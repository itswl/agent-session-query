package index

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/itswl/agent-session-query/internal/model"
	"github.com/itswl/agent-session-query/internal/sources"
	"github.com/itswl/agent-session-query/internal/transcript"
	"github.com/itswl/agent-session-query/internal/txt"
)

// What a turn keeps in line, and what goes to the bodies table instead. A turn is read
// far more often than any one of its outputs: the page draws a step as a line and opens
// it on request, a brief quotes a command and not its log. So the turn holds a preview
// of whatever is long — the head, and more of the tail, where a command says how it
// failed — and the whole text is one lookup away.
const (
	outputInline = 2 << 10  // a tool's output
	inputInline  = 4 << 10  // a tool's arguments, as JSON
	inputString  = 512      // one string inside them
	textInline   = 32 << 10 // words and reasoning: what a turn is read for
	askInHead    = 2000     // characters of the ask, the answer and the error a turn's head carries
	answerInHead = 4000
	errorInHead  = 2000
	// What the words table reads of one tool call. Past this an output is a log, and its
	// head and tail are where the searchable part is.
	outputWords = 32 << 10
	inputWords  = 8 << 10
	failureOut  = 600 // characters of a failed call's output the failures table keeps
)

// reading is one transcript as it was read, ready to be written.
type reading struct {
	source string
	agent  string
	reads  int  // the adapter's reading (sources.Spec.Reads)
	again  bool // read only because that reading is newer than the index's
	ref    sources.Ref
	sess   model.Session
	stats  model.Stats
	turns  []turnRow
	err    string
	readMs int64
	size   int // bytes, about, of what is to be written

	firstID, lastID string
	lastAsk, answer string

	// A read taken up at the mark the session's row held (see transcript.Mark): from is
	// the turn it began at, and prior what the turns before it add up to. mark is the
	// mark this read leaves, as the row keeps it; empty for none.
	from  int
	prior model.Usage
	mark  string
}

type turnRow struct {
	idx                        int
	startedAt, endedAt, lastAt int64
	firstSeq, items            int
	tools, failures            int
	interrupted                bool
	error                      string // the error its work ended on, as its head has it
	hash                       []byte
	src                        []byte // names what the rows are made from: see turnRow
	same                       bool   // the index holds these rows already, and none was made
	head                       string
	body                       []byte
	bodies                     []bodyRow
	usage                      []usageRow
	files                      []model.File
	failed                     []failureRow
	runs                       []run     // the calls that ran a command, until the reading is judged
	words                      [5]string // ask, reply, thinking, tool, output
}

// rowsVersion is part of every turn's src: a change to the rows made of a turn — a
// preview cut elsewhere, a failure's output kept longer — raises it, and the turns an
// older asq made are made again as they are read, rather than kept for having the same
// content.
const rowsVersion = 1

// heldTurn is what the index holds of one turn of a session being read again.
type heldTurn struct {
	src, hash []byte
	stale     bool // its words are to be written again (see wordsStale)
}

// heldTurns is what the index holds of a session's turns, by index: for a read to know
// which of them it need not make again.
type heldTurns map[int]heldTurn

// heldTurns is what the index holds of a session's turns from the turn from on. Nil for a
// session the index does not hold, and when it cannot be had: every turn is then made
// whole.
func (ix *Index) heldTurns(ctx context.Context, sid int64, from int) heldTurns {
	if sid == 0 {
		return nil
	}
	rows, err := ix.ro.QueryContext(ctx, `
SELECT t.idx, t.src, t.hash, EXISTS (SELECT 1 FROM words_stale w WHERE w.sid = t.sid AND w.idx = t.idx)
FROM turns t WHERE t.sid = ? AND t.idx >= ?`, sid, from)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := heldTurns{}
	for rows.Next() {
		var idx int
		var h heldTurn
		if rows.Scan(&idx, &h.src, &h.hash, &h.stale) != nil {
			return nil
		}
		out[idx] = h
	}
	if rows.Err() != nil {
		return nil
	}
	return out
}

// of is the turn idx as the index holds it, when a read may leave it as it is: one whose
// rows are made from what they were made from before. Not the turn that holds the
// session's title (see titleTurn), whose words change with the title, nor one whose words
// are to be written again: the words of a turn left as it is are not made.
func (held heldTurns) of(idx int) *heldTurn {
	h, ok := held[idx]
	if !ok || idx == titleTurn || h.stale || len(h.src) == 0 {
		return nil
	}
	return &h
}

// markVersion numbers what a session's mark holds (see storedMark): a change to it, or to
// what the Writer or an adapter keeps in one, raises it, and a mark an asq of another
// number left is not taken up.
const markVersion = 1

// storedMark is a session's mark as its row keeps it: where a read of its transcript can be
// taken up again, and what it was made with. It is taken up only by a read that would make
// what the read that left it made — the same adapter's reading, the same rows — and only
// while the row is as that read wrote it: another asq that wrote the session since, older
// or newer, wrote its stamp, and not the mark.
type storedMark struct {
	Version int              `json:"v"`
	Rows    int              `json:"rows"`  // rowsVersion
	Reads   int              `json:"reads"` // the adapter's reading
	Stamp   string           `json:"stamp"` // the transcript's fingerprint, as it was read
	Mark    *transcript.Mark `json:"mark"`
}

