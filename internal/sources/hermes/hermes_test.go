package hermes

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/itswl/agent-session-query/internal/model"
	"github.com/itswl/agent-session-query/internal/sources"
	"github.com/itswl/agent-session-query/internal/sources/kit"
	"github.com/itswl/agent-session-query/internal/sources/sourcetest"
	"github.com/itswl/agent-session-query/internal/transcript"
)

// The current schema, reduced to the columns that are read.
const schema = `
CREATE TABLE sessions (
	id TEXT PRIMARY KEY, source TEXT NOT NULL, display_name TEXT, model TEXT,
	started_at REAL NOT NULL, ended_at REAL, message_count INTEGER DEFAULT 0,
	input_tokens INTEGER DEFAULT 0, output_tokens INTEGER DEFAULT 0,
	cache_read_tokens INTEGER DEFAULT 0, cache_write_tokens INTEGER DEFAULT 0, reasoning_tokens INTEGER DEFAULT 0,
	cwd TEXT, git_branch TEXT, estimated_cost_usd REAL, actual_cost_usd REAL, title TEXT, last_activity_at REAL,
	archived INTEGER NOT NULL DEFAULT 0, hidden INTEGER NOT NULL DEFAULT 0);
CREATE TABLE messages (
	id INTEGER PRIMARY KEY AUTOINCREMENT, session_id TEXT NOT NULL, role TEXT NOT NULL, content TEXT,
	tool_call_id TEXT, tool_calls TEXT, tool_name TEXT, timestamp REAL NOT NULL, finish_reason TEXT,
	reasoning TEXT, _compressed_summary INTEGER NOT NULL DEFAULT 0,
	active INTEGER NOT NULL DEFAULT 1, compacted INTEGER NOT NULL DEFAULT 0,
	display_kind TEXT, display_metadata TEXT);`

func home(t *testing.T, statements ...string) (sources.Source, string) {
	t.Helper()
	dir := t.TempDir()
	if len(statements) > 0 {
		exec(t, filepath.Join(dir, "state.db"), statements...)
	}
	return Spec.Open(dir), dir
}

