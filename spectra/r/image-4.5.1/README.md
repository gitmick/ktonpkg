# R 4.5.1 tool image, built by Nix

    build.sh <work> <key> <store-volume>

builds `kton/r:4.5.1-nix` with `nixpkgs.dockerTools.buildLayeredImage` and records the build as a plankton
foton. Two builds in separate stores give the same tar and image id (sha256:0050d2bf… on ai1, 01.12.2026).

- nixpkgs: one commit, nixos-25.11 @ b6018f87da91d19d0ab4cf979885689b469cdd41 (frozen 30.06.2026), R 4.5.1.
- R with its 15 recommended packages (`withRecommendedPackages = true`; nixpkgs' top level sets it false).
- BLAS/LAPACK: the netlib reference implementation from the same commit (liblapack 3.12.1, single-threaded),
  the closest to the BLAS that R's own .Rout.save files were made with. OPEN ITEM for MH; the recorded
  alternative is OpenBLAS 0.3.30 with one thread.
- nixpkgs' doCheck runs R's make check during the build; its log is kept with the package as build evidence.
- Reproducible build (in the spirit of Debian's reproducible-builds work): PKG_BUILT_STAMP and
  --built-timestamp (the pin date) for the Built: stamps, a fixed build directory /build/R-4.5.1 (with
  NIX_BUILD_TOP pointing at it, so that the compiler wrapper keeps R's include and lib paths), a fixed
  container hostname, and reproducible-build.patch (see default.nix for each hunk).
- Nix runs in the pinned nixos/nix image without its own sandbox (no user namespaces on ai1): phase 1
  fetches by hash with network, phase 2 builds with --network none.

`../rout/normalize-rout.R` is the spectra's normaliser: R's own Rdiff comparison (tools::Rdiff as R CMD Rdiff
runs it for make check) as a normaliser, taken from the running R.
