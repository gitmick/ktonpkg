package scope

import (
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gitmick/ktonpkg"
	"kton.dev/plankton/core"
	"kton.dev/plankton/foton"
	pregistry "kton.dev/plankton/registry"
)

// Das Workflow-Profil: ein Ray als Teil einer Revision.
//
// Jeder Step ist ein Potential im plankton-Register — dieselbe Identität, die ktonpkg.Ray.Foton
// rechnet, nur jetzt aufgezeichnet und signiert. Wie die Steps zusammenhängen, kann plankton nicht
// sagen: ein Loch hat keinen Hash, also fehlt der Ausdruck für "die Ausgabe von Step A". Die
// Verdrahtung steht deshalb in einem zusammengesetzten Potential der Art RayKind, dessen Deskriptor
// die Steps per Potential-Id und die Kanten nennt. plankton deutet den Deskriptor nicht, hasht ihn
// aber: die Ray-Id ist die Id dieses Potentials, und die Verdrahtung gehört zu ihr.
//
// FileRef.id (K4) ist dafür nicht der Ort: id ist mitgetragen, nicht abgedeckt, und die Verdrahtung
// muss zur Identität gehören. Ob plankton sie eines Tages selbst ausdrückt, ist eine offene Frage
// im Workstream (kernel-proposals/K4).

// RayKind ist die Protokollart des zusammengesetzten Potentials.
const RayKind = "kton.ray"

// Rollen eines Teils, im Objekt des isPartOf-Claims.
const (
	RoleRay      = "ray"
	RoleStep     = "step"
	RoleCode     = "code"      // die Bytes einer festen Eingabe eines Steps
	RoleTestData = "test-data" // die Vorgabe eines Lochs
	RoleSpectrum = "spectrum"
	RoleRun      = "run" // ein aufgezeichneter Lauf (Messung, Test, Rendern) — Unterart im Objekt
	RoleDocument = "document"
	RoleInstance = "instance" // wie das Werkzeug in improve eingerichtet wird (improve/tool-instance.json)
	RoleBuild    = "build"    // woraus das Image gebaut ist (flake.nix, flake.lock)

	// InstanceEntry ist die Einrichtung eines Werkzeugs im Paket.
	InstanceEntry = "improve/tool-instance.json"
	// Image ist der Claim über eine Werkzeug-Revision: das gepinnte Image (repo@sha256:…).
	Image = "https://kton.dev/v/image"
	// Invocation ist der Claim über eine Werkzeug-Revision: wie der Container aufgerufen wird
	// (die Optionen vor dem Image, etwa Mount und Entrypoint) und über welchen Grid-Provider. Was
	// am Ort hängt — Toolart, Docker-Host —, sagt erst der Standort beim Installieren.
	Invocation = "https://kton.dev/v/invocation"
)

type rayDescriptor struct {
	Format string     `json:"format"`
	Steps  []rayStep  `json:"steps"`
	Wiring []rayWire  `json:"wiring,omitempty"`
	Params []rayParam `json:"params,omitempty"`
	Holes  []rayHole  `json:"holes,omitempty"`
	Order  []string   `json:"order"`
}

type rayStep struct {
	ID        string `json:"id"`
	Potential string `json:"potential"`
}

type rayWire struct {
	Step string `json:"step"`
	Slot string `json:"slot"`
	From string `json:"from"`
}

type rayParam struct {
	Step string `json:"step"`
	Name string `json:"name"`
	From string `json:"from"`
}

type rayHole struct {
	Name     string `json:"name"`
	Step     string `json:"step"`
	Slot     string `json:"slot,omitempty"`
	Param    string `json:"param,omitempty"`
	Type     string `json:"type"`
	Required bool   `json:"required,omitempty"`
}

