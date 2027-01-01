// scope arbeitet mit Paketen als nekton-Scope (ktonpkg/scope, kton-cockpit ADR-009).
//
//	scope from-bundle <altes-paket> <ziel> <revision> --key <schlüssel>   überführen
//	scope inspect <paket>                                                  Paket, Revisionen, Siegel, Prüfbefund
//	scope view <paket> <revision>                                          lesbare Ansicht nach files/<revision>/
//	scope seal <paket> <revision> --key <schlüssel>                        den Kopf der Revision versiegeln
//	                                                                       (ein schon versiegelter Kopf: exit 1)
//	scope invocation <paket> <revision> [member] [--not-latest]            wie jedes Mitglied läuft (JSON),
//	                                                                       nur die zuletzt versiegelte Revision
//	scope add-run <paket> <revision> <foton-id> --registry <plankton-dir> --root <dir>
//	              --pub <schlüssel.pub> --kind reference|render [--step <step>] --key <schlüssel>
//	                                                                       einen Lauf samt Ausgaben aufnehmen
//	scope install <paket> <revision> <plankton-dir> <nekton-dir> <ansicht> beim User einspielen
//	scope union <ziel> <wurzel>… [--names <names.json>]                     union/keys/names für kton-web
//	scope templates <ziel> <name> <revision> --templates <dir> --queries <dir> --key <schlüssel>
//	                                                                       ein Vokabularpaket bauen (Template-Profil)
//	scope verticle <ziel> <name> <revision> --src <dir> --key <schlüssel>
//	                                                                       ein Verticle bauen (Profil verticle)
//	scope classes                                                          Fähigkeiten und Slots mit ihrer Klasse,
//	                                                                       web-safe oder host-only (JSON)
//
// from-bundle --only-measured lässt Referenzen und Dokumente weg, die mit ihren Läufen nachkommen.
//
// Der Schlüssel ist eine Datei mit dem 32-Byte-Seed als Hex, wie `plankton keygen` und
// `nekton keygen` sie schreiben; fehlt sie, wird sie angelegt.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gitmick/ktonpkg"
	"github.com/gitmick/ktonpkg/scope"
	pregistry "kton.dev/plankton/registry"
	"kton.dev/plankton/spectrum"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "classes" {
		emit(scope.Classes())
		return
	}
	if len(os.Args) < 3 {
		fail("usage: scope from-bundle|inspect|view|seal|invocation|add-run|install|migrate|templates|verticle|tool|coverage|spectrum-check|union|convert|classes …")
	}
	args, keyPath := flag(os.Args[2:], "--key")
	args, onlyMeasured := boolFlag(args, "--only-measured")
	switch os.Args[1] {
	case "from-bundle":
		if len(args) != 3 {
			fail("scope from-bundle <altes-paket> <ziel> <revision> --key <schlüssel>")
		}
		b, err := ktonpkg.Open(args[0])
		check(err)
		p, r, err := scope.FromBundle(b, args[1], args[2], key(keyPath), scope.Options{OnlyMeasured: onlyMeasured})
		check(err)
		dir, err := r.WriteView()
		check(err)
		emit(map[string]any{"package": p.ID, "revision": r.ID, "view": dir, "problems": p.Verify()})
	case "inspect":
		p, err := scope.Open(args[0])
		check(err)
		out := map[string]any{"package": p.ID, "name": p.Name, "problems": p.Verify()}
		revs, err := p.Revisions()
		check(err)
		var rs []map[string]any
		for _, r := range revs {
			claims, err := r.Claims()
			check(err)
			var cs []string
			for _, c := range claims {
				cs = append(cs, fmt.Sprintf("%s %s %s %v", short(c.ID), last(c.Predicate), short(c.Subject), c.Object["value"]))
			}
			entry := map[string]any{"label": r.Label, "id": r.ID, "claims": cs}
			if id, err := r.RayID(); err == nil {
				entry["rayId"] = id
			}
			if prof, _ := r.Profile(); prof == scope.ProfileVerticle {
				entry["ui"] = uiNames(r)
			}
			rs = append(rs, entry)
		}
		out["revisions"] = rs
		seals, err := p.Seals()
		check(err)
		var ss []string
		for _, s := range seals {
			ss = append(ss, fmt.Sprintf("%s seals %s at %s", short(s.ID), short(s.Subject), short(fmt.Sprint(s.Object["hash"]))))
		}
		out["seals"] = ss
		emit(out)
	case "view":
		p, err := scope.Open(args[0])
		check(err)
		r, err := p.Revision(args[1])
		check(err)
		dir, err := r.WriteView()
		check(err)
		emit(map[string]any{"view": dir})
	case "seal":
		p, err := scope.Open(args[0])
		check(err)
		p.WithSigner(key(keyPath), scope.Options{})
		r, err := p.Revision(args[1])
		check(err)
		id, err := r.Seal()
		var already *scope.AlreadySealedError
		if errors.As(err, &already) {
			emit(map[string]any{"seal": id, "problems": []string{err.Error()}})
			os.Exit(1)
		}
		check(err)
		emit(map[string]any{"seal": id, "problems": p.Verify()})
	case "invocation":
		args, notLatest := boolFlag(args, "--not-latest")
		if len(args) != 2 && len(args) != 3 {
			fail("scope invocation <paket> <revision> [member] [--not-latest]")
		}
		p, err := scope.Open(args[0])
		check(err)
		out := map[string]any{"package": p.ID, "name": p.Name, "label": args[1]}
		refuse := func(err error) {
			out["problems"] = []string{err.Error()}
			emit(out)
			os.Exit(1)
		}
		r, seal, seals, err := p.SealedRevision(args[1], notLatest)
		if err != nil {
			refuse(err)
		}
		out["revision"], out["seal"] = r.ID, seal.ID
		var all []string
		for _, s := range seals {
			all = append(all, s.ID)
		}
		out["seals"] = all
		if id, err := r.RayID(); err == nil {
			out["ray"] = id
		}
		invs, norm, err := r.Invocations()
		if err != nil {
			refuse(err)
		}
		if len(args) == 3 {
			var one []scope.StepInvocation
			for _, inv := range invs {
				if inv.Name == args[2] {
					one = append(one, inv)
				}
			}
			if len(one) == 0 {
				refuse(fmt.Errorf("no member or counter %q in %s", args[2], r.Label))
			}
			invs = one
		}
		cases, err := r.CounterCases()
		if err != nil {
			refuse(err)
		}
		var counter []scope.CounterCase
		for _, c := range cases {
			if len(args) < 3 || c.Member == args[2] {
				counter = append(counter, c)
			}
		}
		if len(counter) > 0 {
			out["counter_cases"] = counter
		}
		out["members"], out["normalizer"], out["problems"] = invs, norm, p.Verify()
		emit(out)
		if len(p.Verify()) > 0 {
			os.Exit(1)
		}
	case "add-run":
		args, regDir := flag(args, "--registry")
		args, root := flag(args, "--root")
		args, pubPath := flag(args, "--pub")
		args, kind := flag(args, "--kind")
		args, step := flag(args, "--step")
		if len(args) != 3 || regDir == "" || root == "" || pubPath == "" || kind == "" {
			fail("scope add-run <paket> <revision> <foton-id> --registry <dir> --root <dir> --pub <datei> --kind <art> [--step <step>] --key <schlüssel>")
		}
		p, err := scope.Open(args[0])
		check(err)
		p.WithSigner(key(keyPath), scope.Options{})
		r, err := p.Revision(args[1])
		check(err)
		reg, err := pregistry.Open(regDir)
		check(err)
		env, ok := reg.Envelope(args[2])
		if !ok {
			fail(args[2] + " liegt nicht in " + regDir)
		}
		f, _ := reg.Foton(args[2])
		outputs := map[string][]byte{}
		for _, o := range f.Outputs {
			body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(o.Path)))
			check(err)
			outputs[o.Path] = body
		}
		raw, err := os.ReadFile(pubPath)
		check(err)
		pub, err := hex.DecodeString(strings.TrimSpace(string(raw)))
		check(err)
		extra := map[string]any{}
		if step != "" {
			extra["step"] = step
		}
		id, err := r.AddRun(env, ed25519.PublicKey(pub), kind, extra, outputs)
		check(err)
		_, err = r.WriteView()
		check(err)
		emit(map[string]any{"run": id, "problems": p.Verify()})
	case "install":
		if len(args) != 5 {
			fail("scope install <paket> <revision> <plankton-dir> <nekton-dir> <ansicht>")
		}
		p, err := scope.Open(args[0])
		check(err)
		in, err := p.Install(args[1], args[2], args[3])
		check(err)
		r, err := p.Revision(args[1])
		check(err)
		view, err := r.WriteView()
		check(err)
		check(os.RemoveAll(args[4]))
		check(os.CopyFS(args[4], os.DirFS(view)))
		emit(in)
	case "migrate":
		if len(args) != 1 {
			fail("scope migrate <package>")
		}
		moved, err := scope.Migrate(args[0])
		check(err)
		p, err := scope.Open(args[0])
		check(err)
		emit(map[string]any{"package": p.ID, "name": p.Name, "moved": moved, "problems": p.Verify()})
	case "templates":
		args, tdir := flag(args, "--templates")
		args, qdir := flag(args, "--queries")
		if len(args) != 3 {
			fail("scope templates <ziel> <name> <revision> --templates <dir> --queries <dir> --key <schlüssel>")
		}
		p, r, err := scope.BuildTemplates(args[0], args[1], args[2], tdir, qdir, key(keyPath), scope.Options{})
		check(err)
		ts, err := r.Templates()
		check(err)
		qs, err := r.Queries()
		check(err)
		a, err := r.Aliases()
		check(err)
		emit(map[string]any{"package": p.ID, "name": p.Name, "revision": r.ID, "templates": scope.Names(ts),
			"queries": scope.Names(qs), "aliases": a != nil, "problems": p.Verify()})
	case "verticle":
		args, src := flag(args, "--src")
		if len(args) != 3 || src == "" {
			fail("scope verticle <ziel> <name> <revision> --src <dir> --key <schlüssel>")
		}
		p, r, err := scope.BuildVerticle(args[0], args[1], args[2], src, key(keyPath), scope.Options{})
		check(err)
		a, err := r.Aliases()
		check(err)
		out := map[string]any{"package": p.ID, "name": p.Name, "revision": r.ID, "aliases": a != nil, "problems": p.Verify()}
		for k, f := range map[string]func() (map[string][]byte, error){"templates": r.Templates, "queries": r.Queries} {
			m, err := f()
			check(err)
			out[k] = scope.Names(m)
		}
		vs, err := r.Viewers()
		check(err)
		cs, err := r.Controls()
		check(err)
		ms, err := r.MCPTools()
		check(err)
		out["viewers"], out["controls"], out["mcp"] = keys(vs), keys(cs), keys(ms)
		out["ui"] = uiNames(r)
		if id, err := r.RayID(); err == nil {
			out["ray"] = id
		}
		source, err := r.Source()
		check(err)
		if source != nil {
			out["source"] = source
		}
		qs, err := r.PackageRequires()
		check(err)
		if len(qs) > 0 {
			out["requires"] = qs
		}
		emit(out)
	case "tool":
		args, src := flag(args, "--src")
		args, regDir := flag(args, "--registry")
		args, root := flag(args, "--root")
		args, pub := flag(args, "--pub")
		args, runs := multiFlag(args, "--run")
		if len(args) != 2 || src == "" || regDir == "" || root == "" || pub == "" || len(runs) == 0 {
			fail("scope tool <out> <label> --src <dir> --registry <dir> --root <dir> --pub <file> --run <member>[.<step>[/<counter-case>]]=<foton-id>... --key <key>")
		}
		p, r, err := scope.BuildTool(args[0], args[1], src,
			scope.ReferenceRuns{Registry: regDir, Root: root, Pub: pub, ByMember: pairs(runs)}, key(keyPath), scope.Options{})
		check(err)
		spec, err := r.Spectrum()
		check(err)
		sid, err := spec.ID()
		check(err)
		norm, err := r.ToolWideNormalizer()
		check(err)
		emit(map[string]any{"package": p.ID, "name": p.Name, "revision": r.ID, "spectrum": sid,
			"normalizer": norm, "members": len(spec.Members), "problems": p.Verify()})
	case "coverage":
		args, resultPath := flag(args, "--result")
		if len(args) < 1 || len(args) > 2 {
			fail("scope coverage <package> [<revision>] [--result <spectrum-check.json>]")
		}
		r := revisionArg(args)
		var res *spectrum.Result
		if resultPath != "" {
			raw, err := os.ReadFile(resultPath)
			check(err)
			res = &spectrum.Result{}
			check(json.Unmarshal(raw, res))
		}
		cov, err := r.Coverage(res)
		check(err)
		emit(cov)
	case "spectrum-check":
		args, regDir := flag(args, "--registry")
		args, cands := multiFlag(args, "--candidate")
		args, trustDir := flag(args, "--trust-keys")
		if len(args) < 1 || len(args) > 2 || regDir == "" {
			fail("scope spectrum-check <package> [<revision>] --registry <dir> --candidate <member>=<hash>... [--trust-keys <dir of *.pub>]")
		}
		r := revisionArg(args)
		// The candidates' registry and the package's own, read together: the reference runs travel in
		// the package, and the caller's registry is not written to.
		reg, err := pregistry.OpenUnion(regDir, filepath.Join(r.P.Dir, scope.PlanktonDir))
		check(err)
		if trustDir == "" {
			res, err := r.SpectrumCheck(reg, pairs(cands))
			check(err)
			emit(map[string]any{"outcome": res.Outcome(), "result": res,
				"signers": map[string]any{"checked": false, "note": "any signer counts; --trust-keys <dir> counts only records a trusted key signed"}})
			break
		}
		keys, err := scope.KeysIn(trustDir)
		check(err)
		res, rep, err := r.SpectrumCheckTrusted(reg, keys, pairs(cands))
		check(err)
		emit(map[string]any{"outcome": res.Outcome(), "result": res,
			"signers": map[string]any{"checked": true, "keys": rep.Keys, "kept": rep.Kept, "dropped": rep.Dropped, "members": rep.Members}})
	case "union":
		args, namesPath := flag(args, "--names")
		if len(args) < 2 {
			fail("scope union <ziel> <wurzel>… [--names <names.json>]")
		}
		check(writeUnion(args[0], args[1:], namesPath))
	case "convert":
		if len(args) != 3 || args[0] != "dokument" {
			fail("scope convert dokument <documents/<ID>> <out>: the document's chapters as a composition input (chapters.json, content, queries, manifest.json) and CONVERT.json")
		}
		c, err := scope.ConvertDokument(args[1])
		check(err)
		files, err := c.InputFiles()
		check(err)
		for p, b := range files {
			dst := filepath.Join(args[2], filepath.FromSlash(p))
			check(os.MkdirAll(filepath.Dir(dst), 0o755))
			check(os.WriteFile(dst, b, 0o644))
		}
		rep, err := json.MarshalIndent(c.Report, "", "  ")
		check(err)
		check(os.WriteFile(filepath.Join(args[2], "CONVERT.json"), append(rep, '\n'), 0o644))
		emit(map[string]any{"document": c.ID, "class": c.Class, "files": len(files), "eachPart": c.EachPart,
			"classComposition": scope.ClassComposition(c.Class, c.EachPart), "notCarried": c.Report.NotCarried, "unnamed": c.Report.Unnamed})
	default:
		fail("unknown: " + os.Args[1])
	}
}