func exec(t *testing.T, path string, statements ...string) {
	t.Helper()
	db, err := sql.Open("sqlite", kit.FileURI(path)) // a home's path may hold a #
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, stmt := range statements {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
}

// msg is an INSERT for one message row; extra is "columns=>values" for the rest.
func msg(session, role, content string, ts float64, extra string) string {
	cols, vals := "", ""
	if extra != "" {
		parts := strings.SplitN(extra, "=>", 2)
		cols, vals = ", "+parts[0], ", "+parts[1]
	}
	return `INSERT INTO messages (session_id, role, content, timestamp` + cols + `) VALUES ('` + session + `', '` + role + `', '` +
		strings.ReplaceAll(content, "'", "''") + `', ` + strconv.FormatFloat(ts, 'f', -1, 64) + vals + `)`
}

func TestDatabaseSession(t *testing.T) {
	src, dir := home(t, schema,
		`INSERT INTO sessions (id, source, display_name, model, started_at, ended_at, message_count, input_tokens, output_tokens,
			cache_read_tokens, reasoning_tokens, cwd, git_branch, estimated_cost_usd, title)
		 VALUES ('s1', 'tui', 'older name', 'deepseek-chat', 1790000000, 1790000100, 6, 1200, 300, 9000, 120, '/w/proj', 'main', 0.02, 'Fix the nginx config')`,
		msg("s1", "user", "the proxy returns 502", 1790000001, ""),
		msg("s1", "assistant", "", 1790000002, `reasoning, tool_calls, finish_reason=>'check the upstream', '[{"id":"call_1","call_id":"call_1","type":"function","function":{"name":"terminal","arguments":"{\"command\":\"nginx -t\"}"}}]', 'tool_calls'`),
		msg("s1", "tool", `{"output":"syntax is ok","exit_code":0}`, 1790000003, `tool_call_id, tool_name=>'call_1', 'terminal'`),
		msg("s1", "assistant", "The upstream block pointed at the wrong port.", 1790000004, `finish_reason=>'stop'`),
		// what Hermes does not show: a regenerated reply, a row for the model alone, a hidden one
		msg("s1", "assistant", "an answer that was regenerated away", 1790000005, `active=>0`),
		msg("s1", "user", "context only the model reads", 1790000006, `display_metadata=>'{"model_only": true}'`),
		msg("s1", "assistant", "kept out of the display", 1790000007, `display_kind=>'hidden'`),
		msg("s1", "session_meta", "{}", 1790000008, ""),
	)
	s := sourcetest.One(t, src)
	sourcetest.NothingUnread(t, s)
	sess := s.Session
	if sess.ID != "s1" || sess.Title != "Fix the nginx config" || sess.Cwd != "/w/proj" || sess.Branch != "main" ||
		sess.Platform != "tui" || sess.Model != "deepseek-chat" || sess.Path != filepath.Join(dir, "state.db") {
		t.Errorf("session = %+v", sess)
	}
	if sess.StartedAt.Unix() != 1790000000 || sess.UpdatedAt.Unix() != 1790000008 {
		t.Errorf("times = %v / %v", sess.StartedAt, sess.UpdatedAt)
	}
	if len(s.Turns) != 1 {
		t.Fatalf("turns = %d", len(s.Turns))
	}
	turn := s.Turn(t, 1)
	if got := sourcetest.Kinds(turn); got != "prompt thinking tool reply" {
		t.Errorf("items = %s", got)
	}
	tool := sourcetest.Tools(turn)[0]
	// Hermes does not record how a call ended: no status is not the same as success
	if tool.Name != "terminal" || tool.Command != "nginx -t" || !tool.Done || tool.Status != "" || !strings.Contains(tool.Output, "syntax is ok") {
		t.Errorf("tool = %+v", tool)
	}
	if turn.Answer != "The upstream block pointed at the wrong port." || turn.Calls[0].Model != "deepseek-chat" {
		t.Errorf("answer %q calls %+v", turn.Answer, turn.Calls)
	}
	// The counters are the session's own: no response carries any
	want := model.Usage{Input: 1200, Output: 300, CacheRead: 9000, Reasoning: 120}
	if s.Stats.Usage != want || s.Stats.CostUSD != 0.02 {
		t.Errorf("usage = %+v cost %v", s.Stats.Usage, s.Stats.CostUSD)
	}
}

// A turn Hermes could not finish is closed by a row of its own in the model's seat: a
// boundary, not the model's answer. Read as the answer, it made the turn look like one
// that went well — a reader taking the last reply for the result got Hermes's notice for
// it. It is the error the turn ended on instead: what the row keeps of what went wrong,
// and where it keeps nothing, the notice itself, which says whether anything may have run.
//
// The row is typed failed_turn; one written before the kind existed is known by its words,
// the whole of a notice and nothing else — a reply that quotes one is a reply.
func TestAFailedTurnEndsOnTheBoundaryHermesClosesItWith(t *testing.T) {
	calls := `'[{"id":"call_1","call_id":"call_1","type":"function","function":{"name":"terminal","arguments":"{\"command\":\"nginx -t\"}"}}]'`
	src, _ := home(t, schema,
		`INSERT INTO sessions (id, source, model, started_at) VALUES ('s1', 'tui', 'deepseek-chat', 1790000000)`,
		// A tool ran before the failure: the turn did not complete, and some of it may have
		msg("s1", "user", "deploy it", 1790000001, ""),
		msg("s1", "assistant", "", 1790000002, `reasoning, tool_calls, finish_reason=>'check first', `+calls+`, 'tool_calls'`),
		msg("s1", "tool", `{"output":"syntax is ok","exit_code":0}`, 1790000003, `tool_call_id, tool_name=>'call_1', 'terminal'`),
		msg("s1", "assistant", partialNotice, 1790000004,
			`display_kind, display_metadata=>'failed_turn', '{"error": "HTTP 401: bad key", "error_surface": {"layer": "auth", "retryable": false}}'`),
		// Nothing ran, and the row says no more than that: the notice is the error
		msg("s1", "user", "try again", 1790000010, ""),
		msg("s1", "assistant", failedNotice, 1790000011, `display_kind=>'failed_turn'`),
		// Written before the kind existed, with the metadata kept as JSON inside JSON
		msg("s1", "user", "the nightly job", 1790000020, ""),
		msg("s1", "assistant", automatedNotice, 1790000021, `display_metadata=>'"{\"error\": \"HTTP 500: upstream down\"}"'`),
		// A reply that quotes a notice, and one that is a notice to the word
		msg("s1", "user", "what does Hermes say when a turn fails?", 1790000030, ""),
		msg("s1", "assistant", `It says “`+failedNotice+`”, and nothing was run.`, 1790000031, `finish_reason=>'stop'`),
		msg("s1", "user", "and now, word for word?", 1790000040, ""),
		msg("s1", "assistant", failedNotice+" ", 1790000041, ""),
	)
	s := sourcetest.One(t, src)
	sourcetest.NothingUnread(t, s)
	sourcetest.Invariants(t, s)
	if s.Stats.Turns != 5 {
		t.Fatalf("turns = %d, want 5", s.Stats.Turns)
	}
	one := s.Turn(t, 1)
	if got := sourcetest.Kinds(one); got != "prompt thinking tool event" || one.Answer != "" || one.Error != "HTTP 401: bad key" || one.Interrupted {
		t.Errorf("turn 1 = %s, answer %q, ended on %q; want the tool it ran, then the error the row keeps", got, one.Answer, one.Error)
	}
	if it := one.Items[3]; it.Event != model.EventError || it.Text != "HTTP 401: bad key" || it.At.Unix() != 1790000004 {
		t.Errorf("the boundary = %+v", it)
	}
	// The response before the failure is the turn's one call; the boundary adds none
	if tools := sourcetest.Tools(one); len(tools) != 1 || len(one.Calls) != 1 || one.Calls[0].Model != "deepseek-chat" {
		t.Errorf("tools %d, calls %+v", len(tools), one.Calls)
	}
	two, three, four, five := s.Turn(t, 2), s.Turn(t, 3), s.Turn(t, 4), s.Turn(t, 5)
	if got := sourcetest.Kinds(two); got != "prompt event" || two.Answer != "" || two.Error != failedNotice {
		t.Errorf("turn 2 = %s, answer %q, ended on %q; want the notice, which is all the row says", got, two.Answer, two.Error)
	}
	if got := sourcetest.Kinds(three); got != "prompt event" || three.Answer != "" || three.Error != "HTTP 500: upstream down" {
		t.Errorf("turn 3 = %s, answer %q, ended on %q; want the error kept in JSON inside JSON", got, three.Answer, three.Error)
	}
	if got := sourcetest.Kinds(four); got != "prompt reply" || four.Answer != `It says “`+failedNotice+`”, and nothing was run.` || four.Error != "" {
		t.Errorf("turn 4 = %s, answer %q, error %q; a reply that quotes a notice is a reply", got, four.Answer, four.Error)
	}
	if got := sourcetest.Kinds(five); got != "prompt event" || five.Answer != "" || five.Error != failedNotice {
		t.Errorf("turn 5 = %s, answer %q, ended on %q; the notice to the word is the boundary", got, five.Answer, five.Error)
	}
	if s.Session.Model != "deepseek-chat" {
		t.Errorf("model = %q", s.Session.Model)
	}
}

// Hermes writes rows of its own in the user's seat — a provider takes nothing else in the
// middle of a conversation — and its screens draw them as events, not as the person's
// words: a background process finished, a liveness tick, the run taken up again after a
// crash, the model switched, the person's words sent mid-turn (/steer), a message the
// safety filter refused. Read as asks, each opened a turn: the person asked five times
// and the session had ten turns, the first answered by a notice's turn.
//
// The rows are written as Hermes 0.23.4 writes them, its own builders run on a store of
// its own: the words are Hermes's.
func TestWhatHermesWritesInTheUsersSeatOpensNoTurn(t *testing.T) {
	calls := func(id, command string) string {
		return `'[{"id":"` + id + `","call_id":"` + id + `","type":"function","function":{"name":"terminal","arguments":"{\"command\":\"` + command + `\"}"}}]'`
	}
	footer := "\n\n" + notificationFooter
	switched := func(model string) string {
		return modelSwitchMarker + model + " via provider openrouter. From this point forward, use this runtime metadata when answering questions about what model/provider is active.]"
	}
	src, _ := home(t, schema,
		`INSERT INTO sessions (id, source, model, started_at) VALUES ('s1', 'tui', 'm-a', 1790000000)`,
		// A background build, and the notice that it finished, which the model answers
		msg("s1", "user", "start the build", 1790000001, ""),
		msg("s1", "assistant", "", 1790000002, `tool_calls, finish_reason=>`+calls("c1", "make")+`, 'tool_calls'`),
		msg("s1", "tool", `{"output": "Background process started", "session_id": "proc_1"}`, 1790000003, `tool_call_id, tool_name=>'c1', 'terminal'`),
		msg("s1", "assistant", "Started; I will report when it ends.", 1790000004, `finish_reason=>'stop'`),
		msg("s1", "user", "[IMPORTANT: Background process proc_1 completed normally (exit code 0).\nCommand: make\nOutput:\nok]"+footer, 1790000005,
			`display_kind, display_metadata=>'process_complete', '{"display_text": "Background Process Finished: make"}'`),
		msg("s1", "assistant", "The build is done.", 1790000006, `finish_reason=>'stop'`),
		// Two switches between turns: Hermes keeps the newest marker live, and sets the
		// older one aside as it does what was undone
		msg("s1", "user", switched("m-b"), 1790000007, `display_kind, active=>'model_switch', 0`),
		msg("s1", "user", switched("anthropic/claude-x.5"), 1790000008, `display_kind=>'model_switch'`),
		// The person's words sent while the agent worked, inside Hermes's markers
		msg("s1", "user", "and the tests?", 1790000009, ""),
		msg("s1", "assistant", "", 1790000010, `tool_calls, finish_reason=>`+calls("c2", "go test ./...")+`, 'tool_calls'`),
		msg("s1", "tool", `{"output": "ok", "exit_code": 0}`, 1790000011, `tool_call_id, tool_name=>'c2', 'terminal'`),
		msg("s1", "user", steerOpen+"\nuse -race too\n"+steerClose, 1790000012, `display_kind=>'steer'`),
		msg("s1", "assistant", "Ran them with -race: all pass.", 1790000013, `finish_reason=>'stop'`),
		// A liveness tick the model chose to say nothing to
		msg("s1", "user", "[Background process proc_2 heartbeat #1 — still running after 1m (next in 60s when there is new output; you will also be told when it exits).\nCommand: sleep 100\nOutput since last heartbeat:\ntick]"+footer, 1790000014,
			`display_kind, display_metadata=>'internal_notification', '{"display_text": "Background process still running"}'`),
		msg("s1", "assistant", "[SILENT]", 1790000015, `finish_reason=>'stop'`),
		// The app stopped mid-turn; the run taken up again on the next start
		msg("s1", "user", "deploy it", 1790000016, ""),
		msg("s1", "user", "[System note: Your previous turn was interrupted mid-run — the app or its backend process stopped before the turn could finish. Some of the work may already be complete; check the current state before redoing anything, then finish the task. The interrupted request was:]\n\ndeploy it", 1790000017,
			`display_kind=>'auto_continue'`),
		msg("s1", "assistant", "Deployed.", 1790000018, `finish_reason=>'stop'`),
		// Refused by the safety filter: Hermes takes the turn out of the model's context and
		// keeps the message on screen, with a notice
		msg("s1", "user", "a question the filter refuses", 1790000019, `active, compacted, display_kind, display_metadata=>0, 1, 'content_refused', '{"content_refused": {"notice": "`+strings.ReplaceAll(refusedNotice, "'", "''")+`"}}'`),
		msg("s1", "assistant", "I can't help with that.", 1790000020, `active, finish_reason=>0, 'content_filter'`),
		msg("s1", "user", "last question", 1790000021, ""),
		msg("s1", "assistant", "last answer", 1790000022, `finish_reason=>'stop'`),
	)
	s := sourcetest.One(t, src)
	sourcetest.NothingUnread(t, s)
	sourcetest.Invariants(t, s)
	if s.Stats.Turns != 5 {
		for _, turn := range s.Turns {
			t.Logf("turn %d %q: %s", turn.Index, turn.Ask, sourcetest.Kinds(turn))
		}
		t.Fatalf("turns = %d, want the five the person asked", s.Stats.Turns)
	}

	one := s.Turn(t, 1)
	if got := sourcetest.Kinds(one); got != "prompt tool reply context reply event" || one.Answer != "The build is done." || one.Interrupted {
		t.Errorf("turn 1 = %s, answer %q; want the notice inside it, answered", got, one.Answer)
	}
	if it := one.Items[3]; it.Text != "[IMPORTANT: Background process proc_1 completed normally (exit code 0).\nCommand: make\nOutput:\nok]" {
		t.Errorf("the notice = %q; want what the model read, less the footer that says no person wrote it", it.Text)
	}
	if it := one.Items[5]; it.Event != model.EventModelChange || it.Text != "anthropic/claude-x.5 via openrouter" {
		t.Errorf("the switch = %+v; want the newest, as a change of model", it)
	}
	// The switch is the person's, between turns: the turn's work ended at its answer
	if one.EndedAt.Unix() != 1790000006 {
		t.Errorf("turn 1 ended %v", one.EndedAt)
	}

	two := s.Turn(t, 2)
	if got := sourcetest.Kinds(two); got != "prompt tool prompt reply context" || two.Answer != "Ran them with -race: all pass." {
		t.Errorf("turn 2 = %s, answer %q; want the steer inside it, and no silence for an answer", got, two.Answer)
	}
	if it := two.Items[2]; !it.Queued || it.Text != "use -race too" {
		t.Errorf("the steer = %+v; want the person's words, typed while the agent worked", it)
	}

	three := s.Turn(t, 3)
	if got := sourcetest.Kinds(three); got != "prompt context reply" || three.Answer != "Deployed." || three.Interrupted {
		t.Errorf("turn 3 = %s, answer %q, interrupted %v; want the run taken up again, answered", got, three.Answer, three.Interrupted)
	}

	four := s.Turn(t, 4)
	if got := sourcetest.Kinds(four); got != "prompt event" || four.Ask != "a question the filter refuses" || four.Error != refusedNotice || four.Interrupted {
		t.Errorf("turn 4 = %s, ask %q, ended on %q, interrupted %v; want the ask, ended on the refusal", got, four.Ask, four.Error, four.Interrupted)
	}

	if five := s.Turn(t, 5); five.Ask != "last question" || five.Answer != "last answer" {
		t.Errorf("turn 5 = %q → %q", five.Ask, five.Answer)
	}
}

// What Hermes wrote in the user's seat before it typed its rows is known by its words, as
// Hermes knows it: its notes in brackets ("[System: …", which it never shows as the
// person's), a background process's notice, its nudges word for word, and anything that
// ends on the gateway's footer. A kind this does not know is Hermes's too — Hermes's own
// rule is that a typed row in that seat is not the person's, but for a steer. Everything
// else is the person's: a scheduled job's prompt is its ask, whatever it begins with.
func TestRowsHermesWroteUntypedAreKnownByTheirWords(t *testing.T) {
	src, _ := home(t, schema,
		`INSERT INTO sessions (id, source, started_at) VALUES ('s1', 'cron', 1790000000)`,
		msg("s1", "user", "[IMPORTANT: You are running as a scheduled cron job. DELIVER what you find.]\n\ncheck the disks", 1790000001, ""),
		msg("s1", "assistant", "Checking.", 1790000002, ""),
		msg("s1", "user", "[System: Your previous response was truncated by the output length limit. Continue exactly where you left off. Do not restart or repeat prior text. Finish the answer directly.]", 1790000003, ""),
		msg("s1", "assistant", "All disks under 80%.", 1790000004, ""),
		msg("s1", "user", modelSwitchMarker+"m-b. From this point forward, use this runtime metadata when answering questions about what model/provider is active.]", 1790000005, ""),
		msg("s1", "user", "what does [System: mean in a prompt?", 1790000006, ""),
		msg("s1", "assistant", "It marks Hermes's own notes.", 1790000007, ""),
		msg("s1", "user", "[IMPORTANT: Background process proc_9 completed normally (exit code 0).\nCommand: make\nOutput:\nok]", 1790000008, ""),
		msg("s1", "user", "You just executed tool calls but returned an empty response. Please process the tool results above and continue with the task.", 1790000009, ""),
		msg("s1", "user", "a notice of a gateway older than its kinds\n\n"+notificationFooter, 1790000010, ""),
		msg("s1", "user", "a row of a kind from a later Hermes", 1790000011, `display_kind=>'room_digest'`),
		msg("s1", "assistant", "Noted.", 1790000012, ""),
	)
	s := sourcetest.One(t, src)
	sourcetest.NothingUnread(t, s)
	sourcetest.Invariants(t, s)
	if s.Stats.Turns != 2 {
		for _, turn := range s.Turns {
			t.Logf("turn %d %q: %s", turn.Index, turn.Ask, sourcetest.Kinds(turn))
		}
		t.Fatalf("turns = %d, want the job's and the person's question", s.Stats.Turns)
	}
	one, two := s.Turn(t, 1), s.Turn(t, 2)
	if !strings.HasPrefix(one.Ask, "[IMPORTANT: You are running as a scheduled cron job.") || one.Answer != "All disks under 80%." {
		t.Errorf("turn 1 = %q → %q; want the job's prompt, answered past the nudge", one.Ask, one.Answer)
	}
	if got := sourcetest.Kinds(one); got != "prompt reply context reply event" || one.Items[4].Text != "m-b" {
		t.Errorf("turn 1 = %s %+v; want the nudge as context, then the switch to the model it names", got, one.Items)
	}
	if got := sourcetest.Kinds(two); got != "prompt reply context context context context reply" || two.Answer != "Noted." {
		t.Errorf("turn 2 = %s, answer %q", got, two.Answer)
	}
	if it := two.Items[4]; it.Text != "a notice of a gateway older than its kinds" {
		t.Errorf("the notice = %q", it.Text)
	}
}

// A steer is the person's words between Hermes's markers. The opening one's wording may
// change, and its start is enough; a row whose markers are not there is read whole.
func TestASteerIsThePersonsWords(t *testing.T) {
	for content, want := range map[string]string{
		steerOpen + "\nuse -race too\n" + steerClose:                                                   "use -race too",
		"[OUT-OF-BAND USER MESSAGE — reworded in a later Hermes]\nstop after the build\n" + steerClose: "stop after the build",
		"use -race too":                      "use -race too",
		steerOpen + "\nthe close never came": steerOpen + "\nthe close never came",
	} {
		m, then := userRow(transcript.Message{}, "steer", content, "")
		if !m.Queued || then != nil || len(m.Blocks) != 1 || m.Blocks[0].Text != want {
			t.Errorf("%q: %+v, want %q typed while the agent worked", content, m, want)
		}
	}
}

// A refused message's row keeps the notice Hermes shows beside it; one that keeps none
// ends on Hermes's own words.
func TestARefusalWithoutItsNotice(t *testing.T) {
	m, then := userRow(transcript.Message{}, "content_refused", "a question", `{"content_refused": {}}`)
	if m.Role != transcript.User || len(then) != 1 || then[0].Name != model.EventError || then[0].Text != refusedNotice {
		t.Errorf("message %+v, then %+v", m, then)
	}
}

// A response that is a silence marker and nothing else says the agent chose not to reply,
// as Hermes tells it; prose that mentions one is prose.
func TestSilence(t *testing.T) {
	for text, want := range map[string]bool{
		"[SILENT]": true, " [ silent ] ": true, "NO_REPLY.": true, "*no reply*": true, "​[SILENT]": true,
		"[静默]": true, "沉默": true,
		"": false, "[SILENT": false, "I will stay [SILENT] for now": false, "[SILENT] nothing new this tick": false,
		"The build is done.": false, strings.Repeat("SILENT ", 20): false,
	} {
		if got := silent(text); got != want {
			t.Errorf("silent(%q) = %v, want %v", text, got, want)
		}
	}
}

// Silence is no answer only to Hermes's notice: a scheduled job that answers its own prompt
// with it said so, and that is its answer.
func TestSilenceAnsweringTheAskIsTheAnswer(t *testing.T) {
	src, _ := home(t, schema,
		`INSERT INTO sessions (id, source, started_at) VALUES ('s1', 'cron', 1790000000)`,
		msg("s1", "user", "report anything new", 1790000001, ""),
		msg("s1", "assistant", "[SILENT]", 1790000002, ""),
	)
	s := sourcetest.One(t, src)
	if one := s.Turn(t, 1); one.Answer != "[SILENT]" {
		t.Errorf("answer = %q", one.Answer)
	}
}

// Hermes shows live rows and the rows its compression folded away; compression also
// re-inserts the head and tail of the conversation as live copies of archived originals,
// with their original times, so timestamps regress and a message can be held twice.
func TestCompactedRowsStayAndCopiesCollapse(t *testing.T) {
	src, _ := home(t, schema,
		`INSERT INTO sessions (id, source, started_at) VALUES ('s1', 'cron', 1790000000)`,
		msg("s1", "user", "first question", 1790000001, `active, compacted=>0, 1`),
		msg("s1", "assistant", "first answer", 1790000002, `active, compacted=>0, 1`),
		msg("s1", "user", "second question", 1790000003, `active, compacted=>0, 1`),
		msg("s1", "assistant", "the summary of what came before", 1790000010, `_compressed_summary=>1`),
		// the live copy of an archived original: same words, same time, inserted later
		msg("s1", "user", "second question", 1790000003, ""),
		msg("s1", "assistant", "second answer", 1790000011, ""),
	)
	s := sourcetest.One(t, src)
	sourcetest.NothingUnread(t, s)
	if s.Stats.Turns != 2 {
		for _, turn := range s.Turns {
			t.Logf("turn %d %q: %s", turn.Index, turn.Ask, sourcetest.Kinds(turn))
		}
		t.Fatalf("turns = %d, want the two questions once each", s.Stats.Turns)
	}
	if one := s.Turn(t, 1); one.Ask != "first question" || one.Answer != "first answer" {
		t.Errorf("the compacted half is still the conversation: %+v", one)
	}
	two := s.Turn(t, 2)
	if got := sourcetest.Kinds(two); got != "prompt event reply" || two.Items[1].Event != model.EventCompaction || two.Answer != "second answer" {
		t.Errorf("turn 2 = %s %+v", got, two.Items)
	}
}

func TestArchivedByEitherColumnOrNeither(t *testing.T) {
	for name, c := range map[string]struct {
		column string
		want   bool
	}{"archived": {"archived INTEGER NOT NULL DEFAULT 1", true}, "hidden": {"hidden INTEGER NOT NULL DEFAULT 1", true}, "neither": {"note TEXT", false}} {
		src, _ := home(t,
			`CREATE TABLE sessions (id TEXT PRIMARY KEY, source TEXT, started_at REAL, `+c.column+`)`,
			`CREATE TABLE messages (id TEXT, session_id TEXT, role TEXT, content TEXT, timestamp REAL)`,
			`INSERT INTO sessions (id, source, started_at) VALUES ('s', 'tui', 1790000000)`,
			`INSERT INTO messages VALUES ('m1', 's', 'user', 'hello', 1790000001)`,
			`INSERT INTO messages VALUES ('m2', 's', 'assistant', 'hi', 1790000002)`,
		)
		s := sourcetest.One(t, src)
		sourcetest.NothingUnread(t, s)
		if s.Session.Archived != c.want {
			t.Errorf("%s: archived = %v", name, s.Session.Archived)
		}
		// An older schema — text ids, none of the newer columns — still reads
		if s.Stats.Turns != 1 || s.Turn(t, 1).Answer != "hi" {
			t.Errorf("%s: turns = %+v", name, s.Turns)
		}
	}
}

func TestScan(t *testing.T) {
	src, dir := home(t, schema,
		`INSERT INTO sessions (id, source, started_at, title) VALUES ('a', 'tui', 1790000000, 'A'), ('b', 'tui', 1790000050, 'B')`,
		msg("a", "user", "one", 1790000001, ""),
		msg("b", "user", "two", 1790000051, ""),
	)
	db := filepath.Join(dir, "state.db")
	stamps := func() map[string]string {
		refs, err := src.Scan(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, ref := range refs {
			out[ref.Key] = ref.Stamp
		}
		return out
	}
	before := stamps()
	if len(before) != 2 || before[db+"#a"] == "" {
		t.Fatalf("refs = %v", before)
	}
	exec(t, db, msg("b", "assistant", "an answer", 1790000052, ""))
	after := stamps()
	if before[db+"#a"] != after[db+"#a"] {
		t.Error("a message in another session moved this session's stamp")
	}
	if before[db+"#b"] == after[db+"#b"] {
		t.Error("a new message did not move its session's stamp")
	}
	exec(t, db, `UPDATE sessions SET title = 'A, renamed' WHERE id = 'a'`)
	if stamps()[db+"#a"] == after[db+"#a"] {
		t.Error("a new title did not move the session's stamp")
	}
}

// A state.db that cannot be read must not come back as a Hermes with no sessions in it.
func TestUnreadableDatabaseIsAnError(t *testing.T) {
	src, _ := home(t, `CREATE TABLE sessions (name TEXT)`, `CREATE TABLE messages (x TEXT)`)
	if _, err := src.Scan(context.Background()); err == nil {
		t.Error("a schema that moved listed nothing and said nothing")
	}
}

// The older layout: sessions.json and a transcript per session. A session held both ways
// is listed once and read from its transcript, with what the database says about it.
func TestTranscriptFilesAndTheIndex(t *testing.T) {
	src, dir := home(t, schema,
		`INSERT INTO sessions (id, source, started_at, title, cwd) VALUES ('both', 'tui', 1790000000, 'Held both ways', '/w/both')`,
		msg("both", "user", "the database's copy", 1790000001, ""),
	)
	sessions := filepath.Join(dir, "sessions")
	sourcetest.Write(t, filepath.Join(sessions, "sessions.json"), map[string]any{
		"_README": "session index",
		"agent:main:both": map[string]any{"session_id": "both", "display_name": "index name", "platform": "feishu",
			"created_at": "2026-09-22T10:00:00", "updated_at": "2026-09-22T10:05:00", "input_tokens": 50, "output_tokens": 5},
		"agent:main:file": map[string]any{"session_id": "file-only", "display_name": "Only a file", "platform": "tui", "model": "glm-5",
			"created_at": "2026-09-20T10:00:00", "updated_at": "2026-09-20T10:05:00", "input_tokens": 700, "output_tokens": 70, "estimated_cost_usd": 0.5},
		"agent:main:none": map[string]any{"session_id": "nothing-to-read", "display_name": "No transcript anywhere"},
	})
	sourcetest.Write(t, filepath.Join(sessions, "both.jsonl"),
		map[string]any{"role": "user", "content": "the transcript's copy", "timestamp": "2026-09-22T10:00:01"},
		map[string]any{"role": "assistant", "content": "answered", "reasoning": "thinking", "timestamp": "2026-09-22T10:00:05"})
	sourcetest.Write(t, filepath.Join(sessions, "file-only.jsonl"),
		map[string]any{"role": "session_meta", "platform": "tui", "model": "glm-5"},
		map[string]any{"role": "user", "content": "from the older layout", "timestamp": "2026-09-20T10:00:01"},
		map[string]any{"role": "assistant", "content": "", "timestamp": "2026-09-20T10:00:02",
			"tool_calls": []any{map[string]any{"id": "c1", "function": map[string]any{"name": "terminal", "arguments": `{"command":"ls"}`}}}},
		map[string]any{"role": "tool", "tool_call_id": "c1", "content": "a.txt", "timestamp": "2026-09-20T10:00:03"},
		map[string]any{"role": "assistant", "content": "one file", "timestamp": "2026-09-20T10:00:04"})

	all := sourcetest.All(t, src)
	if len(all) != 2 {
		t.Fatalf("sessions = %d, want each session once and none for the record with nothing to read", len(all))
	}
	sourcetest.NothingUnread(t, all...)
	both := sourcetest.ByID(t, all, "both")
	if both.Turn(t, 1).Ask != "the transcript's copy" || both.Session.Title != "Held both ways" || both.Session.Cwd != "/w/both" {
		t.Errorf("both = %+v ask %q", both.Session, both.Turn(t, 1).Ask)
	}
	file := sourcetest.ByID(t, all, "file-only")
	if file.Session.Title != "Only a file" || file.Session.Model != "glm-5" || file.Session.Platform != "tui" {
		t.Errorf("file-only session = %+v", file.Session)
	}
	turn := file.Turn(t, 1)
	if got := sourcetest.Kinds(turn); got != "prompt tool reply" || sourcetest.Tools(turn)[0].Output != "a.txt" || sourcetest.Tools(turn)[0].Command != "ls" {
		t.Errorf("file-only turn = %s", got)
	}
	if file.Stats.Usage != (model.Usage{Input: 700, Output: 70}) || file.Stats.CostUSD != 0.5 {
		t.Errorf("file-only totals = %+v", file.Stats)
	}
}

// profileHome makes the home of a profile of dir, under dir/profiles/name.
func profileHome(t *testing.T, dir, name string) string {
	t.Helper()
	home := filepath.Join(dir, "profiles", name)
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	return home
}

// A named profile is a home of its own under <home>/profiles, and keeps its sessions in its
// state.db alone: started with -p work, Hermes saw none but that one. Every profile's
// sessions are listed beside the home's own and read from its own store — the same id in
// both is two sessions — a profile made while asq runs is seen at the next scan, and one
// that cannot be read is named without keeping the others out.
func TestNamedProfilesAreRead(t *testing.T) {
	src, dir := home(t, schema,
		`INSERT INTO sessions (id, source, started_at, title) VALUES ('s1', 'tui', 1790000000, 'In the default home')`,
		msg("s1", "user", "fix the build", 1790000001, ""),
		msg("s1", "assistant", "Fixed.", 1790000002, ""),
	)
	work := profileHome(t, dir, "work")
	exec(t, filepath.Join(work, "state.db"), schema,
		`INSERT INTO sessions (id, source, started_at, title) VALUES ('s1', 'tui', 1790000000, 'In the work profile')`,
		msg("s1", "user", "deploy the branch", 1790000001, ""),
		msg("s1", "assistant", "Deployed.", 1790000002, ""),
	)
	// The profile's older layout beside its database: a transcript only its index knows
	sourcetest.Write(t, filepath.Join(work, "sessions", "sessions.json"), map[string]any{
		"agent:main:f1": map[string]any{"session_id": "f1", "display_name": "Only a file, in the profile"},
	})
	sourcetest.Write(t, filepath.Join(work, "sessions", "f1.jsonl"),
		map[string]any{"role": "user", "content": "from the older layout", "timestamp": "2026-09-20T10:00:01"},
		map[string]any{"role": "assistant", "content": "read from the profile's file", "timestamp": "2026-09-20T10:00:02"})
	// Not profiles: a hidden directory with a database in it, and one with nothing
	exec(t, filepath.Join(profileHome(t, dir, ".scratch"), "state.db"), schema,
		`INSERT INTO sessions (id, source, started_at) VALUES ('hidden', 'tui', 1790000000)`)
	if err := os.MkdirAll(filepath.Join(dir, "profiles", "empty"), 0o755); err != nil {
		t.Fatal(err)
	}

	if src.Location() != dir {
		t.Errorf("location = %s: the home, whatever profiles are under it", src.Location())
	}
	all := sourcetest.All(t, src)
	sourcetest.NothingUnread(t, all...)
	byPath := map[string]sourcetest.Session{}
	for _, s := range all {
		byPath[s.Session.Path] = s
	}
	if len(all) != 3 {
		t.Fatalf("sessions = %d: the home's, the profile's, and the profile's file; not the hidden directory's", len(all))
	}
	own := byPath[filepath.Join(dir, "state.db")]
	inProfile := byPath[filepath.Join(work, "state.db")]
	file := byPath[filepath.Join(work, "sessions", "f1.jsonl")]
	if own.Session.Title != "In the default home" || own.Turn(t, 1).Ask != "fix the build" {
		t.Errorf("the home's session = %+v, asks %q", own.Session, own.Turn(t, 1).Ask)
	}
	if inProfile.Session.Title != "In the work profile" || inProfile.Turn(t, 1).Ask != "deploy the branch" {
		t.Errorf("the profile's session = %+v, asks %q", inProfile.Session, inProfile.Turn(t, 1).Ask)
	}
	if file.Session.Title != "Only a file, in the profile" || file.Turn(t, 1).Answer != "read from the profile's file" {
		t.Errorf("the profile's file = %+v", file.Session)
	}

	// A profile made while asq runs: its sessions are listed from the next scan on
	refs, err := src.Scan(context.Background())
	if err != nil || len(refs) != 3 {
		t.Fatalf("scan = %d sessions, %v", len(refs), err)
	}
	late := profileHome(t, dir, "late")
	exec(t, filepath.Join(late, "state.db"), schema,
		`INSERT INTO sessions (id, source, started_at) VALUES ('l1', 'tui', 1790000000)`,
		msg("l1", "user", "a late profile", 1790000001, ""),
	)
	if refs, err = src.Scan(context.Background()); err != nil || len(refs) != 4 {
		t.Fatalf("scan after a profile was made = %d sessions, %v", len(refs), err)
	}

	// A profile whose database cannot be read is said so, and the rest is listed all the same
	exec(t, filepath.Join(profileHome(t, dir, "broken"), "state.db"), `CREATE TABLE sessions (name TEXT)`, `CREATE TABLE messages (x TEXT)`)
	if refs, err = src.Scan(context.Background()); err == nil || !strings.Contains(err.Error(), "profile broken") || len(refs) != 4 {
		t.Errorf("scan with a broken profile = %d sessions, %v: the four readable ones and an error naming it", len(refs), err)
	}
}

// A home that is itself a profile — HERMES_HOME points at ~/.hermes/profiles/work — is read
// alone, as before, and its sessions reopen with the profile named; the command for one of
// the default home's names none. A directory that merely sits under one named profiles is
// no profile, as Hermes tells it.
func TestAHomeThatIsAProfileAndTheCommandThatReopensItsSessions(t *testing.T) {
	userHome, _ := os.UserHomeDir()
	empty, dir := home(t)
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("model: default\n"), 0o644); err != nil { // what Hermes makes first
		t.Fatal(err)
	}
	if empty.Exists() {
		t.Error("an empty home is no store")
	}
	work := profileHome(t, dir, "work")
	exec(t, filepath.Join(work, "state.db"), schema,
		`INSERT INTO sessions (id, source, started_at) VALUES ('s1', 'tui', 1790000000)`,
		msg("s1", "user", "in the profile alone", 1790000001, ""),
	)
	if !empty.Exists() {
		t.Error("a home with no store of its own has one in a profile")
	}
	profile := Spec.Open(work)
	if got := sourcetest.One(t, profile); got.Session.Path != filepath.Join(work, "state.db") || got.Turn(t, 1).Ask != "in the profile alone" {
		t.Errorf("the profile as a home = %+v", got.Session)
	}
	db := filepath.Join(work, "state.db")
	for _, c := range []struct {
		path string
		want string
	}{
		{db, "-p work"},
		{filepath.Join(work, "sessions", "s1.jsonl"), "-p work"},
		{filepath.Join(dir, "state.db"), ""},
		{filepath.Join(dir, "sessions", "s1.jsonl"), ""},
		{filepath.Join(dir, "profiles", "Work", "state.db"), ""}, // not a name Hermes gives a profile
		{"/srv/profiles/backups/state.db", ""},                   // under a directory named profiles, not a Hermes root
		{"/srv/hermes/profiles/backups/sessions", ""},            // a directory of the home, not its database
		{"/root-with-nothing/profiles/work/state.db", ""},
		{filepath.Join(userHome, ".hermes", "profiles", "work", "state.db"), "-p work"}, // the classic layout needs no marker
	} {
		if got := Spec.ResumeStore(c.path); strings.Join(got, " ") != c.want {
			t.Errorf("ResumeStore(%s) = %q, want %q", c.path, got, c.want)
		}
	}
}

func TestLocate(t *testing.T) {
	if got := Spec.Locate(sourcetest.Env("/home/u")); got != filepath.Join("/home/u", ".hermes") {
		t.Errorf("default = %s", got)
	}
	if got := Spec.Locate(sourcetest.Env("/home/u", "HERMES_HOME", "/data/hermes")); got != "/data/hermes" {
		t.Errorf("relocated = %s", got)
	}
	if src, _ := home(t); src.Exists() {
		t.Error("an empty home is no store")
	}
}

// A row of a kind Hermes had not written when this was made is counted under its name, in
// the database and in a transcript file alike, and the rest of the session reads as it
// would without it.
func TestUnknownKindsAreCounted(t *testing.T) {
	src, dir := home(t, schema,
		`INSERT INTO sessions (id, source, started_at) VALUES ('db', 'tui', 1790000000)`,
		msg("db", "user", "the proxy returns 502", 1790000001, ""),
		msg("db", "moderator", "a role from a later Hermes", 1790000002, ""),
		msg("db", "assistant", "The upstream block pointed at the wrong port.", 1790000003, `finish_reason=>'stop'`),
	)
	sessions := filepath.Join(dir, "sessions")
	sourcetest.Write(t, filepath.Join(sessions, "sessions.json"), map[string]any{
		"agent:main:file": map[string]any{"session_id": "file", "display_name": "A file"},
	})
	sourcetest.Write(t, filepath.Join(sessions, "file.jsonl"),
		map[string]any{"role": "session_meta", "platform": "tui", "model": "glm-5"},
		map[string]any{"role": "system", "content": "the system prompt"},
		map[string]any{"role": "user", "content": "list the files", "timestamp": "2026-09-20T10:00:01"},
		map[string]any{"role": "moderator", "content": "a role from a later Hermes", "timestamp": "2026-09-20T10:00:02"},
		map[string]any{"type": "checkpoint", "id": "k1", "timestamp": "2026-09-20T10:00:03"},
		map[string]any{"content": "a row that says nothing of what it is"},
		map[string]any{"role": "assistant", "content": "one file", "timestamp": "2026-09-20T10:00:04"})

	all := sourcetest.All(t, src)
	db, file := sourcetest.ByID(t, all, "db"), sourcetest.ByID(t, all, "file")
	if len(db.Unread) != 1 || db.Unread["role:moderator"] != 1 {
		t.Errorf("the database's unread = %v, want the one row of an unknown role", db.Unread)
	}
	want := map[string]int{"role:moderator": 1, "row:checkpoint": 1, "role:(untyped)": 1}
	if len(file.Unread) != len(want) {
		t.Errorf("the file's unread = %v, want %v", file.Unread, want)
	}
	for kind, n := range want {
		if file.Unread[kind] != n {
			t.Errorf("the file's unread = %v, want %v", file.Unread, want)
			break
		}
	}
	for _, s := range []sourcetest.Session{db, file} {
		if s.Stats.Turns != 1 {
			t.Fatalf("%s: turns = %d", s.Session.ID, s.Stats.Turns)
		}
		if turn := s.Turn(t, 1); sourcetest.Kinds(turn) != "prompt reply" {
			t.Errorf("%s: items = %s, want the ask and the answer alone", s.Session.ID, sourcetest.Kinds(turn))
		}
	}
}

// The totals Hermes keeps for a session are read as counts, by model.Tokens's rule: one
// below zero, or past model.MaxTokens, is none — not the bound — while the bound itself is
// a count. A price below zero, past any session's, or infinite is none too — in the
// database's session row and in the older index alike. Where what was billed is not a
// price, what was estimated stands.
func TestTotalsThatAreNotCounts(t *testing.T) {
	src, dir := home(t, schema,
		`INSERT INTO sessions (id, source, started_at, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, reasoning_tokens, actual_cost_usd, estimated_cost_usd)
		 VALUES ('db', 'tui', 1790000000, -1200, 300, 9e18, `+strconv.Itoa(model.MaxTokens+1)+`, `+strconv.Itoa(model.MaxTokens)+`, -0.5, -0.25)`,
		`INSERT INTO sessions (id, source, started_at, output_tokens, actual_cost_usd, estimated_cost_usd) VALUES ('inf', 'tui', 1790000000, 1, 1e999, 2e9)`,
		`INSERT INTO sessions (id, source, started_at, output_tokens, actual_cost_usd, estimated_cost_usd) VALUES ('est', 'tui', 1790000000, 1, 5e300, 0.75)`,
		msg("db", "user", "hello", 1790000001, ""),
		msg("db", "assistant", "hi", 1790000002, ""),
		msg("inf", "user", "hello", 1790000001, ""),
		msg("est", "user", "hello", 1790000001, ""),
	)
	sessions := filepath.Join(dir, "sessions")
	sourcetest.Write(t, filepath.Join(sessions, "sessions.json"), map[string]any{
		"agent:main:file": map[string]any{"session_id": "file", "input_tokens": -700, "output_tokens": 70, "cache_read_tokens": 9e18, "estimated_cost_usd": -0.5},
		"agent:main:big":  map[string]any{"session_id": "big", "output_tokens": 70, "cache_write_tokens": model.MaxTokens + 1, "estimated_cost_usd": 1e300},
	})
	sourcetest.Write(t, filepath.Join(sessions, "file.jsonl"),
		map[string]any{"role": "user", "content": "hello"},
		map[string]any{"role": "assistant", "content": "hi", "usage": map[string]any{"input_tokens": -3, "output_tokens": 2}})
	sourcetest.Write(t, filepath.Join(sessions, "big.jsonl"), map[string]any{"role": "user", "content": "hello"})
	all := sourcetest.All(t, src)
	for _, s := range all {
		sourcetest.Invariants(t, s)
	}
	if db := sourcetest.ByID(t, all, "db"); db.Stats.Usage != (model.Usage{Output: 300, Reasoning: model.MaxTokens}) || db.Stats.CostUSD != 0 {
		t.Errorf("db: usage = %+v, cost %v", db.Stats.Usage, db.Stats.CostUSD)
	}
	if inf := sourcetest.ByID(t, all, "inf"); inf.Stats.CostUSD != 0 {
		t.Errorf("inf: cost %v, want none for a price that is infinite or past any session's", inf.Stats.CostUSD)
	}
	if est := sourcetest.ByID(t, all, "est"); est.Stats.CostUSD != 0.75 {
		t.Errorf("est: cost %v, want what was estimated where what was billed is not a price", est.Stats.CostUSD)
	}
	if file := sourcetest.ByID(t, all, "file"); file.Stats.Usage != (model.Usage{Output: 70}) || file.Stats.CostUSD != 0 {
		t.Errorf("file: usage = %+v, cost %v", file.Stats.Usage, file.Stats.CostUSD)
	}
	if big := sourcetest.ByID(t, all, "big"); big.Stats.Usage != (model.Usage{Output: 70}) || big.Stats.CostUSD != 0 {
		t.Errorf("big: usage = %+v, cost %v", big.Stats.Usage, big.Stats.CostUSD)
	}
}

// A home whose path holds a # is read like any other: the database's sessions are named by
// the database's path and the id after it, and that path is not cut at its own #.
func TestAHomeWhosePathHoldsAHash(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "with#hash")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	exec(t, filepath.Join(dir, "state.db"), schema,
		`INSERT INTO sessions (id, source, started_at) VALUES ('a#1', 'tui', 1790000000)`,
		msg("a#1", "user", "the proxy returns 502", 1790000001, ""),
		msg("a#1", "assistant", "The upstream block pointed at the wrong port.", 1790000002, `finish_reason=>'stop'`))
	s := sourcetest.One(t, Spec.Open(dir))
	sourcetest.NothingUnread(t, s)
	if s.Session.ID != "a#1" || s.Session.Path != filepath.Join(dir, "state.db") || s.Stats.Turns != 1 ||
		s.Turn(t, 1).Answer != "The upstream block pointed at the wrong port." {
		t.Errorf("session = %+v, %d turns", s.Session, s.Stats.Turns)
	}
}

