package hobot

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// Complete the hashchange before the fallback, rather than depending on which
// command wins the race against the page's hashchange event task.
func TestBrowserFallbackRejectsChangedRoute(t *testing.T) {
	for _, readiness := range []string{"load", "domcontentloaded"} {
		for _, change := range []struct{ name, route, script string }{
			{"path", "/other", ""},
			{"query", "/start?other=1#anchor", ""},
			{"fragment", "/start#other", ""},
			{"page globals", "/other", "window.URL=function(){return {href:location.href}};"},
		} {
			t.Run(readiness+"/"+change.name, func(t *testing.T) {
				browser := NewBrowserFetcher(browserExecutable(t), false)
				defer browser.Close()
				var starts, others atomic.Int32
				changed := make(chan struct{})
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					switch {
					case r.URL.Path == "/start" && r.URL.RawQuery == "":
						starts.Add(1)
						w.Header().Set("Content-Type", "text/html")
						_, _ = fmt.Fprintf(w, `<script>addEventListener('hashchange',()=>{history.replaceState(null,'',%q);%sfetch('/changed')},{once:true})</script>`, change.route, change.script)
					case r.URL.Path == "/changed":
						close(changed)
					case r.URL.Path == "/other" || r.URL.RawQuery != "":
						others.Add(1)
						_, _ = io.WriteString(w, "Other")
					default:
						w.WriteHeader(404)
					}
				}))
				defer upstream.Close()
				parent, err := browser.browserContext(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				tab, closeTab := chromedp.NewContext(parent)
				defer closeTab()
				ctx, cancel := context.WithTimeout(tab, 10*time.Second)
				defer cancel()
				if err := chromedp.Do(ctx, chromedp.Navigate(upstream.URL+"/start#changed")); err != nil {
					t.Fatal(err)
				}
				address := upstream.URL + "/start#anchor"
				operation := Operation{WaitUntil: readiness, Requests: []Request{{URL: address}}}
				navigation, err := initialResponse(ctx, operation, false)
				if err != nil || navigation != nil {
					t.Fatalf("same-document response=%+v err=%v", navigation, err)
				}
				select {
				case <-changed:
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
				result, err := initialResponse(ctx, operation, true)
				if err == nil || err.Error() != "initial navigation changed URL before retry" || starts.Load() != 1 || others.Load() != 0 {
					t.Fatalf("starts=%d others=%d response=%+v err=%v", starts.Load(), others.Load(), result, err)
				}
			})
		}
	}
}
