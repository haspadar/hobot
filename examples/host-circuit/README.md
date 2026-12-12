# Configure the shared host circuit

Build and run the deterministic example from the repository root:

```sh
go build -o /tmp/hobot ./cmd/hobot
go run ./examples/host-circuit -hobot /tmp/hobot
```

It starts two native Hobot processes in sequence and its own loopback HTTP fixtures. It verifies the default three-failure cutoff, then the [partial override](override.json): an ordinary 403 after three final 503 operations reaches the fixture and resets the streak; five subsequent final 503 operations reach the fixture, then the next operation receives service HTTP 503 without reaching it. No external source, browser, TLS emulation or solver is used. Each operation sets `retry: false` to make fixture call counts unambiguous. The program stops its child processes on completion

## Server settings

| Setting | Flag | Shipped default | Allowed values |
| --- | --- | --- | --- |
| `serve.host_failure_threshold` | `--host-failure-threshold` | 3 | Integer 1..100 |
| `serve.host_failure_cooldown` | `--host-failure-cooldown` | `"30s"` | Duration 1ms..30m |

```sh
/tmp/hobot serve --config examples/host-circuit/override.json --print-config
/tmp/hobot serve --config examples/host-circuit/override.json
```

Values are embedded from [defaults.json](../../internal/hobot/defaults.json), overlaid by `--config`, then explicit flags. Zero/off, null and invalid types fail startup. There is no new environment override. A restart is required to change this process policy. For containers, mount the partial file and pass `serve --config /config/hobot.json --addr 0.0.0.0:3030 --allow-wildcard`

The cooldown controls both the quiet interval that expires a failure streak and the open-circuit pause. A failed recovery probe reopens for the configured pause; one probe at a time is admitted. Raising the threshold changes admission only. It adds no automatic attempts and does not change request deadlines, retry policies, 250ms pacing, host/global/browser capacity, selected route or terminal refusal rules

## Safety guard versus donor phase budget

| Concern | Shared server circuit | Donor phase orchestration |
| --- | --- | --- |
| Owner | Hobot administrator, one immutable process policy | Calling application |
| State identity | Requested host and selected outbound route, shared across callers and modes | A donor phase/run as defined by the caller |
| Counting | Final eligible operation outcomes after retries | Final logical fetch failures in that phase |
| Failure classes | Existing temporary network failures and ordinary HTTP 502/503/504 | Caller-defined reachability semantics |
| Reset | Attributable answer, configured quiet interval, successful recovery probe | Typically a healthy logical result or new phase |
| Stop signal | Next operation gets API HTTP 503 with `error: "upstream circuit is open"` | Orchestrator stops when its run budget is reached |

An upstream 503 still returns API HTTP 200 with `status: 503`; the operation that reaches the server threshold retains that result. A service admission failure has API HTTP 503 and `error`, with no upstream `status`. Inspect both layers

There is no per-operation breaker policy, caller scope, disabling option or runtime policy switching. All calls to a process share its fixed settings, so different caller budgets cannot create or mix separate server policy states. Other selected routes retain independent circuits and still share host pacing/capacity. Do not rotate routes to evade an open circuit

For an orchestrator with a five-final-failure run budget, a server threshold of five removes the earlier default cutoff at three in an isolated run. It does not implement that run budget: other callers may already have contributed failures, the server streak expires after the configured quiet interval, and its status classification is narrower. Existing circuit accounting does not classify HTTP 500/429/challenge like a legacy wrapper that counts every outage exception. Ordinary 401/403 remain terminal and reset server reachability; a `Cf-Mitigated` response remains terminal and is not an ordinary temporary failure. Cancellation/local processing errors are not donor outages. Keep phase stopping in the orchestrator and retries of an individual request in Hobot

Agents integrating a caller should report the effective server settings, distinguish upstream from service status, and verify on controlled local fixtures. Do not infer a supported fetch method from these settings, contact live sources to test a threshold, enable hidden retries or relax refusal handling
