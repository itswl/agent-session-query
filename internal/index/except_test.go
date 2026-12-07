package index_test

import (
	"reflect"
	"testing"

	"github.com/itswl/agent-session-query/internal/fixture"
	"github.com/itswl/agent-session-query/internal/index"
)

// A session left out by name (Filter.Except) is left out of the count and the pages as well
// as the hits, and the answer says how many of its turns would have been among them —
// those of a partial match too, where the session left out holds every word and no other
// does.
func TestASessionLeftOutIsCounted(t *testing.T) {
	h := fixture.Write(t)
	const asking = "e0e00000-0000-4000-8000-00000000000a"
	writeSession(t, h, asking, "", []turnSaid{
		{ask: "rotate the deploy key, and light the tower", reply: "looking"},
		{ask: "and rotate the deploy key again", reply: "still looking"},
	})
	a := openSynced(t, h)
	all := filter(a)
	s, _, err := a.Resolve(t.Context(), asking)
	if err != nil {
		t.Fatal(err)
	}
	f := all
	f.Except = []int64{s.SID()}

	got, err := a.Index.Search(t.Context(), index.ParseQuery("rotate deploy"), f, index.SearchOptions{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if names := hitNames(got); !reflect.DeepEqual(names, []string{"bbbb2222#1"}) || got.Total != 1 || got.Sessions != 1 {
		t.Errorf("hits %q, %d turns in %d sessions; want the other session's one", names, got.Total, got.Sessions)
	}
	if want := []index.LeftOut{{Ref: s.Ref, Turns: 2}}; !reflect.DeepEqual(got.LeftOut, want) {
		t.Errorf("left out = %+v, want %+v", got.LeftOut, want)
	}

	// Every word is in the session left out alone: the others come closest, and the
	// answer still says where all of them are
	got, err = a.Index.Search(t.Context(), index.ParseQuery("deploy tower"), f, index.SearchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if names := hitNames(got); got.Partial == nil || !reflect.DeepEqual(got.Missing, []string{"tower"}) || !reflect.DeepEqual(names, []string{"bbbb2222#1 lacks tower"}) || got.Outside != nil {
		t.Errorf("deploy tower = %q, partial %+v, missing %q, outside %+v", names, got.Partial, got.Missing, got.Outside)
	}
	if want := []index.LeftOut{{Ref: s.Ref, Turns: 1}}; !reflect.DeepEqual(got.LeftOut, want) {
		t.Errorf("deploy tower: left out = %+v, want %+v", got.LeftOut, want)
	}

	// A session that holds none of it is not said to be left out, and nothing is without
	// a session to leave out
	got, _ = a.Index.Search(t.Context(), index.ParseQuery("flaky"), f, index.SearchOptions{})
	if got.Total != 1 || got.LeftOut != nil {
		t.Errorf("flaky: %d turns, left out %+v", got.Total, got.LeftOut)
	}
	got, _ = a.Index.Search(t.Context(), index.ParseQuery("rotate deploy"), all, index.SearchOptions{})
	if got.Total != 3 || got.LeftOut != nil {
		t.Errorf("without leaving out: %d turns, left out %+v", got.Total, got.LeftOut)
	}
}
