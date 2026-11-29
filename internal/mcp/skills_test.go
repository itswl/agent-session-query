package mcp

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/itswl/agent-session-query/internal/skill"
)

// The modern revision's _meta, as a client sends it.
const modernMeta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"ExampleClient","version":"1.0.0"},"io.modelcontextprotocol/clientCapabilities":{}}`

// ask sends lines over stdio and returns the replies by id, as maps.
func ask(t *testing.T, s *Server, lines ...string) map[string]map[string]any {
	t.Helper()
	var out bytes.Buffer
	if err := s.Serve(t.Context(), strings.NewReader(strings.Join(lines, "\n")+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	got := map[string]map[string]any{}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var r map[string]any
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("not the protocol: %q", line)
		}
		got[fmt.Sprint(r["id"])] = r
	}
	return got
}

// result is a reply's result, and code an error's: 0 where there is none.
func result(t *testing.T, r map[string]any) map[string]any {
	t.Helper()
	res, _ := r["result"].(map[string]any)
	if res == nil {
		t.Fatalf("no result in %v", r)
	}
	return res
}

func code(r map[string]any) float64 {
	e, _ := r["error"].(map[string]any)
	c, _ := e["code"].(float64)
	return c
}

// A client of the Skills extension: it reads what the server declares, lists the skills, and
// holds each entry as a promise of the file it then reads — the size and the digest of the
// bytes, and the front matter parsed from them, field by field.
func TestTheSkillIsServed(t *testing.T) {
	s := server(t)
	uri := "skill://" + skill.Name + "/SKILL.md"
	got := ask(t, s,
		`{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{`+modernMeta+`}}`,
		`{"jsonrpc":"2.0","id":2,"method":"skills/list","params":{`+modernMeta+`}}`,
		`{"jsonrpc":"2.0","id":3,"method":"skills/get","params":{"uri":"`+uri+`",`+modernMeta+`}}`,
		`{"jsonrpc":"2.0","id":4,"method":"resources/list","params":{`+modernMeta+`}}`,
		`{"jsonrpc":"2.0","id":5,"method":"resources/templates/list","params":{`+modernMeta+`}}`,
		`{"jsonrpc":"2.0","id":6,"method":"resources/read","params":{"uri":"`+uri+`",`+modernMeta+`}}`,
	)
	caps, _ := result(t, got["1"])["capabilities"].(map[string]any)
	ext, _ := caps["extensions"].(map[string]any)
	if _, ok := caps["resources"].(map[string]any); !ok || len(ext) != 1 || len(ext[skillsExtension].(map[string]any)) != 0 {
		t.Errorf("server/discover declares %v: resources and the Skills extension, with no settings", caps)
	}
	for _, id := range []string{"2", "3", "4", "5", "6"} {
		r := result(t, got[id])
		if r["resultType"] != "complete" || r["_meta"] == nil || r["cacheScope"] != "public" || r["ttlMs"].(float64) <= 0 {
			t.Errorf("reply %s = %v: said complete, by which server, and how long it may be kept", id, r)
		}
	}
	skills, _ := result(t, got["2"])["skills"].([]any)
	if len(skills) != 1 {
		t.Fatalf("skills = %v", skills)
	}
	entry, _ := skills[0].(map[string]any)
	if same, _ := result(t, got["3"])["skill"].(map[string]any); fmt.Sprint(same) != fmt.Sprint(entry) {
		t.Errorf("skills/get says other than skills/list:\n%v\n%v", same, entry)
	}
	if entry["uri"] != uri {
		t.Errorf("uri = %v", entry["uri"])
	}
	front, _ := entry["frontmatter"].(map[string]any)
	if front["name"] != skill.Name || front["description"] == "" || fmt.Sprint(front["metadata"]) != "map[version:2.1.0]" {
		t.Errorf("frontmatter = %v: every field as the file has it", front)
	}
	files, _ := entry["resources"].([]any)
	file, _ := files[0].(map[string]any)
	sum := sha256.Sum256([]byte(skill.Text))
	if len(files) != 1 || file["uri"] != uri || file["digest"] != "sha256:"+hex.EncodeToString(sum[:]) || file["size"] != float64(len(skill.Text)) {
		t.Errorf("resources = %v: the one file, with the digest and size of the bytes served", files)
	}

	// The file, as the client reads it: what the entry promised
	contents, _ := result(t, got["6"])["contents"].([]any)
	if len(contents) != 1 {
		t.Fatalf("contents = %v", contents)
	}
	content, _ := contents[0].(map[string]any)
	text, _ := content["text"].(string)
	served := sha256.Sum256([]byte(text))
	if content["uri"] != uri || content["mimeType"] != skillMIME || text != skill.Text ||
		len(text) != int(file["size"].(float64)) || hex.EncodeToString(served[:]) != strings.TrimPrefix(fmt.Sprint(file["digest"]), "sha256:") {
		t.Errorf("resources/read = a text of %d bytes: other than the entry told of", len(text))
	}
	if reread, err := skill.FrontmatterOf(text); err != nil || fmt.Sprint(reread) != fmt.Sprint(front) {
		t.Errorf("the front matter read back from the file = %v, %v; the entry says %v", reread, err, front)
	}

	// …and as any client of resources has it
	resources, _ := result(t, got["4"])["resources"].([]any)
	resource, _ := resources[0].(map[string]any)
	if len(resources) != 1 || resource["uri"] != uri || resource["name"] != skill.Name || resource["description"] != front["description"] ||
		resource["mimeType"] != skillMIME || resource["size"] != float64(len(skill.Text)) {
		t.Errorf("resources/list = %v", resources)
	}
	if templates := result(t, got["5"])["resourceTemplates"]; fmt.Sprint(templates) != "[]" {
		t.Errorf("resources/templates/list = %v, want none", templates)
	}
}

// A skill and a file are asked for by their uri alone. Another uri is no skill and no file
// of this server's, however it is written, and nothing is read from anywhere to answer it.
func TestASkillIsAskedForByItsURI(t *testing.T) {
	s := server(t)
	const uri = "skill://agent-sessions/SKILL.md"
	other := []string{"skill://other/SKILL.md", "skill://agent-sessions", "skill://agent-sessions/other.md",
		"skill://agent-sessions/SKILL.md/../x", "skill://agent-sessions/../SKILL.md", "SKILL.md", "file:///etc/passwd",
		"skill://agent-sessions/SKILL.md ", "skill://AGENT-SESSIONS/SKILL.md"}
	var lines []string
	id := 0
	next := func() string { id++; return fmt.Sprint(id) }
	for _, u := range other {
		lines = append(lines,
			`{"jsonrpc":"2.0","id":`+next()+`,"method":"skills/get","params":{"uri":`+quoted(u)+`}}`,
			`{"jsonrpc":"2.0","id":`+next()+`,"method":"resources/read","params":{"uri":`+quoted(u)+`}}`)
	}
	none := next()
	lines = append(lines, `{"jsonrpc":"2.0","id":`+none+`,"method":"skills/get","params":{}}`)
	empty := next()
	lines = append(lines, `{"jsonrpc":"2.0","id":`+empty+`,"method":"skills/get","params":{"uri":""}}`)
	for _, m := range []string{"skills/list", "resources/list", "resources/templates/list"} {
		lines = append(lines, `{"jsonrpc":"2.0","id":`+next()+`,"method":"`+m+`","params":{"cursor":"2"}}`)
	}
	asked, blank, cursors := 0, 0, 0
	for id, r := range ask(t, s, lines...) {
		switch {
		case id == none:
			if c := code(r); c != codeParams || !strings.Contains(fmt.Sprint(r["error"]), "uri of its SKILL.md") {
				t.Errorf("skills/get with no uri = %v", r)
			}
			blank++
		case id == empty:
			if c := code(r); c != codeParams {
				t.Errorf("skills/get with an empty uri = %v", r)
			}
			blank++
		case code(r) == codeParams && strings.Contains(fmt.Sprint(r["error"]), "unknown cursor"):
			cursors++
		default:
			if c := code(r); c != codeParams || !strings.Contains(fmt.Sprint(r["error"]), "no skill is served at") && !strings.Contains(fmt.Sprint(r["error"]), "no resource is served at") {
				t.Errorf("asked for by another uri = %v", r)
			}
			asked++
		}
	}
	if asked != 2*len(other) || blank != 2 || cursors != 3 {
		t.Errorf("%d refused by uri, %d with none, %d by cursor; want %d, 2, 3", asked, blank, cursors, 2*len(other))
	}
}

// The earlier revisions are answered the same, after initialize, without what the modern one
// adds to a reply.
func TestTheSkillInTheEarlierRevisions(t *testing.T) {
	s := server(t)
	got := ask(t, s,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"skills/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"resources/read","params":{"uri":"skill://agent-sessions/SKILL.md"}}`,
	)
	caps, _ := result(t, got["1"])["capabilities"].(map[string]any)
	ext, _ := caps["extensions"].(map[string]any)
	if _, ok := caps["resources"].(map[string]any); !ok || len(ext) != 1 || ext[skillsExtension] == nil {
		t.Errorf("initialize declares %v", caps)
	}
	if r := result(t, got["2"]); len(r["skills"].([]any)) != 1 || r["resultType"] != nil || r["ttlMs"] != nil || r["_meta"] != nil {
		t.Errorf("skills/list = %v", r)
	}
	if r := result(t, got["3"]); len(r["contents"].([]any)) != 1 || r["resultType"] != nil {
		t.Errorf("resources/read = %v", r)
	}
}