// A column holds a value of any type in SQLite. One row's figure of a type it should not
// be — a message's timestamp written as text, which MAX hands back over every number; a
// count with a fraction; a time that is a word — is read as none: it does not make the
// whole store look unreadable, and every session is still listed and read.
func TestAFigureOfTheWrongTypeDoesNotHideTheStore(t *testing.T) {
	src, _ := home(t, schema,
		`INSERT INTO sessions (id, source, started_at, ended_at, message_count, last_activity_at) VALUES ('a', 'tui', 1790000000, 'later', 2.5, x'00')`,
		`INSERT INTO sessions (id, source, started_at) VALUES ('b', 'tui', 1790000100)`,
		msg("a", "user", "the proxy returns 502", 1790000001, ""),
		`INSERT INTO messages (session_id, role, content, timestamp) VALUES ('a', 'assistant', 'The upstream block pointed at the wrong port.', 'yesterday')`,
		msg("b", "user", "another session", 1790000101, ""),
	)
	all := sourcetest.All(t, src)
	if len(all) != 2 {
		t.Fatalf("sessions = %d, want both", len(all))
	}
	sourcetest.NothingUnread(t, all...)
	a := sourcetest.ByID(t, all, "a")
	if a.Stats.Turns != 1 || a.Turn(t, 1).Answer != "The upstream block pointed at the wrong port." || a.Session.StartedAt.Unix() != 1790000000 {
		t.Errorf("a = %+v, %d turns", a.Session, a.Stats.Turns)
	}
	if b := sourcetest.ByID(t, all, "b"); b.Stats.Turns != 1 || b.Turn(t, 1).Ask != "another session" {
		t.Errorf("b = %+v", b.Session)
	}
}