// heldSession is what the index holds of a session's row that a read of it may go on from:
// the mark to take it up at, and what the row says of the session as a whole that the
// turns before the mark gave it.
type heldSession struct {
	mark                             *transcript.Mark
	firstID, lastID, lastAsk, answer string
}

// heldSession is what the index holds of the session sid for a read of ref with the
// store's adapter: no mark when there is none to take up.
func (ix *Index) heldSession(ctx context.Context, st Store, ref sources.Ref, sid int64) heldSession {
	var h heldSession
	if sid == 0 {
		return h
	}
	var stamp, mark string
	var reads int
	if ix.ro.QueryRowContext(ctx, `SELECT stamp, reads, mark, first_id, last_id, last_ask, answer FROM sessions WHERE sid = ?`, sid).
		Scan(&stamp, &reads, &mark, &h.firstID, &h.lastID, &h.lastAsk, &h.answer) != nil || mark == "" {
		return h
	}
	var m storedMark
	if json.Unmarshal([]byte(mark), &m) != nil || m.Mark == nil {
		return h
	}
	if m.Version == markVersion && m.Rows == rowsVersion && m.Reads == st.Spec.Reads && reads == st.Spec.Reads &&
		m.Stamp == stamp && m.Stamp != ref.Stamp {
		h.mark = m.Mark
	}
	return h
}

type bodyRow struct {
	seq  int
	part string
	data []byte
}

type usageRow struct {
	model string
	at    int64
	calls int
	u     model.Usage
}

type failureRow struct {
	seq     int
	at      int64
	tool    string
	kind    string
	status  string
	exit    *int
	command string
	output  string
	key     string // the program and its subcommand (command.Key)
	later   *Later // where that next succeeded (see reading.judge)
}

// turnBody is what a turn's body column holds.
type turnBody struct {
	Items []model.Item      `json:"items"`
	Calls []model.ModelCall `json:"calls,omitempty"`
}

// read parses one transcript into a reading. It does everything that needs no database
// write — the parse, the previews, the compression — so that many can run at once and the
// one writer only has rows to insert.
//
// sid is the session's row when the index holds it already, and 0 when it does not. A
// transcript that is being written is read again, whole, every time it changes; the turns
// it held before are most of it, and making their rows again — their words, above all —
// was most of what a read of a long session cost. A turn whose rows would be made from
// what the index's were made from is left as the index holds it. The last turn is always
// made whole: it is the one being written, and the one what the CLI recorded for the
// session as a whole is entered against.
//
// A session the index holds may also have a mark (see transcript.Mark): where its latest
// turn began, for a CLI that only adds to the end of its files. Offered it, the adapter
// takes the read up there, and only the turns from the mark on are read; one that finds
// no turn beginning there, or fails, has the transcript read whole after all.
func (ix *Index) read(ctx context.Context, st Store, ref sources.Ref, sid int64) *reading {
	start := time.Now()
	held := ix.heldSession(ctx, st, ref, sid)
	rd := ix.readFrom(ctx, st, ref, sid, held)
	if rd == nil {
		held.mark = nil
		rd = ix.readFrom(ctx, st, ref, sid, held)
	}
	rd.readMs = time.Since(start).Milliseconds()
	return rd
}

