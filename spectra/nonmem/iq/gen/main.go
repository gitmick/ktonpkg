// gen writes the nonmem@7.5.0 normaliser script: ICON's IQ rule (spectra/nonmem/iq) with the
// members' reference .ext files appended. It prints the script's hash and the normaliser's ref.
//
//	go run ./spectra/nonmem/iq/gen <out> <member>=<reference .ext>...
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/gitmick/ktonpkg/spectra/nonmem/iq"
	"kton.dev/plankton/core"
)

func main() {
	if len(os.Args) < 3 {
		fail(fmt.Errorf("usage: gen <out> <member>=<reference .ext>..."))
	}
	refs := map[string][]byte{}
	for _, a := range os.Args[2:] {
		m, f, ok := strings.Cut(a, "=")
		if !ok {
			fail(fmt.Errorf("%q: want <member>=<file>", a))
		}
		if _, dup := refs[m]; dup {
			fail(fmt.Errorf("member %s twice", m))
		}
		b, err := os.ReadFile(f)
		fail(err)
		refs[m] = b
	}
	s, err := iq.Script(refs)
	fail(err)
	fail(os.WriteFile(os.Args[1], s, 0o644))
	r, err := iq.Ref(s)
	fail(err)
	fmt.Printf("script %s\nnormalizer %s\n", core.HashBytes(s), r)
}

func fail(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}
