# The page

```sh
asq serve --open        # http://127.0.0.1:7717
```

The page is the same record as the command line, for reading at length. It opens on **Now**:
where every agent stands, then the latest sessions. A box over any view finds a turn by its
words, a session is read as a timeline, and four reports say what a window of time added up
to. It is a client of the [HTTP API](api.md) and uses nothing else, so anything it shows can
be had from the API too.

![Now: where the agents stand, and the latest sessions](screenshots/sessions.png)

## The shell

On a desk, a rail stands at the left: the search, **Now**, the four reports, and the projects
sessions ran in — the seven most recently used, with the rest behind *N more*. *N more* lists
them all. The list takes the room the rail has, fading at its foot while it has more beyond;
where that is not enough for the first of them, it is scrolled to there; *Fewer* leaves the
seven again. Chosen there, a project narrows
the view on screen. One chosen elsewhere is listed with the seven all the same — and first of
them, where it comes from behind *N more*. From a session, it opens that project's list. At
the rail's foot are the status, the help, the theme, and, where the server was started with a
token, the way to sign out.

On a phone there is a bar — the name, the status, the search, and ⋯ for the theme, the help
and the way out — and five tabs at the bottom: **Now, Digest, Failures, Files, Usage**. They
take the safe areas of a notched screen, so nothing sits under the home indicator.

On a phone a session is read with none of this around it: the bar and the tabs stand aside, and
the session's own bar says the way back. On a desk the rail stays.

Installed as an app, it opens on a shortcut: *Search*, *Failures* or *Digest*, from the icon's
menu. Opened again while it is already open, the window there is brought forward rather than a
second one started.

## Now

The first thing on the page is the board: every session where something is waited on — an agent
waiting on a call it made, an agent waiting for you, an agent at work — in three lanes, in the
order they matter.

- **Waiting on a call** — a call made and not yet answered: a command still running, or a prompt
  asking permission to run it, which a transcript does not tell apart. The row says what:
  *waiting on Bash: npm run build*, and for how long. It opens the session at that step.
- **Your turn** — the agent is done and the next move is yours. The row says the last thing the
  agent said. It opens the session at its latest turn, the answer showing.
- **At work** — nothing is asked of you. The row says what the agent said last while it works.

