package txt

import (
	"strings"
	"testing"
)

// A character may be written with several — a letter and its vowel signs, an accent written
// after its letter, an emoji and its skin tone, two emoji and the joiner between them — and
// no cut leaves a bare letter before the mark that says something was left out, nor a
// detached mark after it.
func TestACutKeepsACharacterWhole(t *testing.T) {
	const (
		kitab  = "किताब" // Devanagari: a word of three characters, the first two written with two
		thumbs = "\U0001F44D\U0001F3FD\U0001F44D\U0001F3FD"
		thumb  = "\U0001F44D\U0001F3FD"
		family = "\U0001F468\u200D\U0001F469\u200D\U0001F466"
		decaf  = "cafe\u0301 au lait"
	)
	for _, c := range []struct {
		s     string
		limit int
		want  string
	}{
		{kitab, 1, "…"}, // the first character whole, or nothing: never its letter alone
		{kitab, 2, "कि…"},
		{kitab, 3, "कि…"}, // the second character is left whole to the …
		{kitab, 4, "किता…"},
		{kitab, 5, kitab},
		{kitab, 9, kitab},
		{thumbs, 1, "…"},
		{thumbs, 2, thumb + "…"},
		{thumbs, 3, thumb + "…"},
		{family + " ok", 1, "…"},
		{family + " ok", 2, "…"},
		{family + " ok", 5, family + "…"}, // the family is five characters
		{decaf, 4, "caf…"},
		{decaf, 5, "cafe\u0301…"},
		{"ค้นหา", 1, "…"},
		{"ค้นหา", 2, "ค้…"},
		{"ค้นหา", 3, "ค้น…"},
		{"\U0001F44D ok", 1, "\U0001F44D…"}, // an emoji is one character, of four bytes
		{"…", 1, "…"},
		{"abcdef", 3, "abc…"},
		{"ab", 3, "ab"},
		{"", 3, ""},
	} {
		if got := Truncate(c.s, c.limit, "…"); got != c.want {
			t.Errorf("Truncate(%q, %d) = %q, want %q", c.s, c.limit, got, c.want)
		}
	}
	for _, c := range []struct {
		s    string
		n    int
		want string
	}{
		{"किताब घर में है", 6, "किताब …"}, // at a space, as before
		{"किताबघर", 3, "कि …"},            // inside a word: before a character
		{strings.Repeat(thumbs, 2) + " ok", 3, thumb + " …"},
		{family + " ok", 2, " …"},
		{"the quick brown fox jumps over the lazy dog", 20, "the quick brown fox …"},
		{"abcdefghijklmnopqrstuvwxyz", 10, "abcdefghij …"},
	} {
		if got := Cap(c.s, c.n); got != c.want {
			t.Errorf("Cap(%q, %d) = %q, want %q", c.s, c.n, got, c.want)
		}
	}
	if got := OneLine("किताब\nघर", 2); got != "कि …" {
		t.Errorf("OneLine = %q", got)
	}

	// What the cutters are made of
	runes := []rune(kitab)
	for limit, want := range map[int]int{-1: 0, 0: 0, 1: 0, 2: 2, 3: 2, 4: 4, 5: 5, 6: 5} {
		if got := Cut(runes, limit); got != want {
			t.Errorf("Cut(kitab, %d) = %d, want %d", limit, got, want)
		}
	}
	if got := Cut([]rune(family), 2); got != 0 {
		t.Errorf("Cut(family, 2) = %d: the joiners go with what they join", got)
	}
	for _, c := range []struct{ s, want string }{
		{"\u0301" + kitab, kitab},
		{"\U0001F3FD" + thumb, thumb},
		{"\U0001F3FD", ""},
		{"\u200dab", "ab"},
		{thumbs, thumbs},
		{"", ""},
		{"abc", "abc"},
	} {
		if got := string(Whole([]rune(c.s))); got != c.want {
			t.Errorf("Whole(%q) = %q, want %q", c.s, got, c.want)
		}
	}
	for _, c := range []struct {
		s    string
		at   int
		want int
	}{
		{decaf, 4, 3}, {decaf, 5, 5}, {decaf, 0, 0}, {thumbs, 4, 0}, {thumbs, 8, 8},
		{family + " ok", 7, 0}, {"abc", 2, 2}, {"abc", 3, 3},
	} {
		if got := Before(c.s, c.at); got != c.want {
			t.Errorf("Before(%q, %d) = %d, want %d", c.s, c.at, got, c.want)
		}
	}

	// Preview's budget is in bytes: the head is cut back off a character, the tail moved
	// past what goes on to the one before it
	long := "xy" + strings.Repeat(kitab, 100) + "z"
	if got, cut := Preview(long, 80); !cut || got != long[:17]+"\n… "+bytesHuman(1448-17)+" left out …\n"+long[1448:] {
		t.Errorf("Preview = %q, %v", got, cut)
	}
}
