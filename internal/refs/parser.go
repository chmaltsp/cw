// internal/refs/parser.go
package refs

import (
	"regexp"
)

type Ref struct {
	Type string // "linear", "github", "other"
	ID   string
}

var (
	linearPattern = regexp.MustCompile(`\b([A-Z]+-\d+)\b`)
	prPattern     = regexp.MustCompile(`#(\d+)\b`)
)

func ParseLinearRefs(text string) []string {
	matches := linearPattern.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return nil
	}

	refs := make([]string, len(matches))
	for i, m := range matches {
		refs[i] = m[1]
	}
	return refs
}

func ParsePRRefs(text string) []string {
	matches := prPattern.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return nil
	}

	refs := make([]string, len(matches))
	for i, m := range matches {
		refs[i] = "#" + m[1]
	}
	return refs
}

func ParseAll(text string) []Ref {
	var refs []Ref

	for _, id := range ParseLinearRefs(text) {
		refs = append(refs, Ref{Type: "linear", ID: id})
	}

	for _, id := range ParsePRRefs(text) {
		refs = append(refs, Ref{Type: "github", ID: id})
	}

	return refs
}
