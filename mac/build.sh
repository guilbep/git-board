#!/bin/bash
# build.sh <version> <out>: git-board.app for both kinds of Mac, in <out>, and
# git-board_<version>_mac.zip beside it. Run it on a Mac, after make web-build.
set -euo pipefail
version=$1
mkdir -p "$2"
out=$(cd "$2" && pwd)
cd "$(dirname "$0")/.."
app=$out/git-board.app
in=$app/Contents
[ ! -e "$app" ] || { echo "$app is there already"; exit 1; }
mkdir -p "$in/MacOS" "$in/Helpers" "$in/Resources" "$out/parts"
for arch in arm64 amd64; do
  CGO_ENABLED=0 GOOS=darwin GOARCH=$arch go build -trimpath -ldflags "-s -w ${GO_LDFLAGS:-}" -o "$out/parts/git-board-$arch" ./cmd/git-board &
done
swiftc -O -target arm64-apple-macos13 mac/main.swift -o "$out/parts/window-arm64" &
swiftc -O -target x86_64-apple-macos13 mac/main.swift -o "$out/parts/window-amd64" &
for job in $(jobs -p); do wait "$job"; done
lipo -create "$out"/parts/git-board-* -output "$in/Helpers/git-board"
lipo -create "$out"/parts/window-* -output "$in/MacOS/git-board"
sips -s format icns web/public/icons/icon-512x512.png --out "$in/Resources/git-board.icns" >/dev/null
cat > "$in/Info.plist" <<P
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>io.github.guilbep.git-board.window</string>
<key>CFBundleName</key><string>git-board</string>
<key>CFBundleExecutable</key><string>git-board</string>
<key>CFBundleIconFile</key><string>git-board</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>${version#v}</string>
<key>CFBundleVersion</key><string>${version#v}</string>
<key>LSMinimumSystemVersion</key><string>13.0</string>
<key>LSApplicationCategoryType</key><string>public.app-category.developer-tools</string>
<key>NSHighResolutionCapable</key><true/>
<key>NSAppTransportSecurity</key><dict><key>NSAllowsLocalNetworking</key><true/></dict>
</dict></plist>
P
plutil -lint "$in/Info.plist"
# signed by nobody: Apple Silicon runs no program without a signature
codesign --force -s - "$in/Helpers/git-board"
codesign --force -s - "$app"
codesign --verify --strict "$app"
ditto -c -k --keepParent "$app" "$out/git-board_${version}_mac.zip"
