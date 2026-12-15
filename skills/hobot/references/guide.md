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

Discovery tries every eligible method and solver, even after success or refusal. JSON supplies each successful replayable attempt's Operation and serve curl command without local storage. Human TTY output lists private seven-day `hobot fetch --replay <id>` commands for matching HTTP 200 variants and provides independent mouse/Enter expansion of Proxies, Headers, Attempts and each attempt, wheel/arrows scrolling and `d` for safe details. Completed reports stay interactive until q/Esc; `--auto-exit` skips the wait. The result and the same replay commands remain in scrollback. JSON, verbosity flags, redirected streams, background jobs and TERM=dumb never start the tree. Replay runs the stored Operation locally and requires the original diagnostic routes and unchanged named solver. Use JSON for portable agent workflows. Repeated `--contains`, `--not-contains`, `--matches` and `--not-matches` combine with AND over the body. The optional JSON `content_check_failed` identifies the first failed condition without its value. Content flags require a URL and cannot accompany `--print-config`. Keep checks read-only

The trusted profile is `hobot/diagnose.json` under the OS user configuration directory. A missing file uses defaults. No proxy limit means direct discovery only. With `diagnose.proxy_limit` set to 1–256, only responsive proxies count toward the limit. Check `unavailable_proxies` separately from source attempts. Direct fallback requires `direct_last: true`. If all proxies are unavailable, it permits the entire direct ladder. No diagnostic CLI flags change these limits.


URL discovery keeps the initial request GET and allows page-initiated POST requests in its browser attempt without address lists, flags or confirmation. Attempts can repeat page actions; the caller accepts this risk. Other method restrictions, child-target guards, refusal handling, cancellation and deadlines remain enabled. Request and response content is not logged
