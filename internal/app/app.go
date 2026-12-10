// Package app is the program without a face: the index, the stores it is kept in step
// with, and the handful of operations every way in — the command line, the HTTP API,
// the MCP server, the page — is a rendering of.
package app

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/itswl/agent-session-query/internal/catalog"
	"github.com/itswl/agent-session-query/internal/index"
	"github.com/itswl/agent-session-query/internal/keep"
	"github.com/itswl/agent-session-query/internal/sources"
	"github.com/itswl/agent-session-query/internal/txt"
)

// Version is the release this binary is, set at build time; failing that, the module's
// version as Go recorded it (see moduleVersion).
var Version = "dev"

// Config says where the index is and which stores to read.
type Config struct {
	IndexPath string // empty: the default
	Stores    catalog.Config
	// State is the state directory (see StateDir), where what asq keeps of the sessions a
	// CLI deletes is written down (see internal/keep). Empty: nothing is kept.
	State string
	// Log is told what the program does to the index file of its own accord: a damaged one
	// set aside and made anew, one another asq removed or replaced followed. Nil tells nobody.
	Log io.Writer
}

// App is the open program.
type App struct {
	Index *index.Index
	Set   *catalog.Set

	mu       sync.Mutex
	running  chan struct{} // closed when the sync in flight ends; nil when none is
	caught   chan struct{} // closed when it has read what is new (index.SyncOptions.CaughtUp), or ends
	began    time.Time     // when the sync in flight began
	caughtAt time.Time     // when it caught up; zero until it has
	syncs    atomic.Int64  // how many reads of the stores have run
	last     time.Time     // when the last sync ended
	lastErr  error

	waits    waits    // the folders a look at a file is waiting in (see lookWait)
	pictures pictures // the pictures read from transcripts lately (see Picture)

	state   string     // where what is kept is written down; "" keeps nothing
	copyMu  sync.Mutex // one round of copying what is kept at a time (see keepUp)
	keepMu  sync.Mutex
	keepErr error // what went wrong the last time copies were made

	log io.Writer
}

// Open opens the index and resolves the stores.
func Open(cfg Config) (*App, error) {
	set, err := catalog.New(cfg.Stores, catalog.Env())
	if err != nil {
		return nil, err
	}
	path := cfg.IndexPath
	if path == "" {
		path = index.DefaultPath()
	}
	ix, err := index.Open(path)
	if err != nil {
		return nil, err
	}
	a := &App{Index: ix, Set: set, state: cfg.State, log: cfg.Log}
	if ix.Repaired != nil {
		a.say(ix.Repaired.String())
	}
	return a, nil
}

// say tells the log what the program did of its own accord.
func (a *App) say(what string) {
	if a.log != nil {
		fmt.Fprintf(a.log, "asq: %s\n", what)
	}
}

// Close releases the index.
func (a *App) Close() error { return a.Index.Close() }

// Stores names the stores this process reads. Every query is confined to them: an index
// file can hold what another configuration put there.
func (a *App) Stores() []string { return a.Set.Names() }

// Sync brings the index in step with the stores now. A sync already in flight is waited
// for instead of joined by a second one.
func (a *App) Sync(ctx context.Context, opts index.SyncOptions) (index.SyncResult, error) {
	a.mu.Lock()
	for a.running != nil {
		wait := a.running
		a.mu.Unlock()
		select {
		case <-wait:
		case <-ctx.Done():
			return index.SyncResult{}, ctx.Err()
		}
		a.mu.Lock()
	}
	done, caught := a.claim()
	a.mu.Unlock()
	return a.run(ctx, opts, done, caught)
}

// claim marks a sync as under way, from now. a.mu must be held, and no sync running.
func (a *App) claim() (done, caught chan struct{}) {
	done, caught = make(chan struct{}), make(chan struct{})
	a.running, a.caught, a.began, a.caughtAt = done, caught, time.Now(), time.Time{}
	return done, caught
}

// run is the sync a claim was made for.
func (a *App) run(ctx context.Context, opts index.SyncOptions, done, caught chan struct{}) (index.SyncResult, error) {
	a.syncs.Add(1)
	var once sync.Once
	up := func() {
		once.Do(func() {
			a.caughtUp(caught)
			close(caught)
		})
	}
	then := opts.CaughtUp
	opts.CaughtUp = func() {
		up()
		if then != nil {
			then()
		}
	}
	res, err := a.Index.Sync(ctx, a.Set.Present(), opts)
	if res.Reopened != "" {
		a.say(res.Reopened)
	}
	if err == nil {
		a.keepUp(ctx)
	}
	a.mu.Lock()
	a.running, a.caught, a.last, a.lastErr = nil, nil, time.Now(), err
	a.mu.Unlock()
	up()
	close(done)
	return res, err
}

