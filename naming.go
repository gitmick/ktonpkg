package ktonpkg

// Names of packages, versions and spectra (MH 02.12.2026, qm db13fd46).
//
// Identity stays hash and seal; a name says who stands behind a package and what it is.
//
//	package   <publisher>/<tool>                     com.scinteco/nonmem, com.scinteco/iq-runner-tools
//	version   <upstream>+<recipe>.<pin>.r<n>         7.5.0+nix.b6018f87.r3
//	          <recipe>.<pin>.r<n>                    nix.b6018f87.r1 (a bundle with no upstream version)
//	          <upstream>                             a package with no build of its own
//	full      <package>@<version>                    com.scinteco/r@4.5.1+nix.b6018f87.r2
//	spectrum  <publisher>/<subject>/<check>          com.scinteco/r-4.5.1/make-check-fatal
//
// The publisher is a reverse domain name the publisher controls (com.scinteco). The version is the
// label of the package revision: upstream says which release of the tool, recipe and pin say what it
// was built from (nix and the nixpkgs commit, at least 7 hex digits), r<n> is the publisher's own
// revision of that build. A spectrum is named apart from the tool, by what it checks, so that another
// publisher can run its spectrum against our build or ours against theirs; its subject is
// <tool>-<upstream> (or the bundle name).
//
// The rule applies to packages created from now on. The package name is in the signed genesis record
// of the package and of each revision ("<name>@<label>"), so a rename would change their ids: packages
// sealed before the rule (nonmem@7.5.0 v1-v3, r@4.5.1 v1, r-recommended@4.5.1) are never renamed, keep
// their labels and resolve as before; new names are only for new packages, which refer to the old
// ones by hash where needed.
//
// kton's own packages use kton's namespace (dev.kton, from kton.dev), never a customer's: kton must not
// depend on scinteco (kton-review 02.12.2026).
//
// Paths: a name may become a folder (<publisher>/<tool>@<version>). Every part is lower case, starts
// with a letter or digit and holds only [a-z0-9.-] (the version also '+'), so no part is "." or "..",
// none holds a separator, and two names that differ only in case cannot exist. A lookup by name
// compares the full name: a name from before the rule (no publisher) never matches a namespaced one.
//
// Order: the '+' is not semver build metadata here. CompareVersions orders by upstream (numeric
// dot/dash segments), then, for the same upstream, recipe and pin, by the revision number; versions
// with different recipes or pins are not ordered (a pin is a commit, not a sequence), and a caller
// that wants "the latest" must not guess between them. The latest sealed revision of a package is
// the last one sealed, not the largest label.

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	publisherRe = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z0-9][a-z0-9-]*)+$`)
	toolRe      = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	upstreamRe  = regexp.MustCompile(`^[0-9][0-9a-z]*([.-][0-9a-z]+)*$`)
	buildRe     = regexp.MustCompile(`^([a-z][a-z0-9]*)\.([0-9a-f]{7,40})\.r([1-9][0-9]*)$`)
	subjectRe   = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*(-[0-9][0-9A-Za-z.]*)?$`)
)

// Version is a parsed package version.
type Version struct {
	Upstream string // "" for a bundle
	Recipe   string // "" without a build of its own
	Pin      string
	Revision int
}

// PackageNameProblems says what is wrong with a package name under the rule; nil when it holds.
func PackageNameProblems(name string) []string {
	pub, tool, ok := strings.Cut(name, "/")
	if !ok {
		return []string{fmt.Sprintf("package %q has no publisher: <publisher>/<tool>, e.g. com.scinteco/%s", name, name)}
	}
	var probs []string
	if !publisherRe.MatchString(pub) {
		probs = append(probs, fmt.Sprintf("publisher %q is not a reverse domain name (e.g. com.scinteco)", pub))
	}
	if !toolRe.MatchString(tool) {
		probs = append(probs, fmt.Sprintf("tool %q is not lower-case words joined by '-'", tool))
	}
	return probs
}

