# NONMEM 7.5.0 tool image, built by Nix

    build.sh <media> <licence> <work> <key> <store-volume>

builds `scinteco/improve-docker-tool:nonmem750-nix` with `nixpkgs.dockerTools.buildLayeredImage` and
records the build as a plankton foton.

- nixpkgs: one commit, nixos-23.11 @ 205fd4226592cc83fd4c0885a3e4c9c400efabb5 (`nixpkgs.nix`). gfortran9
  (gcc 9.5) comes from it; NONMEM 7.5.0 does not compile with gfortran 11.
- The media come in as a fixed-output path: the nm750CD folder without the vendor `nonmem.lic`, pinned by
  hash in `default.nix`. `build.sh` checks them against SHA256SUMS first.
- The licence: SETUP75 needs it to unpack the encrypted sources. It is mounted read-only into the build
  container at `/run/secrets/nonmem.lic` for phase 2 only, and is never a derivation input or a store path.
  The derivation removes the copy SETUP75 makes and fails if any `*.lic` is left. At run time it is
  mounted at `/opt/nm/license/nonmem.lic`, or written there by the improve entrypoint from `$nonmem_lic`.
- Nix runs in `nixos/nix@sha256:f159a58f…` without its own sandbox, because the host gives the container
  no user namespaces. Phase 1 fetches the pinned inputs from cache.nixos.org; phase 2 builds NONMEM and the
  image with `--network none`.
- The vendor install binary calls `/bin/mkdir`, `mv`, `rm` and `bash` by absolute path. Phase 2 links them
  from the pinned nixpkgs (`binTools`).
- nmfe75 links models `-static`, so the image carries `glibc.static` and points `LIBRARY_PATH` at it.
- Reproducible: SETUP75's log (`util/SETUP.TXT`) and its installation test (`run/REPORT5.txt`) get fixed
  text in place of the build time and build directory. Two builds in separate stores give the same tar
  and the same image id.
- Layout as in scinteco/improve-docker-tool:nonmem751: `/opt/nm/run/nmfe75`, `/opt/nm/run/nmfe`,
  `/docker-entrypoint.sh` (without the 751 entrypoint's logging of the licence to /tmp/nminfo.txt) and a
  writable `/opt/nm/license`.

The spectrum's normaliser for `.ext` files is `../iq/normalize-ext-iq.sh` from nonmem@7.5.0 v3 on: ICON's IQ
rule (XML_COMPARE, util/xml_compare.xtl) on the final rows of each estimation table. Until v2 it was
`../ext/normalize-ext.sh` (3 significant digits, provisional).
