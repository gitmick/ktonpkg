package ext_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitmick/ktonpkg/spectra/nonmem/ext"
)

const sample = `TABLE NO.     1: First Order Conditional Estimation with Interaction: Goal Function=MINIMUM VALUE OF OBJECTIVE FUNCTION: Problem=1 Subproblem=0
 ITERATION    THETA1       SIGMA(1,1)   OMEGA(1,1)   OBJ
            0  2.00000E+00  6.00000E-01  1.50000E-01   -100.500000000000
  -1000000000  1.70000E+00  5.00000E-02  1.70000E-01   -1000.25000000000
  -1000000001  1.00000E-02  1.00000E-03  1.00000E-02   0.0
`

// A vendor .ext (CRLF) and a run's .ext (LF) with the same numbers normalise to the same bytes:
// qm-oversight d2770efc found that they did not.
func TestCRLFAndLFNormaliseAlike(t *testing.T) {
	if _, err := exec.LookPath("awk"); err != nil {
		t.Skip("no awk")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "n.sh")
	os.WriteFile(script, ext.Script, 0o644)
	norm := func(body string) []byte {
		in, out := filepath.Join(dir, "in"), filepath.Join(dir, "out")
		os.WriteFile(in, []byte(body), 0o644)
		if b, err := exec.Command("sh", script, in, out).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, b)
		}
		b, _ := os.ReadFile(out)
		return b
	}
	lf, crlf := norm(sample), norm(strings.ReplaceAll(sample, "\n", "\r\n"))
	if !bytes.Equal(lf, crlf) {
		t.Fatalf("LF:\n%q\nCRLF:\n%q", lf, crlf)
	}
	if bytes.Contains(lf, []byte("\r")) || !bytes.Contains(lf, []byte("FINAL 1.70e+00 5.00e-02 1.70e-01 -1.00e+03")) {
		t.Fatalf("normalised:\n%s", lf)
	}
}
