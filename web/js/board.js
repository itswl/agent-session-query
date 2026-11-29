// The board is the first thing the page says: which sessions wait on the person, which are
// the person's move, and which have an agent at work — and, beneath it, what a window added
// up to. It lays out what the list answers; it asks for nothing itself, so it runs in node.

import * as f from './format.js';

// The lanes, in the order they matter: a call waited on can have been waiting for hours; a
// session where it is the person's turn is waiting for an answer; an agent at work needs
// nothing. state is what the list is asked for, and the key of the list it answers.
export const LANES = [
  { key: 'waiting', state: 'waiting', label: 'Waiting on a call', icon: 'clock', none: 'Nothing is waiting on you' },
  { key: 'yours', state: 'idle', label: 'Your turn', icon: 'reply', none: 'No answer is waiting for you' },
  { key: 'working', state: 'working', label: 'At work', icon: 'now', none: 'No agent is at work' },
];

export const NEEDS_YOU = 'waiting,idle';

// labelOf is a lane's own words, for a mark beside them or a reader that goes by them
export const labelOf = (lane) => (lane === 'live' ? 'Live' : LANES.find((l) => l.key === lane)?.label || '');

// laneOf is the lane a session stands in, by what its transcript says: '' for one said
// nothing of, which most are. live is one written to just now whose CLI does not say.
export function laneOf(s) {
  switch (s?.live?.state) {
    case 'waiting': return 'waiting';
    case 'idle': return 'yours';
    case 'working': return 'working';
    default: return s?.active ? 'live' : '';
  }
}

// lanes lays three answered lists out for the board: each lane's rows, at most most of
// them, how many there are in all, and how many are left off the board.
export function lanes(lists, most) {
  return LANES.map((lane) => {
    const got = lists[lane.key] || { sessions: [], total: 0 };
    const all = got.sessions;
    return { ...lane, rows: all.slice(0, most), total: got.total || all.length, more: Math.max((got.total || all.length) - Math.min(all.length, most), 0) };
  });
}

// apart is the sessions of the list that the board does not already show: the log beneath
// it is these, so that nothing is on the page twice.
export function apart(sessions, shown) {
  const onBoard = new Set(shown.flatMap((lane) => lane.rows.map((s) => s.ref)));
  return sessions.filter((s) => !onBoard.has(s.ref));
}

// since is for how long a session has stood where it does, in a person's words: "for 12m",
// "for 3h 20m"; '' when its transcript does not say when it came to stand so, or when that
// was less than a minute ago.
export function since(live, now = Date.now()) {
  const t = f.when(live?.since);
  return t && now - t >= 60e3 ? `for ${f.work(now - t)}` : '';
}

// what a lane's row says of its session, in its own words: the call waited on, the answer
// waiting to be read, or what the agent said last while it works. A session whose turn
// ended without an answer — on an error its provider turned away — says what was asked.
export function says(s, lane) {
  if (lane === 'waiting') {
    const l = s.live || {};
    const what = l.command || (l.file ? f.shortPath(l.file) : '');
    return { lead: `waiting on ${l.tool || 'a call'}`, what, code: true };
  }
  if (lane === 'working') return { lead: 'at work', what: f.firstLine(s.answer || s.lastAsk, 160), code: false };
  return { lead: '', what: f.firstLine(s.answer || s.lastAsk, 160), code: false };
}

const KINDS = ['code', 'test', 'docs', 'config'];

// pulse is what a window added up to, figure by figure: what the digest counts. Each figure
// says which view says more of it (to), and the failures say how many are still open — the
// count a person wants before any other. Nothing was asked in the window: an empty pulse.
export function pulse(t) {
  if (!t?.sessions) return [];
  const out = [{ to: 'sessions', text: f.plural(t.sessions, 'session') }];
  if (t.turns) out.push({ to: '', text: f.plural(t.turns, 'turn') });
  if (t.agentMs > 0) out.push({ to: 'usage', text: `${f.work(t.agentMs)} of agent time` });
  const tok = f.totalTokens(t.usage);
  if (tok > 0) out.push({ to: 'usage', text: `${f.tokens(tok)} tokens` });
  const files = KINDS.reduce((n, k) => n + (t.changed?.[k] || 0), 0);
  if (files) out.push({ to: 'files', text: `${f.plural(files, 'file')} changed` });
  // A failure is still open while the same command has not passed since; those are the ones
  // to see to, and the only ones the pulse makes something of
  const open = Math.max((t.failures || 0) - (t.passedLater || 0), 0);
  const failed = `${f.num(t.failures)} failed${f.later(t.failures, t.passedLater)}`;
  out.push(open
    ? { to: 'failures', open: true, text: f.plural(open, 'failure still open', 'failures still open'), title: `${failed}, by the rule of the failures report` }
    : { to: 'failures', text: t.failures ? 'nothing still failing' : 'no failure', title: t.failures ? `${failed}: each was a step of the work, not where it stands` : '' });
  return out;
}

// The window the pulse counts: the one the list is seen in, when it names one; else the
// last day, which is what "now" adds up to.
export const pulseWindow = (since) => since && since !== 'all' ? since : '24h';
