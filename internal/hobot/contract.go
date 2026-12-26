package hobot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/haspadar/hobot/internal/htmlextract"
	"github.com/haspadar/hobot/internal/jsonpointer"
	"golang.org/x/net/http/httpguts"
)

const (
	maxInput      = 1 << 20
	maxOutput     = 4 << 20
	maxRequests   = 8
	maxSteps      = 16
	maxResults    = 8
	maxJSONSource = 16 << 20
)

type Operation struct {
	Proxies          []string       `json:"proxies,omitempty"`
	Discover         fetchDiscovery `json:"discover,omitzero"`
	proxySet         bool
	selectedRoute    bool
	discoveryKey     fetchDiscoveryKey
	discoveryEntry   *fetchDiscoveryEntry
	ForbiddenRetries *int `json:"forbidden_retries,omitempty"`
	HTMLMaxNodes     int  `json:"html_max_nodes,omitempty"`
	// singleRequest preserves the accepted wire form on an execution copy.
	singleRequest bool
	directRoute   bool // Explicit empty proxy bypasses automatic endpoint selection.

	DelayBeforeMS    int          `json:"delay_before_ms,omitempty"`
	RetryPolicy      *RetryPolicy `json:"retry_policy,omitempty"`
	OverallTimeoutMS int          `json:"overall_timeout_ms,omitempty"`
	AttemptTimeoutMS int          `json:"attempt_timeout_ms,omitempty"`
	timeoutSet       bool
	idleTimeoutSet   bool
	Retry            optionalBool     `json:"retry,omitzero"`
	Proxy            string           `json:"proxy,omitempty"`
	TLSFingerprint   string           `json:"tls_fingerprint,omitempty"`
	BrowserMode      string           `json:"browser_mode,omitempty"`
	Mode             string           `json:"mode"`
	WaitUntil        string           `json:"wait_until,omitempty"`
	BodyEncoding     string           `json:"body_encoding,omitempty"`
	Request          *Request         `json:"request,omitempty"`
	Requests         []Request        `json:"requests,omitempty"`
	Steps            []Step           `json:"steps,omitempty"`
	Result           *ResultSelection `json:"result,omitempty"`
	Results          namedSelections  `json:"results,omitempty"`
	TimeoutMS        int              `json:"timeout_ms,omitempty"`
	IdleTimeoutMS    int              `json:"idle_timeout_ms,omitempty"`
}

// optionalBool distinguishes an omitted option from an explicit boolean.
type optionalBool struct {
	value bool
	set   bool
}

func (b *optionalBool) UnmarshalJSON(data []byte) error {
	if !bytes.Equal(data, []byte("true")) && !bytes.Equal(data, []byte("false")) {
		return fmt.Errorf("retry must be a boolean")
	}
	b.value = bytes.Equal(data, []byte("true"))
	b.set = true
	return nil
}

func (b optionalBool) MarshalJSON() ([]byte, error) {
	return json.Marshal(b.value)
}

type namedSelections map[string]ResultSelection

