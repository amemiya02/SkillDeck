#!/usr/bin/env bash
# Wrap a built skilldeck-desktop binary into SkillDeck.app and a drag-to-Applications DMG.
# Usage: build/darwin/package.sh <version> <binary> <out.dmg>
# Called by .github/workflows/release.yml; runs on any Mac (sips, iconutil, hdiutil, codesign).
set -euo pipefail

VERSION="$1"; BIN="$2"; DMG="$3"
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
WORK="$(mktemp -d)"; trap 'rm -rf "$WORK"' EXIT
APP="$WORK/stage/SkillDeck.app"

mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
cp "$BIN" "$APP/Contents/MacOS/skilldeck-desktop"
chmod +x "$APP/Contents/MacOS/skilldeck-desktop"

ICONSET="$WORK/icon.iconset"; mkdir "$ICONSET"
for s in 16 32 128 256 512; do
  sips -z $s $s "$ROOT/cmd/desktop/appicon.png" --out "$ICONSET/icon_${s}x${s}.png" >/dev/null
  sips -z $((s*2)) $((s*2)) "$ROOT/cmd/desktop/appicon.png" --out "$ICONSET/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$ICONSET" -o "$APP/Contents/Resources/icon.icns"

cat > "$APP/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>SkillDeck</string>
  <key>CFBundleDisplayName</key><string>SkillDeck</string>
  <key>CFBundleIdentifier</key><string>io.github.amemiya02.skilldeck</string>
  <key>CFBundleExecutable</key><string>skilldeck-desktop</string>
  <key>CFBundleIconFile</key><string>icon</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleVersion</key><string>${VERSION}</string>
  <key>CFBundleShortVersionString</key><string>${VERSION}</string>
  <key>LSMinimumSystemVersion</key><string>11.0</string>
  <key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
EOF

# ponytail: ad-hoc signature only. Users approve the first launch in System Settings; add a
# Developer ID + notarization step here once there is an Apple developer account.
codesign --force --deep --sign - "$APP"

ln -s /Applications "$WORK/stage/Applications"
rm -f "$DMG"
hdiutil create -quiet -volname "SkillDeck" -srcfolder "$WORK/stage" -ov -format UDZO "$DMG"
