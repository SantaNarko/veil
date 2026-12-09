#!/bin/bash
# End-to-end test: a WireGuard server in one network namespace, the Veil
# helper in another. Checks that traffic really goes through the tunnel.
set -euo pipefail
VEILD=$(realpath "$1")
HERE=$(cd "$(dirname "$0")" && pwd)
WORK=$(mktemp -d)
cleanup() { pkill -f "$WORK" 2>/dev/null || true; ip netns del vsrv 2>/dev/null || true; ip netns del vcli 2>/dev/null || true; }
trap cleanup EXIT
(cd "$HERE/testserver" && go build -o "$WORK/testserver" .)
"$VEILD" keygen > "$WORK/s"; "$VEILD" keygen > "$WORK/c"
key() { grep "$1" "$2" | awk '{print $3}'; }
hex() { python3 -c "import base64,sys;print(base64.b64decode(sys.argv[1]).hex())" "$1"; }
ip netns add vsrv; ip netns add vcli
ip link add vs0 type veth peer name vc0
ip link set vs0 netns vsrv; ip link set vc0 netns vcli
ip -n vsrv addr add 172.31.9.1/24 dev vs0; ip -n vsrv link set vs0 up; ip -n vsrv link set lo up
ip -n vsrv addr add 9.9.9.9/32 dev lo
ip -n vcli addr add 172.31.9.2/24 dev vc0; ip -n vcli link set vc0 up; ip -n vcli link set lo up
ip -n vcli route add default via 172.31.9.1
ip netns exec vsrv "$WORK/testserver" "$(hex "$(key Private "$WORK/s")")" "$(hex "$(key Public "$WORK/c")")" &
cat > "$WORK/web.py" <<'PY'
import http.server
class H(http.server.BaseHTTPRequestHandler):
    def do_GET(s):
        s.send_response(200); s.end_headers(); s.wfile.write(s.client_address[0].encode())
    def log_message(*a): pass
http.server.HTTPServer(("9.9.9.9", 8080), H).serve_forever()
PY
ip netns exec vsrv python3 "$WORK/web.py" &
cat > "$WORK/client.conf" <<CONF
[Interface]
PrivateKey = $(key Private "$WORK/c")
Address = 10.66.0.2/32
[Peer]
PublicKey = $(key Public "$WORK/s")
Endpoint = 172.31.9.1:51820
AllowedIPs = 0.0.0.0/0
CONF
sleep 1
before=$(ip netns exec vcli curl -s -m 5 http://9.9.9.9:8080)
TOKEN=$(head -c 24 /dev/urandom | od -An -tx1 | tr -d ' \n')
ip netns exec vcli env VEIL_TOKEN=$TOKEN "$VEILD" serve --port 47820 &
sleep 1
ip netns exec vcli curl -sf -H "X-Veil-Token: $TOKEN" -X POST --data-binary @"$WORK/client.conf" http://127.0.0.1:47820/up >/dev/null
sleep 2
during=$(ip netns exec vcli curl -s -m 5 http://9.9.9.9:8080)
status=$(ip netns exec vcli curl -s -H "X-Veil-Token: $TOKEN" http://127.0.0.1:47820/status)
ip netns exec vcli curl -sf -H "X-Veil-Token: $TOKEN" -X POST http://127.0.0.1:47820/quit >/dev/null
sleep 1
after=$(ip netns exec vcli curl -s -m 5 http://9.9.9.9:8080)
echo "before=$before during=$during after=$after"
echo "$status"
[ "$before" = "172.31.9.2" ] && [ "$during" = "10.66.0.2" ] && [ "$after" = "172.31.9.2" ] && echo "TUNNEL TEST PASSED"