// caughtUp notes when the sync that claimed caught caught up — only while it is the one in
// flight: called as a sync ends, the next may be claimed already, and has caught up with
// nothing yet.
func (a *App) caughtUp(caught chan struct{}) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.caught == caught {
		a.caughtAt = time.Now()
	}
}

// Fresh makes sure the index is as near to the stores as a question needs, and reports
// whether it is. That is one of three things:
//
//   - The stores were read no longer ago than maxAge. Nothing to do.
//   - They are being read now, and that read began while the one before it was still
//     fresh: the index is being followed, by a watcher or by a caller that came just
//     before. What it holds is what the stores held a moment ago, and the question is
//     answered from that. It is not held up for a read somebody else is already doing —
//     a transcript of fifty megabytes takes seconds to read again, an agent at work
//     makes it due again every few of them, and nobody asking for a list of sessions is
//     waiting for that.
//   - Nobody has read them for a while. They are read now, and the question waits for
//     that, at most wait: a first read of a large history takes longer than any one
//     question should, and the question is then answered from what has been read so far.
//     If a read is already under way, it is the one waited for; a second is not queued
//     behind it.
//
// What is waited for is what is new or changed in the stores. A read that goes on to read
// the rest again, because an adapter now reads it differently (index.SyncOptions.CaughtUp),
// does that after the question is answered — and looks at the stores no more until it is
// done, which on a large history is minutes. Once it caught up longer ago than maxAge, the
// index is not fresh, and waiting does not make it so.
func (a *App) Fresh(ctx context.Context, maxAge, wait time.Duration) bool {
	a.mu.Lock()
	if a.running != nil && !a.caughtAt.IsZero() && time.Since(a.caughtAt) > maxAge {
		a.mu.Unlock()
		return false
	}
	// running is closed once the sync in flight has read what is new: see above
	running, began, last := a.caught, a.began, a.last
	switch {
	case last.IsZero() && running != nil:
		// the first read is under way: it is the one waited for
	case running == nil && !last.IsZero() && time.Since(last) <= maxAge:
		a.mu.Unlock()
		return true
	case running != nil && began.Sub(last) <= maxAge:
		a.mu.Unlock()
		return true
	}
	if running == nil {
		// Claimed before the lock is let go, so that the questions arriving with this
		// one find it under way and wait for it, rather than each starting its own. The
		// sync outlives the question that started it: a first read is not thrown away
		// because one caller stopped waiting
		done, caught := a.claim()
		running = caught
		go func() { _, _ = a.run(context.WithoutCancel(ctx), index.SyncOptions{}, done, caught) }()
	}
	a.mu.Unlock()
	if wait <= 0 {
		select {
		case <-running:
			return true
		case <-ctx.Done():
			return false
		}
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-running:
		return true
	case <-timer.C:
		return false
	case <-ctx.Done():
		return false
	}
}

// Behind is how long the index has not looked at the stores while a sync that caught up
// with them reads the history again for a newer reading (see Fresh); 0 when it is not.
// Every session is in the index meanwhile; what changed in that time is not yet.
func (a *App) Behind() time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.running == nil || a.caughtAt.IsZero() {
		return 0
	}
	return max(time.Since(a.caughtAt), time.Nanosecond)
}

// Query is a selection of sessions as a person or an agent states it.
type Query struct {
	Source  string
	Project string
	// Dirs is one directory by the paths that name it, for the sessions in it or below
	// it (see index.Filter)
	Dirs     []string
	Branch   string
	Text     string
	Since    string // 7d, 12h, 2026-09-01, an RFC 3339 time
	Until    string
	Archived bool
	Agents   bool
	// State keeps the sessions whose latest turn stands so: working, waiting, idle, or
	// several of them, comma-separated
	State string
}

// Relative reports whether a project names a directory from the one asked from — ".",
// "..", "./web", "../api" — rather than a part of a path: "." is in every path.
func Relative(project string) bool {
	if project == "." || project == ".." {
		return true
	}
	for _, start := range []string{"./", "../", "." + string(filepath.Separator), ".." + string(filepath.Separator)} {
		if strings.HasPrefix(project, start) {
			return true
		}
	}
	return false
}