func (s *namedSelections) UnmarshalJSON(data []byte) error {
	if bytes.Equal(data, []byte("null")) {
		return fmt.Errorf("results must be an object")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode((*map[string]ResultSelection)(s))
}

type Request struct {
	Method        string            `json:"method,omitempty"`
	URL           string            `json:"url"`
	Headers       map[string]string `json:"headers,omitempty"`
	Body          json.RawMessage   `json:"body,omitempty"`
	Solver        string            `json:"solver,omitempty"`
	cloudflareSet bool
	Cloudflare    bool `json:"cloudflare,omitempty"`
}
type Step struct {
	Action          string         `json:"action"`
	Selector        string         `json:"selector,omitempty"`
	DurationMS      *int           `json:"duration_ms,omitempty"`
	WaitForResponse *ResponseMatch `json:"wait_for_response,omitempty"`
}
type ResponseMatch struct {
	Method string `json:"method"`
	URL    string `json:"url"`
	SaveAs string `json:"save_as"`
}
type ResultSelection struct {
	HTMLTextPaths *[]string           `json:"html_text_paths,omitempty"`
	Optional      selectionBool       `json:"optional,omitempty"`
	Pattern       string              `json:"pattern,omitempty"`
	XMLSchema     *xmlSchema          `json:"xml_schema,omitempty"`
	Schema        *htmlextract.Schema `json:"schema,omitempty"`
	Type          string              `json:"type,omitempty"`
	Selector      string              `json:"selector,omitempty"`
	From          string              `json:"from,omitempty"`
	Pointer       *string             `json:"pointer,omitempty"`
}

// BodyError describes an interrupted upstream refusal; Body contains no partial bytes.
type BodyError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type Result struct {
	initialForbidden bool
	Status           int                        `json:"status"`
	Headers          http.Header                `json:"headers"`
	Body             string                     `json:"body"`
	BodyEncoding     string                     `json:"body_encoding,omitempty"`
	BodyError        *BodyError                 `json:"body_error,omitempty"`
	Results          map[string]json.RawMessage `json:"results,omitempty"`
	upstreamURL      string
	recovery         map[string]fetchOutcome
}
type Fetcher interface {
	Fetch(context.Context, Operation) (Result, error)
}

func validURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil
}
func validMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return true
	}
	return false
}
func (r *Request) validate() error {
	if r.Solver != "" && (r.cloudflareSet || r.Cloudflare) {
		return fmt.Errorf("solver and cloudflare cannot be combined")
	}
	if r.Solver != "" && !validSolverName(r.Solver) {
		return fmt.Errorf("invalid solver alias")
	}
	if r.Method == "" {
		r.Method = http.MethodGet
	}
	if !validMethod(r.Method) || !validURL(r.URL) {
		return fmt.Errorf("invalid method or http(s) URL")
	}
	for name, value := range r.Headers {
		if !httpguts.ValidHeaderFieldName(name) || !httpguts.ValidHeaderFieldValue(value) {
			return fmt.Errorf("invalid header")
		}
	}
	return nil
}
func (o Operation) validate() error {
	_, err := prepareOperation(o)
	return err
}

