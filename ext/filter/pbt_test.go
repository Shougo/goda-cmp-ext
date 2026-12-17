// Package filter_test checks properties every filter of goda-cmp-ext must
// have, with generated candidates (go.ymotongpoo.com/pbt).
package filter_test

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/Shougo/goda-cmp-ext/ext/filter/converterremoveoverlap"
	"github.com/Shougo/goda-cmp-ext/ext/filter/convertertruncateabbr"
	"github.com/Shougo/goda-cmp-ext/ext/filter/matcherhead"
	"github.com/Shougo/goda-cmp-ext/ext/filter/matcherlength"
	"github.com/Shougo/goda-cmp-ext/ext/filter/matcherprefix"
	"github.com/Shougo/goda-cmp-ext/ext/filter/sorterhead"
	"github.com/Shougo/goda-cmp-ext/ext/filter/sorterlength"
	"github.com/Shougo/goda-cmp-ext/ext/filter/sorterrank"
	"github.com/Shougo/goda-cmp-ext/ext/filter/sortertext"
	"github.com/Shougo/goda-cmp.vim/cmp"
	"go.ymotongpoo.com/pbt"
)

// fullwidth is the full-width forms (ＡＢＣ, ！) and the ideographic space.
var fullwidth = &unicode.RangeTable{R16: []unicode.Range16{
	{Lo: 0x3000, Hi: 0x3000, Stride: 1},
	{Lo: 0xff01, Hi: 0xff60, Stride: 1},
}}

// ascii is the letters and digits, upper and lower case, and "_".
var ascii = &unicode.RangeTable{R16: []unicode.Range16{
	{Lo: '0', Hi: '9', Stride: 1},
	{Lo: 'A', Hi: 'Z', Stride: 1},
	{Lo: '_', Hi: '_', Stride: 1},
	{Lo: 'a', Hi: 'z', Stride: 1},
}}

// text is a word of a candidate: mostly ASCII from a small alphabet (so
// that words share their heads), Japanese, full-width forms, letters whose
// cases are not one to one (Σσς, the Kelvin sign, İı) and the rest of
// Unicode.
func text() pbt.Gen[string] {
	return pbt.StringOfN(pbt.Frequency(
		pbt.W(6, pbt.SampledFrom([]rune("aAbB_1"))),
		pbt.W(3, pbt.RuneIn(ascii)),
		pbt.W(3, pbt.SampledFrom([]rune("あいアイ日本ーｱ"))),
		pbt.W(2, pbt.RuneIn(unicode.Hiragana, unicode.Katakana, unicode.Han)),
		pbt.W(2, pbt.RuneIn(fullwidth)),
		pbt.W(1, pbt.SampledFrom([]rune("ΣσςK\u212akİıiI"))),
		pbt.W(1, pbt.Rune()),
	), 0, 8)
}

// itemGen derives the candidates from cmp.Item (pbt.Make): every string
// field is a text, UserData stays nil.
var itemGen = pbt.Make[cmp.Item](
	pbt.WithType(text()),
	pbt.WithField[cmp.Item]("UserData", pbt.Just[any](nil)),
	pbt.WithField[cmp.Item]("Dup", pbt.IntRange(0, 1)),
)

type input struct {
	Items []cmp.Item
	Typed string
}

// inputGen is up to 30 candidates and what is typed: often the head of the
// text of one candidate, so that matchers keep some.
var inputGen = pbt.Bind(pbt.SliceOfN(itemGen, 0, 30), func(items []cmp.Item) pbt.Gen[input] {
	typed := text()
	if len(items) > 0 {
		head := pbt.Bind(pbt.IntRange(0, len(items)-1), func(i int) pbt.Gen[string] {
			r := []rune(items[i].Filter())
			return pbt.Map(pbt.IntRange(0, len(r)), func(n int) string { return string(r[:n]) })
		})
		typed = pbt.Frequency(pbt.W(3, head), pbt.W(1, text()))
	}
	return pbt.Map(typed, func(s string) input { return input{items, s} })
})

type kind int

const (
	matcher kind = iota
	sorter
	converter
)

