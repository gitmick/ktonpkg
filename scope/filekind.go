package scope

import (
	"fmt"
	"path"
	"strings"

	"github.com/gitmick/ktonpkg"
)

// The subject kind file (kton-cockpit ADR-041 section 6). A file is its path in the checkout and the
// hash of its bytes: subject.path and subject.id. Its IRI, subject.iri, is the node of those bytes,
// https://kton.dev/o/<hex>, as records name them, so a query joins a file to the runs that used or
// made it. Two files with the same bytes are one node and two subjects.
//
// A file has no type, so a when narrows it by paths: patterns over the path in the checkout. Without
// paths, or with an empty list, it is every file. Compose does not check that a subject fits a
// composition's subject, for no kind; a host asks MatchesPath before it offers an entry. The rule is small on purpose, because every host has to give the same
// answer (testdata/paths.json holds the cases):
//   - a pattern without a / is matched against the file's name, in any folder: "*.R";
//   - a pattern with a / is matched against the whole path from the checkout's root: "scripts/*.R";
//   - * is any number of characters, not a /; ** as a whole segment is any number of segments, also
//     none: "data/**/*.csv", "data/**". There is nothing else: no ?, no [ ], no { }, no !;
//   - upper and lower case differ, on every system.

// KindFile is the subject kind of a file in the checkout.
const KindFile = "file"

// SubjectKinds are the kinds of subject a when, a block's accepts or a composition's subject names.
var SubjectKinds = []string{"claim", "foton", "scope", KindFile}

// pathsProblems checks a when's paths: only on a file, which has no type, and each a pattern.
func (w *When) pathsProblems() []string {
	var out []string
	if w.Kind != KindFile {
		if len(w.Paths) > 0 {
			out = append(out, fmt.Sprintf("paths belong to kind file, not %s", w.Kind))
		}
		return out
	}
	if w.Type != "" {
		out = append(out, "kind file has no type; paths says which files")
	}
	for i, p := range w.Paths {
		if msg := patternProblem(p); msg != "" {
			out = append(out, fmt.Sprintf("paths[%d] %q %s", i, p, msg))
		}
	}
	return out
}

func patternProblem(p string) string {
	if strings.ContainsAny(p, "?[]{}!\\") {
		return "uses one of ? [ ] { } ! \\; a pattern has only * and **"
	}
	if !cleanPath(p) {
		return "is not a clean path inside the checkout"
	}
	for _, seg := range strings.Split(p, "/") {
		if seg != "**" && strings.Contains(seg, "**") {
			return "has ** inside a segment; ** stands alone between slashes"
		}
	}
	return ""
}

// cleanPath says that p is a path inside the checkout: relative, with slashes, and nothing to resolve.
func cleanPath(p string) bool {
	return p != "" && p != "." && p != ".." && !strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "../") && path.Clean(p) == p
}

// MatchesPath says whether a when of kind file applies to the file at p, a path in the checkout.
func (w When) MatchesPath(p string) bool {
	if w.Kind != KindFile || !cleanPath(p) {
		return false
	}
	if len(w.Paths) == 0 {
		return true
	}
	for _, pat := range w.Paths {
		if matchPath(pat, p) {
			return true
		}
	}
	return false
}

func matchPath(pattern, p string) bool {
	if patternProblem(pattern) != "" {
		return false
	}
	if !strings.Contains(pattern, "/") && pattern != "**" {
		return matchSegment(pattern, path.Base(p))
	}
	pat, seg := strings.Split(pattern, "/"), strings.Split(p, "/")
	// at[j] says that the pattern read so far matches the first j segments; one pass per part of the
	// pattern, so no pattern makes a host slow.
	at := make([]bool, len(seg)+1)
	at[0] = true
	for _, s := range pat {
		next := make([]bool, len(seg)+1)
		for j := range at {
			switch {
			case s == "**":
				next[j] = at[j] || (j > 0 && next[j-1])
			case j > 0:
				next[j] = at[j-1] && matchSegment(s, seg[j-1])
			}
		}
		at = next
	}
	return at[len(seg)]
}

// matchSegment matches one name against a pattern whose only wildcard is *.
func matchSegment(pattern, name string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == name
	}
	first, last := parts[0], parts[len(parts)-1]
	if len(name) < len(first)+len(last) || !strings.HasPrefix(name, first) || !strings.HasSuffix(name, last) {
		return false
	}
	name = name[len(first) : len(name)-len(last)]
	for _, mid := range parts[1 : len(parts)-1] {
		i := strings.Index(name, mid)
		if i < 0 {
			return false
		}
		name = name[i+len(mid):]
	}
	return true
}

// fileSubject checks a subject of kind file and gives it its IRI; any other subject has no path.
func fileSubject(s Subject) (Subject, error) {
	if s.Kind != KindFile {
		if s.Path != "" {
			return s, refuse("subject", "the subject has a path but its kind is %q, not file", s.Kind)
		}
		return s, nil
	}
	if !cleanPath(s.Path) {
		return s, refuse("subject", "a file needs its path in the checkout; %q is not one", s.Path)
	}
	if !ktonpkg.IsContentHash(s.ID) {
		return s, refuse("subject", "a file needs the hash of its bytes as its id; %q is not one", s.ID)
	}
	if s.Type != "" {
		return s, refuse("subject", "a file has no type; the subject says %s", s.Type)
	}
	iri := contentIRI(s.ID)
	if s.IRI != "" && s.IRI != iri {
		return s, refuse("subject", "a file's iri is the node of its bytes, %s, not %s", iri, s.IRI)
	}
	s.IRI = iri
	return s, nil
}