// Over HTTP the headers say again what the body says. A resource is read by its uri, which
// the base revision has a client name in Mcp-Name; a skill is asked for by its uri too, and
// nothing has a client name it there — one that does is not turned away for it.
func TestTheSkillOverHTTP(t *testing.T) {
	s := server(t)
	const uri = "skill://agent-sessions/SKILL.md"
	post := func(body string, headers map[string]string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		s.ServeHTTP(rec, req)
		return rec
	}
	h := func(method string, more ...string) map[string]string {
		hs := map[string]string{"MCP-Protocol-Version": "2026-07-28", "Mcp-Method": method}
		for i := 0; i+1 < len(more); i += 2 {
			hs[more[i]] = more[i+1]
		}
		return hs
	}
	p := func(method, params string) string {
		return `{"jsonrpc":"2.0","id":1,"method":"` + method + `","params":{` + params + modernMeta + `}}`
	}
	for _, tc := range []struct {
		body    string
		headers map[string]string
		status  int
		want    string
	}{
		{p("skills/list", ""), h("skills/list"), 200, `"uri":"skill://agent-sessions/SKILL.md"`},
		{p("skills/list", ""), h("skills/list", "Mcp-Name", uri), 200, `"skills":[{`},
		{p("skills/get", `"uri":"`+uri+`",`), h("skills/get"), 200, `"skill":{`},
		{p("skills/get", `"uri":"skill://nowhere/SKILL.md",`), h("skills/get"), 200, `"code":-32602`},
		{p("resources/list", ""), h("resources/list"), 200, `"mimeType":"text/markdown"`},
		{p("resources/read", `"uri":"`+uri+`",`), h("resources/read", "Mcp-Name", uri), 200, `"mimeType":"text/markdown"`},
		{p("resources/read", `"uri":"`+uri+`",`), h("resources/read", "Mcp-Name", "=?base64?"+base64.StdEncoding.EncodeToString([]byte(uri))+"?="), 200, `"mimeType":"text/markdown"`},
		{p("resources/read", `"uri":"`+uri+`",`), h("resources/read"), 400, "Mcp-Name"},
		{p("resources/read", `"uri":"`+uri+`",`), h("resources/read", "Mcp-Name", "skill://other/SKILL.md"), 400, "Mcp-Name header value"},
		{p("resources/read", `"uri":"file:///etc/hosts",`), h("resources/read", "Mcp-Name", "file:///etc/hosts"), 200, `"code":-32602`},
		{p("logging/setLevel", ""), h("logging/setLevel"), 404, `"code":-32601`},
		// The earlier revisions: no headers asked for
		{`{"jsonrpc":"2.0","id":1,"method":"skills/list"}`, nil, 200, `"uri":"` + uri + `"`},
		{`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"` + uri + `"}}`, nil, 200, `"mimeType":"text/markdown"`},
	} {
		rec := post(tc.body, tc.headers)
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("POST %s %v = %d %.200s; want %d with %q", tc.body[:min(len(tc.body), 60)], tc.headers, rec.Code, rec.Body, tc.status, tc.want)
		}
	}
}

// quoted is u as JSON has it.
func quoted(u string) string {
	b, _ := json.Marshal(u)
	return string(b)
}
