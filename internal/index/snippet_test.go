package index

import (
	"strings"
	"testing"
)

// A snippet's window opens and closes where the bytes around a match fall, and is held to
// its radius in characters: any of the three may fall inside a character written with
// several. What is left of such a character at the start is left out, and at the end the
// whole character is, so that a snippet reads "…👍🏽👍🏽…OKlighthouse" and not
// "…🏽👍🏽👍🏽…" — a skin tone on its own.
func TestASnippetKeepsACharacterWhole(t *testing.T) {
	const thumbs = "\U0001F44D\U0001F3FD"
	const needle = "lighthouse"
	marked := "\u0430\u0306" // a letter and its mark, two bytes each
	for _, c := range []struct {
		text, want string
		why        string
	}{
		{"x" + strings.Repeat(thumbs, 40) + "OK" + needle, "…" + strings.Repeat(thumbs, 33) + "OK" + needle,
			"the window opens on a skin tone"},
		{needle + " xx" + strings.Repeat(thumbs, 60) + " end", needle + " xx" + strings.Repeat(thumbs, 33) + "…",
			"… and closes inside a thumb"},
		{needle + " " + strings.Repeat(marked, 60) + " end", needle + " " + strings.Repeat(marked, 45) + "…",
			"… and the radius falls between a letter and its mark"},
	} {
		at := strings.Index(c.text, needle)
		if got := snippet(c.text, at, len(needle)); got != c.want {
			t.Errorf("%s: snippet = %q, want %q", c.why, got, c.want)
		}
	}
	// The end of an output, where a failed command says why
	if got := tailPreview(strings.Repeat("किताब", 40), 4); got != "…ताब" {
		t.Errorf("tailPreview = %q", got)
	}
}
