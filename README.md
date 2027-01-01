# ktonpkg

Das kton-Paketformat `kton-package/1`: ein Ordner, in dem die Arbeit unter ihren gewohnten Namen
liegt, und ein Unterordner `kton/`, der sagt, was das ist und was darüber behauptet wird.

```
<paket>/
  kton/package.json      Art (ray | report | verticle | tool), Fassung, Einstieg
  kton/<entry>.json      das Potential — ein Foton oder ein Graph davon (Ray)
  kton/claims/<id>.json  nekton-Claims, DSSE über in-toto
  kton/spectrum.json     optional: das Spektrum eines Werkzeugs (kton §10)
  …                      die Nutzlast, unter ihren gewohnten Namen
```

Hier steht die Identitätsregel für Pakete und Rays **genau einmal**. Wer sie braucht, linkt dieses
Modul, statt sie nachzubauen — das kton-cockpit (ADR-005) ebenso wie improvego. Foton-Identität und
Aktionsschlüssel kommen unverändert aus `kton.dev/plankton/core`.

Dieses Paket kennt improve nicht. Es rechnet, prüft, liest und schreibt — mehr nicht.

| Paket | Inhalt |
|---|---|
| `ktonpkg` | Format, Bundle lesen/schreiben/prüfen, Ray und Spektrum, Identität, Signatur, Anforderungen und Trace |
| `ktonpkg/ktontest` | das kleine Stück, mit dem ein Go-Test aufzeichnet, welche Anforderung er einlöst |

Herkunft: aus `improvego/ktonpkg` und `improvego/ktontest` herausgelöst (Historie von `ktonpkg`
erhalten).

## Names of packages, versions and spectra

(MH 02.12.2026; the rule and its tests are in `naming.go`.) Identity stays hash and seal; the name says who
stands behind a package and what it is.

| what | form | example |
|---|---|---|
| package | `<publisher>/<tool>` | `com.example/nonmem`, `dev.kton/index-guard` |
| version (= the revision label) | `<upstream>+<recipe>.<pin>.r<n>` | `7.5.0+nix.b6018f87.r3` |
| version of a bundle | `<recipe>.<pin>.r<n>` | `nix.b6018f87.r1` |
| spectrum | `<publisher>/<subject>/<check>` | `com.example/r-4.5.1/make-check-fatal` |

- **Publisher:** a reverse domain name the publisher controls. kton's own packages are under `dev.kton`, never
  under a customer's namespace.
- **Spectra are named apart from the tool, by what they check.** That way another publisher can run its own
  spectrum against our build, or ours against its build.
- **New packages only.** The name is in the signed genesis record of every revision, so packages sealed before
  the rule keep their names and labels, and they resolve as before. A new package refers to them by hash.
  `scope tool` refuses a new package unless it has a namespaced name, a version label and a spectrum name.
- **Order:** the `+` is not semver build metadata. Versions are ordered by upstream, then by the numeric
  revision, so r10 comes after r2. Versions with different recipes or pins are not ordered at all. The latest
  sealed revision is the last one sealed, never the largest label.
- **Paths:** every part is lower case, from `[a-z0-9.-]` (the version also allows `+`), and is never `.` or
  `..`. A name used as a folder therefore cannot escape it, and no two names differ only in case. A lookup
  compares the full name.

## Counter-cases of a tool package

A normaliser or comparator that follows a member's run can make everything match. So each one has a counter-case
in `tool.json`: a file it must not take for the member's output. `scope tool` refuses a source without one.

**The counter-case must be close to the member's output: the same output with one number changed**, for a
comparator just beyond the tolerance. The check sees only that the step writes something else for it, and that it
is not another member's output. A file with the one word `nonsense` passes the check and tests nothing, so a person
has to look at the counter-cases.
