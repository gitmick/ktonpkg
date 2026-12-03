// derive lists the commands a set of step scripts runs where they run: the derivation of com.scinteco/iq-runner-tools'
// contents (qm-oversight P1/B1, 02.12.2026).
//
//	go run ./spectra/iq-runner-tools/derive <file>...
//	go run ./spectra/iq-runner-tools/derive --ray <ray.json>
//
// With --ray the files are the inputs of the ray's runner steps (steps without their own image; a
// step with an image, e.g. a pinned JDK, runs there, not in the runner image), paths relative to the ray's
// directory. Two declared exclusions follow from the step code itself: a file passed to vm_run_member
// runs on the target (it is copied there and checked by hash), so it is listed as "target-file" and
// not scanned; a command whose name is an input file of the ray (an executable member without
// extension, e.g. the checks' jq shim) is that member, listed as "member", and that file is scanned.
//
// Each .sh file is parsed with mvdan.cc/sh (bash dialect). A command is the first word of a simple
// command: after the wrappers that run their argument locally (timeout, xargs, env, command, exec,
// nohup, nice, sg -c, bash/sh -c and eval with a literal string, which is parsed in turn). Text inside
// a string is never a command unless one of those wrappers runs it, so what vm "...", vm_stdin, ssh
// and on_host send to the target is not listed; a command substitution inside such a string is
// expanded locally and is listed. Functions declared in any of the files, bash builtins and keywords
// are left out. A command word that is not a literal (e.g. "$IQ_SSH") is listed as dynamic, to be
// resolved by hand and declared. python3 heredocs, -c strings and .py files yield their imports.
//
// Output, sorted: "cmd <name>\t<file:line> ...", "dynamic <word>\t...", "python-import <module>\t...",
// and "file <sha256> <path>" for every input, so the derivation names its inputs by content.
package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

var builtins = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`. : [ alias bg bind break builtin caller cd command compgen complete compopt
		continue declare dirs disown echo enable eval exec exit export false fc fg getopts hash help history jobs
		kill let local logout mapfile popd printf pushd pwd read readarray readonly return set shift shopt source
		suspend test times trap true type typeset ulimit umask unalias unset wait`) {
		builtins[w] = true
	}
}

type found map[string]map[string]bool

func (f found) add(kind, name, at string) {
	k := kind + " " + name
	if f[k] == nil {
		f[k] = map[string]bool{}
	}
	f[k][at] = true
}

var pyImport = regexp.MustCompile(`(?m)^\s*(?:from\s+([\w.]+)\s+import|import\s+([\w., ]+))`)

func imports(f found, src, at string) {
	for _, m := range pyImport.FindAllStringSubmatch(src, -1) {
		mods := m[1]
		if mods == "" {
			mods = m[2]
		}
		for _, mod := range strings.Split(mods, ",") {
			if mod = strings.TrimSpace(strings.Fields(mod + " ")[0]); mod != "" {
				f.add("python-import", strings.Split(mod, ".")[0], at)
			}
		}
	}
}

func lit(w *syntax.Word) (string, bool) {
	if w == nil {
		return "", false
	}
	var b strings.Builder
	for _, p := range w.Parts {
		switch p := p.(type) {
		case *syntax.Lit:
			b.WriteString(p.Value)
		case *syntax.SglQuoted:
			b.WriteString(p.Value)
		case *syntax.DblQuoted:
			for _, q := range p.Parts {
				l, ok := q.(*syntax.Lit)
				if !ok {
					return "", false
				}
				b.WriteString(l.Value)
			}
		default:
			return "", false
		}
	}
	return b.String(), true
}

type deriver struct {
	f       found
	funcs   map[string]bool
	members map[string]bool // basenames of executable members without extension
	target  map[string]bool // basenames passed to vm_run_member
}

func (d *deriver) parse(src, name string, line uint) {
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(src), name)
	if err != nil {
		d.f.add("unparsed", name, fmt.Sprintf("%s:%d %v", name, line, err))
		return
	}
	syntax.Walk(file, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.FuncDecl:
			d.funcs[n.Name.Value] = true
		case *syntax.CallExpr:
			d.call(n, name, line)
		case *syntax.Stmt:
			// python3 heredocs: the heredoc body of a python3 command
			if c, ok := n.Cmd.(*syntax.CallExpr); ok && len(c.Args) > 0 {
				if w, ok := lit(c.Args[0]); ok && strings.HasPrefix(w, "python") {
					for _, r := range n.Redirs {
						if r.Hdoc != nil {
							s, _ := lit(r.Hdoc)
							if s == "" {
								s = rawWord(r.Hdoc)
							}
							imports(d.f, s, at(name, line, r.Pos()))
						}
					}
				}
			}
		}
		return true
	})
}

func rawWord(w *syntax.Word) string {
	var b strings.Builder
	syntax.NewPrinter().Print(&b, w)
	return b.String()
}

func at(name string, base uint, p syntax.Pos) string {
	return fmt.Sprintf("%s:%d", name, base+p.Line()-1)
}