// Filter turns a query into the index's filter, confined to this process's stores.
func (a *App) Filter(q Query) (index.Filter, error) {
	f := index.Filter{Stores: a.Stores(), Source: q.Source, Project: q.Project, Dirs: q.Dirs, Branch: q.Branch,
		Text: q.Text, Archived: q.Archived, Agents: q.Agents}
	if q.Source != "" {
		if err := a.checkSource(q.Source); err != nil {
			return f, err
		}
	}
	var err error
	if f.Since, err = When(q.Since, time.Now()); err != nil {
		return f, fmt.Errorf("since: %w", err)
	}
	if f.Until, err = When(q.Until, time.Now()); err != nil {
		return f, fmt.Errorf("until: %w", err)
	}
	if f.State, err = states(q.State); err != nil {
		return f, fmt.Errorf("state: %w", err)
	}
	return f, nil
}

// states reads where turns may stand, as a person or an agent writes them: comma-separated.
func states(s string) ([]string, error) {
	var out []string
	for part := range strings.SplitSeq(s, ",") {
		part = strings.ToLower(strings.TrimSpace(part))
		if part == "" {
			continue
		}
		if !slices.Contains(index.LiveStates, part) {
			return nil, fmt.Errorf("%q is not one of %s", part, strings.Join(index.LiveStates, ", "))
		}
		if !slices.Contains(out, part) {
			out = append(out, part)
		}
	}
	return out, nil
}

// Window is the time bounds of a query, for the reports that are bounded by when things
// happened rather than by when a session was last written.
func (a *App) Window(q Query, defaultSince string) (index.Window, error) {
	since := q.Since
	if since == "" {
		since = defaultSince
	}
	var w index.Window
	var err error
	if w.Since, err = When(since, time.Now()); err != nil {
		return w, fmt.Errorf("since: %w", err)
	}
	if w.Until, err = When(q.Until, time.Now()); err != nil {
		return w, fmt.Errorf("until: %w", err)
	}
	return w, nil
}

func (a *App) checkSource(name string) error {
	for _, store := range a.Stores() {
		agent, _, _ := strings.Cut(store, "@")
		if store == name || agent == name {
			return nil
		}
	}
	if _, ok := catalog.Find(name); ok {
		return nil // a CLI this build reads, though not one configured here: an empty answer, not an error
	}
	return fmt.Errorf("unknown source %q (one of: %s)", name, strings.Join(a.Stores(), ", "))
}

// When reads a moment as people write one: "7d", "36h", "90m" or "2w" ago; "today",
// "yesterday" or a weekday's name, for the midnight that day began with; a date; a date
// and time; "all" or nothing for no bound. A day is this machine's: what an agent asking
// from elsewhere calls today may not be.
func When(s string, now time.Time) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" || s == "all" {
		return time.Time{}, nil
	}
	if back, ok := daysBack(strings.ToLower(s), now.In(time.Local).Weekday()); ok {
		y, m, d := now.In(time.Local).Date()
		return time.Date(y, m, d-back, 0, 0, 0, 0, time.Local), nil
	}
	if n := len(s); n > 1 {
		if amount, err := strconv.ParseFloat(s[:n-1], 64); err == nil && amount >= 0 {
			unit := map[byte]time.Duration{'m': time.Minute, 'h': time.Hour, 'd': 24 * time.Hour, 'w': 7 * 24 * time.Hour}[s[n-1]]
			if unit > 0 {
				return now.Add(-time.Duration(amount * float64(unit))), nil
			}
		}
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("unreadable time %q (want 7d, 12h, today, yesterday, monday, 2026-09-01 or 2026-09-01T08:00:00Z)", s)
}

// daysBack is how many days before today a day's name means: today 0, yesterday 1, and a
// weekday the latest of its name, today included — monday on a Monday is this morning,
// on a Sunday six days ago.
func daysBack(word string, today time.Weekday) (int, bool) {
	switch word {
	case "today":
		return 0, true
	case "yesterday":
		return 1, true
	}
	for day := time.Sunday; day <= time.Saturday; day++ {
		name := strings.ToLower(day.String())
		if word == name || word == name[:3] {
			return (int(today) - int(day) + 7) % 7, true
		}
	}
	return 0, false
}

