// Package ext is the normaliser of the nonmem@7.5.0 spectrum: normalize-ext.sh keeps the final
// estimates of a NONMEM .ext file at 3 significant digits (PROVISIONAL, MH 01.12.: the basis is an
// open item). Like spectra/nonmem it is one embedded script, run in pinned busybox; its potential
// (Ref) covers the script's bytes, its arguments and the image, and every application has that ref.
package ext

import (
	_ "embed"

	"github.com/gitmick/ktonpkg"
	"github.com/gitmick/ktonpkg/spectra/nonmem"
	"kton.dev/plankton/core"
)

//go:embed normalize-ext.sh
var Script []byte

const (
	// Image runs the script: the same pinned busybox as spectra/nonmem.
	Image = nonmem.Image
	// ScriptPath is where the package carries the script.
	ScriptPath = "steps/normalize/normalize-ext.sh"
)

// Ray is the one-step ray: sh normalize-ext.sh in normalized, in Image; hole "output" is the file.
func Ray() *ktonpkg.Ray {
	return &ktonpkg.Ray{Name: "nonmem-ext-normalize",
		Steps: []ktonpkg.Step{{ID: "normalize",
			Protocol: ktonpkg.Protocol{Image: Image, Command: &ktonpkg.Command{Args: "sh\n<command-file>\nin\nnormalized"}},
			Inputs: []ktonpkg.Input{
				{Slot: "normalize-ext.sh", Path: ScriptPath, Hash: core.HashBytes(Script), Variable: "command-file"},
				{Slot: "in", From: "hole:output"},
			},
			Outputs: []string{"normalized"}}},
		Holes: []ktonpkg.Hole{{Name: "output", Step: "normalize", Slot: "in", Type: ktonpkg.HoleFile, Required: true}}}
}

// Ref is the normaliser's potential.
func Ref() (string, error) {
	f, err := Ray().Foton("normalize", nil, nil)
	if err != nil {
		return "", err
	}
	return f.Protocol.Ref, nil
}

// Application is the foton of one application; the caller signs and adds it.
func Application(output, normalized string) (*core.Foton, error) {
	f, err := Ray().Foton("normalize", ktonpkg.Bindings{"output": output}, nil)
	if err != nil {
		return nil, err
	}
	f.Outputs = []core.FileRef{{Path: "normalized", Hash: normalized}}
	return f, nil
}