// readFrom is read, offered held's mark. It is nil when the adapter took the read up at
// the mark and found no turn beginning there, or failed: what such a read leaves is the
// Writer as it was at the mark, and what of the turns after it was read before it failed,
// which is no session the index should hold.
func (ix *Index) readFrom(ctx context.Context, st Store, ref sources.Ref, sid int64, held heldSession) *reading {
	rd := &reading{source: st.Name, agent: st.Spec.Name, reads: st.Spec.Reads, ref: ref}
	var w *transcript.Writer
	var turns heldTurns
	looked := false
	var last *model.Turn // held back until the next turn says it is not the last
	w = transcript.New(transcript.SinkFunc(func(t *model.Turn) error {
		if t.Index > maxTurnIndex {
			return nil
		}
		if !looked {
			// By the first turn the adapter has taken the read up at the mark, or not. Taken
			// up, the turns before it gave the session what its row says they did
			looked = true
			if w.Resumed() {
				rd.from, rd.prior = held.mark.Turn, held.mark.Before().Usage
				rd.firstID, rd.lastID, rd.lastAsk, rd.answer = held.firstID, held.lastID, held.lastAsk, held.answer
			}
			turns = ix.heldTurns(ctx, sid, rd.from)
		}
		if last != nil {
			rd.turns = append(rd.turns, ix.turnRow(rd, last, turns.of(last.Index)))
		}
		last = t
		return ctx.Err()
	}))
	w.From = held.mark
	err := st.Source.Read(ctx, ref, w)
	stats, werr := w.Finish()
	if w.Resumed() && (err != nil || errors.Is(werr, transcript.ErrNotTakenUp)) && ctx.Err() == nil {
		return nil
	}
	if last != nil && ctx.Err() == nil {
		rd.turns = append(rd.turns, ix.turnRow(rd, last, nil))
	}
	if err == nil {
		err = werr
	}
	if err != nil {
		rd.err = err.Error()
	}
	if m := w.Marked(); m != nil && err == nil {
		b, err := json.Marshal(storedMark{Version: markVersion, Rows: rowsVersion, Reads: st.Spec.Reads, Stamp: ref.Stamp, Mark: m})
		if err == nil {
			rd.mark = string(b)
		}
	}
	rd.sess, rd.stats = w.S, stats
	rd.sess.Source, rd.sess.Agent = st.Name, st.Spec.Name
	if rd.sess.ID == "" {
		rd.sess.ID = ref.Key
	}
	if rd.sess.UpdatedAt.IsZero() {
		rd.sess.UpdatedAt = ref.ModTime.UTC()
	}
	if rd.sess.StartedAt.IsZero() {
		rd.sess.StartedAt = rd.sess.UpdatedAt
	}
	// What the CLI recorded for the session beyond what its responses add up to — all of
	// it, for a CLI that keeps no counters per response — has no response to hang on. It
	// is entered against the session's last turn, under the session's model, so every
	// figure summed from the usage table includes it.
	if r := rd.sess.Recorded; r != nil && r.Usage != nil {
		all := rd.prior // the turns before a mark the read was taken up at
		all.Add(sumUsage(rd.turns))
		if rest := r.Usage.Minus(all); r.Usage.Covers(all) && !rest.IsZero() {
			if len(rd.turns) == 0 {
				rd.turns = append(rd.turns, ix.turnRow(rd, &model.Turn{Index: 0}, nil))
			}
			last := &rd.turns[len(rd.turns)-1]
			merged := false
			for i := range last.usage {
				if last.usage[i].model == rd.sess.Model {
					last.usage[i].u.Add(rest)
					merged = true
					break
				}
			}
			if !merged {
				last.usage = append(last.usage, usageRow{model: rd.sess.Model, at: ms(rd.sess.UpdatedAt), u: rest})
			}
			// The turn's rows changed, though its content did not: the totals are part
			// of what names it, and of what its rows are made from
			total := []byte(strconv.FormatInt(r.Usage.Total(), 36))
			last.hash = append(last.hash, total...)
			last.src = append(last.src, total...)
		}
	}
	rd.judge()
	for i := range rd.turns {
		t := &rd.turns[i]
		rd.size += len(t.head) + len(t.body)
		for _, b := range t.bodies {
			rd.size += len(b.data)
		}
		for _, w := range t.words {
			rd.size += len(w)
		}
	}
	return rd
}

func sumUsage(rows []turnRow) model.Usage {
	var u model.Usage
	for i := range rows {
		for _, r := range rows[i].usage {
			u.Add(r.u)
		}
	}
	return u
}

