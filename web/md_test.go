package web

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// md.js is run in node: transcript text is anyone's text, and the patterns it draws with
// must take a line of it in one pass. The inputs are the ones a line can be made of —
// runs of spaces, line separators, brackets unclosed — and the slow part is not the
// drawing but the doubling back a pattern would do, which is what the times are of.

const mdRun = `
import { readFileSync } from 'node:fs';
globalThis.Node = class Node {
  constructor(tag) { this.tagName = tag.toUpperCase(); this.children = []; this.dataset = {}; this.className = ''; this.attrs = {}; }
  append(...more) { for (const c of more) this.children.push(c); }
  setAttribute(name, value) { this.attrs[name] = String(value); }
  addEventListener() {}
  replaceChildren() { this.children = []; }
  get classList() {
    const names = this.className.split(/\s+/).filter(Boolean);
    return { contains: (c) => names.includes(c), remove: (...gone) => { this.className = names.filter((n) => !gone.includes(n)).join(' '); }, toggle: () => {} };
  }
};
globalThis.document = { createElement: (t) => new Node(t), createElementNS: (ns, t) => new Node(t), addEventListener() {} };
const { md } = await import('./js/md.js');
const cases = JSON.parse(readFileSync('cases.json', 'utf8'));
const times = {};
for (const [name, text] of cases) {
  const t0 = performance.now();
  md(text);
  times[name] = Math.round(performance.now() - t0);
}
// The drawing the bounds are for is the drawing the page does: a heading trimmed of its
// closing marks, a link drawn, a list of its items — and, among unclosed brackets, the
// link that is still there
const drawn = md('# title  #  \nsee [example](http://x.y) there\n- one\n- two');
const kinds = drawn.children.map((c) => c.tagName + (c.className ? '.' + c.className : ''));
const collect = (el, at) => { if (el.tagName === 'A') at.push(el.attrs.href); for (const c of el.children) if (c instanceof Node) collect(c, at); };
const links = [];
collect(drawn, links);
const nested = [];
collect(md('read [a[b](http://x)'), nested);
console.log(JSON.stringify({ times, kinds, links, nested, title: drawn.children[0].children[0] }));
`

func TestAnyonesMarkdownIsDrawnInBoundedTime(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node here to run the page's markdown in")
	}
	cases := []struct{ name, text string }{
		{"a heading line of spaces", "# a" + strings.Repeat(" ", 1000) + "x"},
		{"a heading line of more spaces", "# a" + strings.Repeat(" ", 4000) + "x"},
		{"a heading cut by a line separator", "# " + strings.Repeat(" ", 200) + "a\u2028b"},
		{"brackets unclosed", strings.Repeat("[", 20000)},
		{"a list line of spaces, cut by a line separator", "- " + strings.Repeat(" ", 10000) + "a\u2028b"},
		{"a link that never closes", "[x](http://a" + strings.Repeat("[", 20000)},
	}
	pairs := make([][]string, len(cases))
	for i, c := range cases {
		pairs[i] = []string{c.name, c.text}
	}
	arg, _ := json.Marshal(pairs)
	dir := t.TempDir()
	embedded := map[string]string{"package.json": "{\n\"type\": \"module\"\n}\n", "run.mjs": mdRun}
	for _, name := range []string{"js/md.js", "js/dom.js", "js/format.js"} {
		body, err := fs.ReadFile(Files, name)
		if err != nil {
			t.Fatal(err)
		}
		embedded[name] = string(body)
	}
	embedded["cases.json"] = string(arg)
	for name, body := range embedded {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(node, filepath.Join(dir, "run.mjs"))
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	var got struct {
		Times  map[string]int
		Kinds  []string
		Links  []string
		Nested []string
		Title  string
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("node said %q (%v)", out, err)
	}
	for _, c := range cases {
		if ms := got.Times[c.name]; ms > 1000 {
			t.Errorf("%s took %dms to draw: a line of it holds the page that long", c.name, ms)
		}
	}
	if strings.Join(got.Kinds, " ") != "P.md-h P UL" {
		t.Errorf("a heading, its paragraph and its list drawn as %v", got.Kinds)
	}
	if got.Title != "title" {
		t.Errorf("the heading's closing marks were not trimmed: %q", got.Title)
	}
	if strings.Join(got.Links, " ") != "http://x.y/" || strings.Join(got.Nested, " ") != "http://x/" {
		t.Errorf("links = %v, among unclosed brackets %v", got.Links, got.Nested)
	}
}
