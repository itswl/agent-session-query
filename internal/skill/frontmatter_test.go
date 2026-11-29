package skill

import (
	"fmt"
	"strings"
	"testing"
)

// The front matter of the skill the binary carries, as a client reads it back from the file:
// what the server tells of it has to be the same, field for field, or the client refuses
// the skill (internal/mcp/skills.go).
func TestTheFrontmatterOfTheSkill(t *testing.T) {
	front, err := Frontmatter()
	if err != nil {
		t.Fatalf("the front matter of the skill cannot be read, and it is not served over MCP: %v", err)
	}
	// Read again by hand, from the lines of the file: the name after its colon, the description
	// between the apostrophes of its line, the version under metadata
	lines := strings.Split(strings.ReplaceAll(Text, "\r\n", "\n"), "\n")
	name, _ := strings.CutPrefix(lines[1], "name: ")
	description, ok := strings.CutPrefix(lines[2], "description: '")
	description, ok2 := strings.CutSuffix(description, "'")
	want := map[string]any{"name": name, "description": description, "metadata": map[string]any{"version": strings.TrimPrefix(lines[4], "  version: ")}}
	if !ok || !ok2 || lines[3] != "metadata:" || !strings.HasPrefix(lines[4], "  version: ") || lines[5] != "---" {
		t.Fatalf("the shape of the front matter moved:\n%s", strings.Join(lines[:6], "\n"))
	}
	if fmt.Sprint(front) != fmt.Sprint(want) || len(front) != 3 {
		t.Errorf("front matter = %v\n          want %v", front, want)
	}
	if version := front["metadata"].(map[string]any)["version"]; version != "2.1.0" {
		t.Errorf("the version is %T %v: text, as it is written", version, version)
	}
	if front["name"] != Name {
		t.Errorf("the skill is named %v, where its directory is %s", front["name"], Name)
	}
}

// The part of YAML this reads, read as YAML reads it; and what lies outside that part
// refused, since a guess at it is what makes a client refuse the skill.
func TestTheFrontmatterThatIsRead(t *testing.T) {
	const text = "---\n" +
		"name: a-skill_1\n" +
		"# what it is for\n" +
		"description: 'It''s #1: a skill — \"quoted\"'\n" +
		"other: \"say \\\"hi\\\" \\\\ \\u00e9\\U0001F600\\n\"\n" +
		"\n" +
		"count: 12.1.3   # three parts, so text\n" +
		"metadata:\n" +
		"  # a comment of its own\n" +
		"  version: 2.1.0\n" +
		"\n" +
		"  author: someone\n" +
		"license: MIT\n" +
		"---  \n" +
		"# The body\n---\nnot read\n"
	want := map[string]any{
		"name":        "a-skill_1",
		"description": `It's #1: a skill — "quoted"`,
		"other":       "say \"hi\" \\ é😀\n",
		"count":       "12.1.3",
		"metadata":    map[string]any{"version": "2.1.0", "author": "someone"},
		"license":     "MIT",
	}
	got, err := FrontmatterOf(text)
	if err != nil {
		t.Fatalf("%v", err)
	}
	for k, v := range want {
		if fmt.Sprint(got[k]) != fmt.Sprint(v) {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
	if len(got) != len(want) {
		t.Errorf("front matter = %v", got)
	}
	// However the file was written: Windows' line ends, a byte order mark before the first line
	crlf := "\uFEFF" + strings.ReplaceAll(text[:len(text)-len("not read\n")], "\n", "\r\n")
	if other, err := FrontmatterOf(crlf); err != nil || fmt.Sprint(other) != fmt.Sprint(got) {
		t.Errorf("with CRLF line ends = %v, %v", other, err)
	}
	for _, line := range []string{
		// outside what this reads
		"- a list", "name: x\nmetadata:\n  a:\n    b: c", "version: 2.1", "flag: true", "x: null", "x: ~", "x: yes", "x: OFF",
		"x: 0x10", "x: 1e3", "x: .5", "x: 010", "d: 'never closed", `d: 'closed' and then text`, `d: "closed" text`,
		"\tname: x", "  name: x", "name: x\nname: y", "name: x\n  more: y", "the key: x",
		"key: value\ncontinued on the next line", "name:", "metadata: # nothing under it", `d: "a \x escape"`,
		"d: |", "d: >", "d: &anchor", "d: *alias", "d: %tag", "d: @at", "d: `tick`", "d: a: b", "d: #only a comment",
	} {
		if got, err := FrontmatterOf("---\n" + line + "\n---\nbody"); err == nil {
			t.Errorf("%q was read as %v, and is outside what this reads", line, got)
		}
	}
	// …and the rest is read as YAML reads it
	for line, want := range map[string]string{
		"name: x":                      "map[name:x]",
		"d: 'a' # a comment\nname: x":  "map[d:a name:x]",
		"x: 'it''s fine' # so is this": "map[x:it's fine]",
		"name:\tvalue":                 "map[name:value]",
	} {
		if got, err := FrontmatterOf("---\n" + line + "\n---\nbody"); err != nil || fmt.Sprint(got) != want {
			t.Errorf("%q was read as %v, %v; want %s", line, got, err, want)
		}
	}
	for _, whole := range []string{"", "name: x\n---\n", "---\nname: x\n"} {
		if got, err := FrontmatterOf(whole); err == nil {
			t.Errorf("%q was read as %v", whole, got)
		}
	}
	if got, err := FrontmatterOf("---\n\n---\n"); err != nil || len(got) != 0 {
		t.Errorf("a front matter with nothing in it = %v, %v; want nothing", got, err)
	}
	if got, err := FrontmatterOf("---\nname: x\n---"); err != nil || fmt.Sprint(got) != "map[name:x]" {
		t.Errorf("a file that ends at its closing line = %v, %v", got, err)
	}
}
