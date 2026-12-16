package hobot

import (
	"strings"
	"unicode"
)

func safeDiscoveryCopyOperation(o Operation) bool {
	if o.Request == nil || o.Requests != nil || len(o.Steps) != 0 || len(o.Request.Body) != 0 || o.Result != nil || o.Results != nil {
		return false
	}
	if !validURL(o.Request.URL) || sensitiveDiagnosticURL(o.Request.URL) || diagnosticURL(o.Request.URL) != o.Request.URL {
		return false
	}
	if o.Mode != "plain" && o.Mode != "browser" {
		return false
	}
	// Discovery only captures these three portable, noncredential headers.
	for key, value := range o.Request.Headers {
		if key != "User-Agent" && key != "Accept" && key != "Accept-Language" {
			return false
		}
		if strings.ContainsFunc(value, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) {
			return false
		}
	}
	return o.Request.Method == "" || o.Request.Method == "GET"
}