// filters are the filters of goda-cmp-ext that run without the editor, made
// afresh for each call (sorterrank keeps a cache).
var filters = []struct {
	name string
	kind kind
	make func() cmp.Filter
}{
	{"matcherhead", matcher, func() cmp.Filter { return matcherhead.New(matcherhead.Params{}) }},
	{"matcherhead caseSensitive", matcher, func() cmp.Filter { return matcherhead.New(matcherhead.Params{CaseSensitive: true}) }},
	{"matcherprefix", matcher, func() cmp.Filter { return matcherprefix.New(matcherprefix.Params{}) }},
	{"matcherprefix 2", matcher, func() cmp.Filter { return matcherprefix.New(matcherprefix.Params{PrefixLength: new(2)}) }},
	{"matcherlength", matcher, matcherlength.New},
	{"sorterhead", sorter, sorterhead.New},
	{"sorterlength", sorter, sorterlength.New},
	{"sorterrank", sorter, sorterrank.New},
	{"sortertext", sorter, sortertext.New},
	{"converterremoveoverlap", converter, converterremoveoverlap.New},
	{"convertertruncateabbr", converter, func() cmp.Filter { return convertertruncateabbr.New(convertertruncateabbr.Params{MaxWidth: 5}) }},
}

func run(t *pbt.T, f cmp.Filter, in input, ignoreCase bool) []cmp.Item {
	t.Helper()
	c := &cmp.Context{Bufnr: 1, Lnum: 1, Input: in.Typed, NextInput: "a)", Mode: "i"}
	out, err := f.Filter(context.Background(), cmp.FilterInput{
		Context: c, Complete: in.Typed, Items: in.Items, IgnoreCase: ignoreCase,
	})
	if err != nil {
		t.Fatalf("%s: %v", f.Name(), err)
	}
	return out
}

// subsequence reports whether sub is items with some left out, in the same
// order.
func subsequence(sub, items []cmp.Item) bool {
	i := 0
	for _, it := range items {
		if i < len(sub) && reflect.DeepEqual(sub[i], it) {
			i++
		}
	}
	return i == len(sub)
}

