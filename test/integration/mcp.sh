#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-or-later
# An agent over MCP: sees a new image, has it applied, and sees a broken one
# rolled back, while the next scheduled cycle is hours away.
# Usage: mcp.sh <neptide-binary>   (uses the local Docker daemon; needs curl, jq)
set -u
BIN=$(realpath "$1"); S=$(mktemp -d); R=127.0.0.1:15001; IMG=$R/neptide-mcp-it:1; APP=neptide-mcp-it-app; PORT=19091; PID=
cleanup() { [ -z "$PID" ] || kill "$PID" 2>/dev/null; docker rm -f $APP $APP-neptide-old neptide-mcp-it-registry >/dev/null 2>&1; docker rmi -f $IMG >/dev/null 2>&1; }
fail() { echo "FAIL: $*"; cat "$S/log" 2>/dev/null; cleanup; exit 1; }
cleanup
docker run -d --name neptide-mcp-it-registry -p $R:5000 registry:3.1 >/dev/null
sleep 2
build() { # $1 = version, $2 = healthcheck
  mkdir -p "$S/ctx" && printf 'FROM alpine:3.23\nRUN echo %s > /version\nHEALTHCHECK --interval=1s --timeout=1s --retries=2 CMD %s\nCMD ["sleep","infinity"]\n' "$1" "$2" > "$S/ctx/Dockerfile"
  docker build -q -t $IMG "$S/ctx" >/dev/null 2>&1 && docker push -q $IMG >/dev/null || fail "build $1"
}
version() { docker exec $APP cat /version; }
build v1 "test -f /version"
docker run -d --init --name $APP --label neptide.enable=true $IMG >/dev/null
export NEPTIDE_MCP_TOKEN=integration-test-token-0123456789abcdef
NEPTIDE_STATUS_FILE=$S/status.json NEPTIDE_SERVICES=false NEPTIDE_STABLE=2s NEPTIDE_HEALTH_TIMEOUT=20s "$BIN" --mcp-listen 127.0.0.1:$PORT 2> "$S/log" & PID=$!
expect() { # the target's state, from neptide status: $1 = jq filter, $2 = value
  local got; got=$("$BIN" status --status-file "$S/status.json" --json | jq -r --arg n "$APP" ".targets[] | select(.name == \$n) | $1")
  [ "$got" = "$2" ] || fail "neptide status $1: got '$got', want '$2'"
}
call() { # TOOL ARGS
  curl -sS --max-time 100 http://127.0.0.1:$PORT/mcp -H "Authorization: Bearer $NEPTIDE_MCP_TOKEN" -H 'Content-Type: application/json' \
    -H 'Accept: application/json, text/event-stream' \
    -d "$(jq -nc --arg n "$1" --argjson a "$2" '{jsonrpc: "2.0", id: 1, method: "tools/call", params: {name: $n, arguments: $a}}')" | jq -r '.result.content[0].text'
}
sleep 2
[ "$(curl -s -o /dev/null -w '%{http_code}' -X POST http://127.0.0.1:$PORT/mcp -d '{}')" = 401 ] || fail "answers without a token"
call list_targets '{}' | jq -e ".[] | select(.name == \"$APP\") | .mode == \"update\"" >/dev/null || fail "list_targets"
echo "== new image -> a check reports it and changes nothing"; build v2 "test -f /version"
out=$(call check_updates "{\"target\":\"$APP\"}"); echo "$out"
jq -e '.state == "done" and .events[0].kind == "available"' <<< "$out" >/dev/null || fail "check_updates"
[ "$(version)" = v1 ] || fail "a check updated"
expect .result current
echo "== run_updates -> updated"
out=$(call run_updates "{\"target\":\"$APP\"}"); echo "$out"
jq -e '.events[0].kind == "updated"' <<< "$out" >/dev/null && [ "$(version)" = v2 ] || fail "run_updates"
expect .result updated
echo "== broken image -> rolled back"; build v3 "false"
out=$(call run_updates "{\"target\":\"$APP\"}"); echo "$out"
jq -e '.events[0].kind == "rolled_back"' <<< "$out" >/dev/null && [ "$(version)" = v2 ] || fail "rollback"
expect .result rolled_back
expect .lastUpdate.result rolled_back
call status '{}' | jq -e '(.runs | length) == 4 and .nextCycle != null' >/dev/null || fail "status: $(call status '{}')"
cleanup; echo PASS
