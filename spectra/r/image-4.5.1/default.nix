# The R 4.5.1 tool image, built by Nix: nix-build -A image (see build.sh).
#
# BLAS/LAPACK (open item for MH, default chosen 01.12.2026 per qm-oversight 562f2b24): the netlib
# reference implementation from the same nixpkgs commit (liblapack 3.12.1, single-threaded), the closest to
# the BLAS that R's own tests/*.Rout.save were made with. The recorded alternative is OpenBLAS 0.3.30 (the
# nixpkgs default) with one thread.
let
  pkgs = import ./nixpkgs.nix;
  blas = pkgs.blas.override { blasProvider = pkgs.lapack-reference; };
  lapack = pkgs.lapack.override { lapackProvider = pkgs.lapack-reference; };
  # withRecommendedPackages = true: the 15 recommended packages (src/library/Recommended) are built and
  # installed with R, as R core builds it. nixpkgs' top level sets it false (all-packages.nix), so it is set
  # here explicitly.
  # nixpkgs' doCheck runs R's make check during the build; its log is the build evidence (nix-store -l).
  #
  # Reproducible: R stamps every installed package's DESCRIPTION (and its serialized metadata) with
  # "Built: ...; <Sys.time()>". R's own options fix the stamp: PKG_BUILT_STAMP for the base packages
  # (share/make/basepkg.mk) and R CMD INSTALL --built-timestamp for the recommended ones
  # (src/library/Recommended/Makefile.in). The stamp is the date of the nixpkgs commit.
  # The tools package writes its DESCRIPTION by its own Makefile, which does not pass the stamp; it gets it
  # the same way.
  #
  # R also records the directory it was built in (help paths, srcref of NEWS): Nix without its sandbox
  # (build.sh) builds in a randomly named directory, so the build moves to the fixed /build/R-4.5.1 first,
  # the path a sandboxed Nix build would use.
  #
  # reproducible-build.patch, in the spirit of Debian's reproducible-builds patches (each hunk says why):
  #  - two build-time clocks: the Rd2HTML help page shows the time of its build and install stages, and
  #    methods stores the build time as dateCreated in a class prototype; both read SOURCE_DATE_EPOCH
  #    (which Nix sets) when it is there, and behave as before where it is unset;
  #  - .vinstall_package_descriptions_as_RDS always regenerates Meta/package.rds of the base packages (it
  #    skipped when the .rds was newer, which depended on whether both were written in the same second);
  #  - the recommended packages are unpacked into the fixed rec-src/<pkg> and installed from there, not
  #    from R CMD INSTALL's randomly named temporary directory, whose path ends up in the help metadata.
  R = (pkgs.R.override { inherit blas lapack; withRecommendedPackages = true; }).overrideAttrs (old: {
    patches = (old.patches or [ ]) ++ [ ./reproducible-build.patch ];
    makeFlags = (old.makeFlags or [ ]) ++ [ "PKG_BUILT_STAMP=2026-06-30" ];
    # (\$ keeps bash from expanding the make variable inside the double quotes)
    postPatch = (old.postPatch or "") + ''
      substituteInPlace src/library/Recommended/Makefile.in \
        --replace-fail "INSTALL_OPTS = --pkglock" "INSTALL_OPTS = --built-timestamp=\$(PKG_BUILT_STAMP) --pkglock"
      substituteInPlace src/library/tools/Makefile.in \
        --replace-fail "\"')\" |" "\"', '\$(PKG_BUILT_STAMP)')\" |"
      # R records the modification time of an Rd source file (srcfile): the patched files get the fixed
      # time the rest of the tarball has, not the time of patching
      touch -d @$SOURCE_DATE_EPOCH src/library/tools/man/Rd2HTML.Rd src/library/methods/R/trace.R \
        src/library/tools/R/admin.R src/library/Recommended/Makefile.in
    '';
    preConfigure = ''
      rm -rf /build/R-4.5.1 && mkdir -p /build && cp -a . /build/R-4.5.1 && cd /build/R-4.5.1
      # the compiler wrapper drops -I/-L paths outside the store, /tmp and $NIX_BUILD_TOP (purity); /build is
      # now the build top, as in a sandboxed build, so R's own include/ and lib/ stay visible
      export NIX_BUILD_TOP=/build
    '' + (old.preConfigure or "");
  });
  mkImage = R: pkgs.dockerTools.buildLayeredImage {
    name = "kton/r";
    tag = "4.5.1-nix";
    contents = [ R pkgs.bashInteractive pkgs.coreutils pkgs.gnused pkgs.gnugrep pkgs.gawk pkgs.findutils
                 pkgs.which pkgs.diffutils pkgs.dockerTools.binSh ];
    extraCommands = "mkdir -m 1777 tmp";
    config = {
      Cmd = [ "R" "--vanilla" ];
      Env = [ "PATH=/bin" "HOME=/tmp" "LANG=C" ];
    };
  };
in rec {
  inherit R;
  image = mkImage R;
  # what phase 1 fetches with network: R's inputs (sources by hash, the toolchain) and the image tooling
  prefetch = [ R.inputDerivation blas.inputDerivation lapack.inputDerivation pkgs.lapack-reference.inputDerivation
               (mkImage (pkgs.runCommand "r-stand-in" { } "mkdir -p $out/bin")) ];
}
