package around_test

import (
	"context"
	"slices"
	"testing"

	"github.com/Shougo/goda-cmp-ext/ext/source/around"
	"github.com/Shougo/goda-cmp.vim/cmp"
	"github.com/Shougo/goda-cmp.vim/cmp/cmptest"
)

// The words of the lines around the cursor, the nearest lines first, never
// what is typed.
func TestGather(t *testing.T) {
	h := cmptest.Lines("func fooBarBaz() {", "\tfoo := fooBar + other", "\tfo")
	g, err := around.New(around.Params{}).Gather(context.Background(), h,
		&cmp.Context{Bufnr: 1, Lnum: 3, Input: "\tfo"})
	if err != nil {
		t.Fatal(err)
	}
	var words []string
	for _, it := range g.Items {
		words = append(words, it.Word)
	}
	if g.Start != 1 || slices.Contains(words, "fo") {
		t.Errorf("start %d words %q", g.Start, words)
	}
	if i, j := slices.Index(words, "foo"), slices.Index(words, "fooBarBaz"); i < 0 || j < 0 || i > j {
		t.Errorf("the words of the line above come first: %q", words)
	}
}

// The words are those of the keywordPattern of the source.
func TestKeywordPattern(t *testing.T) {
	h := cmptest.Lines("|  M vim/rc/goda-cmp/config.go", "% git add vim/rc")
	c := &cmp.Context{Bufnr: 1, Lnum: 2, Input: "% git add vim/rc"}
	if err := c.SetKeywordPattern(`[0-9a-zA-Z_./#:-]*`); err != nil {
		t.Fatal(err)
	}
	g, err := around.New(around.Params{}).Gather(context.Background(), h, c)
	if err != nil {
		t.Fatal(err)
	}
	var words []string
	for _, it := range g.Items {
		words = append(words, it.Word)
	}
	if g.Start != 10 || !slices.Contains(words, "vim/rc/goda-cmp/config.go") || slices.Contains(words, "config") {
		t.Errorf("start %d words %q", g.Start, words)
	}
}

// The parts of the words that subwordPattern finds are offered too: the
// branch name in the path of a bundle.
func TestSubwordPattern(t *testing.T) {
	in := "% git pull --ff-only ~/Downloads/exp-electron.bundle exp"
	c := &cmp.Context{Bufnr: 1, Lnum: 1, Input: in}
	if err := c.SetKeywordPattern(`[0-9a-zA-Z_./#:-]*`); err != nil {
		t.Fatal(err)
	}
	gather := func(p around.Params) []string {
		t.Helper()
		g, err := around.New(p).Gather(context.Background(), cmptest.Lines(in), c)
		if err != nil {
			t.Fatal(err)
		}
		if g.Start != len(in)-len("exp") {
			t.Errorf("start %d", g.Start)
		}
		var words []string
		for _, it := range g.Items {
			words = append(words, it.Word)
		}
		return words
	}
	if words := gather(around.Params{}); slices.Contains(words, "exp-electron") {
		t.Errorf("without subwordPattern: %q", words)
	}
	words := gather(around.Params{SubwordPattern: `[0-9a-zA-Z_-]+`})
	for _, w := range []string{"/Downloads/exp-electron.bundle", "Downloads", "exp-electron", "bundle", "--ff-only"} {
		if !slices.Contains(words, w) {
			t.Errorf("%q is missing: %q", w, words)
		}
	}
	if slices.Contains(words, "exp") {
		t.Errorf("what is typed is offered: %q", words)
	}
}

// A subwordPattern that does not compile is an error of the parameters.
func TestSubwordPatternError(t *testing.T) {
	src := around.New(around.Params{})
	ws, ok := src.(interface {
		WithParams(cmp.Params) (any, error)
	})
	if !ok {
		t.Fatal("no WithParams")
	}
	if _, err := ws.WithParams(cmp.Params{"subwordPattern": "("}); err == nil {
		t.Error("no error for a bad subwordPattern")
	}
	if _, err := ws.WithParams(cmp.Params{"subwordPattern": "[a-z]+"}); err != nil {
		t.Error(err)
	}
}
