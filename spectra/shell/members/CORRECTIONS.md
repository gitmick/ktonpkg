# Corrections after the first trial run (02.12.2026, image A sha256:7a9cbf47…, not recorded)

The expected outputs were committed (484095d) before any image run. In the trial, 6 of 20 members gave other
output. What changed, and why:

| member | cause | change | expected.out |
|---|---|---|---|
| cloud-localds | **finding in the image**: nixpkgs' cloud-localds wrapper lacks coreutils (`cp: command not found`) | image: cloud-localds wrapped with coreutils on its PATH (default.nix) | unchanged |
| timeout | member bug: `true` is a bash builtin, timeout needs a program | `timeout 5 sleep 0` | unchanged |
| git | member bug: the bundle carried `main` but no HEAD, so the clone had no checkout | `bundle create … HEAD main` | unchanged |
| ssh-refuse | member bug: ssh takes the first `UserKnownHostsFile`, so the empty file came too late | option order | unchanged |
| coreutils-files | trial harness wrote its stderr file into the member directory | harness only | unchanged |
| hostname-ip | expected encoded a host-kernel detail: whether `ip route get` shows `table local` depends on the kernel's answer, not on shell@1 | the member keeps the first four fields (`local 127.0.0.1 dev lo`) | changed, line 3 |
