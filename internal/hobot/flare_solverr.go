package hobot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/net/http/httpguts"
)

// maxSolverResponse — потолок на тело ответа решателя, чтобы сбойный решатель
// не мог заставить сервис читать в память сколь угодно большой ответ.
const maxSolverResponse = 16 << 20

// flareSolverr — клиент внешнего решателя (FlareSolverr или его Go-порт).
// Проходит проверку Cloudflare и возвращает пропуск — куки и User-Agent.
type flareSolverr struct {
	baseURL    string
	maxTimeout time.Duration
}

func newFlareSolverr(baseURL string, maxTimeout time.Duration) *flareSolverr {
	return &flareSolverr{baseURL: strings.TrimRight(baseURL, "/"), maxTimeout: maxTimeout}
}

// solverError distinguishes temporary failures from invalid configuration or replies.
type solverError struct {
	cause     error
	temporary bool
}

func (e *solverError) Error() string { return e.cause.Error() }
func (e *solverError) Unwrap() error { return e.cause }

func (s *flareSolverr) Solve(ctx context.Context, rawURL string, proxy *url.URL) (Pass, error) {
	if s.maxTimeout < time.Millisecond {
		return Pass{}, &solverError{cause: fmt.Errorf("solver timeout must be at least 1ms")}
	}
	proxyPayload, err := newSolverProxy(proxy)
	if err != nil {
		return Pass{}, &solverError{cause: err}
	}
	endpoint, err := resolveSolverEndpoint(ctx, s.baseURL)
	if err != nil {
		return Pass{}, &solverError{cause: err}
	}
	ctx, cancel := context.WithTimeout(ctx, s.maxTimeout)
	defer cancel()
	payload, err := json.Marshal(solverRequest{
		Cmd:        "request.get",
		URL:        rawURL,
		MaxTimeout: int(s.maxTimeout / time.Millisecond),
		Proxy:      proxyPayload,
	})
	if err != nil {
		return Pass{}, &solverError{cause: safeFetchError(err)}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"/v1", bytes.NewReader(payload))
	if err != nil {
		return Pass{}, &solverError{cause: safeFetchError(err)}
	}
	req.Header.Set("Content-Type", "application/json")
	applySolverProxyHeaders(req, proxyPayload)
	resp, err := solverHTTPClient.Do(req)
	if err != nil {
		return Pass{}, &solverError{cause: safeFetchError(err), temporary: true}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return Pass{}, &solverError{cause: fmt.Errorf("solver answered HTTP %d", resp.StatusCode), temporary: resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500}
	}
	var answer solverResponse
	reader := &solverResponseReader{Reader: io.LimitReader(resp.Body, maxSolverResponse+1)}
	data, err := io.ReadAll(reader)
	if len(data) > maxSolverResponse {
		return Pass{}, &solverError{cause: errors.New("solver response exceeds size limit")}
	}
	if err != nil {
		return Pass{}, &solverError{cause: safeFetchError(err), temporary: reader.err != nil}
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&answer); err != nil {
		return Pass{}, &solverError{cause: &publicFetchError{"solver returned invalid JSON", err}}
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("solver response requires one JSON document")
		}
		return Pass{}, &solverError{cause: &publicFetchError{"solver response requires one JSON document", err}}
	}
	if answer.Status != "ok" {
		return Pass{}, &solverError{cause: errors.New("solver failed to obtain clearance"), temporary: true}
	}
	pass := Pass{Cookie: answer.cookieHeader(), UserAgent: answer.Solution.UserAgent}
	if !answer.hasClearance() || strings.TrimSpace(pass.UserAgent) == "" {
		return Pass{}, &solverError{cause: errors.New("solver returned an incomplete pass")}
	}
	if !httpguts.ValidHeaderFieldValue(pass.Cookie) || !httpguts.ValidHeaderFieldValue(pass.UserAgent) {
		return Pass{}, &solverError{cause: errors.New("solver returned an invalid pass")}
	}
	return pass, nil
}

// solverHTTPClient never follows redirects: proxy credentials in headers and
// the JSON body must not be forwarded to another endpoint.
var solverHTTPClient = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

