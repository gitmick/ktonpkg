# NONMEM 7.5.0, installed by the vendor's SETUP75 into $out, compiled with gfortran9.
#
# media: the 7.5.0 CD folder (nm750CD) as a fixed-output store path, WITHOUT the vendor nonmem.lic.
# licence: SETUP75 needs a licence to unpack the encrypted sources (nonmem75e.zip). It is never an
#   input of this derivation and never a store path: the build reads it from LICENCE_PATH, a read-only
#   mount of the build container (build.sh), and the copy SETUP75 puts into $out/license is removed
#   before $out is registered. The build fails if any *.lic is left in $out. The output does not depend
#   on the licence's content.
{ pkgs, media, licencePath ? "/run/secrets/nonmem.lic" }:
let
  cc = pkgs.gcc9Stdenv;
in cc.mkDerivation {
  pname = "nonmem";
  version = "7.5.0";
  src = media;
  nativeBuildInputs = [ pkgs.gfortran9 pkgs.unzip pkgs.patchelf pkgs.which pkgs.findutils pkgs.file ];
  hardeningDisable = [ "all" ];
  dontConfigure = true;
  dontStrip = true;
  dontPatchELF = true;
  dontFixup = true;
  unpackPhase = ''
    cp -r $src nm750CD
    chmod -R u+w nm750CD
  '';
  buildPhase = ''
    cd nm750CD
    # the media are what SHA256SUMS lists (the vendor licence excepted)
    [ ! -e nonmem.lic ] || { echo "the vendor licence is in the media input" >&2; exit 1; }
    # SETUP75 calls /usr/bin/find and runs the vendor install binary (a glibc ELF)
    substituteInPlace SETUP75 --replace "find=/usr/bin/find" "find=${pkgs.findutils}/bin/find"
    patchShebangs SETUP75 util
    patchelf --set-interpreter "$(cat $NIX_CC/nix-support/dynamic-linker)" install_Linux
    [ -r "${licencePath}" ] || { echo "no licence at ${licencePath} (build.sh mounts it)" >&2; exit 1; }
    ln -s "${licencePath}" nonmem.lic
    bash SETUP75 "$PWD" "$out" gfortran y "$(command -v ar)" same rec q unzip nonmem75e.zip nonmem75r.zip || true
    cd ..
    # SETUP75 exits 0 even when it aborts: take nmfe75 as the sign of a finished install, and on
    # failure show its messages and remove the licence copy before failing
    if [ ! -x "$out/run/nmfe75" ]; then
      rm -f "$out/license/nonmem.lic"
      for m in "$out"/*msgs*.txt "$out"/*/*msgs*.txt; do [ -f "$m" ] && { echo "== $m"; tail -60 "$m"; }; done
      exit 1
    fi
  '';
  installPhase = ''
    rm -f "$out/license/nonmem.lic" "$out/nonmem.lic"
    # SETUP75's log and its installation test carry the build time and the (random) build directory:
    # fixed text instead, so that two builds give the same bytes
    sed -i -e '1s/.*/(build time removed for a reproducible build)/' -e "s#$NIX_BUILD_TOP#<build-dir>#g" \
      "$out/util/SETUP.TXT" "$out/run/REPORT5.txt"
    (cd "$out" && rm -rf examples guides help html ./*.pdf ./*.txt ./*.zip install* SETUP* unzip.SunOS unzip.exe \
      mpi/mpi_lini mpi/mpi_wing mpi/mpi_wini)
    # the licence is mounted (or written by the improve entrypoint) at /opt/nm/license at run time:
    # outside the store, in a writable directory of the image
    rm -rf "$out/license"
    ln -s /var/lib/nonmem/license "$out/license"
    ln -s nmfe75 "$out/run/nmfe"
    [ -x "$out/run/nmfe75" ] || { echo "no nmfe75" >&2; exit 1; }
    if find "$out" \( -name '*.lic' -o -name 'nonmem.lic*' \) | grep -q .; then
      echo "a licence file is left in \$out" >&2; exit 1
    fi
  '';
}
