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
printf '<!doctype html><h1>Container check</h1>\n' > "$fixture/site/index.html"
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
# Run URL discovery without a host display and check the first operation.
# Discovery now keeps trying after the first success, so assert the plain
# success and that the ladder continued past it instead of exactly one attempt.
# Default discovery must not need a display or xvfb-run.
"${compose[@]}" exec -T hobot sh -c 'mkdir -p /tmp/no-xvfb; printf "#!/bin/sh\nexit 99\n" > /tmp/no-xvfb/xvfb-run; chmod +x /tmp/no-xvfb/xvfb-run'
"${compose[@]}" exec -T -e DISPLAY= -e WAYLAND_DISPLAY= -e PATH=/tmp/no-xvfb:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin hobot hobot discover "$url" --contains 'Container check' --json |
    jq -e '.method == "plain" and (.attempts | any(.method == "browser" and .outcome == "success")) and
        (.attempts | any(.route == "solver:flaresolverr" and .outcome == "success")) and
        (.attempts | any(.route == "solver:byparr" and .outcome == "success")) and
        (.operation.request.headers["User-Agent"] | contains("HeadlessChrome/"))'
# Explicit headed mode preserves the isolated Linux Xvfb path.
"${compose[@]}" exec -T -e DISPLAY= -e WAYLAND_DISPLAY= hobot hobot discover "$url" --headed --contains 'Container check' --json |
    jq -e '.method == "plain" and (.attempts | any(.method == "browser" and .outcome == "success")) and
        (.attempts | any(.route == "solver:flaresolverr" and .outcome == "success")) and
        (.attempts | any(.route == "solver:byparr" and .outcome == "success")) and
        (.operation.request.headers["User-Agent"] | contains("Chrome/") and (contains("HeadlessChrome") | not))'
