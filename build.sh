#!/bin/sh
set -eu
cd "$(dirname "$0")"
if [ -f package-lock.json ] && [ ! -d node_modules ]; then npm ci; fi
npm run build

if [ "${1:-}" != release ]; then
  go build -o campfire .
  echo "built ./campfire"
  exit 0
fi

version=${2:?usage: ./build.sh release <version>}
rm -rf dist
mkdir dist
for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
  os=${target%/*}
  arch=${target#*/}
  ext=
  if [ "$os" = windows ]; then ext=.exe; fi
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath \
    -ldflags "-s -w -X main.version=$version" -o "dist/campfire-$os-$arch$ext" .
done
(cd dist && sha256sum -- * > SHA256SUMS)
echo "built $version into dist/"
