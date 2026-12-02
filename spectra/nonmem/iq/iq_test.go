package iq_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitmick/ktonpkg/spectra/nonmem/iq"
)

// Synthetic .ext files (not vendor data). foce: one FOCE table; imp: an IMP table whose OBJ is
// infinite; bayes: an MCMC table with its sd row.
const foce = `TABLE NO.     1: First Order Conditional Estimation with Interaction: Goal Function=MINIMUM VALUE OF OBJECTIVE FUNCTION: Problem=1 Subproblem=0
 ITERATION    THETA1       OMEGA(1,1)   OMEGA(2,1)   OMEGA(2,2)   SIGMA(1,1)   OBJ
            0  2.00000E+00  6.00000E-01  1.00000E-02  1.50000E-01  1.00000E-01   -234.362672489410
  -1000000000  1.50000E+00  5.00000E-01  1.00000E-02  1.60000E-01  4.00000E-02   -1120.26469769760
  -1000000001  1.00000E-02  1.00000E-03  1.00000E-02  1.00000E-02  1.00000E-03   0.0
`

const imp = `TABLE NO.     1: Importance Sampling: Goal Function=FINAL VALUE OF OBJECTIVE FUNCTION: Problem=1 Subproblem=0
 ITERATION    THETA1       OMEGA(1,1)   SIGMA(1,1)   OBJ
            0  2.00000E+00  6.00000E-01  1.00000E-01   -682.314358993542
  -1000000000  1.20000E+00  4.00000E-01  2.00000E-02   1.340780792994260E+154
`

const bayes = `TABLE NO.     1: MCMC Bayesian Analysis: Goal Function=AVERAGE VALUE OF LIKELIHOOD FUNCTION: Problem=1 Subproblem=0
 ITERATION    THETA1       OMEGA(1,1)   SIGMA(1,1)   OBJ
        -2000  2.00000E+00  6.00000E-01  1.00000E-01   -600.0
  -1000000000  1.20000E+00  4.00000E-01  2.00000E-02   -700.0
  -1000000001  1.00000E-01  4.00000E-02  2.00000E-03   10.0
`

func run(t *testing.T, script []byte, body string) string {
	t.Helper()
	if _, err := exec.LookPath("awk"); err != nil {
		t.Skip("no awk")
	}
	dir := t.TempDir()
	s, in, out := filepath.Join(dir, "n.sh"), filepath.Join(dir, "in"), filepath.Join(dir, "out")
	os.WriteFile(s, script, 0o644)
	os.WriteFile(in, []byte(body), 0o644)
	if b, err := exec.Command("sh", s, in, out).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	b, _ := os.ReadFile(out)
	return string(b)
}

func script(t *testing.T) []byte {
	s, err := iq.Script(map[string][]byte{"foce": []byte(strings.ReplaceAll(foce, "\n", "\r\n")), "imp": []byte(imp),
		"bayes": []byte(bayes), "sim": nil})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// final replaces the -1000000000 row of an .ext.
func final(ext, row string) string {
	var out []string
	for _, l := range strings.Split(ext, "\n") {
		if f := strings.Fields(l); len(f) > 0 && f[0] == "-1000000000" {
			l = "  -1000000000  " + row
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

func TestReferencesMapToTheirOwnName(t *testing.T) {
	s := script(t)
	for name, body := range map[string]string{"foce": foce, "imp": imp, "bayes": bayes} {
		if got, want := run(t, s, body), "agrees under ICON xml_compare rule with: "+name+"\n"; got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	if got := run(t, s, ""); got != "" {
		t.Errorf("no tables: %q, want empty", got)
	}
}

// Within xml_compare.xtl's precision a candidate maps to its reference's bytes; just outside, it does not.
func TestPrecisionOfXmlCompareXtl(t *testing.T) {
	s := script(t)
	ref := run(t, s, foce)
	cases := []struct {
		row  string
		pass bool
	}{
		{"1.50000E+00  5.00000E-01  1.00000E-02  1.60000E-01  4.00000E-02   -1120.26469769760", true},
		// THETA: 0.2*1.8+0.2 = 0.56 >= 0.3; OMEGA(1,1): 0.3*0.6 = 0.18 >= 0.1; OMEGA(2,1): 0.49 <= 0.5 abs; OBJ +4.9
		{"1.80000E+00  6.00000E-01  5.00000E-01  1.60000E-01  4.00000E-02   -1115.36469769760", true},
		{"2.20000E+00  5.00000E-01  1.00000E-02  1.60000E-01  4.00000E-02   -1120.26469769760", false}, // THETA 0.7 > 0.2*2.2+0.2
		{"1.50000E+00  8.00000E-01  1.00000E-02  1.60000E-01  4.00000E-02   -1120.26469769760", false}, // DIAG 0.3 > 0.3*0.8
		{"1.50000E+00  5.00000E-01  5.20000E-01  1.60000E-01  4.00000E-02   -1120.26469769760", false}, // OFFDIAG 0.51 > 0.5
		{"1.50000E+00  5.00000E-01  1.00000E-02  1.60000E-01  4.00000E-02   -1114.26469769760", false}, // OBJ_F 6 > 5
	}
	for _, c := range cases {
		if got := run(t, s, final(foce, c.row)); (got == ref) != c.pass {
			t.Errorf("%s: %q (pass %v)", c.row, got, c.pass)
		}
	}
	// IMP: an infinite OBJ written at another precision is the same infinite OBJ; a finite one is not.
	impRef := run(t, s, imp)
	if got := run(t, s, final(imp, "1.20000E+00  4.00000E-01  2.00000E-02   1.3407807929942596E+154")); got != impRef {
		t.Errorf("infinite OBJ: %q", got)
	}
	if got := run(t, s, final(imp, "1.20000E+00  4.00000E-01  2.00000E-02   -1000.0")); got == impRef {
		t.Errorf("finite against infinite OBJ passed")
	}
	// BAYES: |dOBJ| <= 2.0*sqrt(10^2+10^2) = 28.28
	bRef := run(t, s, bayes)
	if got := run(t, s, final(bayes, "1.20000E+00  4.00000E-01  2.00000E-02   -672.0")); got != bRef {
		t.Errorf("BAYES 28 within 2 sd: %q", got)
	}
	if got := run(t, s, final(bayes, "1.20000E+00  4.00000E-01  2.00000E-02   -670.0")); got == bRef {
		t.Errorf("BAYES 30 outside 2 sd passed")
	}
	if got := run(t, s, final(foce, "2.20000E+00  5.00000E-01  1.00000E-02  1.60000E-01  4.00000E-02   -1120.26469769760")); !strings.HasPrefix(got, "agrees with no reference; the input:\nTABLE 1: ") {
		t.Errorf("a failing input is written in full: %q", got)
	}
}

func TestLineEndingsAreNotCompared(t *testing.T) {
	s := script(t)
	if a, b := run(t, s, foce), run(t, s, strings.ReplaceAll(foce, "\n", "\r\n")); a != b {
		t.Fatalf("LF %q, CRLF %q", a, b)
	}
}

func TestRefIsTheApplicationsProtocol(t *testing.T) {
	s := script(t)
	r, err := iq.Ref(s)
	if err != nil {
		t.Fatal(err)
	}
	a, err := iq.Application(s, "sha256:"+strings.Repeat("0", 64), "sha256:"+strings.Repeat("0", 64))
	if err != nil || a.Protocol.Ref != r {
		t.Fatalf("application %v, normaliser %s (%v)", a, r, err)
	}
	if r2, _ := iq.Ref(iq.Rule); r2 == r {
		t.Fatal("the references are part of the normaliser's identity")
	}
}
