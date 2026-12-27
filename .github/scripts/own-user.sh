#!/bin/bash
# own-user.sh <git-board>: a board on localhost answers the user who started it
# and root, and refuses another user (surface/http/peer.go). By real
# connections, so it is the proof for the system it runs on. Needs sudo
# without a password, curl and python3.
set -euo pipefail
bin=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
dir=$(mktemp -d /tmp/own-user.XXXXXX) # not in $TMPDIR: another user reads here
log=$dir/log
port=${PORT:-8391}
pid=
end() {
  status=$?
  [ -z "$pid" ] || kill "$pid" 2>/dev/null || true
  if [ $status != 0 ]; then echo "--- the server's log"; tail -40 "$log"; fi
  rm -rf "$dir"
}
trap end EXIT

failed=0
is() { # what, got, wanted
  if [ "$2" = "$3" ]; then echo "ok    $1: $2"; else echo "FAIL  $1: $2, wanted $3"; failed=1; fi
}
as() { # user, command: in a folder that it can read
  local who=$1; shift
  if [ "$who" = me ]; then (cd / && "$@"); else (cd / && sudo -n -u "$who" "$@"); fi
}
code() { as "$1" curl -s -o /dev/null -m 10 -w '%{http_code}' "$2" || true; }
serve() {
  "$bin" serve --addr "localhost:$port" "$@" >>"$log" 2>&1 &
  pid=$!
  for _ in $(seq 100); do
    if grep -q "git-board listening" "$log"; then return; fi
    sleep 0.1
  done
  echo "the board did not start"; exit 1
}

mkdir "$dir/repo" && cd "$dir/repo"
git init -q .
git config user.name ci && git config user.email ci@example.com
git commit -q --allow-empty -m first
"$bin" me --new >/dev/null
"$bin" new "An issue" >/dev/null
serve
if grep "every user of this computer" "$log"; then echo "FAIL  the check is not on"; exit 1; fi

uname -a
for host in 127.0.0.1 "[::1]"; do
  if [ "$(code me "http://$host:$port/api/board")" = 000 ]; then echo "--    no $host here"; continue; fi
  is "$host, its own user" "$(code me "http://$host:$port/api/board")" 200
  is "$host, root" "$(code root "http://$host:$port/api/board")" 200
  is "$host, nobody" "$(code nobody "http://$host:$port/api/board")" 403
  is "$host, nobody, the page" "$(code nobody "http://$host:$port/")" 403
done

id=$("$bin" ls --json id --jq '.[0].id')
cat >"$dir/client.py" <<'PY'
import socket, sys
how, port, issue, text = sys.argv[1], int(sys.argv[2]), sys.argv[3], sys.argv[4]
body = '{"body":"%s"}' % text
post = ("POST /api/issues/%s/comments HTTP/1.1\r\nHost: localhost\r\nContent-Type: application/json\r\n"
        "Content-Length: %d\r\nConnection: close\r\n\r\n%s" % (issue, len(body), body)).encode()
def answer(s):
    return s.recv(200).split(b" ")[1].decode()
if how == "mapped":  # IPv4, by an IPv6 socket
    try:
        s = socket.socket(socket.AF_INET6)
        s.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_V6ONLY, 0)
    except OSError:
        print("none"); sys.exit()
    s.connect(("::ffff:127.0.0.1", port)); s.sendall(post); print(answer(s))
elif how == "wait":
    s = socket.create_connection(("127.0.0.1", port)); s.sendall(post); print(answer(s))
elif how == "from":  # a port that another user had just before
    s = socket.socket(); s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    s.bind(("127.0.0.1", int(text)))
    s.connect(("127.0.0.1", port)); s.sendall(b"GET /api/board HTTP/1.1\r\nHost: localhost\r\n\r\n"); print(answer(s))
    s.setsockopt(socket.SOL_SOCKET, socket.SO_LINGER, b"\1\0\0\0\0\0\0\0")  # no time wait
elif how == "close":  # closed at once
    for _ in range(200):
        s = socket.create_connection(("127.0.0.1", port)); s.sendall(post); s.close()
PY
chmod 755 "$dir"; chmod 644 "$dir/client.py"
client() { local who=$1; shift; as "$who" python3 "$dir/client.py" "$1" "$port" "$id" "$2"; }
is "a write of its own user" "$(client me wait mine)" 201
is "a write of nobody" "$(client nobody wait not-this)" 403
mapped=$(client me mapped mine-too)
if [ "$mapped" = none ]; then echo "--    no IPv6 socket here"; else
  is "IPv4 by an IPv6 socket, its own user" "$mapped" 201
  is "IPv4 by an IPv6 socket, nobody" "$(client nobody mapped not-this)" 403
fi
is "a port, its own user" "$(client me from 39321)" 200
is "the same port, then nobody" "$(client nobody from 39321)" 403
is "the same port, its own user again" "$(client me from 39321)" 200
client nobody close not-this
sleep 2
is "after 200 writes of nobody, closed at once" "$(code me "http://127.0.0.1:$port/api/board")" 200
is "nobody's words on the board" "$("$bin" show "$id" --json | grep -c not-this || true)" 0
is "its own user's words on the board" "$("$bin" show "$id" --json | grep -c '"mine"' || true)" 1

if [ "$(uname)" = Darwin ]; then # Safari's way to the network
  cat >"$dir/get.swift" <<'SWIFT'
import Foundation
let done = DispatchSemaphore(value: 0)
URLSession.shared.dataTask(with: URL(string: CommandLine.arguments[1])!) { _, r, e in
  print((r as? HTTPURLResponse)?.statusCode ?? 0, terminator: ""); done.signal()
}.resume()
done.wait()
SWIFT
  is "URLSession, its own user" "$(swift "$dir/get.swift" "http://localhost:$port/api/board")" 200
fi

kill "$pid"; wait "$pid" || true
: >"$log"
serve --any-user
is "nobody, with --any-user" "$(code nobody "http://127.0.0.1:$port/api/board")" 200
exit $failed
