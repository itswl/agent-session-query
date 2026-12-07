package index

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// The words table takes the marks off Latin letters (remove_diacritics 2, schema.go): café
// and cafe are one word to it, and résumé and resume, whichever of them is searched for and
// whichever was said. Where in a turn the word is, the program finds (needle.find), and it
// compares the same way: a Latin letter as the letter without its marks, and such a mark
// written after its letter as nothing. What is taken off is the table's own, character by
// character — TestBareIsAsTheWordsTableReadsIt asks SQLite for each — so that a turn found
// by its words is never one the program cannot point into.

// bareLatin is the letter each character from U+00C0 to U+024F is without its marks, as the
// words table reads it; a space for one it reads as it is.
const bareLatin = "" +
	"aaaaaa ceeeeiiii nooooo  uuuuy  " + // U+00C0
	"aaaaaa ceeeeiiii nooooo  uuuuy y" + // U+00E0
	"aaaaaaccccccccdd  eeeeeeeeeegggg" + // U+0100
	"gggghh  iiiiiiii    jjkk llllll " + // U+0120
	"   nnnnnn   oooooo  rrrrrrssssss" + // U+0140
	"sstttt  uuuuuuuuuuuuwwyyyzzzzzzs" + // U+0160
	"                                " + // U+0180
	"oo             uu               " + // U+01A0
	"             aaiioouuuuuuuuuu aa" + // U+01C0
	"      ggkkoooo  j   gg  nnaa    " + // U+01E0
	"aaaaeeeeiiiioooorrrruuuusstt  hh" + // U+0200
	"      aaeeooooooooyy            " + // U+0220
	"                " //                 U+0240

// bareLatinAdded is the same for U+1E00 to U+1EFF, Latin Extended Additional.
const bareLatinAdded = "" +
	"aabbbbbbccddddddddddeeeeeeeeeeff" + // U+1E00
	"gghhhhhhhhhhiiiikkkkkkllllllllmm" + // U+1E20
	"mmmmnnnnnnnnoooooooopppprrrrrrrr" + // U+1E40
	"ssssssssssttttttttuuuuuuuuuuvvvv" + // U+1E60
	"wwwwwwwwwwxxxxyyzzzzzzhtwy s    " + // U+1E80
	"aaaaaaaaaaaaaaaaaaaaaaaaeeeeeeee" + // U+1EA0
	"eeeeeeeeiiiioooooooooooooooooooo" + // U+1EC0
	"oooouuuuuuuuuuuuuuyyyyyyyy      " //   U+1EE0

// bare is a character as the words table compares it, in lower case: a Latin letter without
// its marks — é is e, ǖ is u — and -1 for a mark the table takes off the letter it is
// written after. Any other character is itself.
func bare(r rune) rune {
	c := byte(' ')
	switch {
	case r < 0xC0:
	case r < 0x250:
		c = bareLatin[r-0xC0]
	case r < 0x332:
		if takenOff(r) {
			return -1
		}
	case r >= 0x1E00 && r < 0x1F00:
		c = bareLatinAdded[r-0x1E00]
	case r == 0x212B: // the angstrom sign, which the table reads as Å
		c = 'a'
	}
	if c == ' ' {
		return unicode.ToLower(r)
	}
	return rune(c)
}

// takenOff reports whether r is one of the combining marks the words table takes off the
// letter before it: twenty-six of U+0300 to U+0331, the ones Latin letters are written with
// (SQLite's sqlite3Fts5UnicodeIsdiacritic, whose two masks these are).
func takenOff(r rune) bool {
	switch {
	case r < 0x300 || r > 0x331:
		return false
	case r < 0x320:
		return 0x08029FDF>>(r-0x300)&1 == 1
	}
	return 0x000361F8>>(r-0x320)&1 == 1
}

// marked reports whether s holds a character the words table reads otherwise than as it is,
// beyond its case: a Latin letter with marks, or such a mark.
func marked(s string) bool {
	for i := 0; i < len(s); {
		if s[i] < utf8.RuneSelf {
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if (r >= 0xC0 && r < 0x332 || r >= 0x1E00 && r < 0x1F00 || r == 0x212B) && bare(r) != unicode.ToLower(r) {
			return true
		}
		i += size
	}
	return false
}

// folded is text as the words table compares it — in lower case, its Latin letters bare —
// and, for each of its bytes and for its end, where in text the character it comes from
// begins: what folded holds from at to end is text[from[at]:from[end]], with the marks
// taken off its last letter.
func folded(text string) (string, []int32) {
	var b strings.Builder
	b.Grow(len(text))
	from := make([]int32, 0, len(text)+1)
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		if f := bare(r); f >= 0 {
			n := b.Len()
			b.WriteRune(f)
			for range b.Len() - n {
				from = append(from, int32(i))
			}
		}
		i += size
	}
	return b.String(), append(from, int32(len(text)))
}