// AddRay schreibt einen Ray in die Revision und gibt seine Id zurück (die des zusammengesetzten
// Potentials). fetch liefert die Bytes fester Eingaben nach Hash; testData die Vorgabe je Loch.
func (r *Revision) AddRay(ray *ktonpkg.Ray, fetch ktonpkg.Fetch, testData map[string][]byte) (string, error) {
	p := r.P
	order, err := ray.Order()
	if err != nil {
		return "", err
	}
	for _, st := range ray.Steps {
		if ps := st.ConditionProblems(); len(ps) > 0 {
			return "", fmt.Errorf("Step %s: %s", st.ID, strings.Join(ps, "; "))
		}
	}
	desc := rayDescriptor{Format: "kton-ray/1", Order: order}
	var outputs []foton.FileSpec
	for _, id := range order {
		s := ray.Step(id)
		f, err := ray.Foton(id, nil, nil)
		if err != nil {
			return "", err
		}
		pid, err := p.addPotential(f)
		if err != nil {
			return "", fmt.Errorf("Step %s: %w", id, err)
		}
		desc.Steps = append(desc.Steps, rayStep{ID: id, Potential: pid})
		stepExtra := map[string]any{"step": id}
		if s.Parent != "" {
			stepExtra["parent"] = s.Parent
		}
		if len(s.Verifies) > 0 {
			stepExtra["verifies"] = append([]string(nil), s.Verifies...)
		}
		if len(s.Conditions) > 0 {
			cs := make([]any, 0, len(s.Conditions))
			for _, c := range s.Conditions {
				m := map[string]any{"kind": c.Kind}
				if c.Ref != "" {
					m["ref"] = c.Ref
				}
				cs = append(cs, m)
			}
			stepExtra["conditions"] = cs
		}
		if _, err := r.Claim(pid, PartOf, member(RoleStep, stepExtra)); err != nil {
			return "", err
		}
		if s.Label != "" {
			if _, err := r.Claim(pid, Description, map[string]any{"value": s.Label}); err != nil {
				return "", err
			}
		}
		if s.Rationale != "" {
			if _, err := r.Claim(pid, Rationale, map[string]any{"value": s.Rationale}); err != nil {
				return "", err
			}
		}
		for _, in := range s.Inputs {
			slot := strings.TrimPrefix(in.Slot, "./")
			switch {
			case in.Pinned():
				body, err := fetch(in.Hash)
				if err != nil {
					return "", fmt.Errorf("Step %s, %s: %w", id, slot, err)
				}
				h, err := p.PutBlob(body)
				if err != nil {
					return "", err
				}
				if h != in.Hash {
					return "", fmt.Errorf("step %s, %s: the bytes have the hash %s, not %s", id, slot, h, in.Hash)
				}
				if _, err := r.Claim(h, PartOf, member(RoleCode, map[string]any{"step": id, "slot": slot})); err != nil {
					return "", err
				}
			default:
				desc.Wiring = append(desc.Wiring, rayWire{Step: id, Slot: slot, From: in.From})
			}
		}
		for name, v := range s.Params {
			if strings.HasPrefix(v, ktonpkg.FromHole) {
				desc.Params = append(desc.Params, rayParam{Step: id, Name: name, From: v})
			}
		}
		for _, o := range s.Outputs {
			outputs = append(outputs, foton.FileSpec{Path: id + "/" + strings.TrimPrefix(o, "./")})
		}
	}
	sort.Slice(desc.Params, func(i, j int) bool {
		return desc.Params[i].Step+desc.Params[i].Name < desc.Params[j].Step+desc.Params[j].Name
	})
	var inputs []foton.FileSpec
	for _, h := range ray.Holes {
		desc.Holes = append(desc.Holes, rayHole{Name: h.Name, Step: h.Step, Slot: h.Slot, Param: h.Param,
			Type: h.Type, Required: h.Required})
		if h.Type == ktonpkg.HoleFile {
			inputs = append(inputs, foton.FileSpec{Path: "hole/" + h.Name})
		}
	}
	sort.Slice(desc.Holes, func(i, j int) bool { return desc.Holes[i].Name < desc.Holes[j].Name })
	if len(outputs) == 0 {
		outputs = []foton.FileSpec{{Path: "ray"}}
	}
	rayID, err := p.addSpec(foton.Spec{Inputs: inputs, Outputs: outputs,
		Protocol: &foton.ProtocolSpec{Kind: RayKind, Descriptor: toMap(desc)}})
	if err != nil {
		return "", fmt.Errorf("the ray: %w", err)
	}
	rayExtra := map[string]any{"name": ray.Name}
	// What a hole is for and who fills it is not identity (Ray.ID leaves it out); it travels here.
	notes := map[string]any{}
	for _, h := range ray.Holes {
		n := map[string]any{}
		if h.Description != "" {
			n["description"] = h.Description
		}
		if h.FilledBy != "" {
			n["filledBy"] = h.FilledBy
		}
		if len(n) > 0 {
			notes[h.Name] = n
		}
	}
	if len(notes) > 0 {
		rayExtra["holes"] = notes
	}
	if _, err := r.Claim(rayID, PartOf, member(RoleRay, rayExtra)); err != nil {
		return "", err
	}
	names := make([]string, 0, len(testData))
	for n := range testData {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		h, err := p.PutBlob(testData[name])
		if err != nil {
			return "", err
		}
		hole := ray.Hole(name)
		if hole == nil {
			return "", fmt.Errorf("test data for %q, but the ray has no such hole", name)
		}
		extra := map[string]any{"hole": name, "ray": rayID}
		if hole.Slot != "" {
			extra["slot"] = hole.Slot
		}
		if _, err := r.Claim(h, PartOf, member(RoleTestData, extra)); err != nil {
			return "", err
		}
	}
	return rayID, nil
}