// NoResume says why there is no command that reopens a session on this machine, or "" when
// there is one.
func NoResume(s *index.Session) string {
	if why := cannotResume(s); why != "" {
		return why
	}
	if readElsewhere(s) {
		spec, _ := catalog.Spec(s.Source)
		if keptCopy(s) {
			return spec.Title + " has deleted it, and what is read is the copy asq kept (asq keep), which " + spec.Resume + " does not look in"
		}
		return "it was read from " + s.Source + ", not from " + spec.Title + "'s store on this machine, which is where " + spec.Resume + " looks for it"
	}
	return ""
}

// cannotResume says why the session's CLI does not reopen it anywhere, or "".
func cannotResume(s *index.Session) string {
	spec, ok := catalog.Spec(s.Source)
	title := s.Agent
	if ok {
		title = spec.Title
	}
	switch {
	case s.Parent != nil:
		return "it is a subagent's transcript: a CLI reopens the session it ran in"
	case !ok || spec.Resume == "":
		return title + " has no command that reopens a session by its id"
	case s.ID == "" || spec.Resumable != nil && !spec.Resumable(s.ID):
		return title + " reopens a session by the id it keeps in its file, and this session's file has none"
	case spec.ResumeHere && !isAbsolute(s.Cwd):
		return title + " finds a session only from the directory it was worked in, and this session does not say which that was"
	}
	return ""
}

// readElsewhere says whether a session was read from a store its CLI does not look in on
// this machine: a store added by name — another machine's, a backup. A CLI reopens a
// session from its own store, and a copy of it is not there.
func readElsewhere(s *index.Session) bool {
	_, label, ok := strings.Cut(s.Source, "@")
	return ok && label != ""
}

// keptCopy says whether a session is read from the copies asq keeps (see internal/keep):
// its CLI has deleted it.
func keptCopy(s *index.Session) bool {
	_, label, _ := strings.Cut(s.Source, "@")
	return label == keep.Label
}

// Resume is the command that reopens a session in the CLI that wrote it, on this machine,
// with the cd it needs, or "" when there is none (NoResume says why).
//
// The session is found from anywhere — the CLIs resolve an id across working
// directories. What the directory decides is where the resumed agent then works: it
// inherits the one it is launched in, and anywhere but the session's own it carries on
// about files its tools can no longer reach.
func Resume(s *index.Session) string {
	if NoResume(s) != "" {
		return ""
	}
	return resumeLine(s, runtime.GOOS == "windows")
}

// ResumeThere is, for a session read from a store added by name, the command that reopens
// it where that store is its CLI's own — on the machine it came from — or "" when there is
// none. It is not a command for this machine, and is never given as one.
func ResumeThere(s *index.Session) string {
	if !readElsewhere(s) || keptCopy(s) || cannotResume(s) != "" {
		return ""
	}
	// That machine's shell is the one its paths are written for
	windows := runtime.GOOS == "windows"
	if isAbsolute(s.Cwd) {
		windows = !strings.HasPrefix(s.Cwd, "/")
	}
	return resumeLine(s, windows)
}

// resumeWords is the CLI, what it is told about the session's store (sources.Spec.ResumeStore),
// and the rest of the command that reopens the session — hermes, -p work, --resume — without
// the session's id.
func resumeWords(spec sources.Spec, s *index.Session) (cli string, store []string, rest string) {
	cli, rest, _ = strings.Cut(spec.Resume, " ")
	if spec.ResumeStore != nil {
		store = spec.ResumeStore(s.Path)
	}
	return cli, store, rest
}

// resumeLine is the command that reopens a session, for a shell on Windows or not.
func resumeLine(s *index.Session, windows bool) string {
	spec, _ := catalog.Spec(s.Source)
	cli, store, rest := resumeWords(spec, s)
	// a spec's words are plain: see ResumeArgs. A profile's name is a directory's, and is quoted
	cmd := cli
	for _, word := range store {
		cmd += " " + quoteArg(word, windows)
	}
	if rest != "" {
		cmd += " " + rest
	}
	cmd += " " + quoteArg(resumeID(spec, s.ID), windows)
	if isAbsolute(s.Cwd) {
		cd := "cd "
		if windows {
			cd = "cd /d " // or cmd stays on the drive it was on
		}
		cmd = cd + quoteArg(s.Cwd, windows) + " && " + cmd
	}
	return cmd
}

