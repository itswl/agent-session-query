// Where a session's latest turn stands, as its transcript says it (docs/model.md, "Where a
// turn stands"): the agent at work, waiting on a call, or done and waiting for the person.
// Said only for the CLIs that record it, and only while the transcript was written recently
// enough to believe it; a session it is not said of is marked live while it is written to.
//
// The mark beside a session says where it stands without words (dom.js: mark, lamp); this
// is the words, for a row's facts.

import { h } from './dom.js';
import * as f from './format.js';
import { laneOf, since } from './board.js';

// What the list is narrowed to for the sessions that wait on the person.
export { NEEDS_YOU } from './board.js';

const SINCE = (l) => (l?.since ? ` since ${f.stamp(f.when(l.since))}` : '');

// standing is the words a session's facts carry, or null. href, for a session that waits on
// a call, makes them a link to that call.
export function standing(s, href) {
  const l = s.live;
  const lane = laneOf(s);
  if (!lane) return null;
  const cls = ['standing', 'is-' + lane];
  switch (lane) {
    case 'live':
      return h('span', { class: cls, title: 'Written to in the last two minutes' }, 'live');
    case 'working':
      return h('span', { class: cls, title: `At work${SINCE(l)}: the model answering, or a result on its way back to it` }, 'working');
    case 'waiting': {
      const what = l.command || (l.file ? f.shortPath(l.file) : '');
      const label = `waiting on ${l.tool || 'a call'}${what ? ': ' + f.firstLine(what, 60) : ''}`;
      const title = `${label}${SINCE(l)} — a command still running, or a prompt asking permission to run it`;
      return h(href ? 'a' : 'span', { class: cls, href, title }, label);
    }
    case 'yours':
      return h('span', { class: cls, title: `The agent's turn is over${SINCE(l)}: the next move is yours` }, 'your turn');
  }
  return null;
}
