#!/usr/bin/env bash
# Generate a Windows COFF resource object (.syso) embedding SkillDeck's multi-resolution
# appicon.ico (RT_GROUP_ICON ID 3, matching both Windows Explorer and Wails v3), a PerMonitorV2
# DPI-aware application manifest, and VS_VERSION_INFO metadata.
#
# Usage: build/windows/gen-syso.sh <version> [arch] [out.syso]
# Called by .github/workflows/release.yml; works on Windows (Git Bash), macOS, and Linux.
set -euo pipefail

RAW_VERSION="${1:-0.1.0}"
ARCH="${2:-amd64}"
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
OUT="${3:-$ROOT/cmd/desktop/rsrc_windows_${ARCH}.syso}"

VERSION="${RAW_VERSION#v}"
BASE_VER="${VERSION%%-*}"
BASE_VER="${BASE_VER%%+*}"
IFS='.' read -r V_MAJ V_MIN V_PAT V_BLD <<< "$BASE_VER"
WIN_VER="${V_MAJ:-0}.${V_MIN:-0}.${V_PAT:-0}.${V_BLD:-0}"

WAILS_VER="$(awk '$1 == "github.com/wailsapp/wails/v3" { print $2; exit }' "$ROOT/go.mod")"
WAILS_VER="${WAILS_VER:-v3.1.0}"

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

winpath() {
  if command -v cygpath >/dev/null 2>&1; then
    cygpath -w "$1"
  else
    printf '%s\n' "$1"
  fi
}

cat > "$WORK/wails.exe.manifest" <<EOF
<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly manifestVersion="1.0" xmlns="urn:schemas-microsoft-com:asm.v1" xmlns:asmv3="urn:schemas-microsoft-com:asm.v3">
    <assemblyIdentity type="win32" name="io.github.amemiya02.skilldeck" version="${WIN_VER}" processorArchitecture="*"/>
    <dependency>
        <dependentAssembly>
            <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
        </dependentAssembly>
    </dependency>
    <asmv3:application>
        <asmv3:windowsSettings>
            <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
            <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">permonitorv2,permonitor</dpiAwareness>
        </asmv3:windowsSettings>
    </asmv3:application>
    <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
        <security>
            <requestedPrivileges>
                <requestedExecutionLevel level="asInvoker" uiAccess="false"/>
            </requestedPrivileges>
        </security>
    </trustInfo>
</assembly>
EOF

cat > "$WORK/info.json" <<EOF
{
  "fixed": {
    "file_version": "${WIN_VER}",
    "product_version": "${WIN_VER}"
  },
  "info": {
    "0409": {
      "CompanyName": "SkillDeck",
      "FileDescription": "SkillDeck - Cross-platform Agent Skill Manager",
      "FileVersion": "${VERSION}",
      "InternalName": "skilldeck-desktop",
      "LegalCopyright": "Copyright (c) SkillDeck contributors",
      "OriginalFilename": "skilldeck-desktop.exe",
      "ProductName": "SkillDeck",
      "ProductVersion": "${VERSION}"
    }
  }
}
EOF

mkdir -p "$(dirname "$OUT")"
env -u GOOS -u GOARCH CGO_ENABLED=0 \
  go run "github.com/wailsapp/wails/v3/cmd/wails3@${WAILS_VER}" generate syso \
    -arch "$ARCH" \
    -icon "$(winpath "$ROOT/cmd/desktop/appicon.ico")" \
    -manifest "$(winpath "$WORK/wails.exe.manifest")" \
    -info "$(winpath "$WORK/info.json")" \
    -out "$(winpath "$OUT")"
