package index

import (
	"database/sql"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// The program takes off a Latin letter's marks as the words table does, to the character:
// every character of the Basic Multilingual Plane is given to the table between two letters,
// and the word it makes of them is the word the program makes, but for case. A character the
// table reads as no part of a word is one the program does not change.
func TestBareIsAsTheWordsTableReadsIt(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, q := range []string{wordsTable, `CREATE VIRTUAL TABLE seen USING fts5vocab(words, instance)`} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	add, err := tx.Prepare(`INSERT INTO words (rowid, ask) VALUES (?, ?)`)
	if err != nil {
		t.Fatal(err)
	}
	for r := rune(0x80); r <= 0xFFFF; r++ {
		if utf8.ValidRune(r) {
			if _, err := add.Exec(int64(r), "x"+string(r)+"q"); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	words := map[rune][]string{}
	rows, err := db.Query(`SELECT doc, term FROM seen ORDER BY doc, offset`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var doc int64
		var term string
		if err := rows.Scan(&doc, &term); err != nil {
			t.Fatal(err)
		}
		words[rune(doc)] = append(words[rune(doc)], term)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(words) == 0 {
		t.Fatal("the words table read no word")
	}
	for r := rune(0x80); r <= 0xFFFF; r++ {
		if !utf8.ValidRune(r) {
			continue
		}
		mine, _ := folded("x" + string(r) + "q")
		switch got := words[r]; {
		case len(got) == 1:
			if !strings.EqualFold(got[0], mine) {
				t.Errorf("U+%04X %q: the words table reads %q, the program %q", r, string(r), got[0], mine)
			}
		case bare(r) != unicode.ToLower(r):
			t.Errorf("U+%04X %q: the words table reads %q, apart; the program changes it to %q", r, string(r), got, string(bare(r)))
		}
	}
}

// A needle is found in text as the words table found the turn: with the marks off the
// Latin letters of either — cafe in Café, café in cafe, and an accent written after its
// letter as part of the word found. The form found is said, for a page to mark, and the
// span is the text's own.
func TestANeedleIsFoundWithoutItsMarks(t *testing.T) {
	for _, c := range []struct {
		query, text, word string
	}{
		{"cafe", "Error: the Café menu was not found", "Café"},
		{"café", "the cafe menu", "cafe"},
		{"resume", "in the résumé folder", "résumé"},
		{"resume", "résumés", "résumé"}, // a word searched for alone begins others
		{`"resume folder"`, "in the Résumé folder.", "Résumé folder"},
		{`"cafe"`, "a cafe\u0301 au lait", "cafe\u0301"}, // the accent written after its letter
		{"naïve", "naive bayes", "naive"},
		{"Ångström", "1 angstrom = 0.1 nm", "angstrom"},
		{`"tieng viet"`, "Tiếng Việt", "Tiếng Việt"},
		{"zurich", "Zürich, Zuerich", "Zürich"},
		{"привет", "приве\u0301т", "приве\u0301т"}, // the mark is taken off whatever letter it follows
	} {
		ns := ParseQuery(c.query).needles()
		if len(ns) != 1 {
			t.Fatalf("%s: %d needles", c.query, len(ns))
		}
		at, size, word := ns[0].find(c.text)
		if at < 0 || word != c.word || c.text[at:at+size] != word {
			t.Errorf("%s in %q = %d, %d, %q; want %q", c.query, c.text, at, size, word, c.word)
		}
	}
	// A word as typed is found as before, with no other form to tell of
	for _, c := range []struct{ query, text string }{
		{"café", "le Café"},
		{"CAFÉ", "le café"},
		{"cafe", "cafe"},
	} {
		if at, _, word := ParseQuery(c.query).needles()[0].find(c.text); at < 0 || word != "" {
			t.Errorf("%s in %q = %d, %q; want it found as typed", c.query, c.text, at, word)
		}
	}
	// … and nothing the words table would not have found
	for _, c := range []struct{ query, text string }{
		{"cafe", "a caffè"},
		{`"resume"`, "résumés"}, // a quoted word whole
		{"ø", "o"},              // a letter the table does not take apart
		{"ёлка", "елка"},        // nor one of another script
	} {
		if at, size, word := ParseQuery(c.query).needles()[0].find(c.text); at >= 0 {
			t.Errorf("%s in %q = %d, %d, %q; want none", c.query, c.text, at, size, word)
		}
	}
}