func (d *deriver) call(c *syntax.CallExpr, name string, line uint) {
	args := c.Args
	for len(args) > 0 {
		w, ok := lit(args[0])
		pos := at(name, line, args[0].Pos())
		if !ok {
			d.f.add("dynamic", rawWord(args[0]), pos)
			return
		}
		switch {
		case w == "timeout":
			args = skipOpts(args[1:])
			if len(args) > 0 {
				args = args[1:] // the duration
			}
			d.f.add("cmd", w, pos)
			continue
		case w == "xargs" || w == "nohup" || w == "nice" || w == "command" || w == "exec" || w == "env":
			if w == "xargs" || w == "nohup" || w == "nice" || w == "env" {
				d.f.add("cmd", w, pos)
			}
			args = skipOpts(args[1:])
			for w == "env" && len(args) > 0 {
				if s, ok := lit(args[0]); ok && strings.Contains(s, "=") {
					args = args[1:]
					continue
				}
				break
			}
			if w == "xargs" { // xargs -I X: the -I takes a value
				// skipOpts already passed flags; a value-taking flag's value is left as the command only
				// when it is not a known program name, which the reader sees in the listing
			}
			continue
		case w == "eval" || ((w == "bash" || w == "sh" || w == "sg") && hasDashC(args)):
			if w != "eval" {
				d.f.add("cmd", w, pos)
			}
			if s, ok := lit(args[len(args)-1]); ok && len(args) > 1 {
				if w == "bash" || w == "sh" || w == "eval" {
					d.parse(s, name, line+args[len(args)-1].Pos().Line()-1)
				} else { // sg <group> -c "<cmd>"
					d.parse(s, name, line+args[len(args)-1].Pos().Line()-1)
				}
			}
			return
		case strings.HasPrefix(w, "python") && len(args) > 2:
			if s, _ := lit(args[1]); s == "-c" {
				if code, ok := lit(args[2]); ok {
					imports(d.f, code, pos)
				}
			}
		}
		if w == "vm_run_member" && len(args) > 1 {
			if a := rawWord(args[1]); a != "" {
				d.target[path.Base(strings.Trim(a, `"'`))] = true
			}
		}
		if d.members[w] {
			d.f.add("member", w, pos)
			return
		}
		if !builtins[w] && !d.funcs[w] && !strings.Contains(w, "=") {
			d.f.add("cmd", w, pos)
		}
		return
	}
}

func hasDashC(args []*syntax.Word) bool {
	for _, a := range args[1:] {
		if s, ok := lit(a); ok && s == "-c" {
			return true
		}
	}
	return false
}

func skipOpts(args []*syntax.Word) []*syntax.Word {
	for len(args) > 0 {
		s, ok := lit(args[0])
		if !ok || !strings.HasPrefix(s, "-") {
			break
		}
		args = args[1:]
	}
	return args
}

func main() {
	d := &deriver{f: found{}, funcs: map[string]bool{}, members: map[string]bool{}, target: map[string]bool{}}
	var files []string
	srcs := map[string]string{}
	paths := os.Args[1:]
	if len(paths) == 2 && paths[0] == "--ray" {
		var err error
		if paths, err = rayInputs(paths[1]); err != nil {
			fmt.Fprintln(os.Stderr, "derive:", err)
			os.Exit(1)
		}
		for _, p := range paths {
			if b := path.Base(p); !strings.Contains(b, ".") {
				d.members[b] = true
			}
		}
	}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			fmt.Fprintln(os.Stderr, "derive:", err)
			os.Exit(1)
		}
		srcs[p] = string(b)
		files = append(files, fmt.Sprintf("file %x %s", sha256.Sum256(b), p))
	}
	// two passes: functions and vm_run_member files first (a call may precede its declaration or sit
	// in another file)
	for _, pass := range []int{0, 1} {
		if pass == 1 {
			d.f = found{}
		}
		for p, s := range srcs {
			if pass == 1 && d.target[path.Base(p)] {
				d.f.add("target-file", path.Base(p), p)
				continue
			}
			if !strings.HasSuffix(p, ".py") && !strings.HasSuffix(p, ".sh") && !d.members[path.Base(p)] {
				continue
			}
			if strings.HasSuffix(p, ".py") {
				imports(d.f, s, p)
				continue
			}
			d.parse(s, p, 1)
		}
	}
	var out []string
	for k, ats := range d.f {
		kind, name, _ := strings.Cut(k, " ")
		if kind == "cmd" && d.funcs[name] {
			continue
		}
		var l []string
		for a := range ats {
			l = append(l, a)
		}
		sort.Strings(l)
		out = append(out, fmt.Sprintf("%s %s\t%s", kind, name, strings.Join(l, " ")))
	}
	sort.Strings(out)
	sort.Strings(files)
	fmt.Println(strings.Join(out, "\n"))
	fmt.Println(strings.Join(files, "\n"))
}

// rayInputs: every input path of the ray's steps that have no image of their own.
func rayInputs(ray string) ([]string, error) {
	b, err := os.ReadFile(ray)
	if err != nil {
		return nil, err
	}
	var r struct {
		Steps []struct {
			Protocol struct {
				Image string `json:"image"`
			} `json:"protocol"`
			Inputs []struct {
				Path string `json:"path"`
			} `json:"inputs"`
		} `json:"steps"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, s := range r.Steps {
		if s.Protocol.Image != "" {
			continue
		}
		for _, i := range s.Inputs {
			if i.Path != "" && !seen[i.Path] {
				seen[i.Path] = true
				out = append(out, filepath.Join(filepath.Dir(ray), filepath.FromSlash(i.Path)))
			}
		}
	}
	sort.Strings(out)
	return out, nil
}