// turnRow renders a turn as the rows it is stored in.
//
// It is made in two steps. The first makes what the rows are made from — the turn with its
// long text cut to previews, as JSON, and the whole of that text — and names it, in src.
// A turn the index holds made from the same (held) is left there: the second step, which
// gives the words and the compressed body and is most of what a turn costs, is not taken,
// and the row is marked same. Otherwise it is taken, and hash names the rows as before.
func (ix *Index) turnRow(rd *reading, t *model.Turn, held *heldTurn) turnRow {
	row := turnRow{
		idx: t.Index, startedAt: ms(t.StartedAt), endedAt: ms(t.EndedAt), lastAt: ms(t.LastAt),
		items: len(t.Items), tools: t.Tools, failures: t.Failures, interrupted: t.Interrupted,
		files: t.Files,
	}
	if len(t.Items) > 0 {
		row.firstSeq = t.Items[0].Seq
	}
	row.runs = runsOf(t.Index, t.Items)
	src := sha256.New()
	src.Write([]byte{rowsVersion})

	// The items as the turn's row keeps them: what is too long to keep in line is cut to a
	// preview, and goes to the bodies table whole. t.Items stays whole, for the words
	items, copied := t.Items, false
	item := func(i int) *model.Item {
		if !copied {
			items, copied = slices.Clone(t.Items), true
		}
		return &items[i]
	}
	for i := range t.Items {
		it := &t.Items[i]
		if it.ID != "" && !it.Inherited && (it.Kind == model.Prompt || it.Kind == model.Reply || it.Kind == model.ToolUse) {
			if rd.firstID == "" {
				rd.firstID = it.ID
			}
			rd.lastID = it.ID
		}
		if tool := it.Tool; !it.Inherited && it.Kind == model.ToolUse && tool.Failed() {
			row.failed = append(row.failed, failureRow{
				seq: it.Seq, at: ms(firstTime(tool.EndAt, it.At)), tool: tool.Name, kind: tool.Kind,
				status: tool.Status, exit: tool.Exit, command: txt.Truncate(tool.Command, 2000, "…"),
				output: tailPreview(tool.Output, failureOut),
			})
		}

		if len(it.Text) > textInline {
			row.bodies = append(row.bodies, bodyRow{it.Seq, "text", []byte(it.Text)})
			c := item(i)
			c.Bytes = len(it.Text)
			c.Text, _ = txt.Preview(it.Text, textInline)
		}
		if tool := it.Tool; tool != nil && (len(tool.Output) > outputInline || len(tool.Input) > inputInline) {
			c := item(i)
			cut := *tool
			c.Tool = &cut
			if len(tool.Output) > outputInline {
				row.bodies = append(row.bodies, bodyRow{it.Seq, "output", []byte(tool.Output)})
				cut.OutBytes = len(tool.Output)
				cut.Output, _ = txt.Preview(tool.Output, outputInline)
			}
			if len(tool.Input) > inputInline {
				row.bodies = append(row.bodies, bodyRow{it.Seq, "input", tool.Input})
				cut.InBytes = len(tool.Input)
				cut.Input = clipJSON(tool.Input, inputString)
			}
		}
	}

	// What the turn's calls consumed, by model
	byModel := map[string]int{}
	for i := range t.Calls {
		c := &t.Calls[i]
		j, ok := byModel[c.Model]
		if !ok {
			j = len(row.usage)
			byModel[c.Model] = j
			row.usage = append(row.usage, usageRow{model: c.Model, at: ms(firstTime(c.At, t.StartedAt))})
		}
		row.usage[j].calls++
		if c.Usage != nil {
			row.usage[j].u.Add(*c.Usage)
		}
	}

	body, _ := json.Marshal(turnBody{Items: items, Calls: t.Calls})
	head := *t
	head.Items, head.Calls = nil, nil
	head.Ask = txt.Truncate(head.Ask, askInHead, "…")
	head.Answer = txt.Truncate(head.Answer, answerInHead, "…")
	head.Error = txt.Truncate(head.Error, errorInHead, "…")
	row.error = head.Error
	headJSON, _ := json.Marshal(head)
	if t.Index > 0 {
		rd.lastAsk = head.Ask
	}
	if head.Answer != "" {
		rd.answer = head.Answer
	}

	for i := range row.bodies {
		writeSized(src, row.bodies[i].data)
	}
	writeSized(src, body)
	writeSized(src, headJSON)
	row.src = src.Sum(nil)
	if held != nil && bytes.Equal(held.src, row.src) {
		row.same, row.hash, row.bodies = true, held.hash, nil
		return row
	}

	row.words = turnWords(t.Items)
	h := sha256.New()
	for i := range row.bodies {
		row.bodies[i].data = ix.enc.EncodeAll(row.bodies[i].data, nil)
		h.Write(row.bodies[i].data)
	}
	h.Write(body)
	row.body = ix.enc.EncodeAll(body, nil)
	h.Write(headJSON)
	row.head = string(headJSON)
	row.hash = h.Sum(nil)
	return row
}

// writeSized writes b to h after its length, so that where one part ends and the next
// begins is part of what is named.
func writeSized(h hash.Hash, b []byte) {
	var n [binary.MaxVarintLen64]byte
	h.Write(n[:binary.PutUvarint(n[:], uint64(len(b)))])
	h.Write(b)
}

func firstTime(a, b time.Time) time.Time {
	if !a.IsZero() {
		return a
	}
	return b
}

// turnWords is what a turn gives the words table, by column — ask, reply, thinking, tool,
// output: what each side said, what was run and what came back, each column's words
// followed by their stems. A fork's copy of its parent's rows is the parent's to be found
// in, and injected context is the same text in every session, as a routine event is in
// every session or every turn of its CLI: a word of either would find them all. The items
// are whole: a turn written again from the index (see Index.refill) has what the index
// keeps as a preview read whole first, so that its words come out as they did.
func turnWords(items []model.Item) [5]string {
	var words [5]strings.Builder
	for i := range items {
		it := &items[i]
		if it.Inherited {
			continue
		}
		switch it.Kind {
		case model.Prompt:
			addWords(&words[0], it.Text, textInline)
		case model.Reply:
			addWords(&words[1], it.Text, textInline)
		case model.Thinking:
			addWords(&words[2], it.Text, textInline)
		case model.Event:
			if !it.Routine {
				addWords(&words[2], it.Text, inputWords)
			}
		case model.ToolUse:
			tool := it.Tool
			addWords(&words[3], tool.Name, 0)
			if tool.Command != "" {
				addWords(&words[3], tool.Command, inputWords)
			} else {
				addWords(&words[3], inputText(tool.Input), inputWords)
			}
			addWords(&words[4], tool.Output, outputWords)
		}
	}
	var out [5]string
	for i := range words {
		out[i] = withStems(words[i].String())
	}
	return out
}

// titleWords is a session's title as the words table holds it, in the row of the turn that
// holds it (see titleTurn).
func titleWords(title string) string {
	return withStems(segment(title))
}

