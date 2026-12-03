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

# Changes with the re-derivation at qm-packages 48242d8 (02.12.2026)

qualification removed `sg` and the in-step `cockpit ui cat` (code points A and B), and `id` and `cmp` went with
them. `mkdir` is new (lib.sh creates the known_hosts folder). The image's PATH follows the derivation, so the
members may only use derived commands:

| member | change | expected.out |
|---|---|---|
| coreutils-files | uid/gid/name read with python3 from the image's /etc/passwd instead of `id`; `cmp` lines dropped; `mkdir -p` and `mkdir` of an existing directory (status 1) added | changed: from the new commands' documented output |
| hostname-ip | hostname compared with /etc/hostname by bash instead of `cmp` | unchanged |

The package is now com.scinteco/iq-runner-tools@nix.b6018f87.r1 (MH 02.12.2026, naming rule). The fixed strings
inside the java jar and the git member commit ("shell@1 …") stay: they are test content, and the expected
commit id depends on them.

# Changes with the re-derivation at qm-packages 1ac2d4d (02.12.2026)

qualification removed the jq shim (de9b57f): `jq` is now a runner command (IQS-0018/0020), and so is `env`
(check.sh runs the check through env). `chmod` is no longer one. New member `jq`, with expected output from the
jq manual, written before any run.

| member | change | expected.out |
|---|---|---|
| coreutils-files | the mode is set with python3 instead of `chmod`; `env X=1` added | one line added (`env X=1`) |
| ssh-refuse | the read-only directory gets its mode from python3 instead of `chmod` | unchanged |

# Correction after the pre-check of nix.b6018f87.r1 (02.12.2026; r1 is not sealed and must not be used)

| member | cause | change | expected.out |
|---|---|---|---|
| jq | my expected `rc=2` for an input that is no JSON was not in the jq manual. The manual gives 2 only for usage and system errors; jq 1.8.1 (the pin) exits 5 on an input error | the line now tests a usage error (`--no-such-option`), which is documented as 2 | unchanged (`rc=2`) |

All 64 other members were identical in that pre-check, including qualification's 39 check controls under jq 1.8.1.

# nix.b6018f87.r3 (02.12.2026): qualification's check fix at qm-packages c0c8787

IQS-0018 and IQS-0020 now fail closed (UNDECIDED) when Keycloak's answer is not a JSON array. qualification found
the defect after my jq exit-status note. There are two new cases: IQS-0018/negative-idp-not-json and
IQS-0020/negative-clients-not-json (41 check cases). The derived command set is unchanged, so the image is the same
(sha256:2bbea462…); r3 is a new spectrum on it. r2 stays sealed and valid for the check code at 1ac2d4d.
The image's tag reads nix.b6018f87.r1 because it was set when the image was built. A tag is a local label, not
identity: the package pins the image id. The next image build gets a tag that names no package revision.

# nix.b6018f87.r4 (02.12.2026): qualification's stable check code at qm-packages 507b3b4 (H4 accepted by qm-oversight)

43 check cases (r3 for c0c8787 stays unsealed and is not used). The derived command set is unchanged, so the image is
the same. Five cases carry present.txt (whole transcript lines). The member writes the VERDICT line and then, raw, the
transcript lines equal to a present.txt line (grep -Fx, sort -u); the reference is qualification's expected line
and the sorted present lines.