func key(path string) ed25519.PrivateKey {
	if path == "" {
		fail("--key fehlt")
	}
	if b, err := os.ReadFile(path); err == nil {
		seed, err := hex.DecodeString(strings.TrimSpace(string(b)))
		check(err)
		return ed25519.NewKeyFromSeed(seed)
	}
	seed := make([]byte, ed25519.SeedSize)
	_, err := rand.Read(seed)
	check(err)
	check(os.WriteFile(path, []byte(hex.EncodeToString(seed)), 0o600))
	return ed25519.NewKeyFromSeed(seed)
}

func flag(args []string, name string) ([]string, string) {
	var rest []string
	v := ""
	for i := 0; i < len(args); i++ {
		if args[i] == name && i+1 < len(args) {
			v = args[i+1]
			i++
			continue
		}
		rest = append(rest, args[i])
	}
	return rest, v
}

func boolFlag(args []string, name string) ([]string, bool) {
	var rest []string
	found := false
	for _, a := range args {
		if a == name {
			found = true
			continue
		}
		rest = append(rest, a)
	}
	return rest, found
}

func short(s string) string {
	if len(s) > 19 {
		return s[:19] + "…"
	}
	return s
}

func last(iri string) string {
	if i := strings.LastIndexAny(iri, "/#"); i >= 0 {
		return iri[i+1:]
	}
	return iri
}