// RayID ist die Identität des Rays einer Revision: die Id seines zusammengesetzten Potentials im
// plankton-Register. Sie hängt nur an der Berechnung (Steps, Verdrahtung, Löcher), nicht an Uhr,
// Schlüssel oder Paket — dieselbe Berechnung in zwei Paketen hat dieselbe Ray-Id.
func (r *Revision) RayID() (string, error) {
	claims, err := r.Claims()
	if err != nil {
		return "", err
	}
	for _, c := range claims {
		if c.Predicate == PartOf && value(c)["role"] == RoleRay {
			return c.Subject, nil
		}
	}
	return "", fmt.Errorf("revision %s holds no ray", r.Label)
}

// Ray liest den Ray einer Revision aus den Records zurück. Feste Eingaben zeigen auf
// steps/<step>/<slot>, Testdaten auf testdaten/<loch>/<slot> — die Pfade der lesbaren Ansicht.
func (r *Revision) Ray() (*ktonpkg.Ray, error) {
	claims, err := r.Claims()
	if err != nil {
		return nil, err
	}
	var rayID, name string
	var holeNotes map[string]any
	stepNotes := map[string]map[string]any{}
	labels, rationales := map[string]string{}, map[string]string{}
	testData := map[string]ClaimInfo{}
	for _, c := range claims {
		switch c.Predicate {
		case PartOf:
			v := value(c)
			switch v["role"] {
			case RoleRay:
				rayID, name = c.Subject, str(v["name"])
				holeNotes, _ = v["holes"].(map[string]any)
			case RoleStep:
				stepNotes[str(v["step"])] = v
			case RoleTestData:
				testData[str(v["hole"])] = c
			}
		case Description:
			labels[c.Subject] = str(c.Object["value"])
		case Rationale:
			rationales[c.Subject] = str(c.Object["value"])
		}
	}
	if rayID == "" {
		return nil, fmt.Errorf("revision %s holds no ray", r.Label)
	}
	reg, err := pregistry.Open(filepath.Join(r.P.Dir, PlanktonDir))
	if err != nil {
		return nil, err
	}
	rf, ok := reg.Foton(rayID)
	if !ok {
		return nil, fmt.Errorf("ray %s is not in the package", rayID)
	}
	var desc rayDescriptor
	if err := fromMap(rf.Protocol.Descriptor, &desc); err != nil {
		return nil, fmt.Errorf("the ray's descriptor: %w", err)
	}
	wire := map[string]string{}
	for _, w := range desc.Wiring {
		wire[w.Step+"/"+w.Slot] = w.From
	}
	out := &ktonpkg.Ray{Name: name}
	for _, st := range desc.Steps {
		f, ok := reg.Foton(st.Potential)
		if !ok {
			return nil, fmt.Errorf("the potential of %s (%s) is not in the package", st.ID, st.Potential)
		}
		s := ktonpkg.Step{ID: st.ID, Label: labels[st.Potential], Rationale: rationales[st.Potential]}
		cmd, _ := f.Protocol.Descriptor["command"].(map[string]any)
		if args, ok := cmd["args"].(string); ok {
			s.Protocol.Command = &ktonpkg.Command{Args: args}
		} else if cmd == nil {
			// Without a command the tool names the computation (ktonpkg identity: descriptor).
			s.Protocol.Tool = str(f.Protocol.Descriptor["tool"])
		}
		s.Protocol.Image = str(f.Protocol.Descriptor["image"])
		if f.Protocol.Kind != ktonpkg.KindImprove { // the default is left out, as a source leaves it out
			s.Protocol.Kind = f.Protocol.Kind
		}
		if n := stepNotes[st.ID]; n != nil {
			s.Parent = str(n["parent"])
			if vs, ok := n["verifies"].([]any); ok {
				for _, v := range vs {
					s.Verifies = append(s.Verifies, str(v))
				}
			}
			if cs, ok := n["conditions"].([]any); ok {
				for _, c := range cs {
					if m, ok := c.(map[string]any); ok {
						s.Conditions = append(s.Conditions, core.Condition{Kind: str(m["kind"]), Ref: str(m["ref"])})
					}
				}
			}
		}
		vars := map[string]string{}
		if vs, ok := f.Protocol.Descriptor["variables"].([]any); ok {
			for _, v := range vs {
				if m, ok := v.(map[string]any); ok {
					vars[str(m["slot"])] = str(m["name"])
				}
			}
		}
		for _, in := range f.Inputs {
			i := ktonpkg.Input{Slot: in.Path, Variable: vars[in.Path]}
			if from, ok := wire[st.ID+"/"+in.Path]; ok {
				i.From = from
			} else {
				i.Path, i.Hash = path.Join("steps", st.ID, in.Path), in.Hash
			}
			s.Inputs = append(s.Inputs, i)
		}
		if ps, ok := f.Protocol.Descriptor["params"].(map[string]any); ok {
			for k, v := range ps {
				if s.Params == nil {
					s.Params = map[string]string{}
				}
				s.Params[k] = str(v)
			}
		}
		for _, p := range desc.Params {
			if p.Step == st.ID {
				if s.Params == nil {
					s.Params = map[string]string{}
				}
				s.Params[p.Name] = p.From
			}
		}
		for _, o := range f.Outputs {
			s.Outputs = append(s.Outputs, o.Path)
		}
		out.Steps = append(out.Steps, s)
	}
	for _, h := range desc.Holes {
		hole := ktonpkg.Hole{Name: h.Name, Step: h.Step, Slot: h.Slot, Param: h.Param, Type: h.Type, Required: h.Required}
		if n, ok := holeNotes[h.Name].(map[string]any); ok {
			hole.Description, hole.FilledBy = str(n["description"]), str(n["filledBy"])
		}
		if c, ok := testData[h.Name]; ok {
			if h.Type == ktonpkg.HoleFile {
				hole.Default = path.Join("testdaten", h.Name, h.Slot)
			} else if h.Type == ktonpkg.HoleDir {
				hole.Default = path.Join("testdaten", h.Name, strings.TrimSuffix(h.Slot, "/")) + "/"
			} else if body, err := r.P.Blob(c.Subject); err == nil {
				hole.Default = string(body)
			}
		}
		out.Holes = append(out.Holes, hole)
	}
	return out, nil
}