// ResumeArgs is what Resume says, as a program to run rather than a line for a shell:
// the CLI and its arguments, and the directory the session was worked in when that is
// known. None for a session no CLI reopens.
func ResumeArgs(s *index.Session) (dir string, argv []string) {
	if Resume(s) == "" {
		return "", nil
	}
	spec, _ := catalog.Spec(s.Source)
	cli, store, rest := resumeWords(spec, s)
	argv = append(argv, cli)
	argv = append(argv, store...)
	argv = append(argv, strings.Fields(rest)...)
	argv = append(argv, resumeID(spec, s.ID))
	if isAbsolute(s.Cwd) {
		dir = s.Cwd
	}
	return dir, argv
}

// resumeID is the id the CLI's command reopens a session by.
func resumeID(spec sources.Spec, id string) string {
	if spec.ResumeID != nil {
		return spec.ResumeID(id)
	}
	return id
}

// isAbsolute: a plain absolute path, Unix or Windows.
func isAbsolute(p string) bool {
	if strings.HasPrefix(p, "/") {
		return true
	}
	return len(p) >= 3 && (p[0]|0x20 >= 'a' && p[0]|0x20 <= 'z') && p[1] == ':' && (p[2] == '\\' || p[2] == '/')
}

// ShellArg quotes a value that is not plainly safe to paste into this machine's shell.
// Ids are normally uuids and pass through untouched; the quoting is there so that one
// carrying a space or a quote cannot turn a copied command into two.
func ShellArg(s string) string { return quoteArg(s, runtime.GOOS == "windows") }

// quoteArg quotes for sh, or for cmd.exe — where a single quote is just a character and
// only double quotes group.
//
// The Windows form is CRT/cmd quoting: embedded " is \", a trailing or pre-quote
// backslash run is doubled so it cannot escape the closing quote, % is doubled (the
// batch-file spelling; in an interactive cmd a %VAR% pair can still expand — a cwd
// carrying one is hostile input, and `asq resume --run` does not use this line at all
// on Windows, it execs argv directly), and CR/LF become spaces, since a newline in a
// pasted or executed line is a second command. Residual: !VAR! delayed expansion
// (cmd /V:ON only) cannot be escaped inside quotes.
func quoteArg(s string, windows bool) string {
	if windows {
		s = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s)
	}
	safe := s != ""
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune("-_./=@+:", r), windows && r == '\\':
		default:
			safe = false
		}
	}
	switch {
	case safe:
		return s
	case windows:
		var b strings.Builder
		b.WriteByte('"')
		slashes := 0
		for i := 0; i < len(s); i++ {
			switch s[i] {
			case '\\':
				slashes++
			case '"':
				b.WriteString(strings.Repeat(`\`, 2*slashes+1))
				b.WriteByte('"')
				slashes = 0
			case '%':
				b.WriteString(strings.Repeat(`\`, slashes))
				b.WriteString("%%")
				slashes = 0
			default:
				b.WriteString(strings.Repeat(`\`, slashes))
				b.WriteByte(s[i])
				slashes = 0
			}
		}
		b.WriteString(strings.Repeat(`\`, 2*slashes))
		b.WriteByte('"')
		return b.String()
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Decorate fills in what the index does not know about a session: how to resume it.
func Decorate(list []index.Session) []index.Session {
	for i := range list {
		Resumes(&list[i])
	}
	return list
}

// Resumes fills in how a session is resumed: here, or where the store it was read from is
// its CLI's own.
func Resumes(s *index.Session) {
	s.Resume, s.ResumeThere = Resume(s), ResumeThere(s)
}

// quote is how much of an ask or an answer a row of a list carries. The whole of either
// is the session's own to give, when it is read.
const quote = 400

// Listed prepares sessions for a list: how each resumes, and its last ask and answer cut
// to a row's worth. A page of fifty sessions with every final answer whole is a quarter
// of a megabyte nobody reads.
func Listed(list []index.Session) []index.Session {
	for i := range list {
		Resumes(&list[i])
		list[i].LastAsk = txt.Cap(list[i].LastAsk, quote)
		list[i].Answer = txt.Cap(list[i].Answer, quote)
	}
	return list
}

// ListedHits does the same for what a search found.
func ListedHits(res index.SearchResult) index.SearchResult {
	for i := range res.Hits {
		h := &res.Hits[i]
		h.Ask, h.Answer = txt.Cap(h.Ask, quote), txt.Cap(h.Answer, quote)
		Resumes(&h.Session)
		h.Session.LastAsk, h.Session.Answer = "", "" // the hit's own ask and answer are the ones that matter
	}
	return res
}
