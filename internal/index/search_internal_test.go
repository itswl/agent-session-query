package index

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/itswl/agent-session-query/internal/model"
	"github.com/itswl/agent-session-query/internal/sources"
	"github.com/itswl/agent-session-query/internal/transcript"
)

// choices saturates past maxChoices instead of overflowing into a hang or a wrong small
// number, and is exact at and below it.
func TestChoicesDoesNotOverflow(t *testing.T) {
	if got := choices(62, 31); got <= maxChoices {
		t.Errorf("choices(62, 31) = %d, want > %d (and quickly)", got, maxChoices)
	}
	for _, c := range []struct{ n, k, want int }{
		{0, 0, 1}, {5, 0, 1}, {5, 2, 10}, {5, 3, 10}, {6, 2, 15}, {4, 4, 1}, {3, 5, 0},
	} {
		if got := choices(c.n, c.k); got != c.want {
			t.Errorf("choices(%d, %d) = %d, want %d", c.n, c.k, got, c.want)
		}
	}
	if got := choices(10, 3); got <= maxChoices {
		t.Errorf("choices(10, 3) = %d, want > %d", got, maxChoices)
	}
	// The window a search fetches saturates too: no Limit/Offset overflows it
	if got := searchWant(SearchOptions{Limit: int(^uint(0) >> 1), Offset: int(^uint(0) >> 1)}); got != maxSearchWant {
		t.Errorf("searchWant(huge) = %d, want %d", got, maxSearchWant)
	}
	if o := normalizeSearch(SearchOptions{Offset: -3}); o.Offset != 0 || o.Limit != 20 || o.PerSession != 3 {
		t.Errorf("normalizeSearch = %+v", o)
	}
}

// A negative offset is no offset, in a search as asked.
func TestSearchNegativeOffset(t *testing.T) {
	ix := openTemp(t)
	syncOf(t, ix, growing{turns: 3})
	res, err := ix.Search(context.Background(), ParseQuery("migration"), Filter{},
		SearchOptions{Limit: 2, Offset: -5, PerSession: -1})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Hits) != 2 || res.Total != 3 {
		t.Errorf("hits = %d, total = %d; want 2 of 3", len(res.Hits), res.Total)
	}
}

// topUpStore is two sessions: aaa, many turns saying migration over and over so they
// outrank the other session's turns, and bbb, a few turns saying it once.
type topUpStore struct{}

func (topUpStore) Location() string { return "test" }
func (topUpStore) Exists() bool     { return true }
func (topUpStore) Scan(context.Context) ([]sources.Ref, error) {
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	return []sources.Ref{
		{Key: "a", Stamp: "1", ModTime: at},
		{Key: "b", Stamp: "1", ModTime: at},
	}, nil
}
func (topUpStore) Read(_ context.Context, ref sources.Ref, w *transcript.Writer) error {
	turns, word := 3, "migration"
	if ref.Key == "a" {
		w.S.ID, turns, word = "aaa", 400, strings.Repeat("migration ", 20)
	} else {
		w.S.ID = "bbb"
	}
	w.S.Title = "top up"
	base := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	for i := 1; i <= turns; i++ {
		at := base.Add(time.Duration(i) * time.Minute)
		id := fmt.Sprint(i)
		w.Add(transcript.Message{Role: transcript.User, At: at, Blocks: []transcript.Block{transcript.TextOf(word + "step " + id)}})
		w.Add(transcript.Message{Role: transcript.Assistant, At: at.Add(time.Second), Response: "r" + id, Model: "m",
			Usage: &model.Usage{Input: 1}, Blocks: []transcript.Block{transcript.TextOf("done " + id)}})
	}
	return nil
}

// PerSession can leave a page with one session's single turn while another session's
// turns rank past the first window: the search fetches a wider window until the page
// fills or the matches run out.
func TestSearchTopsUpPastPerSessionSurplus(t *testing.T) {
	ix := openTemp(t)
	if _, err := ix.Sync(context.Background(),
		[]Store{{Name: "test", Spec: sources.Spec{Name: "test", Reads: 1}, Source: topUpStore{}}},
		SyncOptions{Force: true}); err != nil {
		t.Fatal(err)
	}
	res, err := ix.Search(context.Background(), ParseQuery("migration"), Filter{},
		SearchOptions{Limit: 10, PerSession: 1})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 403 {
		t.Fatalf("total = %d, want 403", res.Total)
	}
	seen := map[string]bool{}
	for _, h := range res.Hits {
		seen[h.Session.ID] = true
	}
	if len(res.Hits) != 2 || !seen["aaa"] || !seen["bbb"] {
		t.Errorf("hits = %d (%v), want one turn of each session", len(res.Hits), seen)
	}
}

// A read that fails torn partway through must not advance the session's stamp to the
// torn fingerprint — the next sync would never read the rest — and must not delete the
// turns it never reached.
func TestTornReadKeepsStampAndUnreachedTurns(t *testing.T) {
	ix := openTemp(t)
	syncOf(t, ix, growing{turns: 3})

	syncOf(t, ix, growing{turns: 4, failAfter: 1})

	var stamp string
	var turns int
	if err := ix.ro.QueryRowContext(context.Background(),
		`SELECT stamp, turns FROM sessions`).Scan(&stamp, &turns); err != nil {
		t.Fatal(err)
	}
	if stamp != "3 0" {
		t.Errorf("stamp after torn read = %q, want the prior %q", stamp, "3 0")
	}
	var held int
	if err := ix.ro.QueryRowContext(context.Background(), `SELECT count(*) FROM turns`).Scan(&held); err != nil {
		t.Fatal(err)
	}
	if held != 3 {
		t.Errorf("turns held after torn read = %d, want the 3 already read", held)
	}

	// The next whole read is taken (the stamp never advanced) and completes the session
	syncOf(t, ix, growing{turns: 4})
	if err := ix.ro.QueryRowContext(context.Background(),
		`SELECT stamp FROM sessions`).Scan(&stamp); err != nil {
		t.Fatal(err)
	}
	if stamp != "4 0" {
		t.Errorf("stamp after whole read = %q, want %q", stamp, "4 0")
	}
	if err := ix.ro.QueryRowContext(context.Background(), `SELECT count(*) FROM turns`).Scan(&held); err != nil {
		t.Fatal(err)
	}
	if held != 4 {
		t.Errorf("turns held after whole read = %d, want 4", held)
	}
}

// segment over a long run of combining marks is one forward pass, marks on a word kept
// and marks beginning no word left out — the result the look-back made, without the
// quadratic scan.
func TestSegmentLongMarkRun(t *testing.T) {
	onWord := "a" + strings.Repeat("́", 100_000)
	if got := segment(onWord); got != onWord {
		t.Errorf("marks on a word changed: %d bytes in, %d out", len(onWord), len(got))
	}
	afterSpace := "a " + strings.Repeat("́", 1_000) + "b"
	if got := segment(afterSpace); got != "a b" {
		t.Errorf("marks after a space = %q, want %q", got, "a b")
	}
	atStart := strings.Repeat("́", 100) + "ab"
	if got := segment(atStart); got != "ab" {
		t.Errorf("leading marks = %q, want %q", got, "ab")
	}
}
