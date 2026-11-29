package skill

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

// Frontmatter is what stands between the two --- lines of the SKILL.md the binary carries,
// as a mapping: every field the author wrote and the value a YAML reader gives it, which
// here is a string or a mapping of strings. It is read once.
//
// The Skills extension of MCP has a client parse the file itself and compare what it finds
// with what the server said of it, field by field, and refuse the skill where the two
// differ (internal/mcp/skills.go). So this reads a part of YAML and no more — a plain, a
// single-quoted or a double-quoted scalar on one line, a comment, and a mapping nested one
// level — and refuses everything outside that part rather than guess at it: a list, a value
// that goes on past its line, and a plain scalar that YAML reads as something other than a
// string, such as 2.1, which is a number and not the text "2.1". What it returns is then
// what any YAML reader returns.
func Frontmatter() (map[string]any, error) {
	frontOnce.Do(func() { front, frontErr = FrontmatterOf(Text) })
	return front, frontErr
}

var (
	frontOnce sync.Once
	front     map[string]any
	frontErr  error
)

// FrontmatterOf is the front matter of a SKILL.md's text, read as Frontmatter reads the one
// the binary carries.
func FrontmatterOf(text string) (map[string]any, error) {
	text = strings.TrimPrefix(text, "\uFEFF")     // a byte order mark, where an editor wrote one
	text = strings.ReplaceAll(text, "\r\n", "\n") // a checkout on Windows may write either
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimRight(lines[0], " \t") != "---" {
		return nil, errors.New("SKILL.md does not open with a --- line")
	}
	end := -1
	for i, line := range lines[1:] {
		if strings.TrimRight(line, " \t") == "---" {
			end = i + 1
			break
		}
	}
	if end < 0 {
		return nil, errors.New("the front matter has no closing --- line")
	}
	return mapping(lines[1:end], 0)
}

// mapping reads the lines of a block mapping, each indented by indent spaces: key: value,
// one to a line. A key with nothing after its colon has a mapping of its own on the lines
// beneath it, indented further — one level of that, which is all the Agent Skills
// specification has a use for (metadata) — and nothing at all is an error.
func mapping(lines []string, indent int) (map[string]any, error) {
	out := map[string]any{}
	for i := 0; i < len(lines); {
		line := lines[i]
		lead := len(line) - len(strings.TrimLeft(line, " \t"))
		if strings.Contains(line[:lead], "\t") {
			return nil, fmt.Errorf("%q: a tab does not indent the front matter", line)
		}
		if skip(line) {
			i++
			continue
		}
		if lead != indent {
			return nil, fmt.Errorf("%q: indented by %d spaces, where the mapping it is in is by %d", line, lead, indent)
		}
		rest := line[lead:]
		key, value, ok := strings.Cut(rest, ":")
		if !ok || !plainKey(key) {
			return nil, fmt.Errorf("%q: not \"key: value\"", rest)
		}
		if _, seen := out[key]; seen {
			return nil, fmt.Errorf("%q: %s is written twice", rest, key)
		}
		value = strings.TrimLeft(value, " \t")
		i++
		if value != "" && value[0] != '#' {
			s, err := scalar(value)
			if err != nil {
				return nil, fmt.Errorf("%q: %v", rest, err)
			}
			out[key] = s
			continue
		}
		// What the key holds is on the lines beneath, if anywhere
		start := i
		for i < len(lines) && (skip(lines[i]) || indented(lines[i]) > indent) {
			i++
		}
		if !holds(lines[start:i], indent) {
			return nil, fmt.Errorf("%q: nothing is given for %s", rest, key)
		}
		if indent > 0 {
			return nil, fmt.Errorf("%q: a mapping nested more than one level", rest)
		}
		nested, err := mapping(lines[start:i], indented(firstHeld(lines[start:i])))
		if err != nil {
			return nil, err
		}
		out[key] = nested
	}
	return out, nil
}

// indented is how many spaces a line begins with.
func indented(line string) int { return len(line) - len(strings.TrimLeft(line, " \t")) }

// skip says whether a line holds nothing for a mapping: it is blank, or a comment.
func skip(line string) bool {
	line = strings.TrimLeft(line, " \t")
	return line == "" || line[0] == '#'
}