// --- Hilfen ----------------------------------------------------------------------------------------

func member(role string, extra map[string]any) map[string]any {
	v := map[string]any{"role": role}
	for k, x := range extra {
		v[k] = x
	}
	return map[string]any{"value": v}
}

func value(c ClaimInfo) map[string]any {
	v, _ := c.Object["value"].(map[string]any)
	return v
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func toMap(v any) map[string]any {
	b, _ := json.Marshal(v)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

func fromMap(m map[string]any, v any) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// addPotential zeichnet ein Potential auf, wie ktonpkg es rechnet, und prüft, dass der Kernel
// dieselbe Id vergibt — zwei Meinungen über eine Identität würden sonst still auseinanderlaufen.
func (p *Package) addPotential(f *core.Foton) (string, error) {
	spec := foton.Spec{Protocol: &foton.ProtocolSpec{Kind: f.Protocol.Kind, Descriptor: f.Protocol.Descriptor}}
	for _, in := range f.Inputs {
		spec.Inputs = append(spec.Inputs, foton.FileSpec{Path: in.Path, Hash: in.Hash})
	}
	for _, o := range f.Outputs {
		spec.Outputs = append(spec.Outputs, foton.FileSpec{Path: o.Path, Hash: o.Hash})
	}
	id, err := p.addSpec(spec)
	if err != nil {
		return "", err
	}
	want, err := f.FotonID()
	if err == nil && want != id {
		return "", fmt.Errorf("the kernel assigns %s, ktonpkg computes %s", id, want)
	}
	return id, nil
}

func (p *Package) addSpec(spec foton.Spec) (string, error) {
	if p.key == nil {
		return "", fmt.Errorf("the package is open read-only")
	}
	env, id, err := foton.SignWith(spec, ed25519.PrivateKey(p.key))
	if err != nil {
		return "", err
	}
	got, err := p.AddFoton(env)
	if err != nil {
		return "", err
	}
	if got != id {
		return "", fmt.Errorf("the registry assigns %s for %s", got, id)
	}
	return id, nil
}

// AddTestDataDir legt die Testdaten eines Ordnerlochs in die Revision: jede Datei ein Teil der Rolle
// test-data, ihr Ort im Ordner als Slot (<slot>/<name>). In der lesbaren Ansicht stehen sie unter
// testdaten/<loch>/<slot>/, und dorthin zeigt die Vorgabe des Lochs.
func (r *Revision) AddTestDataDir(rayID, hole, slot string, files map[string][]byte) error {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		h, err := r.P.PutBlob(files[n])
		if err != nil {
			return err
		}
		extra := map[string]any{"hole": hole, "ray": rayID, "slot": path.Join(strings.TrimSuffix(slot, "/"), n)}
		if _, err := r.Claim(h, PartOf, member(RoleTestData, extra)); err != nil {
			return err
		}
	}
	return nil
}