func (o *Operation) validatePrepared() error {
	if o.ForbiddenRetries != nil && (*o.ForbiddenRetries < 0 || *o.ForbiddenRetries > 9) {
		return fmt.Errorf("forbidden_retries must be 0..9")
	}
	if o.Mode == "" {
		o.Mode = "plain"
	}
	if o.BrowserMode != "" && (o.Mode != "browser" || (o.BrowserMode != "headless" && o.BrowserMode != "headed")) {
		return fmt.Errorf("browser_mode requires browser mode and headless or headed")
	}
	if err := validatePlainDelay(o.DelayBeforeMS, o.Mode); err != nil {
		return err
	}
	if o.TLSFingerprint != "" && o.Mode != "plain" {
		return fmt.Errorf("tls_fingerprint requires plain mode")
	}
	if o.WaitUntil != "" && (o.Mode != "browser" || (o.WaitUntil != "load" && o.WaitUntil != "domcontentloaded")) {
		return fmt.Errorf("wait_until requires browser mode and load or domcontentloaded")
	}
	if o.Retry.set && o.Mode != "plain" {
		return fmt.Errorf("retry requires plain mode")
	}
	if o.BodyEncoding != "" {
		if o.BodyEncoding != "base64" {
			return fmt.Errorf("body_encoding must be base64")
		}
		if (o.Mode != "plain" && o.Mode != "browser") || o.Results != nil {
			return fmt.Errorf("body_encoding requires a single-result plain or browser operation")
		}
	}
	if o.TimeoutMS == 0 {
		o.TimeoutMS = shippedConfiguration().RequestDefaults.TimeoutMS
	}
	if o.TimeoutMS < 1 || o.TimeoutMS > 300000 {
		return fmt.Errorf("timeout_ms must be 1..300000")
	}
	if o.IdleTimeoutMS < 0 || o.IdleTimeoutMS > 300000 {
		return fmt.Errorf("idle_timeout_ms must be 0..300000")
	}
	if o.IdleTimeoutMS > 0 && o.Mode != "plain" {
		return fmt.Errorf("idle_timeout_ms requires plain mode")
	}
	if (o.Request == nil) == (o.Requests == nil) {
		return fmt.Errorf("provide request or requests")
	}
	if o.Request != nil {
		o.Requests = []Request{*o.Request}
	}
	if len(o.Requests) == 0 || len(o.Requests) > maxRequests {
		return fmt.Errorf("requests must contain 1..8 entries")
	}
	for i := range o.Requests {
		if err := o.Requests[i].validate(); err != nil {
			return err
		}
	}
	if err := o.validateFetchSelection(); err != nil {
		return err
	}
	if err := o.validateRetryPolicy(); err != nil {
		return err
	}
	switch o.Mode {
	case "plain":
		if o.TLSFingerprint != "" {
			if !validTLSFingerprint(o.TLSFingerprint) {
				return fmt.Errorf("unknown tls_fingerprint")
			}
			if o.RetryPolicy != nil && o.RetryPolicy.ReadOnlyPost {
				return fmt.Errorf("tls_fingerprint cannot be combined with read_only_post")
			}
		}
		if len(o.Steps) > 0 || (o.Result != nil && *o.Result != (ResultSelection{})) {
			return fmt.Errorf("plain does not accept steps or result")
		}
		if o.Results != nil {
			return o.validateSelections(nil)
		}
	case "browser":
		return o.validateBrowser()
	default:
		return fmt.Errorf("unknown mode")
	}
	return nil
}
func (o Operation) validateBrowser() error {
	if o.BodyEncoding == "base64" && (len(o.Steps) != 0 || o.Result != nil || o.Results != nil || o.WaitUntil != "" || o.RetryPolicy != nil) {
		return fmt.Errorf("browser base64 does not accept steps, result, results, wait_until or retry_policy")
	}
	if o.Request == nil || len(o.Requests) != 1 || o.Requests[0].Method != "GET" || len(o.Requests[0].Body) > 0 {
		return fmt.Errorf("browser requires a single GET request without body")
	}
	if o.Requests[0].protected() {
		return fmt.Errorf("cloudflare is not supported in browser mode")
	}
	if len(o.Steps) > maxSteps {
		return fmt.Errorf("too many steps")
	}
	headers := make(map[string]bool, len(o.Requests[0].Headers))
	for name := range o.Requests[0].Headers {
		canonical := http.CanonicalHeaderKey(name)
		if headers[canonical] {
			return fmt.Errorf("duplicate browser header %q", name)
		}
		headers[canonical] = true
		switch canonical {
		case "Accept", "Accept-Language", "User-Agent":
		default:
			return fmt.Errorf("unsupported browser header %q", name)
		}
	}
	names := map[string]bool{}
	for _, step := range o.Steps {
		if step.Action == "wait" {
			if step.DurationMS == nil || *step.DurationMS < 1 || *step.DurationMS > 30000 || step.Selector != "" || step.WaitForResponse != nil {
				return fmt.Errorf("wait requires duration_ms 1..30000 without selector or wait_for_response")
			}
			continue
		}
		if step.DurationMS != nil {
			return fmt.Errorf("duration_ms requires wait action")
		}
		if step.Selector == "" || len(step.Selector) > 1024 {
			return fmt.Errorf("invalid selector")
		}
		if step.Action != "click" && step.Action != "wait_for" {
			return fmt.Errorf("unknown action")
		}
		if m := step.WaitForResponse; m != nil {
			if step.Action != "click" || !validMethod(m.Method) || !validURL(m.URL) || m.SaveAs == "" || len(m.SaveAs) > 64 || names[m.SaveAs] {
				return fmt.Errorf("invalid wait_for_response")
			}
			names[m.SaveAs] = true
		}
	}
	return o.validateSelections(names)
}

func (o Operation) validateSelections(sources map[string]bool) error {
	if err := htmlextract.ValidateNodeLimit(o.HTMLMaxNodes); err != nil {
		return err
	}
	if o.HTMLMaxNodes != 0 && !hasHTMLSelections(o.Results) {
		return fmt.Errorf("html_max_nodes requires named html_value results")
	}
	if o.Results == nil {
		return o.singleResult().validate(sources, false, o.Mode)
	}
	if o.Result != nil {
		return fmt.Errorf("provide result or results, not both")
	}
	if len(o.Results) == 0 || len(o.Results) > maxResults {
		return fmt.Errorf("results must contain 1..%d entries", maxResults)
	}
	for name, selection := range o.Results {
		if name == "" || len(name) > 64 {
			return fmt.Errorf("invalid result name")
		}
		if err := selection.validate(sources, true, o.Mode); err != nil {
			return fmt.Errorf("result %q: %w", name, err)
		}
	}
	return nil
}

