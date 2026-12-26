# Run and configure Hobot

[Reference](README.md) · [Recipes](../examples/)

## Configuration

Shipped configurable defaults live in [`defaults.json`](../internal/hobot/defaults.json), embedded in the standalone binary. For serve and fetch, use one optional partial `--config` override; explicitly supplied flags win. Serve and discover use the same `request_defaults`, while Operation fields express the caller's own requirements. See [configuration scope, precedence, API value semantics and the executable local example](../examples/configuration/)

```sh
hobot serve --config examples/configuration/override.json --timeout-ms 4000 --print-config
```

Discover reads only the trusted per-user configuration; see [persistent diagnostic routes](../examples/discover/#persistent-diagnostic-routes). Serve does not read it

`--print-config` shows effective settings with proxy and solver endpoints redacted, without making requests. Help takes its defaults from the bundled file. For serve, the compatibility flag `--proxy-config` remains available separately from `--config`

Configuration loading resolves bundled defaults, the selected file and supported environment overrides before applying explicit flags once. Repeated discovery conditions retain their command-line order and numbering. Both configuration formats reject null values and duplicate fields recursively, including solver objects inside arrays. Struct field names follow Go's case-insensitive JSON matching; proxy and pool dictionary names are case-sensitive, so `East` and `east` remain distinct. Exact duplicate dictionary names are rejected.

`serve`, `fetch` and `discover` return status zero for `-h` and `--help` without starting work. Unknown flags remain errors

## Network access

The default bind is `127.0.0.1:3030`. The API has no authentication. To listen on another interface, replace the documentation-only address below with a trusted interface's IP:

```sh
go run ./cmd/hobot serve --addr 192.0.2.10:3030
```

Unspecified addresses require an explicit `--allow-wildcard` flag. The image uses it to accept traffic on the container interface; the Compose port mapping restricts host access to loopback. For container-to-container calls, attach only trusted services to the network. The API can make outbound requests on behalf of callers, so keep it off public and untrusted networks.

## Run without Compose

From the repository directory, build the image and run it in the foreground:

```sh
docker build --pull -t hobot .
docker run --rm --init --shm-size=256m \
  --cap-drop=ALL --security-opt no-new-privileges:true \
  --security-opt seccomp=./docker/seccomp.json \
  -p 127.0.0.1:3030:3030 hobot
```

The container runs as a non-root user. The included seccomp profile is based on [Moby’s default profile](https://github.com/moby/profiles/blob/a0fa70805f742f7da15b367770d802ea2a86c68b/seccomp/default.json) and allows Chromium to create the namespaces used by its sandbox. See the [profile license](../docker/LICENSE.seccomp).

For Compose, use `docker compose logs -f hobot` to follow logs and `docker compose down` to stop. Rebuild with `docker compose build --pull --no-cache` to pick up Debian security updates, then run `docker compose up -d`.

## Run from source

With Go 1.27.5 installed, run `go run ./cmd/hobot serve`. Install Chrome or Chromium to use browser mode. For a visible browser window during local debugging, run `go run ./cmd/hobot serve --headed`.

Start with the default limit or an explicit positive integer:

```sh
go run ./cmd/hobot serve
go run ./cmd/hobot serve --host-concurrency 8
```

For `docker run`, append `serve --addr 0.0.0.0:3030 --allow-wildcard --host-concurrency 8` after the image name. Zero, negative and non-integer limits fail startup. Slots include operations waiting for their paced start; exhaustion immediately returns service HTTP 503 with an `error` field. Chromium defaults to one simultaneous scenario.

## Compose concurrency

The image includes headless Chromium. Compose publishes the API at `127.0.0.1:3030` on your machine.

To set an explicit per-host operation limit (20 by default):

```sh
HOBOT_HOST_CONCURRENCY=8 docker compose up --build -d
```

`serve.forbidden_retries` is an integer 0..9 (default 2), counting additional ordinary 403 retries through unused allowed endpoints. Zero disables it. It appears in `serve --print-config`; see [routing exclusions](proxies.md#default-forbidden-recovery).

The optional operation field `forbidden_retries` in `POST /fetch` overrides `serve.forbidden_retries` for that operation only: integer 0..9 additional ordinary 403 retries, so 4 permits at most five attempts. Omission or null preserves the server setting; 0 disables recovery. All route restrictions, safety exclusions and original deadlines still apply.

## Discovery route selection

`diagnose.proxy_limit` is optional: omission means direct-only discovery, zero selects all responsive distinct configured endpoints, and 1 through 256 selects at most that many. Selection probes endpoints without source requests or credentials, deduplicates identical endpoints using sorted names, and never falls back to direct unless `diagnose.direct_last` is true. That field requires an explicit limit, including zero. `--proxy-limit` overrides the file for one discover invocation only; subsequent invocations retain the file's value. Null, negative, noninteger and greater-than-256 values are invalid

`hobot discover <url> --transport http` selects only plain HTTP candidates after ordinary Chromium header capture, without solver dependency startup. Omission or `--transport all` preserves the full ladder. See [the CLI guide](cli.md) for terminal inspection and route names
