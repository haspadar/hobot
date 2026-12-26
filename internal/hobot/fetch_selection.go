package hobot

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"
)

// fetchDiscovery is a wire selector, never a request to replay caller headers.
type fetchDiscovery struct {
	enabled  bool
	TTL      string  `json:"ttl,omitempty"`
	Contains *string `json:"contains,omitempty"`
	Matches  *string `json:"matches,omitempty"`
}

func (d fetchDiscovery) IsZero() bool { return !d.enabled }
func (d fetchDiscovery) MarshalJSON() ([]byte, error) {
	if d.TTL == "" && d.Contains == nil && d.Matches == nil {
		return json.Marshal(d.enabled)
	}
	type fields fetchDiscovery
	return json.Marshal(fields(d))
}
func (d *fetchDiscovery) UnmarshalJSON(data []byte) error {
	*d = fetchDiscovery{}
	if bytes.Equal(data, []byte("false")) {
		return nil
	}
	if bytes.Equal(data, []byte("true")) {
		d.enabled = true
		return nil
	}
	fields, err := retryObjectFields(data)
	if err != nil {
		return errors.New("discover must be a boolean or object")
	}
	for name, value := range fields {
		if (name != "ttl" && name != "contains" && name != "matches") || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return errors.New("invalid discover fields")
		}
	}
	type discoveryJSON fetchDiscovery
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode((*discoveryJSON)(d)); err != nil {
		return errors.New("invalid discover field type")
	}
	d.enabled = true
	if _, set := fields["ttl"]; set {
		if _, err := d.ttl(); err != nil || d.TTL == "" {
			return errors.New("discover ttl must be a positive duration")
		}
	}
	_, err = d.checks()
	return err
}
func (d fetchDiscovery) ttl() (time.Duration, error) {
	if d.TTL == "" {
		return time.Hour, nil
	}
	duration, err := time.ParseDuration(d.TTL)
	if err != nil || duration <= 0 {
		return 0, errors.New("discover ttl must be a positive duration")
	}
	return duration, nil
}
func (d fetchDiscovery) checks() (discoveryContentChecks, error) {
	var checks discoveryContentChecks
	if d.Contains != nil {
		checks = append(checks, discoveryContentCheck{flag: "--contains", index: 1, value: *d.Contains})
	}
	if d.Matches != nil {
		checks = append(checks, discoveryContentCheck{flag: "--matches", index: 1, value: *d.Matches})
	}
	return checks, checks.validate()
}
func (o Operation) validateFetchSelection() error {
	explicit := o.proxySet || o.directRoute || (o.Proxy != "" && !o.selectedRoute)
	if (explicit && (o.Proxies != nil || o.Discover.enabled)) || (o.Proxies != nil && o.Discover.enabled) {
		return errors.New("provide only one of proxy, proxies or active discover")
	}
	if o.Proxies != nil {
		if len(o.Proxies) == 0 {
			return errors.New("proxies must contain endpoint aliases")
		}
		seen := map[string]bool{}
		for _, name := range o.Proxies {
			if !validRouteName(name) || seen[name] {
				return errors.New("proxies requires unique nonempty endpoint aliases")
			}
			seen[name] = true
		}
	}
	if !o.Discover.enabled {
		return nil
	}
	if o.Mode != "plain" || len(o.Requests) != 1 || o.Requests[0].Method != "GET" || len(o.Requests[0].Body) != 0 {
		return errors.New("discover requires one bodyless plain GET")
	}
	if unsafeFetchDiscoveryURL(o.Requests[0].URL) {
		return errors.New("discover URL contains sensitive parameters")
	}
	if _, err := o.Discover.ttl(); err != nil {
		return err
	}
	_, err := o.Discover.checks()
	return err
}

// A discovery URL can reach every configured endpoint. URL.Query silently
// drops malformed pairs, so reject ambiguous query strings before fan-out.
func unsafeFetchDiscoveryURL(raw string) bool {
	if sensitiveDiagnosticURL(raw) {
		return true
	}
	target, err := url.Parse(raw)
	if err != nil {
		return true
	}
	values, err := url.ParseQuery(target.RawQuery)
	if err != nil {
		return true
	}
	for name := range values {
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "auth", "key", "api-key", "access-key", "sig", "passwd", "pwd":
			return true
		}
	}
	return false
}

// Route capabilities are checked for the entire selection before diagnostics or
// any outgoing request; error text deliberately excludes aliases and endpoints.
func (h *FetchHandler) validateFetchRoutes(o Operation) error {
	if o.Proxies == nil && !o.Discover.enabled {
		return nil
	}
	if err := h.validateCapabilities(o); err != nil {
		return err
	}
	seen := map[*proxySlot]bool{}
	for _, name := range o.Proxies {
		if h.rotation == nil || h.rotation.byName[name] == nil || h.proxies[name] == nil {
			return errors.New("proxies requires configured endpoint aliases")
		}
		slot := h.rotation.byName[name]
		if seen[slot] {
			return errors.New("proxies contains duplicate endpoint URLs")
		}
		seen[slot] = true
		candidate := o
		candidate.Proxy = name
		if _, err := h.operationFetcher(candidate); err != nil {
			return err
		}
	}
	return nil
}

func (h *FetchHandler) fetchRouteNames(o Operation) []string {
	if o.discoveryEntry != nil {
		return h.selectionCache.names(o.discoveryKey, o.discoveryEntry)
	}
	return o.Proxies
}

func (r *proxyRotation) reserveSelected(mode string, names []string, used map[*proxySlot]bool) (string, func()) {
	if r == nil {
		return "", nil
	}
	allowed := make(map[*proxySlot]string, len(names))
	for _, name := range names {
		if slot := r.byName[name]; slot != nil {
			allowed[slot] = name
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	// The global cursor rotates independent calls; names retain the caller's aliases.
	for offset := range len(r.order) {
		i := (r.next + offset) % len(r.order)
		slot := r.byName[r.order[i]]
		name, ok := allowed[slot]
		if !ok || used[slot] || slot.active != 0 || (mode == "browser" && !slot.browserCompatible) {
			continue
		}
		if used != nil {
			used[slot] = true
		}
		slot.active++
		r.next = (i + 1) % len(r.order)
		return name, func() { r.mu.Lock(); slot.active--; r.mu.Unlock() }
	}
	return "", nil
}

var errNoDiscoveredProxy = errors.New("discovery found no working proxy")
