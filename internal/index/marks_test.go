package index_test

import (
	"context"
	"database/sql"
	"reflect"
	"strings"
	"testing"

	"github.com/itswl/agent-session-query/internal/app"
	"github.com/itswl/agent-session-query/internal/fixture"
	"github.com/itswl/agent-session-query/internal/index"
)

// A word of a script whose vowel signs are combining marks is found as the word it is. The
// words table reads किताब whole, as a query does, and कम (few) does not find काम (work):
// before, both came apart into their consonants, and so did every word around them. The
// other scripts read as they did: a spaceless one by its characters, and an accent written
// after its letter as the letter.
func TestWordsOfScriptsWithCombiningMarks(t *testing.T) {
	h := fixture.Write(t)
	const id = "aa0a0000-0000-4000-8000-00000000000a"
	// Each word is spelled once, and a query is spelled as the word it looks for
	const (
		kitab    = "किताब"    // Devanagari: a book
		kam      = "कम"       // … few
		kaam     = "काम"      // … work: the same consonants, a vowel sign between
		pustaken = "पुस्तकें" // … books
		bangla   = "বাংলা"    // Bengali
		kom      = "কম"       // Bengali: few, where Devanagari says kam
		khnha    = "ค้นหา"    // Thai: to search
	)
	writeSession(t, h, id, "Find the book", []turnSaid{
		{ask: "किताब कहाँ है", output: kam + " मिला: 3 " + pustaken, reply: "घर में है।"},
		{ask: "काम कैसा चल रहा है", output: "যা করেছি তার সারাংশ: " + bangla, reply: "ঠিক চলছে"},
		{ask: "หนังสืออยู่ที่ไหน", output: "ช่วย" + khnha + "ไฟล์นี้ 本を見つけた", reply: "ภาษาไทยก็ได้"},
		// An accent written after its letter, and a voiced kana in two characters
		{ask: "cafe\u0301 au lait", output: "\u304b\u3099\u304d\u304f\u3051\u3053", reply: "ครับ"},
	})
	cfg := h.Config(t)
	a, err := app.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := a.Sync(ctx, index.SyncOptions{}); err != nil {
		a.Close()
		t.Fatal(err)
	}
	f := filter(a)
	for _, c := range []struct {
		query string
		hits  []string
	}{
		{kitab, []string{"aa0a0000#1"}},
		{kam, []string{"aa0a0000#1"}},
		{`"कम"`, []string{"aa0a0000#1"}},
		{kaam, []string{"aa0a0000#2"}},
		{`"काम"`, []string{"aa0a0000#2"}},
		{kam + " -" + pustaken, nil},
		{"घर में", []string{"aa0a0000#1"}},
		{bangla, []string{"aa0a0000#2"}},
		{kom, nil},
		// A script written without spaces, by its characters
		{khnha, []string{"aa0a0000#3"}},
		{"ช่วย" + khnha, []string{"aa0a0000#3"}},
		{"หนังสือ", []string{"aa0a0000#3"}},
		{"ภาษาไทย", []string{"aa0a0000#3"}},
		{"本を", []string{"aa0a0000#3"}},
		{"\u304b\u3099\u304d", []string{"aa0a0000#4"}}, // the kana as written, in two characters
		// An accent after its letter, and the same word with the letter it makes
		{"caf\u00e9", []string{"aa0a0000#4"}},  // the accent with its letter, as one character
		{"cafe\u0301", []string{"aa0a0000#4"}}, // … and after it, as it was written
		{"cafe\u0301 au lait", []string{"aa0a0000#4"}},
	} {
		res, err := a.Index.Search(ctx, index.ParseQuery(c.query), f, index.SearchOptions{PerSession: -1})
		if names := hitNames(res); err != nil || !reflect.DeepEqual(names, c.hits) || res.Partial != nil {
			t.Errorf("%s = %q, partial %+v, %v; want %q", c.query, names, res.Partial, err, c.hits)
		}
	}
	res, _ := a.Index.Search(ctx, index.ParseQuery(kam), f, index.SearchOptions{PerSession: -1})
	if len(res.Hits) != 1 || len(res.Hits[0].Matches) == 0 {
		t.Fatalf("%s = %+v", kam, res.Hits)
	}
	if m := res.Hits[0].Matches[0]; m.Part != "output" || !strings.Contains(m.Snippet, kam+" मिला") || strings.Contains(m.Snippet, kaam) {
		t.Errorf("match = %+v: the snippet is cut around the word as it was said", m)
	}

	// An index whose words table an earlier asq made — with every word of these scripts in
	// pieces — has it made anew when it is opened, and the next sync writes the words again
	// from what the index holds: no transcript is read for it
	a.Close()
	db, err := sql.Open("sqlite", cfg.IndexPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`DROP TABLE words`,
		`CREATE VIRTUAL TABLE words USING fts5 (ask, reply, thinking, tool, output, title, content = '', contentless_delete = 1, tokenize = "unicode61 remove_diacritics 2")`,
		`UPDATE meta SET value = '2' WHERE key = 'words'`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	db.Close()
	a, err = app.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if synced, err := a.Sync(ctx, index.SyncOptions{}); err != nil || synced.Read != 0 {
		t.Fatalf("the sync after = %+v, %v", synced, err)
	}
	for query, want := range map[string]int{kam: 1, kaam: 1, `"कम"`: 1, kitab + " घर": 1, bangla: 1, "rotating": 1} {
		if got, _ := a.Index.Search(ctx, index.ParseQuery(query), f, index.SearchOptions{PerSession: -1}); got.Total != want {
			t.Errorf("%s after the words were made anew: %d turns, want %d", query, got.Total, want)
		}
	}
}

// A turn found by a word without the marks its Latin letters were said with, or with marks
// they were said without, is shown where the word is: the line and the step, as for any
// other — the words table reads café as cafe, and so does what finds the place.
func TestAWordFoundWithoutItsMarksIsShownWhereItIs(t *testing.T) {
	h := fixture.Write(t)
	const id = "acce0000-0000-4000-8000-00000000000c"
	writeSession(t, h, id, "Check the menus", []turnSaid{
		{ask: "run the check", output: "a beta gamma delta Error: the Café menu was not found in the résumé folder. epsilon zeta", reply: "done"},
		{ask: "and the other one", output: "the cafe menu is in the resume folder", reply: "found it"},
	})
	a := openSynced(t, h)
	f := filter(a)
	for _, c := range []struct {
		query, hit, word string
	}{
		{"cafe", "acce0000#1", "Café"},
		{"resume", "acce0000#1", "résumé"},
		{`"resume folder"`, "acce0000#1", "résumé folder"},
		{"café", "acce0000#2", "cafe"},
		{"résumé", "acce0000#2", "resume"},
	} {
		res, err := a.Index.Search(t.Context(), index.ParseQuery(c.query), f, index.SearchOptions{PerSession: -1})
		if err != nil {
			t.Fatal(err)
		}
		var hit *index.Hit
		for i := range res.Hits {
			if hitNames(index.SearchResult{Hits: res.Hits[i : i+1]})[0] == c.hit {
				hit = &res.Hits[i]
			}
		}
		if res.Total != 2 || hit == nil {
			t.Fatalf("%s = %q, %d turns; want both, %s among them", c.query, hitNames(res), res.Total, c.hit)
		}
		if len(hit.Matches) != 1 {
			t.Fatalf("%s: %s has matches %+v; want the output's line", c.query, c.hit, hit.Matches)
		}
		if m := hit.Matches[0]; m.Part != "output" || m.Seq == 0 || m.Word != c.word || !strings.Contains(m.Snippet, c.word) {
			t.Errorf("%s: %s's match = %+v; want the output's step, cut around %q", c.query, c.hit, m, c.word)
		}
	}
}
