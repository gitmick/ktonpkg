#!/bin/sh
# Builds the scope binaries a release carries: release/build.sh <tag> <output directory>
#
#   scope-<os>-<arch>[.exe]   without cgo, with the module version in `go version -m`
#   SHA256SUMS                for all of them
#
# Run it on a clean checkout of the tag, with the output outside the checkout: a file in the tree makes
# go stamp every later binary as built from a modified tree, and the script refuses such a binary. The
# same tag and the same go give the same bytes.
set -eu
[ $# = 2 ] || { echo "usage: release/build.sh <tag> <output directory>" >&2; exit 2; }
tag=$1
mkdir -p "$2"
out=$(cd "$2" && pwd)
cd "$(dirname "$0")/.."
case "$out/" in "$(pwd)"/*) echo "the output directory $out is inside the checkout" >&2; exit 2 ;; esac
[ -z "$(ls -A "$out")" ] || { echo "the output directory $out is not empty" >&2; exit 2; }
[ "$(git rev-parse HEAD)" = "$(git rev-parse "refs/tags/$tag^{commit}")" ] || { echo "HEAD is not $tag" >&2; exit 2; }

for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64; do
  os=${target%/*} arch=${target#*/} ext=
  [ "$os" != windows ] || ext=.exe
  bin=$out/scope-$os-$arch$ext
  GOWORK=off CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -o "$bin" ./cmd/scope
  go version -m "$bin" > "$out/.info"
  if ! grep -q "mod.github.com/gitmick/ktonpkg.$tag\b" "$out/.info" || grep -q 'vcs.modified=true\|+dirty' "$out/.info"; then
    echo "$bin is not built from a clean $tag:" >&2
    grep 'mod\|vcs' "$out/.info" >&2
    exit 1
  fi
done
rm "$out/.info"
cd "$out"
sha256sum scope-* > SHA256SUMS
cat SHA256SUMS
