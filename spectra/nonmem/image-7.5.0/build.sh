#!/usr/bin/env bash
# build.sh <media> <licence> <work> <key> <store-volume>: builds the NONMEM 7.5.0 image with Nix and
# records the build as a foton.
#   <media>         the 7.5.0 media folder (nm750CD/ and SHA256SUMS)
#   <licence>       a NONMEM licence: mounted read-only for the build proper only; never staged, recorded,
#                   printed or put into the store
#   <work>          where the image tar, the logs and the registry go
#   <key>           the signing key (a path)
#   <store-volume>  a docker volume for /nix. A second, independent build uses a fresh volume: same
#                   store path, same tar, same image id, or the build is not reproducible.
# Nix runs in the pinned nixos/nix image without its sandbox (this host has no user namespaces for it),
# so the isolation is the container: phase 1 fetches from cache.nixos.org what the pinned nixpkgs
# names by hash (no licence mounted); phase 2 builds NONMEM and the image with --network none.
set -euo pipefail
NIX=nixos/nix@sha256:f159a58f390677f41e8e900a74b6e2f9c7f27b364122ae6acf7a652ce6c551c0
MEDIA=$(cd "$1" && pwd); LIC=$2; WORK=$3; KEY=$4; VOL=$5
RECIPE=$(cd "$(dirname "$0")" && pwd)
[ -r "$LIC" ] || { echo "licence $LIC not readable" >&2; exit 1; }
LIC=$(cd "$(dirname "$LIC")" && pwd)/$(basename "$LIC")
mkdir -p "$WORK/out"; WORK=$(cd "$WORK" && pwd)
(cd "$MEDIA/media" && sha256sum --quiet -c "$MEDIA/SHA256SUMS")
run() { docker run --rm -v "$VOL:/nix" -v "$RECIPE:/recipe:ro" -v "$MEDIA/media:/media:ro" -v "$WORK/out:/out" "$@"; }
opts='--option build-users-group "" --option sandbox false'
run "$NIX" sh -c "cd /recipe && nix-build $opts -A prefetch --no-out-link" > "$WORK/phase1.log" 2>&1 \
  || { echo "phase 1 failed, see $WORK/phase1.log" >&2; exit 1; }
run --network none -v "$LIC:/run/secrets/nonmem.lic:ro" "$NIX" sh -c "cd /recipe && \
  bt=\$(nix-build $opts --option substituters '' -A binTools --no-out-link) && \
  for t in mkdir mv rm bash; do [ -e /bin/\$t ] || ln -s \$bt/bin/\$t /bin/\$t; done && \
  img=\$(nix-build $opts --option substituters '' -A image --no-out-link) && \
  nm=\$(nix-build $opts --option substituters '' -A nonmem --no-out-link) && \
  cp \$img /out/nonmem-7.5.0.tar.gz && echo \$img > /out/image-store-path.txt && echo \$nm > /out/nonmem-store-path.txt" \
  > "$WORK/phase2.log" 2>&1 || { echo "phase 2 failed, see $WORK/phase2.log" >&2; exit 1; }
id=$(docker load -q -i "$WORK/out/nonmem-7.5.0.tar.gz" | awk '/Loaded image/{print $NF}')
id=$(docker image inspect "$id" --format '{{.Id}}')
echo "$id" > "$WORK/out/image.id"
if docker run --rm --entrypoint /bin/sh "$id" -c 'find / -xdev -name "*.lic" 2>/dev/null | grep -q .'; then
  echo "a licence file is in the image" >&2; exit 1
fi
# the record: the Nix expression, the pin (inside nixpkgs.nix) and the media by hash -> the image
STAGE=$WORK/record; rm -rf "$STAGE"; mkdir -p "$STAGE/recipe" "$STAGE/media" "$STAGE/out"
ins=()
for f in default.nix nixpkgs.nix nonmem.nix docker-entrypoint.sh build.sh; do cp "$RECIPE/$f" "$STAGE/recipe/"; ins+=(--in "recipe/$f"); done
while read -r sum path; do
  path=${path#./}; [ "$(basename "$path")" = nonmem.lic ] && continue
  mkdir -p "$STAGE/media/$(dirname "$path")"; ln "$MEDIA/media/$path" "$STAGE/media/$path" 2>/dev/null || cp "$MEDIA/media/$path" "$STAGE/media/$path"
  ins+=(--in "media/$path")
done < "$MEDIA/SHA256SUMS"
cp "$MEDIA/SHA256SUMS" "$STAGE/media/"; ins+=(--in media/SHA256SUMS)
for f in nonmem-7.5.0.tar.gz image.id image-store-path.txt nonmem-store-path.txt; do cp "$WORK/out/$f" "$STAGE/out/"; done
mkdir -p "$WORK/registry"; plankton pubkey "$KEY" > "$WORK/builder.pub"
fid=$(cd "$STAGE" && plankton author "${ins[@]}" --out out/nonmem-7.5.0.tar.gz --out out/image.id \
  --out out/image-store-path.txt --out out/nonmem-store-path.txt \
  --cmd "docker run $NIX nix-build -A image (phase 1 with network: -A prefetch; phase 2 --network none, licence ro at /run/secrets/nonmem.lic)" \
  --sign "$KEY" --registry "$WORK/registry" --add --print-id 2>"$WORK/author.log")
rm -rf "$STAGE/media"
echo "image  $id"
echo "tar    sha256:$(sha256sum "$WORK/out/nonmem-7.5.0.tar.gz" | cut -d' ' -f1)"
echo "store  $(cat "$WORK/out/image-store-path.txt")"
echo "nonmem $(cat "$WORK/out/nonmem-store-path.txt")"
echo "build  $fid"
