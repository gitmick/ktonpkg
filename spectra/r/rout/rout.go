// Package rout is the normaliser of the r@4.5.1 spectra: normalize-rout.R is R's own output comparison
// (tools::Rdiff as R CMD Rdiff runs it for make check) turned into a normaliser. It runs in the r@4.5.1
// image itself, pinned by digest; its potential (Ref) covers the script's bytes, its arguments and the
// image, and every application has that ref.
package rout

import (
	_ "embed"

	"github.com/gitmick/ktonpkg"
	"kton.dev/plankton/core"
)

//go:embed normalize-rout.R
var Script []byte

const (
	// Image is the r@4.5.1 image built by spectra/r/image-4.5.1 (its config digest).
	Image = "oci://docker.io/kton/r@sha256:0050d2bf45f72826a40b16045e8e7cd7733542b4fbf12a11eef08126b2e15327"
	// ScriptPath is where the package carries the script.
	ScriptPath = "steps/normalize/normalize-rout.R"
)

// Ray is the one-step ray: Rscript --vanilla normalize-rout.R in normalized, in Image.
func Ray() *ktonpkg.Ray {
	return &ktonpkg.Ray{Name: "r-rout-normalize",
		Steps: []ktonpkg.Step{{ID: "normalize",
			Protocol: ktonpkg.Protocol{Image: Image, Command: &ktonpkg.Command{Args: "Rscript\n--vanilla\n<command-file>\nin\nnormalized"}},
			Inputs: []ktonpkg.Input{
				{Slot: "normalize-rout.R", Path: ScriptPath, Hash: core.HashBytes(Script), Variable: "command-file"},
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