// ParseVersion reads <upstream>+<recipe>.<pin>.r<n>, <recipe>.<pin>.r<n> or <upstream>.
func ParseVersion(v string) (Version, error) {
	up, build, hasBuild := strings.Cut(v, "+")
	if !hasBuild {
		if m := buildRe.FindStringSubmatch(v); m != nil {
			return Version{Recipe: m[1], Pin: m[2], Revision: atoi(m[3])}, nil
		}
		if !upstreamRe.MatchString(v) {
			return Version{}, fmt.Errorf("version %q is neither <upstream>, <upstream>+<recipe>.<pin>.r<n> nor <recipe>.<pin>.r<n>", v)
		}
		return Version{Upstream: v}, nil
	}
	if !upstreamRe.MatchString(up) {
		return Version{}, fmt.Errorf("version %q: upstream %q does not start with a digit or has other characters", v, up)
	}
	m := buildRe.FindStringSubmatch(build)
	if m == nil {
		return Version{}, fmt.Errorf("version %q: build %q is not <recipe>.<pin>.r<n> (e.g. nix.b6018f87.r1)", v, build)
	}
	return Version{Upstream: up, Recipe: m[1], Pin: m[2], Revision: atoi(m[3])}, nil
}

func (v Version) String() string {
	b := ""
	if v.Recipe != "" {
		b = fmt.Sprintf("%s.%s.r%d", v.Recipe, v.Pin, v.Revision)
	}
	switch {
	case v.Upstream == "":
		return b
	case b == "":
		return v.Upstream
	}
	return v.Upstream + "+" + b
}

// SpectrumNameProblems says what is wrong with a spectrum name under the rule; nil when it holds.
func SpectrumNameProblems(name string) []string {
	parts := strings.Split(name, "/")
	if len(parts) != 3 {
		return []string{fmt.Sprintf("spectrum %q is not <publisher>/<subject>/<check>, e.g. com.scinteco/r-4.5.1/make-check-fatal", name)}
	}
	var probs []string
	if !publisherRe.MatchString(parts[0]) {
		probs = append(probs, fmt.Sprintf("publisher %q is not a reverse domain name", parts[0]))
	}
	if !subjectRe.MatchString(parts[1]) {
		probs = append(probs, fmt.Sprintf("subject %q is not <tool>-<upstream> or a bundle name", parts[1]))
	}
	if !toolRe.MatchString(parts[2]) {
		probs = append(probs, fmt.Sprintf("check %q is not lower-case words joined by '-'", parts[2]))
	}
	return probs
}

// CompareVersions orders a and b: -1, 0 or 1, and false when they are not ordered (different
// recipes or pins of the same upstream).
func CompareVersions(a, b Version) (int, bool) {
	if c := compareUpstream(a.Upstream, b.Upstream); c != 0 {
		return c, true
	}
	if a.Recipe != b.Recipe || a.Pin != b.Pin {
		return 0, a == b
	}
	switch {
	case a.Revision < b.Revision:
		return -1, true
	case a.Revision > b.Revision:
		return 1, true
	}
	return 0, true
}

func compareUpstream(a, b string) int {
	split := func(s string) []string {
		return strings.FieldsFunc(s, func(r rune) bool { return r == '.' || r == '-' })
	}
	x, y := split(a), split(b)
	for i := 0; i < len(x) && i < len(y); i++ {
		nx, okx := num(x[i])
		ny, oky := num(y[i])
		switch {
		case okx && oky && nx != ny:
			if nx < ny {
				return -1
			}
			return 1
		case !(okx && oky) && x[i] != y[i]:
			return strings.Compare(x[i], y[i])
		}
	}
	switch {
	case len(x) < len(y):
		return -1
	case len(x) > len(y):
		return 1
	}
	return 0
}

func num(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	return atoi(s), true
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}