// titleTurn is the turn whose row in the words table holds its session's title: the first
// ask, as turns are numbered. A word of the title finds the session once, there, and not
// in each of its turns — which would have every turn match, be counted and be listed by
// Find for a word only the title says. It is held whether the session's CLI named it or it
// is titled by how its first ask begins: title: finds it either way.
const titleTurn = 1

// addWords appends text for the words table, keeping the head and the tail of anything
// longer than limit.
func addWords(b *strings.Builder, s string, limit int) {
	if s == "" {
		return
	}
	if limit > 0 && len(s) > limit {
		s, _ = txt.Preview(s, limit)
	}
	if b.Len() > 0 {
		b.WriteByte('\n')
	}
	b.WriteString(segment(s))
}

// inputText is the string values of a call's arguments, which is the part of them a
// person would search for: a path, a pattern, a query — not the keys.
func inputText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return ""
	}
	var b strings.Builder
	var walk func(any)
	walk = func(v any) {
		switch t := v.(type) {
		case string:
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(t)
		case []any:
			for _, item := range t {
				walk(item)
			}
		case map[string]any:
			// In the order of the keys, not of a map's whim: the same call reads the
			// same every time it is indexed and every time a match in it is shown
			keys := make([]string, 0, len(t))
			for k := range t {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				walk(t[k])
			}
		}
	}
	walk(v)
	return b.String()
}

// tailPreview is the end of an output, cleaned: where a failed command says why.
func tailPreview(s string, n int) string {
	s = strings.TrimSpace(txt.Clean(s))
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	runes := []rune(s)
	return "…" + string(txt.Whole(runes[len(runes)-n:])) // not on a mark the cut left behind
}

// clipJSON shortens the long strings inside a JSON value, leaving its shape — and so
// its validity — as it was: a reader can still see which file an edit named and how its
// text begins and ends.
func clipJSON(raw json.RawMessage, limit int) json.RawMessage {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil {
		return raw
	}
	var walk func(any) any
	walk = func(v any) any {
		switch t := v.(type) {
		case string:
			if len(t) > limit {
				s, _ := txt.Preview(t, limit)
				return s
			}
		case []any:
			for i := range t {
				t[i] = walk(t[i])
			}
		case map[string]any:
			for k := range t {
				t[k] = walk(t[k])
			}
		}
		return v
	}
	out, err := json.Marshal(walk(v))
	if err != nil {
		return raw
	}
	return out
}

// written is what writing one reading came to.
type written struct {
	changed bool // anything was written
	err     error
}

// writeAll stores readings in one transaction, each as write would, and the words of all
// of them after everything else (see wordsOp). What a transaction costs is paid once for
// them all — the words table's most, which writes what it has gathered as a segment of its
// own at each commit, and merges the segments as they pile up. Should one of them fail,
// each is written again in a transaction of its own, so that one that cannot be written
// does not keep the others out.
func (ix *Index) writeAll(ctx context.Context, rds []*reading) []written {
	out := make([]written, len(rds))
	all := func(tx *sql.Tx, rds []*reading, out []written) error {
		var words []wordsOp
		for i, rd := range rds {
			_, changed, w, err := ix.write(ctx, tx, rd)
			if err != nil {
				return err
			}
			out[i].changed, words = changed, append(words, w...)
		}
		return putWords(ctx, tx, words)
	}
	if len(rds) > 1 {
		err := ix.tx(ctx, func(tx *sql.Tx) error { return all(tx, rds, out) })
		if err == nil || ctx.Err() != nil {
			for i := range out {
				if err != nil {
					out[i] = written{err: err}
				}
			}
			return out
		}
	}
	for i := range rds {
		out[i] = written{}
		if err := ix.tx(ctx, func(tx *sql.Tx) error { return all(tx, rds[i:i+1], out[i:i+1]) }); err != nil {
			out[i] = written{err: err}
		}
	}
	return out
}

