#!/bin/sh
# Build on the target system with the platform SDK and a native Go toolchain.
set -eu
umask 022
cd "$(dirname "$0")"
version=$(tr -d '\r\n' <VERSION)
printf '%s\n' "$version" | grep -Eq '^[0-9]+\.[0-9]+(\.[0-9]+)?$' || exit 2
os=$(go env GOHOSTOS)
arch=$(go env GOHOSTARCH)
export GOOS=$os GOARCH=$arch CGO_ENABLED=1
tags=desktop,production
export GOFLAGS="${GOFLAGS:-} -buildvcs=false"
case "$os/$arch" in
    linux/amd64|linux/arm64) tags="$tags,webkit2_41" ;;
    darwin/arm64) export MACOSX_DEPLOYMENT_TARGET=12.0 ;;
    *) echo 'Build on Debian amd64/arm64 or Apple Silicon macOS' >&2; exit 2 ;;
esac
mkdir -p dist
tmp=$(mktemp -d "$PWD/dist/.clipboard-build.XXXXXXXX")
trap 'rm -rf -- "$tmp"' EXIT
product=Castorice-Clipboard
go mod verify
go test -tags "$tags" ./...
go vet -tags "$tags" ./...
go build -trimpath -tags "$tags" -ldflags '-s -w' -o "$tmp/$product" .
go list -deps -tags "$tags" -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}' . > "$tmp/modules"
sort -u "$tmp/modules" > "$tmp/licenses"
{
    printf 'Go standard library\n\n'
    cat "$(go env GOROOT)/LICENSE"
    printf '\nCastorice-WebRuleAnalyzer (theme and motion styles)\n\n'
    cat licenses/WebRuleAnalyzer-MIT.txt
    while IFS='|' read -r name ver dir; do
        [ -n "$name" ] || continue
        printf '\n%s %s\n' "$name" "$ver"
        for f in "$dir"/LICEN[CS]E* "$dir"/COPYING* "$dir"/NOTICE* "$dir"/PATENTS*; do
            if [ -f "$f" ]; then printf '\n%s\n' "$(basename "$f")"; cat "$f"; fi
        done
    done < "$tmp/licenses"
} > "$tmp/THIRD-PARTY-LICENSES.txt"

sed '/<!-- github:start -->/,/<!-- github:end -->/d' README.md > "$tmp/README.md"
if [ "$os" = linux ]; then
    output="$product-$version-debian-$arch.deb"
    root=$tmp/pkg
    docs=$root/usr/share/doc/castorice-clipboard
    icons=$root/usr/share/icons/hicolor/256x256/apps
    applications=$root/usr/share/applications
    mkdir -p "$root/DEBIAN" "$root/usr/bin" "$docs" "$icons" "$applications"
    install -m 755 "$tmp/$product" "$root/usr/bin/castorice-clipboard"
    cp "$tmp/README.md" "$tmp/THIRD-PARTY-LICENSES.txt" "$docs/"
    cp LICENSE "$docs/copyright"
    cp winres/icon.png "$icons/castorice-clipboard.png"
    cat > "$applications/castorice-clipboard.desktop" <<'EOF'
[Desktop Entry]
Type=Application
Name=Castorice-Clipboard
Name[zh_CN]=Castorice 剪贴板
Exec=/usr/bin/castorice-clipboard
Icon=castorice-clipboard
Categories=Utility;
Terminal=false
EOF
    mkdir "$tmp/debian"
    printf 'Source: castorice-clipboard\n\nPackage: castorice-clipboard\nArchitecture: any\n' > "$tmp/debian/control"
    deps=$(cd "$tmp" && dpkg-shlibdeps -O "pkg/usr/bin/castorice-clipboard")
    cat > "$root/DEBIAN/control" <<EOF
Package: castorice-clipboard
Version: $version
Architecture: $arch
Section: utils
Priority: optional
Maintainer: Castorice-Clipboard contributors <53976253+Kokomi-maomeng@users.noreply.github.com>
Depends: ${deps#shlibs:Depends=}, xdg-utils
Homepage: https://github.com/Kokomi-maomeng/Castorice-Clipboard
Description: Local desktop clipboard history for text and PNG images
 Search, pin, export and reuse clipboard records on this computer.
EOF
    dpkg-deb --build --root-owner-group "$root" "dist/$output"
    (cd dist && sha256sum "$output" > "$output.sha256")
else
    output="$product-$version-macos-arm64.zip"
    app=$tmp/$product.app
    contents=$app/Contents
    mkdir -p "$contents/MacOS" "$contents/Resources"
    cp "$tmp/$product" "$contents/MacOS/"
    cp "$tmp/README.md" LICENSE "$tmp/THIRD-PARTY-LICENSES.txt" "$contents/Resources/"
    mkdir "$tmp/app.iconset"
    for size in 16 32 128 256 512; do
        sips -z "$size" "$size" winres/icon.png --out "$tmp/app.iconset/icon_${size}x${size}.png" >/dev/null
        twice=$((size * 2))
        sips -z "$twice" "$twice" winres/icon.png --out "$tmp/app.iconset/icon_${size}x${size}@2x.png" >/dev/null
    done
    iconutil -c icns "$tmp/app.iconset" -o "$contents/Resources/app.icns"
    cat > "$contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleName</key><string>$product</string>
<key>CFBundleExecutable</key><string>$product</string>
<key>CFBundleIdentifier</key><string>app.castorice.clipboard</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>$version</string>
<key>CFBundleVersion</key><string>$version</string>
<key>CFBundleIconFile</key><string>app.icns</string>
<key>NSHighResolutionCapable</key><true/>
<key>LSMinimumSystemVersion</key><string>12.0</string>
</dict></plist>
EOF
    plutil -lint "$contents/Info.plist"
    test "$(lipo -archs "$contents/MacOS/$product")" = arm64
    test "$(plutil -extract CFBundleShortVersionString raw "$contents/Info.plist")" = "$version"
    test "$(plutil -extract CFBundleVersion raw "$contents/Info.plist")" = "$version"
    codesign --force --sign - "$app"
    codesign --verify --strict "$app"
    ditto -c -k --norsrc --noextattr --keepParent "$app" "dist/$output"
    ditto -x -k "dist/$output" "$tmp/verify"
    codesign --verify --deep --strict "$tmp/verify/$product.app"
    (cd dist && shasum -a 256 "$output" > "$output.sha256")
fi
printf '%s\n' "dist/$output"
