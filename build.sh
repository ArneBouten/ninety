#!/bin/sh
# Builds every release file into dist/.
set -e
V=${1:-0.1.0}
LD="-s -w -X main.version=$V"
rm -rf dist && mkdir dist
(cd cmd/ninety && go-winres make --in ../../winres/winres.json --arch amd64,arm64 --product-version "$V.0" --file-version "$V.0")
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$LD -H windowsgui" -o dist/Ninety-Setup-Windows-x64.exe ./cmd/ninety
CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -trimpath -ldflags "$LD -H windowsgui" -o dist/Ninety-Setup-Windows-ARM64.exe ./cmd/ninety
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "$LD" -o dist/ninety-darwin-arm64 ./cmd/ninety
CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags "$LD" -o dist/ninety-darwin-amd64 ./cmd/ninety
lipo -output dist/Ninety -create dist/ninety-darwin-arm64 dist/ninety-darwin-amd64
rm dist/ninety-darwin-arm64 dist/ninety-darwin-amd64
chmod 755 dist/Ninety
(cd dist && zip -q -X Ninety-macOS.zip Ninety && rm Ninety)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$LD" -o dist/ninety-linux-x64 ./cmd/ninety
GOOS=js GOARCH=wasm go build -trimpath -ldflags "-s -w" -o dist/ninety.wasm ./cmd/wasm
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" dist/
(cd dist && sha256sum Ninety-Setup-Windows-x64.exe Ninety-Setup-Windows-ARM64.exe Ninety-macOS.zip ninety-linux-x64 > SHA256SUMS.txt)
ls -la dist
