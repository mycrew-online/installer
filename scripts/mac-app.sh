#!/bin/bash
# Builds dist/mycrew-installer-macos.zip on a Mac: one app for Apple and Intel
# processors, with an ad-hoc signature. Usage: scripts/mac-app.sh [version]
set -euo pipefail
cd "$(dirname "$0")/.."
version="${1:-dev}"
number="$(echo "${version#v}" | cut -d- -f1)"
[[ "$number" =~ ^[0-9.]+$ ]] || number=0.0.0
name="DreamBuiltSim.com Installer"
app="dist/$name.app"
rm -rf "$app" dist/mac dist/mycrew-installer-macos.zip
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" dist/mac/icon.iconset
flags="-s -w -X main.version=$version -X main.signIn=${SIGN_IN:-off} -X main.issuer=${ISSUER:-} -X main.clientID=${CLIENT_ID:-} -X 'main.scopes=${SCOPES:-}' -X main.apiBase=${API:-}"
for arch in arm64 amd64; do
  CGO_ENABLED=0 GOOS=darwin GOARCH=$arch go build -trimpath -ldflags "$flags" -o "dist/mac/$arch" .
done
lipo -create dist/mac/arm64 dist/mac/amd64 -output "$app/Contents/MacOS/mycrew-installer"
for s in 16 32 128 256 512; do
  sips -z $s $s winres/icon.png --out "dist/mac/icon.iconset/icon_${s}x$s.png" >/dev/null
  sips -z $((s*2)) $((s*2)) winres/icon.png --out "dist/mac/icon.iconset/icon_${s}x$s@2x.png" >/dev/null
done
iconutil -c icns dist/mac/icon.iconset -o "$app/Contents/Resources/icon.icns"
cat > "$app/Contents/Info.plist" <<P
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleName</key><string>$name</string>
<key>CFBundleDisplayName</key><string>$name</string>
<key>CFBundleIdentifier</key><string>online.mycrew.installer</string>
<key>CFBundleExecutable</key><string>mycrew-installer</string>
<key>CFBundleIconFile</key><string>icon</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>$number</string>
<key>CFBundleVersion</key><string>$number</string>
<key>LSMinimumSystemVersion</key><string>13.0</string>
<key>LSUIElement</key><true/>
</dict></plist>
P
codesign --force --sign - "$app"
codesign --verify --strict "$app"
ditto -c -k --keepParent "$app" dist/mycrew-installer-macos.zip
rm -rf dist/mac
