# The one nixpkgs commit everything comes from: nixos-23.11, frozen, with gfortran9 (gcc 9.5).
# NONMEM 7.5.0 does not compile with gfortran 11 (qualification, measured on iq50-4).
import (builtins.fetchTarball {
  url = "https://github.com/NixOS/nixpkgs/archive/205fd4226592cc83fd4c0885a3e4c9c400efabb5.tar.gz";
  sha256 = "1f5d2g1p6nfwycpmrnnmc2xmcszp804adp16knjvdkj8nz36y1fg";
}) { system = "x86_64-linux"; config = { }; overlays = [ ]; }
