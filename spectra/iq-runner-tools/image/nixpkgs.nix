# The one nixpkgs commit everything comes from: nixos-25.11, frozen 30.06.2026, the same pin as r@4.5.1.
import (builtins.fetchTarball {
  url = "https://github.com/NixOS/nixpkgs/archive/b6018f87da91d19d0ab4cf979885689b469cdd41.tar.gz";
  sha256 = "0ln4yw7z3g9lb0x081hc0pd2j1wsx2qqf6bgmwwvdbkcl4bcy1dp";
}) { system = "x86_64-linux"; config = { }; overlays = [ ]; }
