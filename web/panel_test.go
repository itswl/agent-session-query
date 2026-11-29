package web

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

// A panel is what a sheet over the page is made of, and the one body in it that scrolls is
// the one panel() makes: what is given as its body must not be a second. A scroll container
// with nothing of its own to scroll keeps a wheel and a finger from reaching the one around
// it — for that the Brief sheet could not be scrolled at all — so the class is taken off a
// body that comes with it. dom.js is run in node over the little document it needs.
const panelRun = `
class Node {
  constructor(tag) { this.tagName = tag.toUpperCase(); this.children = []; this.dataset = {}; this.className = ''; }
  append(...more) { for (const c of more) if (c instanceof Node) this.children.push(c); }
  setAttribute(name, value) { if (name === 'class') this.className = String(value); }
  addEventListener() {}
  get classList() {
    const names = this.className.split(/\s+/).filter(Boolean);
    return { contains: (c) => names.includes(c), remove: (...gone) => { this.className = names.filter((n) => !gone.includes(n)).join(' '); } };
  }
}
globalThis.Node = Node;
globalThis.document = { createElement: (tag) => new Node(tag), addEventListener() {} };
const { h, panel } = await import('./js/dom.js');
const within = (el, cls) => (el.classList.contains(cls) ? 1 : 0) + el.children.reduce((n, c) => n + within(c, cls), 0);
const said = () => h('p', null, 'what the brief says');
const plain = panel({ title: 'Brief', body: h('div', { class: 'brief-body' }, said()), id: 'brief-title' });
const own = panel({ title: 'Brief', body: h('div', { class: 'panel-body' }, said()), id: 'brief-title' });
console.log(JSON.stringify({
  'a body of its own': within(plain.el, 'panel-body'),
  'a body that came as one': within(own.el, 'panel-body'),
  'the scroller is the one made here': within(own.body, 'panel-body') === 1 && own.el.children[1] === own.body,
  'what it holds is held still': own.body.children[0].children.length === 1 && own.body.children[0].children[0].tagName === 'P',
  'its other classes stay': (() => { const b = h('div', { class: 'panel-body brief-body' }); panel({ title: 'Brief', body: b }); return b.className; })(),
}));
`

func TestAPanelHasOneScroller(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node here to run the page's panels in")
	}
	dir := t.TempDir()
	embedded := map[string]string{"package.json": "{\n\"type\": \"module\"\n}\n", "run.mjs": panelRun}
	for _, name := range []string{"js/format.js", "js/dom.js"} {
		body, err := fs.ReadFile(Files, name)
		if err != nil {
			t.Fatal(err)
		}
		embedded[name] = string(body)
	}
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
	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("node said %q (%v)", out, err)
	}
	want := map[string]any{
		"a body of its own":                 float64(1),
		"a body that came as one":           float64(1),
		"the scroller is the one made here": true,
		"what it holds is held still":       true,
		"its other classes stay":            "brief-body",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("panel = %v, want %v", got, want)
	}
}