// permutation reports whether a and b hold the same items.
func permutation(a, b []cmp.Item) bool {
	if len(a) != len(b) {
		return false
	}
	used := make([]bool, len(b))
	for _, x := range a {
		found := false
		for j, y := range b {
			if !used[j] && reflect.DeepEqual(x, y) {
				used[j], found = true, true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func words(items []cmp.Item) []string {
	w := make([]string, len(items))
	for i, it := range items {
		w[i] = it.Word
	}
	return w
}

// Every filter: the result is made of the candidates (a matcher keeps some
// in their order, a sorter reorders them all, a converter keeps their
// number), the same input gives the same result, and the input is left as
// it was.
func TestPBTFilters(t *testing.T) {
	for _, f := range filters {
		t.Run(f.name, func(t *testing.T) {
			pbt.Check(t, func(t *pbt.T) {
				in := inputGen.Draw(t, "input")
				ignoreCase := pbt.Bool().Draw(t, "ignoreCase")
				orig := slices.Clone(in.Items)
				out := run(t, f.make(), in, ignoreCase)
				t.Classify(len(out) > 0 && len(out) < len(in.Items), "some dropped, some kept")
				if !reflect.DeepEqual(in.Items, orig) {
					t.Fatalf("the input was modified:\n got %#v\nwant %#v", in.Items, orig)
				}
				switch f.kind {
				case matcher:
					if !subsequence(out, in.Items) {
						t.Fatalf("not a part of the candidates in their order:\n out %q\n  in %q", words(out), words(in.Items))
					}
				case sorter:
					if !permutation(out, in.Items) {
						t.Fatalf("not the candidates reordered:\n out %q\n  in %q", words(out), words(in.Items))
					}
				case converter:
					if len(out) != len(in.Items) {
						t.Fatalf("%d candidates for %d", len(out), len(in.Items))
					}
				}
				if again := run(t, f.make(), in, ignoreCase); !reflect.DeepEqual(again, out) {
					t.Fatalf("another result for the same input:\n first %q\nsecond %q", words(out), words(again))
				}
			})
		})
	}
}

// Typing one more character keeps the same candidates or fewer: what a
// matcher keeps for "ab" it kept for "a" too.
func TestPBTMatchersNarrow(t *testing.T) {
	for _, f := range filters {
		if f.kind != matcher {
			continue
		}
		t.Run(f.name, func(t *testing.T) {
			pbt.Check(t, func(t *pbt.T) {
				in := inputGen.Draw(t, "input")
				more := text().Draw(t, "more")
				ignoreCase := pbt.Bool().Draw(t, "ignoreCase")
				short := run(t, f.make(), in, ignoreCase)
				long := run(t, f.make(), input{in.Items, in.Typed + more}, ignoreCase)
				t.Classify(len(long) > 0, "kept some")
				if !subsequence(long, short) {
					t.Fatalf("%q keeps %q, %q only %q", in.Typed+more, words(long), in.Typed, words(short))
				}
			})
		})
	}
}

// matcherhead keeps the candidates that start with what is typed, the case
// ignored when nothing typed is upper case.
func TestPBTMatcherHead(t *testing.T) {
	pbt.Check(t, func(t *pbt.T) {
		in := inputGen.Draw(t, "input")
		out := run(t, matcherhead.New(matcherhead.Params{}), in, false)
		smart := strings.ContainsFunc(in.Typed, unicode.IsUpper)
		t.Classify(smart, "upper case typed")
		var want []cmp.Item
		for _, it := range in.Items {
			w := it.Filter()
			if strings.HasPrefix(w, in.Typed) || !smart && strings.EqualFold(firstRunes(w, utf8.RuneCountInString(in.Typed)), in.Typed) {
				want = append(want, it)
			}
		}
		if !reflect.DeepEqual(words(out), words(want)) {
			t.Fatalf("%q keeps %q, want %q", in.Typed, words(out), words(want))
		}
	})
}

func firstRunes(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}

// The sorters order by what they say: sorterlength by the number of
// characters of the word, sortertext by Item.Sort; both keep the order of
// equal ones.
func TestPBTSortersOrder(t *testing.T) {
	cases := []struct {
		name string
		f    cmp.Filter
		key  func(cmp.Item) string
		cmp  func(a, b cmp.Item) int
	}{
		{"sorterlength", sorterlength.New(), nil, func(a, b cmp.Item) int {
			return utf8.RuneCountInString(a.Word) - utf8.RuneCountInString(b.Word)
		}},
		{"sortertext", sortertext.New(), nil, func(a, b cmp.Item) int { return strings.Compare(a.Sort(), b.Sort()) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pbt.Check(t, func(t *pbt.T) {
				in := inputGen.Draw(t, "input")
				out := run(t, c.f, in, false)
				want := slices.Clone(in.Items)
				slices.SortStableFunc(want, c.cmp)
				if !reflect.DeepEqual(out, want) {
					t.Fatalf("order:\n got %q\nwant %q", words(out), words(want))
				}
			})
		})
	}
}

// convertertruncateabbr leaves no label longer than maxWidth characters,
// and leaves the shorter ones alone.
func TestPBTTruncateAbbr(t *testing.T) {
	pbt.Check(t, func(t *pbt.T) {
		in := inputGen.Draw(t, "input")
		width := pbt.IntRange(2, 8).Draw(t, "maxWidth")
		out := run(t, convertertruncateabbr.New(convertertruncateabbr.Params{MaxWidth: width}), in, false)
		truncated := false
		for i, it := range out {
			n := utf8.RuneCountInString(it.Display())
			truncated = truncated || in.Items[i].Display() != it.Display()
			if n > width {
				t.Fatalf("%q is %d characters, maxWidth %d", it.Display(), n, width)
			}
			if utf8.RuneCountInString(in.Items[i].Display()) <= width && it != in.Items[i] {
				t.Fatalf("%q was changed into %q", in.Items[i].Display(), it.Display())
			}
		}
		t.Classify(truncated, "truncated")
	})
}
