#!/bin/bash
# try.sh <git-board.app> <out>: opens the app on a Mac as a person does, over
# a folder with one repository, and keeps a picture of the screen in <out>.
set -euo pipefail
app=$(cd "$1" && pwd)
mkdir -p "$2"
out=$(cd "$2" && pwd)
bin=$app/Contents/Helpers/git-board
file "$bin" "$app/Contents/MacOS/git-board" | tee "$out/files.txt"
mkdir -p "$HOME/try/lab/maps"
cd "$HOME/try/lab/maps"
git init -q .
git -c user.name=ci -c user.email=ci@example.com commit -q --allow-empty -m first
git config user.name ci && git config user.email ci@example.com
"$bin" me --new >/dev/null
"$bin" new "Fold the map" >/dev/null
"$bin" home folder "$HOME/try"
open "$app"
for _ in $(seq 60); do
  pgrep -f "$bin home --no-open" >/dev/null && break
  sleep 0.5
done
sleep 5
screencapture -x "$out/screen.png" || echo "no picture of the screen"
osascript -e 'tell application "System Events" to get name of every window of process "git-board"' | tee "$out/windows.txt" || true
pgrep -f "$app/Contents/MacOS/git-board" >/dev/null || { echo "the app has ended"; exit 1; }
# home asks who comes: a session is there once the page has given its code back
log=$(find "$HOME/Library/Caches/git-board/home" -name '*.log' | head -1)
[ -z "$log" ] || cp "$log" "$out/home.log"
osascript -e 'tell application "git-board" to quit' || pkill -f "$app/Contents/MacOS/git-board"
"$bin" home stop
