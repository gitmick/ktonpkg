#!/usr/bin/env bash
# build.sh <work> <key> <store-volume>: builds the com.scinteco/iq-runner-tools image with Nix and records the build as a foton.
# As spectra/r/image-4.5.1/build.sh: Nix runs in the pinned nixos/nix image without its own sandbox, so the
# isolation is the container. Phase 1 fetches what the pinned nixpkgs names by hash, with network (the
# packages are substituted from cache.nixos.org, signature-checked by Nix); phase 2 builds the image with
# --network none; phase 3 (build evidence, also --network none) rebuilds the core tools from source with
# nix-build --check: their test suites run where nixpkgs enables them, and Nix compares each rebuild
# with the substituted output. A second build in a separate store must give the same tar and image id.
set -euo pipefail
NIX=nixos/nix@sha256:f159a58f390677f41e8e900a74b6e2f9c7f27b364122ae6acf7a652ce6c551c0
WORK=$1; KEY=$2; VOL=$3
RECIPE=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$WORK/out/evidence"; WORK=$(cd "$WORK" && pwd)
run() { docker run --rm --hostname shell-build -v "$VOL:/nix" -v "$RECIPE:/recipe:ro" -v "$WORK/out:/out" "$@"; }
opts='--option build-users-group "" --option sandbox false --cores 8'
run "$NIX" sh -c "cd /recipe && nix-build $opts -A prefetch --no-out-link" > "$WORK/phase1.log" 2>&1 \
  || { echo "phase 1 failed, see $WORK/phase1.log" >&2; exit 1; }
run --network none "$NIX" sh -c "cd /recipe && \
  img=\$(nix-build $opts --option substituters '' -A image --no-out-link) && \
  root=\$(nix-build $opts --option substituters '' -A root --no-out-link) && \
  ca=\$(nix-build $opts --option substituters '' -A cacert --no-out-link) && \
  cp \$img /out/iq-runner-tools.tar.gz && echo \$img > /out/image-store-path.txt && \
  for p in \$(nix-store -qR \$root); do echo \"\$p \$(nix-store -q --hash \$p)\"; done > /out/closure.txt && \
  echo \"\$ca \$(nix-store -q --hash \$ca) \$(sha256sum \$ca/etc/ssl/certs/ca-bundle.crt | cut -d' ' -f1)\" > /out/cacert.txt" \
  > "$WORK/phase2.log" 2>&1 || { echo "phase 2 failed, see $WORK/phase2.log" >&2; exit 1; }
[ -s "$WORK/out/iq-runner-tools.tar.gz" ] || { echo "no image, see $WORK/phase2.log" >&2; exit 1; }
# phase 3: evidence; a failing --check is recorded, not fatal (the result is in evidence/<pkg>.result)
run --network none "$NIX" sh -c "cd /recipe && nix-build $opts --option substituters '' -A evidenceCoreutils --no-out-link \
  > /out/evidence/coreutils-source.log 2>&1; echo \$? > /out/evidence/coreutils-source.result" || true
for p in bashInteractive gawk gnugrep gnused findutils git jq; do
  run --network none "$NIX" sh -c "cd /recipe && nix-build $opts --option substituters '' -A evidence.$p --check --no-out-link \
    > /out/evidence/$p.log 2>&1; echo \$? > /out/evidence/$p.result" || true
done
docker load -q -i "$WORK/out/iq-runner-tools.tar.gz" >/dev/null
id=sha256:$(tar -xzOf "$WORK/out/iq-runner-tools.tar.gz" manifest.json | python3 -I -c 'import json,sys; print(json.load(sys.stdin)[0]["Config"].split(".")[0].split("/")[-1])')
echo "$id" > "$WORK/out/image.id"
tar -xzOf "$WORK/out/iq-runner-tools.tar.gz" "${id#sha256:}.json" > "$WORK/out/image-config.json"
STAGE=$WORK/record; rm -rf "$STAGE"; mkdir -p "$STAGE/recipe" "$STAGE/out"; ins=()
for f in default.nix nixpkgs.nix build.sh; do cp "$RECIPE/$f" "$STAGE/recipe/"; ins+=(--in "recipe/$f"); done
outs=()
for f in iq-runner-tools.tar.gz image-config.json image.id image-store-path.txt closure.txt cacert.txt; do
  cp "$WORK/out/$f" "$STAGE/out/"; outs+=(--out "out/$f")
done
mkdir -p "$WORK/registry"; plankton pubkey "$KEY" > "$WORK/builder.pub"
fid=$(cd "$STAGE" && plankton author "${ins[@]}" "${outs[@]}" \
  --cmd "docker run $NIX nix-build -A image (phase 1 with network: -A prefetch; phase 2 --network none)" \
  --sign "$KEY" --registry "$WORK/registry" --add -o "$WORK/build-record.dsse.json" --print-id 2>"$WORK/author.log")
echo "image  $id"
echo "tar    sha256:$(sha256sum "$WORK/out/iq-runner-tools.tar.gz" | cut -d' ' -f1)"
echo "store  $(cat "$WORK/out/image-store-path.txt")"
echo "cacert $(cat "$WORK/out/cacert.txt")"
echo "closure $(wc -l < "$WORK/out/closure.txt") paths"
for p in "$WORK"/out/evidence/*.result; do echo "check  $(basename "$p" .result) exit $(cat "$p")"; done
echo "build  $fid"
