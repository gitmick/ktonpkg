// apply re-executes the com.scinteco/iq-runner-tools normaliser on outputs and records each application,
// so that plankton's Reproduces (and so scope spectrum-check) can reach L1 for two runs:
//
//	go run ./spectra/iq-runner-tools/apply <normalize-expected.sh> <registry> <key> <file>...
//
// The script is the package's steps/normalize/normalize-expected.sh (with its #E lines). For each file it
// runs the script in the pinned busybox (no network), signs the application (hash of the file, hash of
// what the script wrote) with key (a hex ed25519 seed) and adds it to registry. It prints
// "<file hash> -> <normalized hash> <application id>". Re-executing rather than trusting a recorded
// application: kton security normalizer-forge.
package main

import (
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gitmick/ktonpkg"
	"github.com/gitmick/ktonpkg/spectra/nonmem"
	"kton.dev/plankton/core"
	"kton.dev/plankton/foton"
	pregistry "kton.dev/plankton/registry"
)

const (
	// Image is the pinned busybox the normaliser runs in (tool.json normalizer.image).
	Image      = nonmem.Image
	ScriptPath = "steps/normalize/normalize-expected.sh"
	slot       = "normalize-expected.sh"
)

// ray is the normaliser step as scope tool writes it: frame "sh <command-file>" plus hole and output.
func ray(script []byte) *ktonpkg.Ray {
	return &ktonpkg.Ray{Name: "iq-runner-tools-normalize",
		Steps: []ktonpkg.Step{{ID: "normalize",
			Protocol: ktonpkg.Protocol{Image: Image, Command: &ktonpkg.Command{Args: "sh\n<command-file>\nin\nnormalized"}},
			Inputs: []ktonpkg.Input{
				{Slot: slot, Path: ScriptPath, Hash: core.HashBytes(script), Variable: "command-file"},
				{Slot: "in", From: "hole:in"},
			},
			Outputs: []string{"normalized"}}},
		Holes: []ktonpkg.Hole{{Name: "in", Step: "normalize", Slot: "in", Type: ktonpkg.HoleFile, Required: true}}}
}

func main() {
	args := os.Args[1:]
	if len(args) < 4 {
		fail(fmt.Errorf("usage: apply <normalize-expected.sh> <registry> <key> <file>..."))
	}
	script, err := os.ReadFile(args[0])
	fail(err)
	regDir, keyPath, files := args[1], args[2], args[3:]
	raw, err := os.ReadFile(keyPath)
	fail(err)
	seed, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	fail(err)
	if len(seed) != ed25519.SeedSize {
		fail(fmt.Errorf("%s: not a hex ed25519 seed", keyPath))
	}
	priv := ed25519.NewKeyFromSeed(seed)
	fail(os.MkdirAll(regDir, 0o755))
	reg, err := pregistry.Open(regDir)
	fail(err)
	image := strings.TrimPrefix(strings.TrimPrefix(Image, "oci://"), "docker.io/library/")
	for _, f := range files {
		in, err := os.ReadFile(f)
		fail(err)
		w, err := os.MkdirTemp("", "iqrt-apply-")
		fail(err)
		fail(os.WriteFile(filepath.Join(w, "in"), in, 0o644))
		fail(os.WriteFile(filepath.Join(w, slot), script, 0o644))
		cmd := exec.Command("docker", "run", "--rm", "--network", "none", "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()),
			"-v", w+":/w", "-w", "/w", image, "sh", slot, "in", "normalized")
		if out, err := cmd.CombinedOutput(); err != nil {
			fail(fmt.Errorf("%s: %v: %s", f, err, out))
		}
		norm, err := os.ReadFile(filepath.Join(w, "normalized"))
		fail(err)
		os.RemoveAll(w)
		app, err := ray(script).Foton("normalize", ktonpkg.Bindings{"in": core.HashBytes(in)}, nil)
		fail(err)
		app.Outputs = []core.FileRef{{Path: "normalized", Hash: core.HashBytes(norm)}}
		spec := foton.Spec{Protocol: &foton.ProtocolSpec{Kind: app.Protocol.Kind, Descriptor: app.Protocol.Descriptor}}
		for _, i := range app.Inputs {
			spec.Inputs = append(spec.Inputs, foton.FileSpec{Path: i.Path, Hash: i.Hash})
		}
		for _, o := range app.Outputs {
			spec.Outputs = append(spec.Outputs, foton.FileSpec{Path: o.Path, Hash: o.Hash})
		}
		env, _, err := foton.SignWith(spec, priv)
		fail(err)
		id, _, err := reg.Add(env)
		fail(err)
		if want, err := app.FotonID(); err != nil || want != id {
			fail(fmt.Errorf("%s: the kernel assigns %s, ktonpkg computes %s (%v)", f, id, want, err))
		}
		fmt.Printf("%s -> %s %s\n", core.HashBytes(in), core.HashBytes(norm), id)
	}
}

func fail(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "apply:", err)
		os.Exit(1)
	}
}