func emit(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func check(err error) {
	if err != nil {
		fail(err.Error())
	}
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}

func keys[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// multiFlag takes every occurrence of name and its value.
func multiFlag(args []string, name string) ([]string, []string) {
	var rest, vals []string
	for i := 0; i < len(args); i++ {
		if args[i] == name && i+1 < len(args) {
			vals = append(vals, args[i+1])
			i++
			continue
		}
		rest = append(rest, args[i])
	}
	return rest, vals
}

// pairs reads k=v arguments.
func pairs(kvs []string) map[string]string {
	out := map[string]string{}
	for _, kv := range kvs {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			fail("want <name>=<value>, not " + kv)
		}
		out[k] = v
	}
	return out
}

// revisionArg opens <package> and its revision by label, or the latest sealed one.
func revisionArg(args []string) *scope.Revision {
	p, err := scope.Open(args[0])
	check(err)
	if len(args) == 2 {
		r, err := p.Revision(args[1])
		check(err)
		return r
	}
	r, _, err := p.Sealed()
	check(err)
	return r
}

// uiNames lists a revision's ui part: slot entries (name -> slot), blocks, compositions, content.
func uiNames(r *scope.Revision) map[string]any {
	ui, err := r.UIEntries()
	check(err)
	bs, err := r.Blocks()
	check(err)
	cs, err := r.Compositions()
	check(err)
	content, err := r.Content()
	check(err)
	slots := map[string]string{}
	for n, e := range ui {
		slots[n] = e.Slot
	}
	return map[string]any{"slots": slots, "blocks": keys(bs), "compositions": keys(cs), "content": scope.Names(content)}
}
