package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"sync"

	"github.com/itswl/agent-session-query/internal/skill"
)

// The agent-sessions skill is served as the Skills extension has a server serve it
// (io.modelcontextprotocol/skills): told of by skills/list and skills/get, and read as a
// file with resources/read. A client that speaks the extension — Claude Code from 2.1.331,
// VS Code, OpenCode behind a flag — shows it as this server's own skill,
// /asq:agent-sessions in Claude Code, without anyone saving it where the CLI reads skills,
// and it is always the skill of the release that answers. A client that speaks only
// resources reads the file as any resource, and has the same words.
//
// The extension is written against revision 2026-07-28 and later, and a client asks for a
// skill only once it has seen the server declare it. The answers are the same in whatever
// revision they are asked, as the server keeps nothing of one request to the next.
//
// A skill has one file here, so there is no directory to read (directoryRead is not
// declared) and the manifest of its entry is one line. The extension has the client hold
// the entry as a promise of the file — its size and digest, and its front matter field by
// field — and refuse the file where it differs; so the digest is of the bytes served, and
// the front matter is read back from the same text (skill.Frontmatter).
const (
	skillsExtension = "io.modelcontextprotocol/skills"
	skillMIME       = "text/markdown"
)

// servedSkill is the skill as its entry tells of it.
type servedSkill struct {
	uri         string
	frontmatter map[string]any
	digest      string
	size        int
}

var (
	servedOnce sync.Once
	served     *servedSkill
	servedWhy  string // why none is: the skill the binary carries cannot be told of
)

// skillServed is the skill as it is told of, read once from the text the binary carries;
// nil where that cannot be, which is a fault of the release and not of the machine: the
// tests say of it before one is made (skill_test.go). Nothing of the skill is served then,
// in any form, and New says why in the log.
func skillServed() *servedSkill {
	servedOnce.Do(func() {
		front, err := skill.Frontmatter()
		description, _ := front["description"].(string)
		switch {
		case err != nil:
			servedWhy = err.Error()
		case front["name"] != skill.Name:
			servedWhy = fmt.Sprintf("its front matter names it %v, where its directory is %s", front["name"], skill.Name)
		case description == "":
			servedWhy = "its front matter has no description"
		default:
			sum := sha256.Sum256([]byte(skill.Text))
			served = &servedSkill{uri: "skill://" + skill.Name + "/SKILL.md", frontmatter: front,
				digest: "sha256:" + hex.EncodeToString(sum[:]), size: len(skill.Text)}
		}
	})
	return served
}

// entry is what skills/list holds for the skill and skills/get answers: the uri of its
// SKILL.md, its front matter as it was written, and every file of it with the size and the
// digest of what resources/read serves.
func (k *servedSkill) entry() map[string]any {
	return map[string]any{
		"uri":         k.uri,
		"frontmatter": k.frontmatter,
		"resources":   []any{map[string]any{"uri": k.uri, "digest": k.digest, "size": k.size}},
	}
}

// resource is the skill's file as resources/list holds it: named and described as its front
// matter says, as the extension asks of a SKILL.md, beside what any resource has.
func (k *servedSkill) resource() map[string]any {
	return map[string]any{"uri": k.uri, "name": skill.Name, "description": k.frontmatter["description"],
		"mimeType": skillMIME, "size": k.size}
}

// answer is what the five methods that serve the skill say, each as its specification has
// it. The skill's file is the one resource of this server — the sessions are asked for by
// tools, which render what a model reads — and it is served by its uri alone or not at all:
// nothing is read from anywhere to answer a uri.
func (k *servedSkill) answer(method string, params json.RawMessage) (any, *rpcError) {
	switch method {
	case "skills/list":
		if rpcErr := onePage(params); rpcErr != nil {
			return nil, rpcErr
		}
		return map[string]any{"skills": []any{k.entry()}}, nil
	case "skills/get":
		uri, rpcErr := asked(params, "a skill is asked for by the uri of its SKILL.md")
		if rpcErr != nil {
			return nil, rpcErr
		}
		if uri != k.uri {
			return nil, &rpcError{Code: codeParams, Message: "no skill is served at " + strconv.Quote(uri), Data: map[string]any{"uri": uri}}
		}
		return map[string]any{"skill": k.entry()}, nil
	case "resources/list":
		if rpcErr := onePage(params); rpcErr != nil {
			return nil, rpcErr
		}
		return map[string]any{"resources": []any{k.resource()}}, nil
	case "resources/templates/list":
		if rpcErr := onePage(params); rpcErr != nil {
			return nil, rpcErr
		}
		return map[string]any{"resourceTemplates": []any{}}, nil // nothing here is a template
	case "resources/read":
		uri, rpcErr := asked(params, "a resource is read by its uri")
		if rpcErr != nil {
			return nil, rpcErr
		}
		if uri != k.uri {
			return nil, &rpcError{Code: codeParams, Message: "no resource is served at " + strconv.Quote(uri), Data: map[string]any{"uri": uri}}
		}
		return map[string]any{"contents": []any{map[string]any{"uri": k.uri, "mimeType": skillMIME, "text": skill.Text}}}, nil
	}
	return nil, &rpcError{Code: codeNoMethod, Message: "unknown method: " + method}
}

// asked is the uri a request names, or what it left out.
func asked(params json.RawMessage, missing string) (string, *rpcError) {
	var p struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return "", &rpcError{Code: codeParams, Message: "unreadable params: " + err.Error()}
	}
	if p.URI == "" {
		return "", &rpcError{Code: codeParams, Message: missing}
	}
	return p.URI, nil
}

// onePage refuses the cursor of a list that has one page: everything it holds is in the first.
func onePage(params json.RawMessage) *rpcError {
	var p struct {
		Cursor string `json:"cursor"`
	}
	if json.Unmarshal(params, &p) != nil || p.Cursor == "" {
		return nil
	}
	return &rpcError{Code: codeParams, Message: "unknown cursor: everything this server lists is in one page"}
}
