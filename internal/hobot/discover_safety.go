package hobot

import (
	"net/url"
	"strings"
)

type diagnosticCase struct {
	Transport string
	Operation Operation
	solverURL string
}

func safeDiagnosticMethod(method string) bool { return method == "GET" || method == "HEAD" }
func sensitiveDiagnosticURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return true
	}
	for name := range u.Query() {
		lower := strings.ToLower(name)
		for _, part := range []string{"token", "secret", "password", "cookie", "session", "signature", "authorization", "api_key", "apikey", "access_key", "credential"} {
			if strings.Contains(lower, part) {
				return true
			}
		}
	}
	return false
}
func diagnosticURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	u.User = nil
	u.RawQuery = ""
	u.ForceQuery = false
	u.Fragment = ""
	u.RawFragment = ""
	return u.String()
}
