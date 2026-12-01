#!/usr/bin/env bash
# build.sh <work> <key> <store-volume>: builds the R 4.5.1 image with Nix and records the build as a foton.
# As spectra/nonmem/image-7.5.0/build.sh: Nix runs in the pinned nixos/nix image without its own sandbox
# (no user namespaces for it on ai1), so the isolation is the container. Phase 1 fetches what the pinned
# nixpkgs names by hash, with network; phase 2 builds R (with its make check) and the image with
# --network none. A second build in a separate store must give the same tar and image id.
set -euo pipefail
NIX=nixos/nix@sha256:f159a58f390677f41e8e900a74b6e2f9c7f27b364122ae6acf7a652ce6c551c0
WORK=$1; KEY=$2; VOL=$3
RECIPE=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$WORK/out"; WORK=$(cd "$WORK" && pwd)
# a fixed hostname: libtool records the host it was configured on
run() { docker run --rm --hostname r-build -v "$VOL:/nix" -v "$RECIPE:/recipe:ro" -v "$WORK/out:/out" "$@"; }
opts='--option build-users-group "" --option sandbox false --cores 8'
run "$NIX" sh -c "cd /recipe && nix-build $opts -A prefetch --no-out-link" > "$WORK/phase1.log" 2>&1 \
  || { echo "phase 1 failed, see $WORK/phase1.log" >&2; exit 1; }
run --network none "$NIX" sh -c "cd /recipe && \
  img=\$(nix-build $opts --option substituters '' -A image --no-out-link) && \
  r=\$(nix-build $opts --option substituters '' -A R --no-out-link) && \
  cp \$img /out/r-4.5.1.tar.gz && echo \$img > /out/image-store-path.txt && echo \$r > /out/r-store-path.txt && \
  nix-store -l \$(nix-store -qd \$r) > /out/r-build-check.log 2>&1 || true" \
  > "$WORK/phase2.log" 2>&1 || { echo "phase 2 failed, see $WORK/phase2.log" >&2; exit 1; }
[ -s "$WORK/out/r-4.5.1.tar.gz" ] || { echo "no image, see $WORK/phase2.log" >&2; exit 1; }
docker load -q -i "$WORK/out/r-4.5.1.tar.gz" >/dev/null
# the image id from the tar's own manifest, not from the tag (a parallel build may have loaded it too)
id=sha256:$(tar -xzOf "$WORK/out/r-4.5.1.tar.gz" manifest.json | python3 -I -c 'import json,sys; print(json.load(sys.stdin)[0]["Config"].split(".")[0].split("/")[-1])')
echo "$id" > "$WORK/out/image.id"
tar -xzOf "$WORK/out/r-4.5.1.tar.gz" "${id#sha256:}.json" > "$WORK/out/image-config.json"
STAGE=$WORK/record; rm -rf "$STAGE"; mkdir -p "$STAGE/recipe" "$STAGE/out"; ins=()
for f in default.nix nixpkgs.nix build.sh reproducible-build.patch; do cp "$RECIPE/$f" "$STAGE/recipe/"; ins+=(--in "recipe/$f"); done
for f in r-4.5.1.tar.gz image-config.json image.id image-store-path.txt r-store-path.txt; do cp "$WORK/out/$f" "$STAGE/out/"; done
mkdir -p "$WORK/registry"; plankton pubkey "$KEY" > "$WORK/builder.pub"
fid=$(cd "$STAGE" && plankton author "${ins[@]}" --out out/r-4.5.1.tar.gz --out out/image-config.json --out out/image.id \
  --out out/image-store-path.txt --out out/r-store-path.txt \
  --cmd "docker run $NIX nix-build -A image (phase 1 with network: -A prefetch; phase 2 --network none)" \
  --sign "$KEY" --registry "$WORK/registry" --add -o "$WORK/build-record.dsse.json" --print-id 2>"$WORK/author.log")
echo "image  $id"
echo "tar    sha256:$(sha256sum "$WORK/out/r-4.5.1.tar.gz" | cut -d' ' -f1)"
echo "store  $(cat "$WORK/out/image-store-path.txt")"
echo "R      $(cat "$WORK/out/r-store-path.txt")"
echo "build  $fid"