type solverRequest struct {
	Cmd        string       `json:"cmd"`
	URL        string       `json:"url"`
	MaxTimeout int          `json:"maxTimeout"`
	Proxy      *solverProxy `json:"proxy,omitempty"`
}

// solverProxy — маршрут прокси в форме, которую принимают FlareSolverr и Byparr.
type solverProxy struct {
	URL      string  `json:"url"`
	Username *string `json:"username,omitempty"`
	Password *string `json:"password,omitempty"`
}

// newSolverProxy переводит endpoint из конфигурации маршрутов в форму решателя.
// Credentials выносятся в отдельные поля: FlareSolverr с аутентификацией
// собирает расширение Chrome и требует все три ключа, а Byparr читает их из
// заголовков. Указатели сохраняют пустой пароль в JSON, тогда как отсутствие
// userinfo не отправляет поля вовсе. Значения заголовков проверяются здесь же:
// net/http обрезает пробелы по краям и искажает такие credentials.
func newSolverProxy(endpoint *url.URL) (*solverProxy, error) {
	if endpoint == nil {
		return nil, nil
	}
	proxy := &solverProxy{URL: solverProxyBase(endpoint)}
	if endpoint.User != nil {
		username := endpoint.User.Username()
		password, _ := endpoint.User.Password()
		if !validSolverProxyHeaderValue(username) || !validSolverProxyHeaderValue(password) {
			return nil, errors.New("proxy credentials cannot be sent to the solver")
		}
		proxy.Username = &username
		proxy.Password = &password
	}
	return proxy, nil
}

func validSolverProxyHeaderValue(value string) bool {
	return value == strings.Trim(value, " \t") && utf8.ValidString(value) && httpguts.ValidHeaderFieldValue(value)
}

// solverProxyBase — scheme://host:port без credentials; socks5h переводятся в
// socks5, потому что браузеры решателей не различают эти схемы. Порт по
// умолчанию указывается явно: расширение FlareSolverr форматирует его как %d.
func solverProxyBase(endpoint *url.URL) string {
	scheme := endpoint.Scheme
	if scheme == "socks5h" {
		scheme = "socks5"
	}
	host := endpoint.Host
	if endpoint.Port() == "" {
		host = net.JoinHostPort(endpoint.Hostname(), defaultProxyPort(scheme))
	}
	return scheme + "://" + host
}

func defaultProxyPort(scheme string) string {
	switch scheme {
	case "http":
		return "80"
	case "https":
		return "443"
	case "socks5":
		return "1080"
	default:
		return ""
	}
}

// applySolverProxyHeaders передаёт маршрут Byparr, который читает прокси из
// заголовков X-Proxy-Server/X-Proxy-Username/X-Proxy-Password, а не из тела.
func applySolverProxyHeaders(req *http.Request, proxy *solverProxy) {
	if proxy == nil {
		return
	}
	req.Header.Set("X-Proxy-Server", proxy.URL)
	if proxy.Username != nil {
		req.Header.Set("X-Proxy-Username", *proxy.Username)
		req.Header.Set("X-Proxy-Password", *proxy.Password)
	}
}

type solverResponse struct {
	Status   string `json:"status"`
	Message  string `json:"message"`
	Solution struct {
		Cookies   []solverCookie `json:"cookies"`
		UserAgent string         `json:"userAgent"`
	} `json:"solution"`
}

type solverCookie struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

func (r solverResponse) cookieHeader() string {
	parts := make([]string, 0, len(r.Solution.Cookies))
	for _, c := range r.Solution.Cookies {
		parts = append(parts, c.Name+"="+c.Value)
	}
	return strings.Join(parts, "; ")
}

func (r solverResponse) hasClearance() bool {
	for _, cookie := range r.Solution.Cookies {
		if cookie.Name == "cf_clearance" && strings.TrimSpace(cookie.Value) != "" {
			return true
		}
	}
	return false
}

// Record actual read failures separately from JSON syntax errors such as a
// truncated document delivered in an otherwise complete HTTP response.
type solverResponseReader struct {
	io.Reader
	err error
}

func (r *solverResponseReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		r.err = err
	}
	return n, err
}