// Whether a message is the summary compression left is read as whatever the column
// holds: a word or a blob in one row is that row's flag unknown, not the session
// unreadable. (Whether a row is live, Hermes itself decides in its query, and a row whose
// flag is not 1 is not shown, by Hermes or here.)
func TestAFlagOfTheWrongTypeDoesNotHideTheSession(t *testing.T) {
	src, _ := home(t, schema,
		`INSERT INTO sessions (id, source, started_at) VALUES ('f', 'tui', 1790000000)`,
		msg("f", "user", "check the queue", 1790000001, ""),
		`INSERT INTO messages (session_id, role, content, timestamp, active, _compressed_summary) VALUES ('f', 'assistant', 'The queue is drained.', 1790000002, 1, 'no')`,
		`INSERT INTO messages (session_id, role, content, timestamp, active, _compressed_summary) VALUES ('f', 'user', 'and the dead letters?', 1790000003, 1, x'00')`,
		`INSERT INTO messages (session_id, role, content, timestamp, active, _compressed_summary) VALUES ('f', 'assistant', 'What compression kept.', 1790000004, 1, '1')`,
	)
	s := sourcetest.One(t, src)
	if s.Stats.Turns != 2 || s.Turn(t, 1).Answer != "The queue is drained." || s.Turn(t, 2).Ask != "and the dead letters?" {
		t.Fatalf("turns = %d: answer %q, ask %q", s.Stats.Turns, s.Turn(t, 1).Answer, s.Turn(t, 2).Ask)
	}
	if got := sourcetest.Kinds(s.Turn(t, 2)); got != "prompt event" {
		t.Errorf("a summary flagged '1' = %s, want the compaction event", got)
	}
}