// write stores a reading in tx: the session's row, and whichever of its turns changed
// since it was last read. It reports whether anything was written, and gives what is to be
// written to the words table, which it does not touch (see wordsOp).
func (ix *Index) write(ctx context.Context, tx *sql.Tx, rd *reading) (sid int64, changed bool, words []wordsOp, err error) {
	liveState, liveJSON := liveRow(rd.sess.Live)
	err = func() error {
		s, st := &rd.sess, &rd.stats
		p := model.Parent{}
		if s.Parent != nil {
			p = *s.Parent
		}
		// Where the latest turn stands is shown with the session, and can change while no
		// turn does: a turn marked over adds nothing to it. A change to it is a change of
		// the session, while it is recent enough to be shown (see liveFor)
		var wasLive, wasStamp, wasMark string
		if err := tx.QueryRowContext(ctx, `SELECT live, stamp, mark FROM sessions WHERE source = ? AND key = ?`, rd.source, rd.ref.Key).
			Scan(&wasLive, &wasStamp, &wasMark); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		// A read that did not finish (rd.err) holds a torn transcript: it must not advance
		// the stamp to this read's fingerprint, or the next sync would take what is here
		// for the whole of it and never read the rest. The stamp is left as it was — ""
		// for a session new to the index, which the next sync reads again — and the mark
		// a whole read left is kept, not replaced by a torn read's empty one
		stamp, mark := rd.ref.Stamp, rd.mark
		if rd.err != "" {
			stamp, mark = wasStamp, wasMark
		}
		if wasLive != liveJSON && time.Since(s.UpdatedAt) < WaitingFor {
			changed = true
		}
		err := tx.QueryRowContext(ctx, `
INSERT INTO sessions (source, agent, key, stamp, reads, id, path, title, cwd, branch, model, version, platform,
  started_at, updated_at, archived, running, live_state, live,
  parent_session, parent_agent, parent_call, parent_run, agent_type, fork,
  turns, items, tools, failures, calls, tok_in, tok_out, tok_cr, tok_cw, tok_think, cost,
  last_ask, answer, first_id, last_id, error, read_ms, read_at, mark)
VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?, ?,?,?,?,?,?, ?,?,?,?,?,?, ?,?,?,?,?,?,?,?,?,?,?, ?,?,?,?,?,?,?,?)
ON CONFLICT (source, key) DO UPDATE SET
  agent=excluded.agent, stamp=excluded.stamp, reads=excluded.reads, reads_seq=sessions.reads_seq+1, id=excluded.id, path=excluded.path, title=excluded.title,
  cwd=excluded.cwd, branch=excluded.branch, model=excluded.model, version=excluded.version,
  platform=excluded.platform, started_at=excluded.started_at, updated_at=excluded.updated_at,
  archived=excluded.archived, running=excluded.running, live_state=excluded.live_state, live=excluded.live,
  parent_session=excluded.parent_session, parent_agent=excluded.parent_agent,
  parent_call=excluded.parent_call, parent_run=excluded.parent_run, agent_type=excluded.agent_type,
  fork=excluded.fork,
  turns=excluded.turns, items=excluded.items, tools=excluded.tools, failures=excluded.failures,
  calls=excluded.calls, tok_in=excluded.tok_in, tok_out=excluded.tok_out, tok_cr=excluded.tok_cr,
  tok_cw=excluded.tok_cw, tok_think=excluded.tok_think, cost=excluded.cost,
  last_ask=excluded.last_ask, answer=excluded.answer, first_id=excluded.first_id,
  last_id=excluded.last_id, error=excluded.error, read_ms=excluded.read_ms, read_at=excluded.read_at,
  mark=excluded.mark
RETURNING sid`,
			rd.source, rd.agent, rd.ref.Key, stamp, rd.reads, s.ID, s.Path, s.Title, s.Cwd, s.Branch, s.Model, s.Version, s.Platform,
			ms(s.StartedAt), ms(s.UpdatedAt), b2i(s.Archived), b2i(s.Running), liveState, liveJSON,
			p.Session, p.Agent, p.Call, p.Run, p.Type, b2i(p.Fork),
			st.Turns, st.Items, st.Tools, st.Failures, st.Calls,
			st.Usage.Input, st.Usage.Output, st.Usage.CacheRead, st.Usage.CacheWrite, st.Usage.Reasoning, st.CostUSD,
			rd.lastAsk, rd.answer, rd.firstID, rd.lastID, rd.err, rd.readMs, time.Now().UnixMilli(), mark,
		).Scan(&sid)
		if err != nil {
			return err
		}
		// A session another store of its CLI holds — a backup, another machine's copy, what
		// asq keeps — is a copy of the one the CLI's own store holds, when it does: link
		// says so once the sync is done (see counts there), and it is said now, so that a
		// first read does not count it twice until then. The CLI's own store is read first.
		if rd.source != rd.agent && s.ID != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE sessions SET copy_of = coalesce((
  SELECT CASE WHEN o.copy_of > 0 THEN o.copy_of ELSE o.sid END FROM sessions o
  WHERE o.id = ? AND o.source = ? AND o.parent_session = ? ORDER BY o.sid LIMIT 1), 0)
WHERE sid = ? AND copy_of = 0`, s.ID, rd.agent, p.Session, sid); err != nil {
				return err
			}
		}

		// The turns before a mark the read was taken up at are as the index holds them
		have := map[int]heldTurn{}
		rows, err := tx.QueryContext(ctx, `SELECT idx, hash, src FROM turns WHERE sid = ? AND idx >= ?`, sid, rd.from)
		if err != nil {
			return err
		}
		for rows.Next() {
			var idx int
			var h heldTurn
			if err := rows.Scan(&idx, &h.hash, &h.src); err != nil {
				rows.Close()
				return err
			}
			have[idx] = h
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		// The turns whose words are to be written again though their rows are not: those
		// another asq wrote, and the one that holds the title when it changed — which the
		// upsert above has just named, if it did (see wordsStale). A newer asq's table is
		// left to it: those are its to write (see wordsAhead)
		ahead, err := wordsAhead(ctx, tx)
		if err != nil {
			return err
		}
		stale := map[int]bool{}
		if !ahead {
			if stale, err = staleTurns(ctx, tx, sid); err != nil {
				return err
			}
		}
		put := func(t *turnRow, again bool) {
			op := wordsOp{id: turnRowID(sid, t.idx), again: again, row: t}
			if t.idx == titleTurn {
				op.title = titleWords(s.Title)
			}
			words = append(words, op)
		}

		var unwritten []int // stale turns whose words this read did not make: see below
		for i := range rd.turns {
			t := &rd.turns[i]
			old, known := have[t.idx]
			delete(have, t.idx)
			if known && bytes.Equal(old.hash, t.hash) {
				if !bytes.Equal(old.src, t.src) {
					// Rows another asq made, or this one before it named them: named now
					if _, err := tx.ExecContext(ctx, `UPDATE turns SET src = ? WHERE sid = ? AND idx = ?`, t.src, sid, t.idx); err != nil {
						return err
					}
				}
				if stale[t.idx] {
					if t.same {
						// Its words became stale after this read looked (see heldTurns), and
						// were not made: they are left for the next sync to write
						unwritten = append(unwritten, t.idx)
						continue
					}
					put(t, true)
				}
				continue
			}
			if t.same {
				// Another asq wrote the turn after this read looked, and the read holds no
				// rows to put in its place. The turn stays as that one wrote it, and the
				// session is read again, whole, at the next sync
				if _, err := tx.ExecContext(ctx, `UPDATE sessions SET stamp = '' WHERE sid = ?`, sid); err != nil {
					return err
				}
				continue
			}
			changed = true
			if known {
				if err := deleteTurn(ctx, tx, sid, t.idx); err != nil {
					return err
				}
			}
			if err := insertTurn(ctx, tx, sid, t); err != nil {
				return err
			}
			put(t, known)
		}
		// Turns the transcript no longer has go — unless this read did not finish, when
		// the turns it never reached are not gone, only unread, and stay as held
		if rd.err == "" {
			for idx := range have {
				changed = true
				if err := deleteTurn(ctx, tx, sid, idx); err != nil {
					return err
				}
				words = append(words, wordsOp{id: turnRowID(sid, idx), again: true})
			}
		}
		// The failures before the turns written, whose command may have passed in them
		if err := judged(ctx, tx, sid, rd); err != nil {
			return err
		}
		// Those of the turns before a mark the read was taken up at are not in the reading:
		// they are judged from what the index holds, now that it holds the turns after them
		if rd.from > 0 {
			if _, err := ix.judgeSession(ctx, tx, sid); err != nil {
				return err
			}
		}
		// Every turn the session has now holds the words this asq writes — which, in a newer
		// asq's table, that asq is still to write its own way
		if ahead {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM words_stale WHERE sid = ? AND idx >= ?`, sid, rd.from); err != nil {
			return err
		}
		for _, idx := range unwritten {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO words_stale (sid, idx) VALUES (?, ?)`, sid, idx); err != nil {
				return err
			}
		}
		// A turn before the mark whose words are to be written again — the one that holds
		// the title, when the title changed — has them made from what the index holds, and
		// written with the rest of the words
		for idx := range stale {
			if idx < rd.from {
				_, err := ix.refillSession(ctx, tx, sid, func(op wordsOp) error {
					words = append(words, op)
					return nil
				})
				return err
			}
		}
		return nil
	}()
	return sid, changed, words, err
}

// liveRow is where a session's latest turn stands as its row keeps it: the state, and the
// rest as JSON. A command waited on is kept to a line's worth: it is shown in a list.
func liveRow(live *model.Live) (string, string) {
	if live == nil {
		return "", ""
	}
	l := *live
	l.Command = txt.Truncate(l.Command, liveCommand, "…")
	data, err := json.Marshal(l)
	if err != nil {
		return "", ""
	}
	return l.State, string(data)
}

// liveCommand is how much of a command waited on a session's row keeps.
const liveCommand = 300

// staleTurns are the turns of a session words_stale names.
func staleTurns(ctx context.Context, tx *sql.Tx, sid int64) (map[int]bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT idx FROM words_stale WHERE sid = ?`, sid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]bool{}
	for rows.Next() {
		var idx int
		if err := rows.Scan(&idx); err != nil {
			return nil, err
		}
		out[idx] = true
	}
	return out, rows.Err()
}

