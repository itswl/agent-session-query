// What every report's head has, drawn the same way in all of them: its title, the window of
// time it covers, the project it is narrowed to, and whatever else that report narrows by.
// One scope, read the same wherever it is, is what makes the reports one thing in four
// parts rather than four pages.

import { h, choices } from './dom.js';
import { WINDOWS } from './windows.js';
import * as projects from './projects.js';

// head draws it. since is how the report says its window — 7 days, unless its address names
// another — and href(change) is its address with that change: { since: '30d' }, { project: '' }.
// children is what else stands in the scope's row.
export function head({ title, since, project, href, children }) {
  return h('header', { class: 'view-head' },
    h('div', { class: 'view-title' }, h('h1', { tabIndex: -1 }, title)),
    h('div', { class: 'scope' },
      choices('Window', WINDOWS.map(([k, name]) => [href({ since: k }), name, k === since])),
      projects.picker(project, (p) => href({ project: p })),
      children));
}
