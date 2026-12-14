package hobot

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

func diagnoseCommand(args []string, out, stderr io.Writer) error {
	flags := flag.NewFlagSet("diagnose", flag.ContinueOnError)
	flags.SetOutput(stderr)
	c := shippedConfiguration()
	options := addConfigurationFlags(flags)
	addRequestFlags(flags, &c)
	planPath := flags.String("plan", "", "JSON с явным списком cases для одного разрешённого URL")
	discoverURL := flags.String("url", "", "один URL для автоматического подбора способа (взаимоисключающий с --plan)")
	contains := flags.String("contains", "", "признак настоящей страницы: текст, который должен быть в теле")

	flags.DurationVar(&c.Diagnose.Budget.Duration, "budget", c.Diagnose.Budget.Duration, "общий бюджет, от 1ms до 30m")
	flags.IntVar(&c.Diagnose.MaxAttempts, "max-attempts", c.Diagnose.MaxAttempts, fmt.Sprintf("максимум случаев одного запуска, 1..%d; одна попытка на случай", maxDiagnosticAttempts))
	jsonOutput := flags.Bool("json", false, "машиночитаемый отчёт без тел, cookies и URL query")
	curlEnabled := flags.Bool("enable-curl", false, "явно разрешить эталонный curl, если установлен")
	solver := flags.String("flare-solverr", "", "явный loopback endpoint FlareSolverr для контрольного стенда")
	control := flags.Bool("control-fixture", false, "подтвердить локальный контрольный стенд для решателя")
	selected := flags.String("select", "", "имя успешного случая для ручного экспорта Operation")
	output := flags.String("output", "", "новый файл Operation; требует --select")
	flags.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Использование: hobot diagnose --plan plan.json | --url <url> [параметры]\n--plan: полное сравнение явного списка случаев для одного URL; 200 требует явной проверки содержимого\n--url: авто-подбор способа (plain → отпечаток → headers → локальный эталон FlareSolverr → browser), внутри способа прокси по порядку, затем прямой; успех — непустой 2xx без challenge, с проверкой --contains при её наличии\nОтчёт --url: только выполненные попытки по порядку, затем выбранный способ или причина остановки\nДля собственных или разрешённых источников; только GET/HEAD, без повторов\n401/403 или challenge: в --plan останавливают серию, в --url записываются как отказ и подбор продолжается\nURL query скрыт в отчёте; выбранный публичный URL сохраняется в сценарии\nНе помещайте секреты в URL, selectors или обычные headers; фильтр имён не распознаёт произвольные секреты")
		flags.PrintDefaults()
	}
	if err := parseConfiguration(flags, args, &c, options); err != nil {
		return err
	}
	if options.print {
		return printConfiguration(out, c)
	}
	if flags.NArg() != 0 || (*planPath == "" && *discoverURL == "") {
		return errors.New("укажите --plan или --url; справка: hobot diagnose --help")
	}
	if *planPath != "" && *discoverURL != "" {
		return errors.New("--plan и --url взаимоисключающие")
	}
	if *discoverURL != "" {
		if !validURL(*discoverURL) || sensitiveDiagnosticURL(*discoverURL) {
			return errors.New("--url требует http(s) адрес без credentials и секретных параметров")
		}
		if *selected != "" || *output != "" || *curlEnabled {
			return errors.New("--select, --output и --enable-curl применимы только с --plan")
		}
		if *solver != "" && (!*control || !diagnosticLoopback(*solver) || sensitiveDiagnosticURL(*solver) || !diagnosticLoopback(*discoverURL)) {
			return errors.New("FlareSolverr требует --control-fixture и loopback URL источника и решателя")
		}
		return diagnoseURL(*discoverURL, *contains, *solver, c, out, *jsonOutput)
	}
	if *contains != "" {
		return errors.New("--contains применим только с --url")
	}
	if (*selected == "") != (*output == "") {
		return errors.New("--select и --output задаются вместе")
	}
	file, err := os.Open(*planPath)
	if err != nil {
		return errors.New("не удалось открыть план")
	}
	plan, err := readDiagnosticPlan(file)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	config := c.proxyConfig()
	routes, err := config.routes()
	if err != nil {
		return errors.New("некорректный proxy-config")
	}
	cases, err := plan.prepareWithDefaults(routes, c.RequestDefaults)
	if err != nil {
		return err
	}
	if err := diagnosticCapabilities(cases, *curlEnabled, *solver, *control); err != nil {
		return err
	}
	browser := newDiagnosticBrowserFetcher("")
	defer browser.Close()
	fingerprints := newFingerprintPool()
	defer fingerprints.close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	run := diagnosticRun{routes: routes, browser: browser, solver: *solver, budget: c.Diagnose.Budget.Duration, attempts: c.Diagnose.MaxAttempts, fingerprints: fingerprints}
	report := run.execute(ctx, cases)
	if err := writeDiagnosticReport(out, report, *jsonOutput); err != nil {
		return err
	}
	if err := diagnosticOutcome(report, *selected != ""); err != nil {
		return err
	}
	if *selected != "" {
		return exportDiagnostic(cases, report, *selected, *output)
	}
	return nil
}

func diagnosticOutcome(report diagnosticReport, selecting bool) error {
	if report.StopReason != "" {
		return fmt.Errorf("серия остановлена: %s; см. отчёт", report.StopReason)
	}
	for _, item := range report.Cases {
		if item.ClientStatus != "ok" || (!selecting && item.CheckStatus != "pass") {
			return errors.New("диагностика содержит неуспешные случаи; см. отчёт")
		}
	}
	return nil
}

func diagnoseURL(rawURL, contains, solver string, c configuration, out io.Writer, asJSON bool) error {
	browser := newDiagnosticBrowserFetcher("")
	defer browser.Close()
	fingerprints := newFingerprintPool()
	defer fingerprints.close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	routes, err := c.proxyConfig().routes()
	if err != nil {
		return errors.New("некорректный proxy-config")
	}
	selectedRoutes, err := diagnosticRoutes(c.Diagnose, routes)
	if err != nil {
		return err
	}
	run := diagnosticRun{routes: routes, discoveryRoutes: selectedRoutes, browser: browser, solver: solver, fingerprints: fingerprints, budget: c.Diagnose.Budget.Duration, attempts: c.Diagnose.MaxAttempts}
	report := run.discover(ctx, rawURL, contains, c.RequestDefaults)
	if err := writeDiscoveryReport(out, report, asJSON); err != nil {
		return err
	}
	if report.StopReason != "" {
		return errors.New("автоподбор завершился без результата; см. отчёт")
	}
	return nil
}

func diagnosticCapabilities(cases []diagnosticCase, curlEnabled bool, solver string, control bool) error {
	for _, c := range cases {
		if c.Transport == "curl" {
			if !curlEnabled {
				return errors.New("curl требует явного --enable-curl")
			}
			if _, err := exec.LookPath("curl"); err != nil {
				return errors.New("curl недоступен")
			}
			if c.Operation.IdleTimeoutMS != 0 {
				return errors.New("эталонный curl не поддерживает idle_timeout_ms")
			}
		}
		if c.Transport == "flaresolverr" && (!control || !diagnosticLoopback(solver) || !diagnosticLoopback(c.Operation.Request.URL)) {
			return errors.New("FlareSolverr требует --control-fixture и loopback URL источника и решателя")
		}
	}
	return nil
}
func diagnosticLoopback(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || !validURL(raw) {
		return false
	}
	if u.Hostname() == "localhost" {
		return true
	}
	ip := net.ParseIP(u.Hostname())
	return ip != nil && ip.IsLoopback()
}
