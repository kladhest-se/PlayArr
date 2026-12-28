#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
identity="${PLAYARR_SIGN_IDENTITY:-${PLAYDL_SIGN_IDENTITY:-}}"
if [[ -z "$identity" ]]; then
 identity=$(security find-identity -v -p codesigning | awk '/"Developer ID Application: / {print $2}' | sort -u)
fi
if [[ -z "$identity" || "$identity" == *$'\n'* ]]; then
 echo "Set PLAYARR_SIGN_IDENTITY to a single Developer ID Application identity." >&2
 exit 1
fi
xcodebuild -project 'Add to PlayArr/Add to PlayArr.xcodeproj' -scheme 'Add to PlayArr' -configuration Release -derivedDataPath "$PWD/build" CODE_SIGN_STYLE=Manual CODE_SIGN_IDENTITY=- DEVELOPMENT_TEAM= CODE_SIGN_INJECT_BASE_ENTITLEMENTS=NO build
app="build/Build/Products/Release/Add to PlayArr.app"
for target in "$app/Contents/PlugIns/Add to PlayArr Extension.appex" "$app"; do
 codesign --force --timestamp --options runtime --entitlements Release.entitlements --sign "$identity" "$target"
 codesign --verify --strict -R='anchor apple generic and certificate leaf[field.1.2.840.113635.100.6.1.13] exists' "$target"
done
mkdir -p ../dist
zipfile=../dist/Add-to-PlayArr-Safari.zip
ditto -c -k --keepParent "$app" "$zipfile"
ditto -x -k "$zipfile" verified
codesign --verify --deep --strict 'verified/Add to PlayArr.app'
node smoke.cjs
