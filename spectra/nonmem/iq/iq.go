// Package iq is the normaliser of nonmem@7.5.0 from v3 on (MH 02.12.2026): ICON's own
// installation-qualification rule (XML_COMPARE, util/xml_compare.f90 with util/xml_compare.xtl)
// applied to the final rows of a NONMEM .ext file. normalize-ext-iq.sh holds the rule; Script appends
// the members' reference final rows, so the script a package carries names its references by content.
// The vendor's reference values live only in the package, never in this repository.
// Like spectra/nonmem/ext it runs in pinned busybox; its potential covers the script's bytes.
package iq

import (
	"bufio"
	"bytes"
	_ "embed"
	"fmt"
	"sort"
	"strings"

	"github.com/gitmick/ktonpkg"
	"github.com/gitmick/ktonpkg/spectra/nonmem"
	"kton.dev/plankton/core"
)

//go:embed normalize-ext-iq.sh
var Rule []byte

const (
	// Image runs the script: the same pinned busybox as spectra/nonmem.
	Image = nonmem.Image
	// ScriptPath is where the package carries the script.
	ScriptPath = "steps/normalize/normalize-ext-iq.sh"
)

// Script is Rule with the reference .ext of each member appended as "#R <member> <line>" lines: the
// table titles, ITERATION headers and the -1000000000/-1000000001 rows, CR removed. Members whose
// reference has no estimation table (simulations) are left out: an input without tables normalises
// to an empty file. Members are in name order, so the script depends only on the references.
func Script(refs map[string][]byte) ([]byte, error) {
	names := make([]string, 0, len(refs))
	for m := range refs {
		if m == "" || strings.ContainsAny(m, " \t\r\n") {
			return nil, fmt.Errorf("member name %q", m)
		}
		names = append(names, m)
	}
	sort.Strings(names)
	var b bytes.Buffer
	b.Write(Rule)
	for _, m := range names {
		sc := bufio.NewScanner(bytes.NewReader(refs[m]))
		sc.Buffer(make([]byte, 1<<20), 1<<26)
		for sc.Scan() {
			l := strings.TrimRight(sc.Text(), "\r")
			f := strings.Fields(l)
			if strings.HasPrefix(l, "TABLE NO.") || (len(f) > 0 && (f[0] == "ITERATION" || f[0] == "-1000000000" || f[0] == "-1000000001")) {
				fmt.Fprintf(&b, "#R %s %s\n", m, l)
			}
		}
		if err := sc.Err(); err != nil {
			return nil, fmt.Errorf("%s: %w", m, err)
		}
	}
	return b.Bytes(), nil
}

// Ray is the one-step ray for a script: sh normalize-ext-iq.sh in normalized, in Image.
func Ray(script []byte) *ktonpkg.Ray {
	return &ktonpkg.Ray{Name: "nonmem-ext-iq-normalize",
		Steps: []ktonpkg.Step{{ID: "normalize",
			Protocol: ktonpkg.Protocol{Image: Image, Command: &ktonpkg.Command{Args: "sh\n<command-file>\nin\nnormalized"}},
			Inputs: []ktonpkg.Input{
				{Slot: "normalize-ext-iq.sh", Path: ScriptPath, Hash: core.HashBytes(script), Variable: "command-file"},
				{Slot: "in", From: "hole:output"},
			},
			Outputs: []string{"normalized"}}},
		Holes: []ktonpkg.Hole{{Name: "output", Step: "normalize", Slot: "in", Type: ktonpkg.HoleFile, Required: true}}}
}

// Ref is the potential of the normaliser with this script.
func Ref(script []byte) (string, error) {
	f, err := Ray(script).Foton("normalize", nil, nil)
	if err != nil {
		return "", err
	}
	return f.Protocol.Ref, nil
}

// Application is the foton of one application of the script; the caller signs and adds it.
func Application(script []byte, output, normalized string) (*core.Foton, error) {
	f, err := Ray(script).Foton("normalize", ktonpkg.Bindings{"output": output}, nil)
	if err != nil {
		return nil, err
	}
	f.Outputs = []core.FileRef{{Path: "normalized", Hash: normalized}}
	return f, nil
}
