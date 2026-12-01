# The NONMEM 7.5.0 tool image, built by Nix: nix-build -A image (see build.sh).
#   media: the 7.5.0 CD folder; it enters the store filtered (no vendor nonmem.lic) and pinned by hash.
{ mediaPath ? /media/nm750CD }:
let
  pkgs = import ./nixpkgs.nix;
  media = builtins.path {
    path = mediaPath;
    name = "nm750CD";
    filter = p: t: baseNameOf p != "nonmem.lic";
    sha256 = "sha256:146vya78lijsa5lwvx3xpkcj77rl345y0wi2zmq9f97m48aykkzr";
  };
  nonmem = import ./nonmem.nix { inherit pkgs media; };
  entrypoint = pkgs.writeScriptBin "docker-entrypoint.sh" (builtins.readFile ./docker-entrypoint.sh);
  mkImage = nonmem: pkgs.dockerTools.buildLayeredImage {
    name = "scinteco/improve-docker-tool";
    tag = "nonmem750-nix";
    # nmfe75 compiles each control stream with gfortran at run time and links it -static
    contents = [ nonmem pkgs.gfortran9 pkgs.glibc.static pkgs.bashInteractive pkgs.coreutils pkgs.gnused pkgs.gnugrep
                 pkgs.gawk pkgs.findutils pkgs.which pkgs.dockerTools.binSh entrypoint ];
    extraCommands = ''
      mkdir -p opt var/lib/nonmem/license
      ln -s ${nonmem} opt/nm
      mkdir -m 1777 tmp
      ln -s ${entrypoint}/bin/docker-entrypoint.sh docker-entrypoint.sh
    '';
    config = {
      Entrypoint = [ "/docker-entrypoint.sh" ];
      Cmd = [ "--help" ];
      Env = [ "PATH=/opt/nm/run:/bin" "HOME=/tmp" "LIBRARY_PATH=${pkgs.glibc.static}/lib" ];
    };
  };
in rec {
  inherit nonmem media;
  # The vendor install binary and scripts call /bin/mkdir, /bin/mv, /bin/rm and /bin/bash by absolute
  # path. The build runs without Nix's sandbox (build.sh), so phase 2 links these from the pinned
  # nixpkgs into the build container's /bin before nix-build.
  binTools = pkgs.runCommand "nonmem-bin-tools" { } ''
    mkdir -p $out/bin
    ln -s ${pkgs.coreutils}/bin/mkdir ${pkgs.coreutils}/bin/mv ${pkgs.coreutils}/bin/rm ${pkgs.bash}/bin/bash $out/bin/
  '';
  image = mkImage nonmem;
  # Everything the build needs from cache.nixos.org, realised with network BEFORE the build proper,
  # which then runs with --network none (build.sh): NONMEM's inputs and the image tooling, with a
  # stand-in for NONMEM so that nothing of NONMEM is built here.
  prefetch = [ binTools nonmem.inputDerivation (mkImage (pkgs.runCommand "nonmem-stand-in" { } "mkdir -p $out/run")) ];
}
