#!/bin/bash
# Builds dist/DSO-510 Studio.app (arm64 + x86_64). Needs Go 1.25+ and the Command Line Tools.
set -euo pipefail
cd "$(dirname "$0")"
export CGO_ENABLED=1 GOOS=darwin MACOSX_DEPLOYMENT_TARGET=12.0
APP="dist/DSO-510 Studio.app"
mkdir -p build/icon.iconset
for a in arm64:arm64 amd64:x86_64; do
  (cd src && GOARCH=${a%:*} CC="clang -arch ${a#*:}" go build -trimpath -buildvcs=false -ldflags="-s -w" -o "../build/studio-${a%:*}" .)
done
for n in 16 32 128 256 512; do
  sips -z $n $n src/assets/icon.png --out build/icon.iconset/icon_${n}x$n.png >/dev/null
  sips -z $((2*n)) $((2*n)) src/assets/icon.png --out build/icon.iconset/icon_${n}x$n@2x.png >/dev/null
done
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
iconutil -c icns build/icon.iconset -o "$APP/Contents/Resources/icon.icns"
lipo -create build/studio-arm64 build/studio-amd64 -output "$APP/Contents/MacOS/DSO510_Studio"
cat > "$APP/Contents/Info.plist" <<'P'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>DSO510_Studio</string>
<key>CFBundleIdentifier</key><string>local.dso510.studio.go</string>
<key>CFBundleName</key><string>DSO-510 Studio</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>1.0</string>
<key>CFBundleVersion</key><string>1</string>
<key>CFBundleIconFile</key><string>icon</string>
<key>CFBundleDevelopmentRegion</key><string>ru</string>
<key>LSMinimumSystemVersion</key><string>12.0</string>
<key>NSHighResolutionCapable</key><true/>
<key>NSAppTransportSecurity</key><dict><key>NSAllowsLocalNetworking</key><true/></dict>
</dict></plist>
P
codesign --force -s - "$APP"
codesign --verify --strict "$APP"
echo "Built: $PWD/$APP"
