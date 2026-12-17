// Package matcherhead is a matcher that keeps the candidates starting with
// the typed text.
package matcherhead

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Shougo/goda-cmp.vim/cmp"
)

// Params are the settings of the filter. The zero value ignores case, except
// that a typed capital letter makes the match case sensitive (smartcase).
// The source option ignoreCase ignores case completely.
type Params struct {
	// CaseSensitive turns the case folding off completely.
	CaseSensitive bool `json:"caseSensitive"`
}

type filter struct{ p Params }

// New returns the filter, named "matcherhead".
func New(p Params) cmp.Filter { return filter{p} }

func (filter) Name() string { return "matcherhead" }

// WithParams sets the parameters from Vim script (filterParams).
func (f filter) WithParams(p cmp.Params) (any, error) {
	np, err := cmp.PatchParams(f.p, p)
	if err != nil {
		return nil, err
	}
	return New(np), nil
}

func (f filter) Filter(_ context.Context, in cmp.FilterInput) ([]cmp.Item, error) {
	typed := in.Complete
	fold := in.IgnoreCase || (!f.p.CaseSensitive && !strings.ContainsFunc(typed, unicode.IsUpper))
	out := make([]cmp.Item, 0, len(in.Items))
	for _, it := range in.Items {
		w := it.Filter()
		if fold && hasPrefixFold(w, typed) || !fold && strings.HasPrefix(w, typed) {
			out = append(out, it)
		}
	}
	return out, nil
}

// hasPrefixFold reports whether s begins with prefix under simple Unicode
// case folding, as strings.EqualFold compares: "Σ" and "ς" are the same
// letter, "İ" and "i" are not. (strings.ToLower is not folding: it makes
// "Σ" "σ", and "İ" "i".)
func hasPrefixFold(s, prefix string) bool {
	for _, p := range prefix {
		r, n := utf8.DecodeRuneInString(s)
		if n == 0 || !sameFold(r, p) {
			return false
		}
		s = s[n:]
	}
	return true
}

func sameFold(a, b rune) bool {
	if a == b {
		return true
	}
	if a < utf8.RuneSelf && b < utf8.RuneSelf {
		return 'A' <= a && a <= 'Z' && a+'a'-'A' == b || 'A' <= b && b <= 'Z' && b+'a'-'A' == a
	}
	// The orbit of a under SimpleFold holds every letter it folds with.
	for r := unicode.SimpleFold(a); r != a; r = unicode.SimpleFold(r) {
		if r == b {
			return true
		}
	}
	return false
}
