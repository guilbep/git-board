#!/bin/bash
# app.sh <git-board>: home as an app (docs/guide/home.md, As an app), on the
# system that it runs on: the icon, its start without a terminal, a start again
# after an update, the start with the computer, stop and remove.
set -euo pipefail
from=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
dir=$(mktemp -d "${TMPDIR:-/tmp}/app.XXXXXX")
dir=$(cd "$dir" && pwd -P) # as the list of processes names it
export HOME=$dir/home XDG_DATA_HOME= XDG_CONFIG_HOME= XDG_CACHE_HOME=
mkdir -p "$HOME" "$dir/bin" "$dir/git/lab/maps" "$dir/seen"
bin=$dir/bin/git-board
cp "$from" "$bin"
export PATH=$dir/bin:$PATH
mac=; [ "$(uname)" = Darwin ] && mac=1
failed=0
ok() { echo "ok    $1"; }
bad() { echo "FAIL  $1"; failed=1; }
check() { local what=$1; shift; if "$@"; then ok "$what"; else bad "$what"; fi; }
pids() { pgrep -f "$bin home --no-open --notify" || true; }
end() {
  status=$?
  "$bin" home stop "$dir/git" >/dev/null 2>&1 || true
  if [ $status != 0 ]; then find "$HOME" -name '*.log' -exec tail -20 {} +; fi
}
trap end EXIT

# a browser and a notifier that write down what they are asked
if [ -n "$mac" ]; then
  mkdir -p "$HOME/Applications/Google Chrome.app"
  names="open osascript terminal-notifier"
else
  names="google-chrome xdg-open notify-send"
fi
for n in $names; do
  # shellcheck disable=SC2016 # the script's own words
  printf '#!/bin/sh\n[ "$1" = --help ] && echo "  --action" && exit\necho "$0 $*" >> "%s/seen/%s"\n' "$dir" "$n" > "$dir/bin/$n"
  chmod +x "$dir/bin/$n"
done
window=$dir/seen/$([ -n "$mac" ] && echo open || echo google-chrome)

cd "$dir/git/lab/maps"
git init -q .
git config --global user.name ci && git config --global user.email ci@example.com
git commit -q --allow-empty -m first
"$bin" me --new >/dev/null
"$bin" new "Fold the map" >/dev/null

"$bin" home install "$dir/git" --at-login
if [ -n "$mac" ]; then
  app="$HOME/Applications/git-board.app"
  icon="$app/Contents/MacOS/git-board"
  login="$HOME/Library/LaunchAgents/io.github.guilbep.git-board.plist"
  check "the application's list is one that macOS reads" plutil -lint "$app/Contents/Info.plist"
  check "the login's list is one that macOS reads" plutil -lint "$login"
  check "macOS reads the icon" sips -g pixelWidth "$app/Contents/Resources/git-board.icns"
  start=("$icon" --no-open)
else
  icon="$HOME/.local/share/git-board/app"
  entry="$HOME/.local/share/applications/io.github.guilbep.git-board.desktop"
  login="$HOME/.config/autostart/io.github.guilbep.git-board.desktop"
  if command -v desktop-file-validate >/dev/null; then
    check "the menu's entry is a good one" desktop-file-validate "$entry"
    check "the login's entry is a good one" desktop-file-validate "$login"
  fi
  start=("$icon" --no-open)
fi

# as a desktop starts it: another folder, and a short PATH
bare() { (cd / && env -i HOME="$HOME" TMPDIR="${TMPDIR:-/tmp}" PATH=/usr/bin:/bin "$@"); }
bare "${start[@]}"
first=$(pids)
check "it starts without a window" test -n "$first" -a ! -e "$window"
bare "$icon"
check "the icon opens a window" grep -q -- "--app=http://localhost:" "$window"
check "and starts no second one" test -n "$first" -a "$(pids)" = "$first"

# an update: the same place, another file
cp "$bin" "$bin.new" && touch "$bin.new" && mv "$bin.new" "$bin"
bare "$icon"
second=$(pids)
check "after an update the next start is of the new one" test -n "$second" -a "$second" != "$first"

"$bin" home stop "$dir/git"
for _ in $(seq 100); do [ -z "$(pids)" ] && break; sleep 0.1; done
check "stop" test -n "$second" -a -z "$(pids)"

# what goes wrong is said where a person sees it
mv "$dir/git" "$dir/away"
if bare "$icon" 2>/dev/null; then bad "a folder that is gone"; fi
check "a start that fails is a notification" grep -q "did not open" "$dir"/seen/*
mv "$dir/away" "$dir/git"

"$bin" home install --remove
check "remove takes all of it away" test ! -e "$icon" -a ! -e "$login"
exit $failed
