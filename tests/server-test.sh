#!/bin/bash
# End-to-end test of Veil Server: the server in one network namespace, the Veil
# helper in another with no route to the "internet" except through the tunnel.
set -euo pipefail
SERVER=$(realpath "$1"); VEILD=$(realpath "$2")
WORK=$(mktemp -d)
PIDS=()
cleanup() { for p in "${PIDS[@]}"; do kill "$p" 2>/dev/null || true; done; sleep 0.5; ip netns del ssrv 2>/dev/null || true; ip netns del scli 2>/dev/null || true; }
trap cleanup EXIT
ip netns add ssrv; ip netns add scli
ip link add ss0 type veth peer name sc0
ip link set ss0 netns ssrv; ip link set sc0 netns scli
ip -n ssrv addr add 172.31.10.1/24 dev ss0; ip -n ssrv link set ss0 up; ip -n ssrv link set lo up
ip -n ssrv addr add 9.9.9.9/32 dev lo
ip -n scli addr add 172.31.10.2/24 dev sc0; ip -n scli link set sc0 up; ip -n scli link set lo up
cat > "$WORK/web.py" <<'PY'
import http.server
class H(http.server.BaseHTTPRequestHandler):
    def do_GET(s):
        s.send_response(200); s.end_headers(); s.wfile.write(b"hello through veil")
    def log_message(*a): pass
http.server.HTTPServer(("9.9.9.9", 8080), H).serve_forever()
PY
ip netns exec ssrv python3 "$WORK/web.py" >/dev/null 2>&1 &
PIDS+=($!)
mkdir -p "$WORK/data"
cat > "$WORK/data/server.json" <<JSON
{"privateKey":"$("$VEILD" keygen | awk '/Private/{print $3}')","publicKey":"","port":51820,"subnet":"10.66.0.0/24","publicHost":"172.31.10.1","autoHost":false,"upnp":false,"dnsUpstreams":["127.0.0.1:5353"],"peers":[]}
JSON
# the public key is derived again by the server from the private key it uses
ip netns exec ssrv env VEIL_SERVER_DIR="$WORK/data" "$SERVER" -background >"$WORK/server.log" 2>&1 &
PIDS+=($!)
sleep 2
TOKEN=$(ip netns exec ssrv curl -s http://127.0.0.1:51821/ | grep -o 'content="[0-9a-f]\{36\}"' | cut -d'"' -f2)
H="X-Veil-Token: $TOKEN"
KEY=$(ip netns exec ssrv curl -sf -H "$H" -X POST -d '{"Name":"CI"}' http://127.0.0.1:51821/api/peers/add | python3 -c "import json,sys,urllib.parse;print(urllib.parse.quote(json.load(sys.stdin)['publicKey']))")
ip netns exec ssrv curl -sf -H "$H" "http://127.0.0.1:51821/api/peers/config?key=$KEY" > "$WORK/peer.conf"
T=$(head -c 24 /dev/urandom | od -An -tx1 | tr -d ' \n')
ip netns exec scli env VEIL_TOKEN=$T VEIL_NO_DNS=1 "$VEILD" serve --port 47821 >"$WORK/veild.log" 2>&1 &
PIDS+=($!)
sleep 1
ip netns exec scli curl -sf -H "X-Veil-Token: $T" -X POST --data-binary @"$WORK/peer.conf" http://127.0.0.1:47821/up >/dev/null
sleep 2
out=$(ip netns exec scli curl -s -m 8 http://9.9.9.9:8080 || true)
code=$(ip netns exec ssrv curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:51821/api/status)
echo "response: $out  (api without token: $code)"
[ "$out" = "hello through veil" ] && [ "$code" = "403" ] && echo "SERVER TEST PASSED"
