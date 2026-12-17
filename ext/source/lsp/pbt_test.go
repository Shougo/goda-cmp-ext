package lsp

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"go.ymotongpoo.com/pbt"
)

// encodings are the position encodings a server may choose.
var encodings = []string{encUTF8, encUTF16, encUTF32}

// astral is characters out of the BMP: 4 bytes in UTF-8, a surrogate pair
// in UTF-16 (emoji, CJK Extension B).
var astral = &unicode.RangeTable{R32: []unicode.Range32{
	{Lo: 0x1f300, Hi: 0x1f64f, Stride: 1},
	{Lo: 0x20000, Hi: 0x2a6df, Stride: 1},
}}

// lineGen is a line of a buffer: ASCII, Japanese (3 bytes) and characters
// out of the BMP (4 bytes), always valid UTF-8 as Vim sends it.
var lineGen = pbt.StringOfN(pbt.Frequency(
	pbt.W(4, pbt.SampledFrom([]rune("ab (_."))),
	pbt.W(3, pbt.SampledFrom([]rune("あ日本ー"))),
	pbt.W(2, pbt.RuneIn(unicode.Hiragana, unicode.Katakana, unicode.Han)),
	pbt.W(3, pbt.SampledFrom([]rune("😀🎉𠮷"))),
	pbt.W(2, pbt.RuneIn(astral)),
), 0, 12)

// boundaries is the byte offsets of the starts of the characters of line,
// and len(line).
func boundaries(line string) []int {
	var b []int
	for i := range line {
		b = append(b, i)
	}
	return append(b, len(line))
}

// byteOffset is the inverse of units: the position of a character boundary
// in a server's units converts back to the same byte offset.
func TestPBTByteOffsetUnits(t *testing.T) {
	for _, enc := range encodings {
		t.Run(enc, func(t *testing.T) {
			pbt.Check(t, func(t *pbt.T) {
				line := lineGen.Draw(t, "line")
				bs := boundaries(line)
				k := bs[pbt.IntRange(0, len(bs)-1).Draw(t, "boundary")]
				u := units(line[:k], enc)
				if got := byteOffset(line, u, enc); got != k {
					t.Fatalf("byteOffset(%q, %d) = %d, want %d", line, u, got, k)
				}
			})
		})
	}
}

// byteOffset clamps any character offset, even a negative one or one past
// the line, to a character boundary of the line.
func TestPBTByteOffsetRange(t *testing.T) {
	for _, enc := range encodings {
		t.Run(enc, func(t *testing.T) {
			pbt.Check(t, func(t *pbt.T) {
				line := lineGen.Draw(t, "line")
				n := units(line, enc)
				char := pbt.Frequency(
					pbt.W(6, pbt.IntRange(-2, n+2)),
					pbt.W(1, pbt.Int()),
				).Draw(t, "char")
				t.Classify(char < 0, "negative")
				t.Classify(char > n, "past the line")
				b := byteOffset(line, char, enc)
				if b < 0 || b > len(line) {
					t.Fatalf("byteOffset(%q, %d) = %d, out of 0..%d", line, char, b, len(line))
				}
				if b < len(line) && !utf8.RuneStart(line[b]) {
					t.Fatalf("byteOffset(%q, %d) = %d, inside a character", line, char, b)
				}
			})
		})
	}
}

// snippetGen is text heavy in the characters of the snippet syntax, so that
// tab stops, placeholders, choices and escapes, whole or cut, come up.
var snippetGen = pbt.StringOfN(pbt.Frequency(
	pbt.W(6, pbt.SampledFrom([]rune(`${}:|,\`))),
	pbt.W(3, pbt.SampledFrom([]rune("01_aZ "))),
	pbt.W(1, pbt.SampledFrom([]rune("あ😀"))),
	pbt.W(1, pbt.Rune()),
), 0, 16)

// stripSnippet takes any text, broken snippets included, without a panic.
func TestPBTStripSnippetAny(t *testing.T) {
	pbt.Check(t, func(t *pbt.T) {
		s := snippetGen.Draw(t, "s")
		_ = stripSnippet(s)
	})
}

// plain reports whether s has no snippet syntax: no "$" before a digit or
// "{" (a tab stop, a placeholder, a choice or a variable) and no "\" before
// "$", "}" or "\" (an escape). Other "$" and "\" are literal in the LSP
// snippet grammar.
func plain(s string) bool {
	for i := 0; i+1 < len(s); i++ {
		switch {
		case s[i] == '$' && (isDigit(s[i+1]) || s[i+1] == '{'):
			return false
		case s[i] == '\\' && strings.IndexByte(`$}\`, s[i+1]) >= 0:
			return false
		}
	}
	return true
}

// stripSnippet leaves text without snippet syntax as it is.
func TestPBTStripSnippetPlain(t *testing.T) {
	pbt.Check(t, func(t *pbt.T) {
		s := snippetGen.Draw(t, "s")
		t.Assume(plain(s))
		t.Classify(strings.ContainsAny(s, `$\`), `with "$" or "\"`)
		if got := stripSnippet(s); got != s {
			t.Fatalf("stripSnippet(%q) = %q", s, got)
		}
	})
}

// escapeChoice escapes an option of a choice: a backslash before "$", "}",
// "\\", "," and "|".
func escapeChoice(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune(`$}\,|`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// A choice, its options escaped, gives its first option.
func TestPBTStripSnippetChoice(t *testing.T) {
	pbt.Check(t, func(t *pbt.T) {
		opts := pbt.SliceOfN(snippetGen, 1, 4).Draw(t, "options")
		esc := make([]string, len(opts))
		for i, o := range opts {
			esc[i] = escapeChoice(o)
		}
		s := "${1|" + strings.Join(esc, ",") + "|}"
		t.Classify(strings.ContainsAny(opts[0], `,|\`), `"," "|" or "\" in the first`)
		if got := stripSnippet(s); got != opts[0] {
			t.Fatalf("stripSnippet(%q) = %q, want %q", s, got, opts[0])
		}
	})
}
