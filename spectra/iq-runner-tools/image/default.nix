# com.scinteco/iq-runner-tools@nix.b6018f87.r1: the runner tools of the IQ/TQ steps, one bundle for one
# purpose (MH 02.12.2026, formerly shell@1), built by Nix: nix-build -A image (see build.sh).
#
# What is on PATH is exactly the derived command set (../derive over the runner steps of iq.improve, see
# DERIVATION.txt) and nothing else: /bin holds one link per command. The packages behind them come
# from the one nixpkgs commit (nixpkgs.nix). Their own helpers (git's, virt-install's python, ...)
# stay reachable by store path, as Nix links them; they are in the closure, which build.sh lists.
#
# Host parameters, baked in and declared (runtime contract, qualification RUNTIME-CONTRACT.md):
#   runnerUid/runnerGid  the runner user on ai1 (lanes, 1002): ssh needs the uid in /etc/passwd, and
#                        the mounted keys are readable by that uid only
#   libvirtGid           ai1's libvirt group (116), the group of /run/libvirt/libvirt-sock; the step
#                        gets it with --group-add, and the name resolves here so that id -nG shows it
# Another runner host with other ids is another revision.
{ runnerUid ? 1002, runnerGid ? 1002, libvirtGid ? 116 }:
let
  pkgs = import ./nixpkgs.nix;
  # command -> the package that provides it (DERIVATION.txt; coreutils covers the rest of its list)
  coreutilsCmds = [ "basename" "cat" "comm" "cut" "date" "dirname" "env" "head" "mkdir" "mktemp" "mv" "rm"
                    "seq" "sha256sum" "sleep" "sort" "stat" "tail" "tee" "timeout" "tr" "wc" ];
  cmds = map (c: { inherit c; p = pkgs.coreutils; }) coreutilsCmds ++ [
    { c = "bash"; p = pkgs.bashInteractive; }
    { c = "awk"; p = pkgs.gawk; }
    { c = "find"; p = pkgs.findutils; }
    { c = "grep"; p = pkgs.gnugrep; }
    { c = "sed"; p = pkgs.gnused; }
    { c = "git"; p = pkgs.git; }
    # the checks parse Keycloak JSON with jq on the runner (qualification de9b57f dropped the shim that ran it on the VM)
    { c = "jq"; p = pkgs.jq.bin or pkgs.jq; }
    { c = "hostname"; p = pkgs.hostname-debian; }
    { c = "ip"; p = pkgs.iproute2; }
    # a headless JDK 17 (license-tool.jar is built --release 17); javac is in it but not on PATH
    { c = "java"; p = pkgs.jdk17_headless; }
    { c = "openssl"; p = pkgs.openssl.bin; }
    { c = "python3"; p = pkgs.python3; }
    { c = "ssh"; p = pkgs.openssh; }
    { c = "scp"; p = pkgs.openssh; }
    { c = "ssh-keygen"; p = pkgs.openssh; }
    { c = "virsh"; p = pkgs.libvirt; }
    { c = "virt-install"; p = pkgs.virt-manager; }
    { c = "qemu-img"; p = pkgs.qemu-utils; }
    # nixpkgs' cloud-localds wrapper puts cdrkit, qemu-utils, util-linux ... on its PATH but not coreutils, which
    # it calls (cp, mktemp, cat, mv, rm, truncate); with PATH=/bin holding only the derived commands it fails
    # ("cp: command not found", found by the cloud-localds member). This wrapper adds coreutils for it alone.
    { c = "cloud-localds"; p = pkgs.writeShellScriptBin "cloud-localds"
        "PATH=${pkgs.coreutils}/bin:$PATH exec ${pkgs.cloud-utils}/bin/cloud-localds \"$@\""; }
  ];
  # test tooling, not on PATH: the members start an sshd of the same openssh build (ssh/scp controls)
  testBin = { sshd = "${pkgs.openssh}/bin/sshd"; };
  root = pkgs.runCommand "iq-runner-tools-root" { } (''
    mkdir -p $out/bin $out/opt/test/bin $out/etc/ssl/certs $out/share
    ln -s ${pkgs.bashInteractive}/bin/bash $out/bin/sh
  '' + pkgs.lib.concatMapStrings ({ c, p }: ''
    test -x ${p}/bin/${c} || { echo "no ${c} in ${p}" >&2; exit 1; }
    ln -s ${p}/bin/${c} $out/bin/${c}
  '') cmds + pkgs.lib.concatStrings (pkgs.lib.mapAttrsToList (c: p: ''
    ln -s ${p} $out/opt/test/bin/${c}
  '') testBin) + ''
    ln -s ${pkgs.cacert}/etc/ssl/certs/ca-bundle.crt $out/etc/ssl/certs/ca-bundle.crt
    ln -s ${pkgs.cacert}/etc/ssl/certs/ca-bundle.crt $out/etc/ssl/certs/ca-certificates.crt
    ln -s ${pkgs.tzdata}/share/zoneinfo $out/share/zoneinfo
    ln -s ${pkgs.tzdata}/share/zoneinfo/UTC $out/etc/localtime
    cat > $out/etc/passwd <<EOF
    root:x:0:0:root:/root:/bin/bash
    runner:x:${toString runnerUid}:${toString runnerGid}:runner:/home/runner:/bin/bash
    sshd:x:74:74:sshd privilege separation:/var/empty:/bin/false
    nobody:x:65534:65534:nobody:/var/empty:/bin/false
    EOF
    cat > $out/etc/group <<EOF
    root:x:0:
    runner:x:${toString runnerGid}:
    libvirt:x:${toString libvirtGid}:runner
    sshd:x:74:
    nogroup:x:65534:
    EOF
    printf 'passwd: files\ngroup: files\nhosts: files dns\n' > $out/etc/nsswitch.conf
    sed -i 's/^    //' $out/etc/passwd $out/etc/group
  '');
  mkImage = root: pkgs.dockerTools.buildLayeredImage {
    name = "scinteco/iq-runner-tools";
    # the tag names the image build, not a package revision (one image serves several revisions): a label, not identity
    tag = "nix.b6018f87";
    contents = [ root ];
    extraCommands = "mkdir -m 1777 tmp; mkdir -p home/runner var/empty root; chmod 0755 var/empty";
    fakeRootCommands = "chown ${toString runnerUid}:${toString runnerGid} home/runner";
    config = {
      Cmd = [ "/bin/bash" ];
      User = "${toString runnerUid}:${toString runnerGid}";
      Env = [ "PATH=/bin" "HOME=/home/runner" "LANG=C.UTF-8" "TZ=UTC" "TZDIR=/share/zoneinfo"
              "SSL_CERT_FILE=/etc/ssl/certs/ca-bundle.crt" "GIT_SSL_CAINFO=/etc/ssl/certs/ca-bundle.crt" ];
    };
  };
in rec {
  inherit root;
  image = mkImage root;
  # the cacert the image trusts, by store path (qm-oversight B7: its hash is recorded)
  cacert = pkgs.cacert;
  # build evidence: these are rebuilt from source with nix-build --check in phase 3 (build.sh), which
  # runs their test suites where nixpkgs enables them and compares the result with the substituted output
  evidence = { inherit (pkgs) bashInteractive gawk gnugrep gnused findutils git jq; };
  # coreutils' configure refuses to run as root, and Nix runs as root in the build container (no build
  # users): its evidence is a separate source build with FORCE_UNSAFE_CONFIGURE=1 (its test suite runs, as
  # root, so the tests that need an unprivileged user skip); it is not compared with the substituted output
  evidenceCoreutils = pkgs.coreutils.overrideAttrs { FORCE_UNSAFE_CONFIGURE = 1; };
  # what phase 1 fetches with network: the image's closure (substituted), the evidence packages' sources
  prefetch = [ (mkImage root) evidenceCoreutils.inputDerivation ] ++ map (p: p.inputDerivation) (builtins.attrValues evidence);
}