// holds says whether any line of a block is one that maps: neither blank nor a comment, and
// indented past indent.
func holds(lines []string, indent int) bool {
	for _, line := range lines {
		if !skip(line) && indented(line) > indent {
			return true
		}
	}
	return false
}

// firstHeld is the first line of a block that maps, for its indentation.
func firstHeld(lines []string) string {
	for _, line := range lines {
		if !skip(line) {
			return line
		}
	}
	return lines[0]
}

// plainKey says whether key is a key as this reads one: a word of letters, digits, hyphens
// and underscores, which is how every field of a skill's front matter is written.
func plainKey(key string) bool {
	if key == "" {
		return false
	}
	for _, r := range key {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
		default:
			return false
		}
	}
	return true
}

// scalar reads a value on one line as YAML reads it: a plain scalar to the end of the line
// or to a comment; a single-quoted one, in which nothing is escaped and an apostrophe is
// written twice; or a double-quoted one, with the escapes a JSON reader knows. After a
// quoted scalar there may be a comment, and nothing else.
func scalar(value string) (string, error) {
	switch value[0] {
	case '\'':
		body, rest, ok := strings.Cut(value[1:], "'")
		for ok && strings.HasPrefix(rest, "'") { // an apostrophe inside is written twice
			var more string
			more, rest, ok = strings.Cut(rest[1:], "'")
			body += "'" + more
		}
		if !ok || !trail(rest) {
			return "", errors.New("a single-quoted value does not close on its line")
		}
		return body, nil
	case '"':
		var b strings.Builder
		for i := 1; i < len(value); i++ {
			c := value[i]
			if c != '"' && c != '\\' {
				b.WriteByte(c)
				continue
			}
			if c == '"' {
				if !trail(value[i+1:]) {
					return "", errors.New("a double-quoted value has something after its closing quote")
				}
				return b.String(), nil
			}
			i++
			if i >= len(value) {
				return "", errors.New("a double-quoted value ends on a backslash")
			}
			switch value[i] {
			case '"', '/', '\\':
				b.WriteByte(value[i])
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case 'u', 'U':
				width := 4
				if value[i] == 'U' {
					width = 8
				}
				if i+width >= len(value) {
					return "", errors.New("a \\u escape is cut short")
				}
				n, err := strconv.ParseUint(value[i+1:i+1+width], 16, 32)
				if err != nil || n > utf8.MaxRune || !utf8.ValidRune(rune(n)) {
					return "", errors.New("a \\u escape does not name a character")
				}
				b.WriteRune(rune(n))
				i += width
			default:
				return "", errors.New("a double-quoted value has an escape this does not read: \\" + string(value[i]))
			}
		}
		return "", errors.New("a double-quoted value does not close on its line")
	}
	if before, _, found := strings.Cut(value, " #"); found { // a comment ends it
		value = before
	}
	value = strings.TrimRight(value, " \t")
	if value == "" {
		return "", errors.New("a plain value is empty")
	}
	if strings.Contains(value, ": ") {
		return "", errors.New("a plain value holds \": \"")
	}
	if strings.ContainsAny(value[:1], ",[]{}#&*!|>%@`") {
		return "", errors.New("a plain value may not begin with " + value[:1])
	}
	if typed.MatchString(value) {
		return "", fmt.Errorf("%s is read by YAML as other than text: write it in quotes", value)
	}
	return value, nil
}

// trail says whether what follows a closed quoted scalar is nothing but a comment.
func trail(rest string) bool {
	rest = strings.TrimLeft(rest, " \t")
	return rest == "" || rest[0] == '#'
}

// typed matches the plain scalars YAML reads as a boolean, a number or nothing at all: under
// the core schema, and the yes and no of the older one that YAML 1.1 readers keep to.
var typed = regexp.MustCompile(`^(?:~|null|Null|NULL)$|^(?:true|True|TRUE|false|False|FALSE|yes|Yes|YES|no|No|NO|on|On|ON|off|Off|OFF)$|^[+-]?(?:\.\d+|\d+(?:\.\d*)?)(?:[Ee][+-]?\d+)?$|^[+-]?\.(?:inf|Inf|INF)$|^\.(?:nan|NaN|NAN)$|^[+-]?0[oO][0-7]+$|^[+-]?0[xX][\da-fA-F]+$`)