func (o Operation) singleResult() ResultSelection {
	if o.Result == nil {
		return ResultSelection{}
	}
	return *o.Result
}

func (s ResultSelection) validate(sources map[string]bool, named bool, mode string) error {
	if s.HTMLTextPaths != nil {
		if s.Type != "json_value" {
			return fmt.Errorf("html_text_paths requires json_value")
		}
		if err := htmlextract.ValidateHTMLTextPaths(*s.HTMLTextPaths); err != nil {
			return err
		}
	}
	if s.Optional != "" && string(s.Optional) != "true" && string(s.Optional) != "false" {
		return fmt.Errorf("optional must be a boolean")
	}
	if mode == "plain" && s.Type != "json_value" && s.Type != "html_value" && s.Type != "xml_value" && s.Type != "regex_matches" {
		return fmt.Errorf("plain results only accept json_value, html_value, xml_value or regex_matches")
	}
	if s.Type == "" && named {
		return fmt.Errorf("result type is required")
	}
	if s.Type != "json_value" && s.Optional != "" {
		return fmt.Errorf("optional requires json_value")
	}
	if s.Type != "json_value" && s.Pointer != nil {
		return fmt.Errorf("pointer requires json_value")
	}
	if s.Type != "html_value" && s.Schema != nil {
		return fmt.Errorf("schema requires html_value")
	}
	if s.XMLSchema != nil && s.Type != "xml_value" {
		return fmt.Errorf("xml_schema requires xml_value")
	}
	if s.Pattern != "" && s.Type != "regex_matches" {
		return fmt.Errorf("pattern requires regex_matches")
	}
	switch s.Type {
	case "regex_matches":
		if !named || s.Selector != "" || s.From != "" {
			return fmt.Errorf("regex_matches requires named results without selector or from")
		}
		_, _, err := compileTextPattern(s.Pattern)
		return err
	case "xml_value":
		if mode != "plain" || !named || s.XMLSchema == nil || s.Selector != "" || s.From != "" {
			return fmt.Errorf("xml_value requires plain named results and xml_schema")
		}
		return s.XMLSchema.validate()
	case "", "html":
		if s.Selector != "" || s.From != "" {
			return fmt.Errorf("html does not accept selector or from")
		}
	case "text":
		if s.Selector == "" || len(s.Selector) > 1024 || s.From != "" {
			return fmt.Errorf("text requires selector")
		}
	case "response_body":
		if !sources[s.From] || s.Selector != "" {
			return fmt.Errorf("response_body requires a saved response")
		}
	case "html_value":
		if !named || s.Schema == nil || s.Selector != "" || s.From != "" {
			return fmt.Errorf("html_value requires a named result and schema without selector or from")
		}
		return htmlextract.Validate(*s.Schema)
	case "json_value":
		if !named || s.Pointer == nil || !jsonpointer.Valid(*s.Pointer) {
			return fmt.Errorf("json_value requires a named result and a valid pointer")
		}
		if mode == "plain" {
			if s.Selector != "" || s.From != "" {
				return fmt.Errorf("plain json_value uses the final response body")
			}
		} else if (s.Selector == "") == (s.From == "") || len(s.Selector) > 1024 ||
			(s.From != "" && !sources[s.From]) {
			return fmt.Errorf("browser json_value requires a selector or a saved response")
		}
	default:
		return fmt.Errorf("unknown result type")
	}
	return nil
}
func (o Operation) timeout() time.Duration {
	if o.OverallTimeoutMS > 0 {
		return time.Duration(o.OverallTimeoutMS) * time.Millisecond
	}
	return time.Duration(o.TimeoutMS) * time.Millisecond
}
func (r Request) body() []byte {
	var s string
	if json.Unmarshal(r.Body, &s) == nil {
		return []byte(s)
	}
	return r.Body
}

func emptyResponseStatus(status int) bool {
	return status == http.StatusNoContent || status == http.StatusResetContent
}

type selectionBool string

func (b *selectionBool) UnmarshalJSON(data []byte) error {
	switch string(data) {
	case "true", "false":
		*b = selectionBool(data)
		return nil
	default:
		return fmt.Errorf("optional must be a boolean")
	}
}

func (b selectionBool) MarshalJSON() ([]byte, error) {
	if b == "" {
		return []byte("false"), nil
	}
	return []byte(b), nil
}
