package hobot

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDiscoveryArgumentsKeepValuesAndOrder(t *testing.T) {
	flags := flag.NewFlagSet("discover", flag.ContinueOnError)
	target := flags.String("url", "", "")
	verbose := flags.Bool("v", false, "")
	checks := addDiscoveryContentFlags(flags)
	args, err := discoveryArguments(flags, []string{"--contains", "--not-matches", "-v", "http://127.0.0.1/", "--not-contains=pear", "--contains", "http://127.0.0.1/value"})
	if err != nil {
		t.Fatal(err)
	}
	if err := flags.Parse(args); err != nil {
		t.Fatal(err)
	}
	want := discoveryContentChecks{
		{flag: "--contains", index: 1, value: "--not-matches"},
		{flag: "--not-contains", index: 1, value: "pear"},
		{flag: "--contains", index: 2, value: "http://127.0.0.1/value"},
	}
	if *target != "http://127.0.0.1/" || !*verbose || flags.NArg() != 0 || !reflect.DeepEqual(*checks, want) {
		t.Fatalf("target=%q verbose=%v remaining=%v checks=%+v", *target, *verbose, flags.Args(), *checks)
	}
}

func TestDiscoverArgumentErrorsBeforeRequests(t *testing.T) {
	var hits atomic.Int32
	source := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer source.Close()
	secret := "hidden-pear"
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"missing", nil},
		{"missing with options", []string{"--json", "-v"}},
		{"extra", []string{source.URL, source.URL + "/" + secret}},
		{"mixed after", []string{source.URL, "--url=" + source.URL + "/" + secret}},
		{"mixed before", []string{"--url", source.URL, source.URL + "/" + secret}},
		{"repeated named", []string{"--url", source.URL, "--url=" + source.URL + "/" + secret}},
		{"empty positional", []string{""}},
		{"empty named", []string{"--url="}},
		{"missing flag value", []string{source.URL, "--contains"}},
		{"invalid regexp", []string{source.URL, "--matches=" + secret + "["}},
		{"invalid bool", []string{source.URL, "--json=" + secret}},
		{"unknown flag value", []string{source.URL, "--unknown=" + secret}},
		{"unknown flag name", []string{source.URL, "--" + secret}},
		{"invalid address", []string{"file:///" + secret}},
		{"positional credentials", []string{"http://user:" + secret + "@127.0.0.1/"}},
		{"named credentials", []string{"--url=http://user:" + secret + "@127.0.0.1/"}},
		{"positional token", []string{source.URL + "?token=" + secret}},
		{"named token", []string{"--url", source.URL + "?token=" + secret}},
		{"print extra", []string{"--print-config", source.URL, secret}},
		{"print mixed", []string{source.URL, "--print-config", "--url=" + source.URL}},
		{"print secret", []string{source.URL + "?token=" + secret, "--print-config"}},
		{"print empty", []string{"--url=", "--print-config"}},
		{"print conditions", []string{"--print-config", "--contains=" + secret}},
		{"terminator", []string{source.URL, "--", "--json=" + secret}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, stderr bytes.Buffer
			err := diagnoseCommand(tc.args, &out, &stderr)
			if err == nil || strings.Contains(err.Error()+out.String()+stderr.String(), secret) || out.Len() != 0 {
				t.Fatalf("error=%v stdout=%s stderr=%s", err, &out, &stderr)
			}
		})
	}
	if hits.Load() != 0 {
		t.Fatalf("requests=%d", hits.Load())
	}
}

func TestDiscoverRemovedOptionsAroundTarget(t *testing.T) {
	for _, name := range []string{"plan", "select", "output", "enable-curl", "max-attempts", "proxy-limit", "proxy_limit", "proxy-config", "config", "timeout-ms", "idle-timeout-ms", "budget"} {
		for _, args := range [][]string{{"--" + name + "=hidden-pear", "http://127.0.0.1/"}, {"http://127.0.0.1/", "--" + name + "=hidden-pear"}} {
			t.Run(name+args[0], func(t *testing.T) {
				var out, stderr bytes.Buffer
				err := diagnoseCommand(args, &out, &stderr)
				if err == nil || !strings.Contains(err.Error(), "flag provided but not defined: -"+name) || strings.Contains(err.Error()+out.String()+stderr.String(), "hidden-pear") {
					t.Fatalf("error=%v stdout=%s stderr=%s", err, &out, &stderr)
				}
			})
		}
	}
}

func TestDiscoverHelpUsesPositionalForm(t *testing.T) {
	for _, option := range []string{"--help", "-h"} {
		var stderr bytes.Buffer
		err := diagnoseCommand([]string{option}, io.Discard, &stderr)
		if !errors.Is(err, flag.ErrHelp) || !strings.Contains(stderr.String(), "Usage: hobot discover <url> [options]") || !strings.Contains(stderr.String(), "compatibility form") {
			t.Fatalf("error=%v help=%s", err, &stderr)
		}
	}
}

func TestDiscoverURLFormsUseLocalTarget(t *testing.T) {
	browserExecutable(t)
	setDiagnosticConfig(t, `{"diagnose":{"solvers":[]}}`)
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<main>pear</main>")
	}))
	defer source.Close()
	for _, args := range [][]string{
		{source.URL, "--contains=pear", "--json"},
		{"--contains=pear", "--json", source.URL},
		{"--contains=pear", source.URL, "--json"},
		{"--url", source.URL, "--contains=pear", "--json"},
		{"--url=" + source.URL, "--contains=pear", "--json"},
		{"--contains=pear", "--json", "--", source.URL},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var out bytes.Buffer
			if err := diagnoseCommand(args, &out, io.Discard); err != nil {
				t.Fatalf("error=%v report=%s", err, &out)
			}
			var report discoveryReport
			if err := json.Unmarshal(out.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
			if len(report.Attempts) != 3 || report.Attempts[0].Outcome != "success" || report.Attempts[0].Operation == nil || report.Attempts[0].Operation.Request.URL != source.URL {
				t.Fatalf("report=%s", &out)
			}
		})
	}
}