// wordsOp is a turn's row of the words table to be written once everything else a
// transaction writes has been. The words table keeps what is written to it in memory, and
// writes it out as a segment of its own at the end of the transaction — and before any
// statement that might have to be undone alone, a write that fires a trigger among them,
// once the table is part of the transaction. Written between a session's other rows, a
// turn's words were a segment each, which the table then spent its time merging.
type wordsOp struct {
	id    int64    // the turn's rowid in the words table
	again bool     // the turn may have a row already, which goes
	row   *turnRow // what the turn holds now; nil when it is gone
	title string   // the session's title, for the turn that holds it (see titleTurn)
}

// putWords writes rows of the words table, by rowid: the table writes out what it has
// gathered whenever a rowid is lower than the one before.
func putWords(ctx context.Context, tx *sql.Tx, ops []wordsOp) error {
	slices.SortStableFunc(ops, func(a, b wordsOp) int { return cmp.Compare(a.id, b.id) })
	for _, op := range ops {
		if op.row == nil {
			if _, err := tx.ExecContext(ctx, `DELETE FROM words WHERE rowid = ?`, op.id); err != nil {
				return err
			}
			continue
		}
		if err := putTurnWords(ctx, tx, op.id, op.row, op.title, op.again); err != nil {
			return err
		}
	}
	return nil
}

