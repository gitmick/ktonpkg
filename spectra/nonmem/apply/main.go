// apply re-executes the NONMEM normaliser on outputs and records each application, so plankton's
// Reproduces (and so scope spectrum-check) can reach L1 for two runs:
//
//	go run ./spectra/nonmem/apply [--out <root>] [--ext | --iq <script>] <registry> <key> <file>...
//
// --out keeps what the normaliser wrote for the one file given, as <root>/normalized, the path the
// record names: scope tool takes the run of a member's step with its output from there.
//
// --ext applies spectra/nonmem/ext (normalize-ext.sh, nonmem@7.5.0 v1/v2) instead of
// spectra/nonmem (normalize-nonmem.sh). --iq applies a spectra/nonmem/iq script (nonmem@7.5.0 v3 on:
// ICON's IQ rule with the references inside), the package's steps/normalize/normalize-ext-iq.sh.
//
// For each file it runs normalize-nonmem.sh in its pinned busybox image (nonmem.Image, no network),
// signs nonmem.Application(hash of the file, hash of what the script wrote) with key (a hex ed25519
// seed) and adds it to registry. It prints "<file hash> -> <normalized hash> <application id>".
// Re-executing rather than trusting a recorded application: kton security normalizer-forge.
package main

import (
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gitmick/ktonpkg/spectra/nonmem"
	"github.com/gitmick/ktonpkg/spectra/nonmem/ext"
	"github.com/gitmick/ktonpkg/spectra/nonmem/iq"
	"kton.dev/plankton/core"
	"kton.dev/plankton/foton"
	pregistry "kton.dev/plankton/registry"
)

func main() {
	args, root := os.Args[1:], ""
	if len(args) > 1 && args[0] == "--out" {
		root, args = args[1], args[2:]
	}
	script, scriptName, application := nonmem.Script, "normalize-nonmem.sh", nonmem.Application
	if len(args) > 0 && args[0] == "--ext" {
		script, scriptName, application = ext.Script, "normalize-ext.sh", ext.Application
		args = args[1:]
	} else if len(args) > 1 && args[0] == "--iq" {
		b, err := os.ReadFile(args[1])
		fail(err)
		script, scriptName = b, "normalize-ext-iq.sh"
		application = func(output, normalized string) (*core.Foton, error) { return iq.Application(b, output, normalized) }
		args = args[2:]
	}
	if len(args) < 3 {
		fail(fmt.Errorf("usage: apply [--out <root>] [--ext | --iq <script>] <registry> <key> <file>..."))
	}
	regDir, keyPath, files := args[0], args[1], args[2:]
	if root != "" && len(files) != 1 {
		fail(fmt.Errorf("--out keeps the output of one file, got %d", len(files)))
	}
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
	image := strings.TrimPrefix(strings.TrimPrefix(nonmem.Image, "oci://"), "docker.io/library/")
	for _, f := range files {
		in, err := os.ReadFile(f)
		fail(err)
		w, err := os.MkdirTemp("", "nonmem-apply-")
		fail(err)
		fail(os.WriteFile(filepath.Join(w, "in"), in, 0o644))
		fail(os.WriteFile(filepath.Join(w, scriptName), script, 0o644))
		cmd := exec.Command("docker", "run", "--rm", "--network", "none", "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()),
			"-v", w+":/w", "-w", "/w", image, "sh", scriptName, "in", "normalized")
		if out, err := cmd.CombinedOutput(); err != nil {
			fail(fmt.Errorf("%s: %v: %s", f, err, out))
		}
		norm, err := os.ReadFile(filepath.Join(w, "normalized"))
		fail(err)
		os.RemoveAll(w)
		if root != "" {
			fail(os.WriteFile(filepath.Join(root, "normalized"), norm, 0o644))
		}
		app, err := application(core.HashBytes(in), core.HashBytes(norm))
		fail(err)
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
