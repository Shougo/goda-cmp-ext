package matcherhead_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/Shougo/goda-cmp-ext/ext/filter/matcherhead"
	"github.com/Shougo/goda-cmp.vim/cmp"
)

func TestMatcherHeadCase(t *testing.T) {
	f := matcherhead.New(matcherhead.Params{})
	items := []cmp.Item{{Word: "Foo"}, {Word: "foo"}, {Word: "bar"}}
	run := func(f cmp.Filter, typed string) []string {
		out, _ := f.Filter(context.Background(), cmp.FilterInput{Complete: typed, Items: items})
		var w []string
		for _, i := range out {
			w = append(w, i.Word)
		}
		return w
	}
	if got := run(f, "fo"); !reflect.DeepEqual(got, []string{"Foo", "foo"}) {
		t.Errorf("ignore case: %q", got)
	}
	if got := run(f, "Fo"); !reflect.DeepEqual(got, []string{"Foo"}) {
		t.Errorf("smartcase: %q", got)
	}
	if got := run(matcherhead.New(matcherhead.Params{CaseSensitive: true}), "fo"); !reflect.DeepEqual(got, []string{"foo"}) {
		t.Errorf("case sensitive: %q", got)
	}
}

// The case is folded, not lowered: "ς" keeps "Σ" (strings.ToLower makes it
// "σ"), and "i" does not keep "İ" (ToLower makes it "i"). Found by
// TestPBTMatcherHead of ext/filter.
func TestMatcherHeadFold(t *testing.T) {
	items := []cmp.Item{{Word: "Σ"}, {Word: "ς"}, {Word: "σ"}, {Word: "İ"}, {Word: "i"}, {Word: "ＡＢ"}, {Word: "K"}}
	f := matcherhead.New(matcherhead.Params{})
	for typed, want := range map[string][]string{
		"ς": {"Σ", "ς", "σ"},
		"i": {"i"},
		"ａ": {"ＡＢ"},
		"k": {"K"},
	} {
		out, _ := f.Filter(context.Background(), cmp.FilterInput{Complete: typed, Items: items})
		var got []string
		for _, it := range out {
			got = append(got, it.Word)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q keeps %q, want %q", typed, got, want)
		}
	}
}
