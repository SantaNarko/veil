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
# a tiny DNS server that answers 1.2.3.4 for every name (stands in for 1.1.1.1)
cat > "$WORK/dns.py" <<'PY'
import socket
s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.bind(("127.0.0.1", 5353))
while True:
    q, a = s.recvfrom(512)
    i = 12
    while q[i]: i += q[i] + 1
    qend = i + 5
    r = q[:2] + b"\x81\x80" + q[4:6] + b"\x00\x01\x00\x00\x00\x00" + q[12:qend] + b"\xc0\x0c\x00\x01\x00\x01\x00\x00\x00\x3c\x00\x04" + bytes([1, 2, 3, 4])
    s.sendto(r, a)
PY
ip netns exec ssrv python3 "$WORK/dns.py" >/dev/null 2>&1 &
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
[ "$out" = "hello through veil" ] && [ "$code" = "403" ] || { echo "basic test failed"; exit 1; }

# ---- ad blocker: a name on the user's block list gets "does not exist", others resolve
API="http://127.0.0.1:51821"
ip netns exec ssrv curl -sf -H "$H" -X POST -d '{"Enabled":true,"Deny":["ads.example.com","https://tracker.test/x"]}' $API/api/adblock >/dev/null
sleep 1
q() { ip netns exec scli python3 - "$1" <<'PY'
import socket, sys, struct
name = sys.argv[1]
q = b"\x12\x34\x01\x00\x00\x01\x00\x00\x00\x00\x00\x00" + b"".join(bytes([len(p)]) + p.encode() for p in name.split(".")) + b"\x00\x00\x01\x00\x01"
s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.settimeout(5)
s.sendto(q, ("10.66.0.1", 53))
r, _ = s.recvfrom(512)
rcode = r[3] & 15
print("NXDOMAIN" if rcode == 3 else ("OK " + ".".join(map(str, r[-4:])) if struct.unpack(">H", r[6:8])[0] else "EMPTY"))
PY
}
a1=$(q www.normal.org); a2=$(q ads.example.com); a3=$(q sub.ads.example.com); a4=$(q tracker.test)
echo "normal: $a1 | blocked: $a2 | subdomain: $a3 | from URL: $a4"
[ "$a1" = "OK 1.2.3.4" ] && [ "$a2" = "NXDOMAIN" ] && [ "$a3" = "NXDOMAIN" ] && [ "$a4" = "NXDOMAIN" ] || { echo "ad blocker failed"; exit 1; }
# switch it off for this one device
ip netns exec ssrv curl -sf -H "$H" -X POST -d "{\"Key\":\"$(python3 -c "import urllib.parse,sys;print(urllib.parse.unquote(sys.argv[1]))" "$KEY")\",\"AdBlock\":false}" $API/api/peers/update >/dev/null
a5=$(q ads.example.com)
echo "with ads allowed for this device: $a5"
[ "$a5" = "OK 1.2.3.4" ] || { echo "per-device switch failed"; exit 1; }
act=$(ip netns exec ssrv curl -sf -H "$H" "$API/api/activity?key=$KEY")
echo "$act" | grep -q '"name":"ads.example.com","blocked":true' || { echo "activity log failed: $act"; exit 1; }
top=$(ip netns exec ssrv curl -sf -H "$H" $API/api/adblock)
echo "$top" | python3 -c "import json,sys; a=json.load(sys.stdin); assert a['blocked']>=3 and a['top'][0]['name'] in ('ads.example.com','sub.ads.example.com','tracker.test'), a; print('blocked so far:', a['blocked'], 'lists:', len(a['lists']))"
use=$(ip netns exec ssrv curl -sf -H "$H" "$API/api/usage?key=$KEY")
echo "$use" | python3 -c "import json,sys; u=json.load(sys.stdin); assert len(u['days'])==30, u; print('usage days:', len(u['days']))"
echo "SERVER TEST PASSED"
