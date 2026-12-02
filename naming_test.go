package ktonpkg

import (
	"strings"
	"testing"
)

func TestPackageNames(t *testing.T) {
	for _, ok := range []string{"com.scinteco/nonmem", "com.scinteco/iq-runner-tools", "org.r-project/r", "com.scinteco/r"} {
		if p := PackageNameProblems(ok); p != nil {
			t.Errorf("%s: %v", ok, p)
		}
	}
	for _, bad := range []string{"nonmem@7.5.0", "shell", "scinteco/r", "com.scinteco/R", "com.scinteco/r_x",
		"Com.Scinteco/r", "com.scinteco/", "com.scinteco/r/x", "com.scinteco/r@4.5.1"} {
		if PackageNameProblems(bad) == nil {
			t.Errorf("%s passed", bad)
		}
	}
}

func TestVersions(t *testing.T) {
	for v, want := range map[string]Version{
		"7.5.0+nix.b6018f87.r3": {Upstream: "7.5.0", Recipe: "nix", Pin: "b6018f87", Revision: 3},
		"4.5.1+nix.b6018f87da91d19d0ab4cf979885689b469cdd41.r12": {Upstream: "4.5.1", Recipe: "nix",
			Pin: "b6018f87da91d19d0ab4cf979885689b469cdd41", Revision: 12},
		"nix.b6018f87.r1": {Recipe: "nix", Pin: "b6018f87", Revision: 1},
		"5.0.1-6":         {Upstream: "5.0.1-6"},
		"2026.1":          {Upstream: "2026.1"},
	} {
		got, err := ParseVersion(v)
		if err != nil || got != want {
			t.Errorf("%s: %+v %v, want %+v", v, got, err, want)
		}
		if got.String() != v {
			t.Errorf("%s prints as %s", v, got.String())
		}
	}
	for _, bad := range []string{"", "v1", "v2", "7.5.0+nix", "7.5.0+nix.b6018f8.r0", "7.5.0+nix.B6018F87.r1",
		"7.5.0+nix.b601.r1", "7.5.0+b6018f87.r1", "nix.b6018f87", "7.5.0+nix.b6018f87.r1+x", "7.5.0 ", "5.0.1-RC1",
		"../x", "7.5.0/x"} {
		if _, err := ParseVersion(bad); err == nil {
			t.Errorf("%q passed", bad)
		}
	}
}

func TestSpectrumNames(t *testing.T) {
	for _, ok := range []string{"com.scinteco/nonmem-7.5.0/icon-examples-xmlcompare", "com.scinteco/r-4.5.1/make-check-fatal",
		"com.scinteco/r-4.5.1/recommended-tests", "com.scinteco/iq-runner-tools/runner-controls"} {
		if p := SpectrumNameProblems(ok); p != nil {
			t.Errorf("%s: %v", ok, p)
		}
	}
	for _, bad := range []string{"nonmem@7.5.0", "nonmem-7.5.0/icon-examples-xmlcompare", "com.scinteco/r-4.5.1",
		"com.scinteco/R-4.5.1/x", "com.scinteco/r-4.5.1/Make_Check", "a/b/c/d"} {
		if SpectrumNameProblems(bad) == nil {
			t.Errorf("%s passed", bad)
		}
	}
}

func TestVersionOrder(t *testing.T) {
	v := func(s string) Version {
		x, err := ParseVersion(s)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	for _, c := range []struct {
		a, b string
		want int
		ok   bool
	}{
		{"4.5.1+nix.b6018f87.r2", "4.5.1+nix.b6018f87.r10", -1, true}, // numeric, not text (r10 after r2)
		{"4.5.1+nix.b6018f87.r3", "4.5.1+nix.b6018f87.r3", 0, true},
		{"4.5.1+nix.b6018f87.r9", "4.10.0+nix.b6018f87.r1", -1, true},
		{"4.5.1+nix.b6018f87.r1", "4.5.1+nix.0123abc.r2", 0, false}, // different pins: not ordered
		{"nix.b6018f87.r1", "nix.b6018f87.r2", -1, true},
		{"5.0.1-6", "5.0.1-10", -1, true},
	} {
		got, ok := CompareVersions(v(c.a), v(c.b))
		if got != c.want || ok != c.ok {
			t.Errorf("%s vs %s: %d %v, want %d %v", c.a, c.b, got, ok, c.want, c.ok)
		}
	}
}

// Every name the rule admits is safe as a path: no "." or ".." part, no separator inside a part,
// lower case only (no two names differ only in case).
func TestNamesAreSafePaths(t *testing.T) {
	for _, n := range []string{"com.scinteco/r", "dev.kton/index-guard", "com.scinteco/iq-runner-tools"} {
		if PackageNameProblems(n) != nil {
			t.Fatal(n)
		}
		for _, part := range strings.Split(n, "/") {
			if part == "." || part == ".." || part != strings.ToLower(part) || strings.ContainsAny(part, "\\:") {
				t.Errorf("%s: part %q", n, part)
			}
		}
	}
	for _, bad := range []string{"../r", "com.scinteco/..", "com.scinteco/.", "./r", "com..scinteco/r", "com.scinteco/r\\x"} {
		if PackageNameProblems(bad) == nil {
			t.Errorf("%q passed", bad)
		}
	}
}
