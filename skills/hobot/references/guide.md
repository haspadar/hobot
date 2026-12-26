# Hobot task index

Prefer documentation from the matching release or checkout. Links below point to the current main branch. Read only the page needed for the question.

| Question | Reference |
| --- | --- |
| How do I install the CLI? | [CLI](https://github.com/haspadar/hobot/blob/main/reference/cli.md) |
| What did a diagnostic attempt mean? | [Reports, checks and persistent routes](https://github.com/haspadar/hobot/tree/main/examples/discover) |
| Which operation should I use? | [Recipe index](https://github.com/haspadar/hobot/tree/main/examples) |
| What fields are allowed? | [HTTP contract](https://github.com/haspadar/hobot/blob/main/reference/http.md) and [OpenAPI](https://raw.githubusercontent.com/haspadar/hobot/main/openapi.yaml) |
| How do I wait for content or capture a response? | [Browser](https://github.com/haspadar/hobot/blob/main/reference/browser.md) and [click example](https://github.com/haspadar/hobot/tree/main/examples/ajax-capture) |
| How do I extract typed values? | [HTML schemas](https://github.com/haspadar/hobot/blob/main/reference/extraction.md) |
| Why did the request stop? | [Errors](https://github.com/haspadar/hobot/blob/main/reference/errors.md) and [timeouts](https://github.com/haspadar/hobot/blob/main/reference/reliability.md) |

## Offline essentials

For ordinary HTTP use `POST /fetch` with JSON `{"request":{"url":"https://example.invalid/"}}`. A response can contain upstream `status` and `body` or named `results`. Check the service status, then upstream status, incomplete body errors and expected content. A service failure has its own HTTP status and `error`.

For JavaScript use `"mode":"browser"` with a single GET. For example, add `"steps":[{"action":"wait_for","selector":"h1"}]` and `"result":{"type":"text","selector":"h1"}`. Browser actions stay in the same page. For an AJAX response, place `wait_for_response` on the triggering click and select its `save_as` name using `from`.

For supplied HTML use `POST /extract` with `{"html":"<h1>Pear</h1>","results":{"title":{"type":"html_value","schema":{"selector":"h1"}}}}`. No target URL is needed.

By default (`--transport all`), discovery tries every eligible method and solver, even after success or refusal. For applications, select a matching HTTP 200 attempt with a nonempty command and send only its `operation` object to the configured service with `POST /fetch`. Skip redacted attempts. See the [Go client](https://github.com/haspadar/hobot/tree/main/examples/fetch-go). Interactive reports support click/Enter to expand a row, `j` to copy JSON, `s` to skip a candidate and `d` for details. Discovery exits automatically with a preferred operation and the latest report path. Use `--json` for automation. Repeated `--contains`, `--not-contains`, `--matches` and `--not-matches` combine with AND over the body. The optional JSON `content_check_failed` identifies the first failed condition without its value. Content flags require a URL and cannot accompany `--print-config`. Keep checks read-only

For example, a terminal row labeled HTTP + Solver / FlareSolverr corresponds to `method: "cloudflare"` and `route: "solver:flaresolverr"` with the default configuration. A solver name describes the discovery attempt. The receiving service resolves the exported solver alias. A `cloudflare_tls` attempt additionally exports `tls_fingerprint: "chrome_154"`; all solver HTTP attempts precede all solver TLS attempts, across eligible proxy and direct routes. Use the [report example](https://github.com/haspadar/hobot#agents-and-scripts) for the machine-readable fields.

The trusted profile is `hobot/diagnose.json` under the OS user configuration directory. A missing file uses defaults. No proxy limit means direct discovery only. With `diagnose.proxy_limit` set to zero, all responsive distinct endpoints are selected in sorted alias order. Values 1–256 select at most that many responsive endpoints, deduplicating identical endpoint identities. Check `unavailable_proxies` separately from source attempts. Direct fallback requires `direct_last: true`. If all proxies are unavailable, it permits the entire direct ladder. `--proxy-limit` takes precedence for the current run only, leaving the user file unchanged. `direct_last` requires an explicit limit, including zero.


URL discovery keeps the initial request GET and allows page-initiated POST requests in its browser attempt without address lists, flags or confirmation. Attempts can repeat page actions; the caller accepts this risk. Other method restrictions, child-target guards, refusal handling, cancellation and deadlines remain enabled. Request and response content is not logged

## Browser modes

Ordinary discovery prefers actual headed Chromium header capture (private Xvfb on Linux), with native headless fallback if unavailable. Capture aborts before source transmission. Default complete Linux Docker discovery independently tests headless (`method: "browser"`) and headed (`method: "browser_headed"`) Chromium on every eligible route after HTTP, TLS and both solver groups. Each headed Linux attempt uses a separate private Xvfb; display startup failure fails the attempt without headless fallback. Native browser stages outside Linux default to headless only. Explicit `--headed` preserves headed capture and headed-only testing

Keep the exported `browser_mode` in replay operations. It accepts only `headless` and `headed`, requires `mode: "browser"` and affects only that operation. Omission preserves the service setting; null, empty strings and unknown values are errors. Otherwise equal routes prefer headless over headed

Header capture is independent of browser stages: headless and headed navigations keep their own native network and JavaScript identities. Captured headers are reused only by plain transports, never across browser modes

Client JSON, clipboard, curl, report operations and templates omit inherited request defaults and diagnostic `retry: false`, so replay inherits ordinary service retries and timeouts. Keep required solver timeout deviations and explicit direct or named proxy routes

## HTTP-only discovery and terminal inspection

`hobot discover <url> --transport http --proxy-limit 0` runs only plain HTTP across all responsive distinct configured routes. It retains ordinary Chromium header capture, content checks, redirects, deadlines, cancellation and exports, but skips TLS profiles, browser navigation candidates and all solver preparation and calls. Omission of the transport flag or `--transport all` preserves the full ladder. An omitted proxy limit remains direct-only

Proxies initially shows a Selected child with configured names and a selected count excluding direct. Headers initially shows User-Agent, Accept and Accept-Language; an absent value is marked `(not sent)`. Attempts show names instead of proxy numbers. Long values shorten by terminal cell width with an ellipsis; Enter reveals complete wrapped safe text. Endpoints, credentials, cookies and authorization headers stay hidden