// putTurnWords writes a turn's row of the words table, with its session's title when it is
// the turn that holds it (see titleTurn): a turn with no words of its own has none, and is
// not found by the title alone. again says the turn may have a row already, which goes.
func putTurnWords(ctx context.Context, tx *sql.Tx, id int64, t *turnRow, title string, again bool) error {
	if again {
		if _, err := tx.ExecContext(ctx, `DELETE FROM words WHERE rowid = ?`, id); err != nil {
			return err
		}
	}
	if t.words == [5]string{} {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO words (rowid, ask, reply, thinking, tool, output, title) VALUES (?,?,?,?,?,?,?)`,
		id, t.words[0], t.words[1], t.words[2], t.words[3], t.words[4], title)
	return err
}

func insertTurn(ctx context.Context, tx *sql.Tx, sid int64, t *turnRow) error {
	if _, err := tx.ExecContext(ctx, `
INSERT INTO turns (sid, idx, started_at, ended_at, last_at, first_seq, items, tools, failures, interrupted, error, hash, head, body, src)
VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		sid, t.idx, t.startedAt, t.endedAt, t.lastAt, t.firstSeq, t.items, t.tools, t.failures, b2i(t.interrupted), t.error,
		t.hash, t.head, t.body, t.src); err != nil {
		return err
	}
	for _, b := range t.bodies {
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO bodies (sid, seq, part, idx, data) VALUES (?,?,?,?,?)`,
			sid, b.seq, b.part, t.idx, b.data); err != nil {
			return err
		}
	}
	for _, u := range t.usage {
		if _, err := tx.ExecContext(ctx, `
INSERT OR REPLACE INTO usage (sid, idx, model, at, calls, tok_in, tok_out, tok_cr, tok_cw, tok_think)
VALUES (?,?,?,?,?,?,?,?,?,?)`,
			sid, t.idx, u.model, u.at, u.calls, u.u.Input, u.u.Output, u.u.CacheRead, u.u.CacheWrite, u.u.Reasoning); err != nil {
			return err
		}
	}
	at := t.startedAt
	if at == 0 {
		at = t.lastAt
	}
	for _, f := range t.files {
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO files (sid, idx, path, changed, at) VALUES (?,?,?,?,?)`,
			sid, t.idx, f.Path, b2i(f.Changed), at); err != nil {
			return err
		}
	}
	for _, f := range t.failed {
		var exit any
		if f.exit != nil {
			exit = *f.exit
		}
		var later Later
		if f.later != nil {
			later = *f.later
		}
		if _, err := tx.ExecContext(ctx, `
INSERT OR REPLACE INTO failures (sid, seq, idx, at, tool, kind, status, exit_code, command, output,
  command_key, later_idx, later_seq, later_at, later_command, judged) VALUES (?,?,?,?,?,?,?,?,?,?, ?,?,?,?,?,?)`,
			sid, f.seq, t.idx, f.at, f.tool, f.kind, f.status, exit, f.command, f.output,
			f.key, later.Turn, later.Seq, ms(later.At), later.Command, laterVersion); err != nil {
			return err
		}
	}
	return nil
}

// deleteTurn removes a turn's rows, but for its words: those go after everything else a
// transaction writes (see wordsOp).
func deleteTurn(ctx context.Context, tx *sql.Tx, sid int64, idx int) error {
	for _, q := range []string{
		`DELETE FROM turns WHERE sid = ? AND idx = ?`,
		`DELETE FROM bodies WHERE sid = ? AND idx = ?`,
		`DELETE FROM usage WHERE sid = ? AND idx = ?`,
		`DELETE FROM files WHERE sid = ? AND idx = ?`,
		`DELETE FROM failures WHERE sid = ? AND idx = ?`,
		`DELETE FROM words_stale WHERE sid = ? AND idx = ?`,
	} {
		if _, err := tx.ExecContext(ctx, q, sid, idx); err != nil {
			return err
		}
	}
	return nil
}

// deleteSession removes a transcript the store no longer holds.
func deleteSession(ctx context.Context, tx *sql.Tx, sid int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM words WHERE rowid >= ? AND rowid <= ?`, turnRowID(sid, 0), turnRowID(sid, maxTurnIndex)); err != nil {
		return err
	}
	// The failures before the turns, which would otherwise be marked to be judged again as
	// each turn goes (see failuresJudged)
	for _, table := range []string{"failures", "turns", "bodies", "usage", "files", "words_stale", "sessions"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE sid = ?`, sid); err != nil {
			return err
		}
	}
	return nil
}
