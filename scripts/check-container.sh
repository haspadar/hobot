#!/usr/bin/env bash
set -euo pipefail

fixture=$(mktemp -d)
fixture_pid=
project="hobot-check-$$"
compose=(docker compose -p "$project" -f compose.yaml -f "$fixture/compose.yaml")
cleanup() {
    local status=$?
    if (( status != 0 )); then
        "${compose[@]}" logs >&2 || true
    fi
    "${compose[@]}" down >&2 || true
    if [[ -n "$fixture_pid" ]]; then
        kill "$fixture_pid" 2>/dev/null || true
    fi
    rm -rf "$fixture"
}
trap cleanup EXIT

# Use a non-default timeout to catch a launcher falling back to built-in settings.
export HOBOT_CONFIG="$fixture/profile.json"
jq '.fetch.timeout_ms = 17000' docker/diagnose-compose.json > "$HOBOT_CONFIG"
chmod 644 "$HOBOT_CONFIG"
mkdir "$fixture/site"
printf '<h1>Container check</h1><p id="identity"></p><script>document.getElementById("identity").textContent=navigator.userAgent</script>' > "$fixture/site/index.html"
python3 - "$fixture/site" <<'PYFIXTURE' &
import functools
import http.server
import sys

class Fixture(http.server.SimpleHTTPRequestHandler):
    def end_headers(self):
        self.send_header("Set-Cookie", "cf_clearance=fixture; Path=/")
        super().end_headers()

handler = functools.partial(Fixture, directory=sys.argv[1])
http.server.ThreadingHTTPServer(("0.0.0.0", 3031), handler).serve_forever()
PYFIXTURE
fixture_pid=$!

image=$(docker compose config --format json | jq -er '.services.hobot.image // (.name + "-hobot")')
cat > "$fixture/compose.yaml" <<YAML
services:
  hobot:
    image: $image
    ports: !override
      - "127.0.0.1::3030"
YAML
# Docker Desktop supplies host.docker.internal itself.
if [[ "$(uname -s)" == Linux ]]; then
    cat >> "$fixture/compose.yaml" <<'YAML'
    extra_hosts:
      - "host.docker.internal:host-gateway"
  flaresolverr:
    extra_hosts:
      - "host.docker.internal:host-gateway"
  byparr:
    extra_hosts:
      - "host.docker.internal:host-gateway"
YAML
fi

"${compose[@]}" pull --policy missing flaresolverr byparr
"${compose[@]}" up -d --no-build --pull never
# Invalid local command exercises logging without contacting a source or proxy.
"${compose[@]}" exec -T flaresolverr curl -sS --max-time 10 http://127.0.0.1:8191/v1 \
    -H 'Content-Type: application/json' \
    -d '{"cmd":"log-check","proxy":{"username":"log-user","password":"log-secret-marker"}}' |
    jq -e '.status == "error" and (.message | contains("log-check"))'
"${compose[@]}" logs --no-color flaresolverr > "$fixture/solver.log"
grep -q 'log-check' "$fixture/solver.log"
if grep -q 'log-secret-marker' "$fixture/solver.log"; then
    echo "FlareSolverr logged a proxy password" >&2
    exit 1
fi
for command in discover fetch; do
    COMPOSE_PROJECT_NAME="$project" COMPOSE_FILE="compose.yaml:$fixture/compose.yaml" \
        ./scripts/hobot-docker "$command" --print-config > "$fixture/$command.json"
done
jq -e '.fetch.timeout_ms == 17000 and (.diagnose.solvers | length == 2)' "$fixture/discover.json"
cmp "$fixture/discover.json" "$fixture/fetch.json"
api="http://$("${compose[@]}" port hobot 3030)/fetch"
url=http://host.docker.internal:3031/
curl --retry 10 --retry-connrefused --retry-delay 1 --max-time 10 -sS -o /dev/null "$api"
curl --fail-with-body --max-time 15 -sS "$api" -H 'Content-Type: application/json' \
    -d "{\"request\":{\"url\":\"$url\"}}" |
    jq -e '.status == 200 and (.body | contains("<h1>Container check</h1>"))'
curl --fail-with-body --max-time 45 -sS "$api" -H 'Content-Type: application/json' \
    -d "{\"mode\":\"browser\",\"request\":{\"url\":\"$url\"},\"result\":{\"type\":\"text\",\"selector\":\"h1\"}}" |
    jq -e '.status == 200 and .body == "Container check"'
# Replay both browser operations on the same live API, checking the JavaScript identity.
"${compose[@]}" exec -T -e DISPLAY= -e WAYLAND_DISPLAY= hobot hobot discover "$url" --contains 'Container check' --json > "$fixture/report.json"
jq -e '.method == "plain" and (.attempts | map(.method) ==
    ["plain","tls_fingerprint","cloudflare","cloudflare","cloudflare_tls","cloudflare_tls","browser","browser_headed"]) and
    (.attempts | all(.outcome == "success")) and
    (.attempts[4:6] | map(.operation.request.solver) == ["flaresolverr","byparr"]) and
    (.attempts[4:6] | all(.operation.tls_fingerprint == "chrome_154")) and
    (.attempts[6:] | map(.operation.browser_mode) == ["headless","headed"]) and
    (.operation.request.headers["User-Agent"] | contains("Chrome/") and (contains("HeadlessChrome/") | not)) and
    (.attempts[6:] | all(.operation.request.headers == null)) and
    (.attempts | all(.operation | has("retry") or has("idle_timeout_ms") | not)) and
    (.operation | has("timeout_ms") | not)' "$fixture/report.json"
for mode in headless headed; do
    jq -ce --arg mode "$mode" '.attempts[].operation | select(.browser_mode == $mode) |
        .result = {"type":"text","selector":"#identity"}' "$fixture/report.json" |
        curl --fail-with-body --max-time 45 -sS "$api" -H 'Content-Type: application/json' --data-binary @- |
        jq -e --arg mode "$mode" '.status == 200 and (.body | contains("Chrome/")) and
            ((.body | contains("HeadlessChrome/")) == ($mode == "headless"))'
done
# Missing Xvfb must not hide the headless result or silently substitute it.
"${compose[@]}" exec -T hobot sh -c 'mkdir -p /tmp/no-xvfb; printf "#!/bin/sh\nexit 99\n" > /tmp/no-xvfb/xvfb-run; chmod +x /tmp/no-xvfb/xvfb-run'
"${compose[@]}" exec -T -e DISPLAY= -e WAYLAND_DISPLAY= -e PATH=/tmp/no-xvfb:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin hobot hobot discover "$url" --flare-solverr "" --json |
    jq -e '(.attempts | any(.method == "browser" and .outcome == "success")) and
        (.attempts | any(.method == "browser_headed" and .outcome == "error" and .operation == null))'
"${compose[@]}" exec -T -e DISPLAY= -e WAYLAND_DISPLAY= hobot hobot discover "$url" --headed --flare-solverr "" --json |
    jq -e '.method == "plain" and (.attempts | map(.method) == ["plain","tls_fingerprint","browser_headed"]) and
        .attempts[-1].outcome == "success" and (.operation.request.headers["User-Agent"] | contains("Chrome/") and (contains("HeadlessChrome") | not))'