Where an agent stands is read from its transcript
([which CLIs say it](sources.md#where-a-turn-stands)). *Working* is said for ten minutes after
the transcript was last written — an agent at work writes as it goes — and the other two for a
day. A session none of this is said of is marked *live* while it was written to in the last two
minutes.

A lane shows its four most recent sessions (two on a phone) and its heading counts them all.
*N more* opens the list narrowed to that lane, and a chip at the top of the list says which, with
× to take it off. A lane with nothing in it says so, in its own words: *Nothing is waiting on
you*. On a phone the board is folded to one lane at a time, its heading opening it. The board
is asked for on its own: where it could not be had, it says so, and the list beneath is not
held up.

Beneath the board, one line says what the window added up to — *Last 24 hours: 9 sessions · 14
turns · 12m of agent time · 2.3M tokens · 9 files changed · 2 failures still open*. Each figure
is the way to the view that says more of it, in the same window; the failures are counted as
[the failures report counts them](#reports), so the figure in red is what is still to see to.
The window is the list's; all of it counts the last day, which is what *now* adds up to.

Beneath that, the log: sessions by day, newest first, fifty at a time — all but the ones on the
board, since nothing is on the page twice. A row is the session's title, when it was last written
to, its last ask and how it was answered, and the facts worth scanning for: where its agent
stands, in words; which CLI; how many turns and tool calls; how many of those failed and how
many of those the same command passed later — in red while one has not, muted once each has;
subagents, project, branch. A session its CLI did not name is titled by how its first ask
begins, and while that is its last ask too, the line beneath the title is the answer alone,
which a phone has room for.

What changed since you last looked is marked too: a session begun since is *new*, one begun
before and written to since is *updated*, and a line — *Changed since your last visit · Today
14:05* — runs above the first row that is older. The time is when you last looked at the list
before this visit. A visit lasts while the page is looked at: a reload, Back from a session or
a few minutes in another tab do not end it, so the marks stay while they are worked through.
Five minutes away — the page hidden or closed, the machine asleep — does, and the next visit
is marked from when you left. *Mark as seen* on the line clears the marks at once. A first
visit marks nothing.

Above the board is the scope of the list: the window — **24 hours, 7 days, 30 days, All time** —
the project, and *Filters*. The filters are the stores (each with how many sessions of it the
list shows), archived sessions, subagent transcripts, and, once the list is narrowed to one, the
branch. A row's branch is a filter too: a tap on it narrows the list to the sessions on that
branch (a branch whose name contains it, as on the command line), and *All branches* takes it
off. A row's CLI narrows it to that store the same way.

A menu stays on screen. One that would run past an edge of the window is moved in from it, and
one that has no room beneath it — as the theme has at the foot of the rail, on any desk —
opens over its button instead.

All of it lives in the address, so a narrowed list can be bookmarked and Back goes where you
expect. A filtered list is marked from the same time as the whole one, and looking at it counts
as looking at the list: if it did not, someone who always reads one project would find
everything in it marked. The window and the project go on from here to every other view; see
[one window and one project throughout](#one-window-and-one-project-throughout).

**Hand off** makes a [pack](cli.md#handing-over) of what the list selects, for another agent:
what was asked and answered in its most recent sessions, as Markdown, made by the server as `asq
pack` makes it. A sheet says what it covers — the latest turn of each session, or every turn;
the 10, 20 or 50 most recent — and draws it, with a button that copies it whole.

## Finding a session

The search is one box, opened over whatever is on screen: `/`, ⌘K or Ctrl K, the field in the
rail, the glass on a phone's bar. A session on a phone has no bar of the page's: from there the
search is a step back to a view, and the glass in a session's own bar looks in that session
alone.

![The search over the page](screenshots/palette.png)

Empty, it lists the five views, in the scope they were left in: the arrows move to one and Enter
goes there. A session's reference pasted whole — `claude/3f2a9c1e`, with `#4` or `#4.31` on the
end — is a place to go, not a thing to look for: Enter opens it.

With words in it, it answers as they are typed: the best few turns, each under its session's
title and number, with what was asked there, the line the words were found in, when, and how many
of its calls are still failing. The arrows move through them, Enter opens the one on them, Esc
closes the box and leaves the page as it was. A turn opens at the step that matched; when the
words are in its ask, at the turn, whose ask is showing already. At the foot is how many turns in
how many sessions were found, and **All results**, the search page.

The query syntax is the [command line's](cli.md#finding); `?` shows it, and the box's own foot
says the start of it. The search keeps the list's filters, and from anywhere else the project
being followed.

The search page has everything a search can say about why it found what it did. Results are
**turns**, best match first, each under its session's title with what was asked there and the
lines the words were found in — a reply, the reasoning, a tool's input or its output — with the
matches marked and the other forms of a word found (*retried* for retries) among them, how many
of its calls failed and how many of those passed later, and whether its work ended on an *error*
— its first line on hover — or the person stopped it. When no turn holds every word, a note
above the results says so and names any word no turn holds, and the results are the turns that
come closest, each saying which words it lacks. When the filters kept the search from matching,
it says how many turns outside them match, with a link that clears them — or, for a match only
archived sessions hold, includes those; when none do, it names the words turns outside them hold.
The page's own box keeps the address current as it is typed in, so a search can be linked to.
Nothing in the results is marked as new: they are ranked, not dated, so there is no line where
the older ones begin. A search is not a look at the list either, and does not move the time the
list is marked from.

![Search results](screenshots/search.png)

## A session

`/s/<store>/<id>` — the address is the session's ref, and `#4` on the end is turn 4, `#4.31`
step 31 in it. Any of these can be pasted to someone with the same history. `#4` brings turn 4
into view and leaves its steps as they are — the answer is what is usually come for, and the
steps hide it; `#4.31` opens the turn's steps to show that step.

The bar that stays at the top has the way back, where the session's agent stands — in a lamp and
in words, while there is something to stand at: *working*, *waiting on Bash: npm test*, *your
turn* — the title once the page's own has scrolled away, find, **Brief**, **Keep** and ⋯, which
holds *Export* (Markdown, JSON, JSON Lines or a standalone page), *Copy the reference* and *Copy
the resume command*. On a phone the bar has find and ⋯ alone: *Brief* and *Keep* stand in the
session's head.

![A session](screenshots/session.png)

The head says what the session is: the title; a line of facts — the CLI's mark, the project, the
branch, the model and its version, where its agent stands; and, on a desk, a card with when it
ran, its totals — turns, tool calls, *Failed*, in red while one is still open, *Passed later*,
tokens in and out, the share of the prompt that came from cache, and its cost where its CLI
recorded one — and the command that reopens it in its own CLI, with a button that copies it.
For a session read from a store added by name, that is the command for the machine it came from,
labelled so. On a phone the facts are one line, and a row of **Brief**, **Keep** and *Details*;
*Details* opens the rest as a sheet from the bottom.

**Keep** keeps a copy of the session and its subagents in asq's own folder, so that it stays
when its CLI deletes it ([`asq keep`](cli.md#maintaining)); pressed again, it stops. It is
offered for the CLIs that delete their own sessions, says *Kept* while it is kept, and a session
read from the copy says *kept copy*. A subagent's transcript links to the session it ran in, and
a session lists its subagents beneath its head, folded when there are more than six.

### Where the reader is

Where the reader is in a session is said three ways: by the bar at the top, which says where the
agent stands; by the outline of the turns, or the strip that stands in for it; and by the line down
the timeline, whose nodes say how each turn ended.

On a wide desk — from 1180px — and for a session of up to 300 turns, an **outline** of the turns
stands beside the timeline: each by its number, a dot for how it ended, and how its ask begins.
The one in view is marked and kept in sight as the page is read; a turn gone to by its number is
marked the same way. *Failed only* folds it to the turns that went wrong — one with a failed call
still open, or one whose work ended on an error — whenever there are any.

Everywhere else — a narrower desk, a phone, or a session too long to list — a **strip** stands
under the bar instead: every turn as a mark, as tall as the turn was long and in the colour of
how it ended. A pointer on it goes to the turn beneath, and drags along it; with the keyboard,
when it has the focus, ← and → step, Home and End go to the ends. Beside it, the turn in view is
a number that can be typed over — `12`, Enter, goes to turn 12 — with the count of them all
after it, and the way to the next failed turn, to the top and to the newest turn.

Down the timeline itself, the turns: for each, the ask in full, a line of facts (what kinds of
tool calls, files changed, tokens), and the answer. *3 files changed* opens the list of them,
named from the session's directory, each a link to [Files](#reports) at that path, for how it
stands now. A turn with failed calls says how many, in red, unless the same command passed later
for each of them — in that turn or the three after it, [as failures judges it](api.md#reports) —
when it says so, muted: those were steps of the work, not where it stands. A turn whose work
ended on an error — a provider that refused the call, a call to the model that failed — says
*error* and the error's first line, in red, and the line whole on hover: before any calls that
failed, and rather than *interrupted* when it was stopped too, since the error says why. One the
person stopped says *interrupted*. The turn the agent is at says *working* or *waiting* while the
session does, rather than how it ended. Only this outline is loaded up front — a long session is
megabytes — and a turn's steps are fetched when it is opened.

![A turn's steps](screenshots/session-steps.png)

Opened, a turn is its steps in order. A tool call is one row — what kind of call, by its mark;
the tool, what it was given, how it ended, how long it took — that opens to its input and output.
Long output arrives as its head and tail; *Show all* fetches the rest. Reasoning and injected
context are folded; a compaction or an interruption is a labelled divider, and an event the CLI
writes as a matter of course — a step's length, the settings a session opened with — a quiet
one; rows a forked agent copied from its parent are grouped and dimmed. A call that started a
subagent links to it.

A picture pasted into the ask, or returned by a tool — a screenshot — is shown beneath it once
the turn is opened, read from the transcript then, and opens whole in a tab of its own; the row
of a call that returned one says *1 picture*. The page shows PNG, JPEG, GIF and WebP the
transcript holds, up to 8 MB. Any other file — a PDF, an SVG, a picture the transcript only
names — is its mark in the text alone: `[image · svg · 2 KB]`.

How a call ended is said by its mark and, when it is anything but fine, in words: *error*,
*interrupted*, *no result yet* — and **outcome not recorded** when the CLI wrote down no outcome
at all, which is not the same as success and is not shown as one.

While a session is being written the page follows it: new turns appear, open turns refresh, and
if you were reading at the end you stay at the end. Scroll up and it leaves you where you are;
the button at the bottom takes you back to the newest turn, or turns following off.

**Find** looks in this session alone, in every turn — the browser's own find sees only the steps
of the turns that are open. It takes the [search's syntax](cli.md#finding) and lists the turns
that hold the words in the order of the session, each with the lines they were found in; one
opens its turn at that step. When no turn of the session holds them all, it lists those that
come closest, and says what each lacks. Enter or the arrows beside the box step through them, the
first step from the turn in view, and Shift+Enter steps back. A session's subagents are sessions
of their own, and are found on their own pages. It is `f`, or the glass in the session's bar.

### Handing a session on

**Brief** opens the [handoff brief](cli.md#handing-over) in a sheet — at the right of a desk,
from the bottom of a phone's screen — with a button that copies it whole. It covers the latest
turn; or, chosen above it, the turn in view and every turn after it (*From #7*), since what to
hand over is where the reader has got to as often as where the session ended; or the whole
session. A sheet scrolls by itself — a wheel, a finger, or the arrow keys, Page Up, Page Down,
Home and End with the focus in it — and the page beneath it stays where it was.

![The handoff brief](screenshots/brief.png)

## Reports

Four reports say what a window of time added up to: **Digest** per project, **Failures**, **Files**
and **Usage**. Each has the same head: the window and the project.

### One window and one project throughout

Every view offers the same windows, in the same words: **24 hours, 7 days, 30 days, All time**.
They roll — the last 24 hours, not today — so a window reads the same whenever it is asked. A
window and a project, chosen once — in a view's own head, or a project in the rail — go with you
from view to view: every link in the rail and every tab carries them on, through a session read
on the way. Each view's address names them, so a narrowed view can be bookmarked and Back undoes
the choice. Esc from a session goes back to the list or report it was opened from as it was, its
project and its window; a session opened from neither goes back to the sessions of the project
being followed.

A view whose address names no window opens with its own: the list and Usage all time, Failures,
Files and the Digest the last week. The figures of the Now page count the list's window. Each
report says its scope in what it found — *3 failed calls in work/api in the last 7 days* — and
has × beside a project for all projects again. A project named in a report — a row of Usage's
table, a heading of the Digest — opens its sessions in the window the report is of, since that is
what its figures count.

The store does not travel: it stays a filter of the list, which a search takes too. The reports
are of a project's work, and Usage and the Digest say for themselves which stores did it —
narrowed to one, they would have nothing to compare.

**Usage** — every window at once as figures, whichever is chosen, the chosen one marked as the
one the rest adds up to; how long agents worked in each; the last thirty days as stacked bars
(cache reads, cache writes, new input, output; *Without cache reads* rescales to what is left,
since cache reads are usually most of it); then, in 30 days and all time, the window by week
(keyed by the Monday each begins on), and in all time by month, the latest twelve of each; then
tables by model, store, project and session over the chosen window, which each names — with how
much of the output was reasoning, where the provider said, and the share of the prompt that came
from cache; a session is its title, opening it, with its subagents' tokens in it. Every table but
the models' ends with *Agent time*, how long agents worked on its turns. *New input* is the part
of the prompt neither read from cache nor written to it: with the two cache columns it is the
whole prompt, which the command line and a session's page call *in*. Every rounded figure
carries its exact value on hover, and the chart can be read as a table. The reports are in tokens
and time: a session's own cost, where its CLI recorded one, is on the session's page and [is not
summed](cli.md#measuring).

![Usage](screenshots/usage.png)

**Failures** — the tool calls that failed in the window: the command, how it ended, the end of
what it printed, a link to the step, and where the same command passed later. *Still open* keeps
the ones whose command did not, and counts them; *Every failure* lists them all. *Newest first*
is one row a call; *By command* is one entry per command that failed — how often, how many still
open, in how many sessions, and the latest — the ones still open first. The chips below narrow to
one tool. A failure since you last looked at Failures is marked *new*, by the same visits as [the
log](#now); the count above says how many, beside its *Mark as seen*. A window with none says how
many came before it, with a link to all time.

![Failures](screenshots/failures.png)

**Files** — the turns that changed a file in the window, newest first, each with the ask that
led to it and how the file stands now against what that turn left: *as this turn left it*,
*written since*, *changed since*, *not written since*, *deleted* — judged on this machine, from
the file itself ([how](api.md#reports)). A file whose folder cannot be read in time — on a Mac,
macOS asking on its screen whether `asq` may read Documents or Desktop — is listed without it,
and the page names the folder ([on macOS](deploy.md#keeping-it-running)). The box narrows to
paths that contain what is typed; *Read or changed* adds the turns that only read them.

![Files](screenshots/files.png)

**Digest** — the window's figures: sessions, turns, tool calls, the failures still open, projects,
how long agents worked, tokens, files changed; most of them are the way to the view that says
more of the figure, in the same window. Then the same window per project: sessions, turns, tool
calls and failures — how many of them passed later too — how long agents worked, tokens, files
changed by kind, which models and CLIs did the work; then the project's latest sessions, each
opening it, with how its turns in the window ended — its calls that failed, and whether its last
turn ended on an *error* or was *interrupted* — and the last thing its agent said. Above the
projects, *When agents worked* is the week by hour, on the clock of the machine `asq` runs on,
each hour as dark as the time agents worked in it, and each day's time at the end of its row.

![Digest](screenshots/digest.png)

## Keys

| | |
|---|---|
| `/` · ⌘K | the search, over whatever is on screen (Ctrl K too) |
| `j` `k` | next, previous — a row of the board or the log, a turn in a session |
| `Enter` | open |
| `o` | show or hide a turn's steps |
| `e` | expand every step of the opened turns |
| `g g` · `G` | top · bottom |
| `12 G` | turn 12 of a session |
| `x` `X` | next, previous failed turn — after the one in view, and round from the end: one with a failed call still open, or one that ended on an error; a turn whose failures all passed later is passed over |
| `←` `→` | on the strip, when it has the focus: the turn before, the turn after |
| `f` | find in this session |
| `Esc` | back to the list or report a session was opened from — or, with the search, the find or a sheet open, closes it |
| `?` | search syntax and keys |

## Dark, small, signed in

The page follows the system's colour scheme, and the theme is a choice of three — *As the
system*, *Light*, *Dark* — made the same way on a desk (at the foot of the rail) and on a phone
(in ⋯). A choice can be undone, and the system followed again. On a phone the browser's own bar
is told the colour too. An iPhone's Home Screen app takes no colour given to the bar above the
page while the page is open, so a theme chosen there is kept and the page is loaded again in
it, with the colour said before anything is drawn. It is laid out for a phone as well as a
desk: the board folds, the outline gives way to the strip, a sheet comes from the bottom
instead of the side.

<p>
<img src="screenshots/sessions-dark.png" width="62%" alt="Now, dark">
<img src="screenshots/phone-now.png" width="27%" alt="Now on a phone">
</p>

<p>
<img src="screenshots/phone-session.png" width="27%" alt="A session on a phone">
</p>

When the server was started with a token the page asks for it once and nothing else is shown
until it has it. The token is exchanged for a cookie that script cannot read, and is not kept by
the page. See [who may ask](deploy.md#who-may-ask).

If the index is still reading a large history, the status says how far it is and what is on
screen covers what has been read. If a store could not be read, a notice says which and why: an
empty list is never the only sign that something broke. If no store held a session at all, the
list says where the server looked — each store's place, and whether it is there and could be read
— and that `asq doctor` on that machine says more.

Which `asq` is running is at the foot of the help (`?`), with a link to what that release
changed. A page left open while the server was upgraded still runs the page it was loaded with;
it says so, and offers to reload. A server whose binary an upgrade replaced goes on with the old
one until it is restarted; the page says that too, an open one within a few seconds of the
upgrade.

Opened when the server cannot be reached — the machine asleep, the tunnel to it down — the page,
or the app installed from it, says so on a page of its own, with *Retry*, where it would show the
browser's error or the tunnel's. A service worker keeps that page and what it is drawn with, and
nothing else: no answer of the API, nothing of the record, so there is nothing to show until the
server answers again. Each version of the page brings its own, and lets the last one go. A
browser allows a service worker only over HTTPS or on this machine; a page served over plain HTTP
to another one has none, and shows the browser's error.

## Quick, and quiet

**Going from one view to another is not a wait.** Each view keeps what it was last answered for
as long as the page is open. Opened again, it draws that at once and asks for the fresh answer
behind it; an answer that has not changed draws nothing, so what is under the pointer stays
there. If the fresh answer cannot be had, what was drawn stays, and a line above it says that it
could not be refreshed and why, with a way to try again: a failure does not take away what was
there, and what was there is not passed off as current. The next answer that comes takes the
line away.

A list is kept by its address. Back from a session returns to it whole and to where it was read,
the board and all, and the rows that changed meanwhile are folded in where they stand. The link
in the rail and a filter taken off again show it at once from its top, and its first page then
becomes what the server says now: what was kept below it may no longer match — the last 24 hours
have moved on — or be gone. A search comes back whole on Back too, but is asked for afresh any
other way, since what it found is ranked rather than dated and cannot be brought up to date row
by row. Pointing at a view's link asks for it before the click lands. A picture drawn is drawn
again from what the page has, so a turn refreshed as it is written does not fetch its pictures
again. Nothing of this outlives the page, and all of it is dropped when the sign-in is lost. What
the browser keeps longer is the theme; for the marks of what changed since you last looked, times;
for the tab's life, which notices were dismissed in it, as a hash of what they said: no answer, no
text, no id; and the service worker's page for when the server cannot be reached
([above](#dark-small-signed-in)).

**The status says one of three things**: *up to date*; *reading 412 of 1,276…* while the index
catches up — a first read, or many transcripts after a while away; *reconnecting…* if the
connection has been gone for more than a moment. It is said at the foot of the rail, and on a
phone by the dot in its bar. It does not report the reading that follows a session as it is
written. With an agent at work that never stops, and the page shows its result anyway: a
change moves a session between the lanes of the board, and brings a new turn into a session
being read, without the page being asked.

**A tab nobody is looking at asks for nothing.** Changes that arrive while the page is hidden
are remembered as one fact — something changed — and fetched when it is looked at again. After a
minute hidden it lets go of the stream as well, so the server stops following the stores closely
for the sake of a tab in the background. A tab opened in the background counts that minute from
when it loaded, and one whose stream was being reconnected when the minute ran out does not open
it again until it is looked at.

## How it is built

By hand, and that is a decision rather than an economy.

- **No build step, no dependencies.** HTML, CSS and ES modules, embedded in the binary as they
  are: `web/` is what the browser gets. There is nothing to install, audit or keep up to date,
  and `asq serve --page-dir web` serves the directory live for working on it.
- **Laid out by a few modules that ask the page for nothing.** What the board shows of three
  answered lists (`board.js`), and the scope a view's address is read from and written to
  (`scope.js`), are worked out apart from the page and run in node in a test, so that the
  arithmetic of the lanes and of the addresses is tried where it can be seen to fail.
- **Transcript text never becomes markup.** A transcript is other people's text — model output,
  tool output, whatever a web page said to an agent. Every string from the API reaches the page
  as a text node or an attribute value, through one element-building function that refuses the
  alternatives. The Markdown rendering of replies is a small subset (code, emphasis, lists,
  links to `http` and `https` only) built as nodes, not parsed into HTML.
- **A policy that enforces it.** The page is served with a Content-Security-Policy that allows
  scripts and styles from its own files only — no inline script, no inline style, no other
  origin, no framing. If the rule above were ever broken, the injected text still could not run.
  Pictures come from its own origin too: a transcript's are sent by the API, as the picture
  their bytes are and nothing else.
- **Replies that are not pages.** What the API sends is JSON with no `<`, `>` or `&` in it —
  they travel as `\u003c`-style escapes — so a reply opened where a page was expected is text.
- **Named for what they are.** The page asks for its script, its style and its fonts under
  `/a/<tag>/`, where the tag is a hash of all its files; under that path they are kept for good.
  A new version is new paths, so a browser — or a cache in between that keeps scripts whatever
  the server says, as Cloudflare does for four hours by default — never runs a page the server
  no longer is. By their own paths the files are still served, and asked for again each time.
- **Tested for what a bundler would have caught.** `web/web_test.go` checks that every module a
  module imports exists, that everything the page points at is embedded, that no script uses a
  sink that turns text into markup, that the HTML needs nothing inline, and that the browser is
  written the theme and times and nothing else. `web/board_test.go` checks that every width the
  scripts ask of the window is one the style lays out by, since a board that folds where nothing
  opens it is a blank lane, and runs, as they are in node, the placing of what asks nothing of
  the page: where a menu goes so that it stays on screen, and which of the rail's projects stand
  behind *N more* — said of every one, since the button opens nothing if the list ends before
  they do.

The stream that keeps it live carries no content — only which sessions changed — and the page
asks for what it is showing. So a missed event costs a stale row until the next one, never a
wrong one.
