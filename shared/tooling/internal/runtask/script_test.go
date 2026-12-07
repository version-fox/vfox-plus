// Copyright 2026 Han Li and contributors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//   http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package runtask

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// A reader of the scripts of the steps of the workflows: the part of the language of bash that they are written in, enough to say
// which programs a script runs, with which words, in which directory. It knows words and their quotes, the variables that it is
// told and those that a script sets, command substitutions (whose commands it runs too), redirections, lists and pipelines, the
// keywords of if, and for loops over a list of words. A script that it cannot read fails the test that reads it.

// unknownValue stands for what a script computes and the reader does not: a variable that it was not told, or the output of a
// command that it does not run.
const unknownValue = "\x00value\x00"

// wordPart is a piece of a word: literal text, a parameter to expand, or a command substitution.
type wordPart struct {
	text, param, substitution string
	isParam, isSubstitution   bool
}

// shellToken is a word, an operator that ends a command (a newline, ;, &, &&, ||, |), or a redirection with its target.
type shellToken struct {
	parts    []wordPart
	operator string
	redirect string // > >> < or >&, with the target in parts
}

func (t shellToken) isWord() bool { return t.operator == "" && t.redirect == "" }

// literal is the text of a word that has nothing to expand, and whether it has none.
func (t shellToken) literal() (string, bool) {
	var b strings.Builder
	for _, p := range t.parts {
		if p.isParam || p.isSubstitution {
			return "", false
		}
		b.WriteString(p.text)
	}
	return b.String(), t.isWord()
}

// lexScript splits a script into tokens.
func lexScript(s string) ([]shellToken, error) {
	var tokens []shellToken
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '\\' && i+1 < len(s) && s[i+1] == '\n':
			i += 2
		case c == '#':
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case c == '\n' || c == ';':
			tokens = append(tokens, shellToken{operator: string(c)})
			i++
		case c == '&' || c == '|':
			if i+1 < len(s) && s[i+1] == c {
				tokens = append(tokens, shellToken{operator: s[i : i+2]})
				i += 2
			} else {
				tokens = append(tokens, shellToken{operator: string(c)})
				i++
			}
		case c == '>' || c == '<' || (c >= '0' && c <= '9' && i+1 < len(s) && (s[i+1] == '>' || s[i+1] == '<')):
			if c >= '0' && c <= '9' {
				i++
			}
			op := string(s[i])
			i++
			if i < len(s) && (s[i] == '>' || s[i] == '&') {
				op += string(s[i])
				i++
			}
			if op == ">&" || op == "<&" {
				// A copy of a descriptor, such as 2>&1, has no file.
				for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '-') {
					i++
				}
				continue
			}
			for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
				i++
			}
			target, next, err := lexWord(s, i)
			if err != nil {
				return nil, err
			}
			tokens = append(tokens, shellToken{redirect: op, parts: target})
			i = next
		case c == '(' || c == ')' || c == '`':
			return nil, fmt.Errorf("the script has %q at %d, which the reader does not read: %q", c, i, s)
		default:
			parts, next, err := lexWord(s, i)
			if err != nil {
				return nil, err
			}
			tokens = append(tokens, shellToken{parts: parts})
			i = next
		}
	}
	return tokens, nil
}

// lexWord reads the word that starts at i, and returns where it ends.
func lexWord(s string, i int) ([]wordPart, int, error) {
	var parts []wordPart
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			parts = append(parts, wordPart{text: text.String()})
			text.Reset()
		}
	}
	expand := func(at int) (int, error) {
		flush()
		part, next, err := lexExpansion(s, at)
		if err != nil {
			return 0, err
		}
		if part.text != "" {
			text.WriteString(part.text)
		} else {
			parts = append(parts, part)
		}
		return next, nil
	}
	for i < len(s) {
		c := s[i]
		switch {
		case strings.IndexByte(" \t\r\n;&|<>()`", c) >= 0:
			flush()
			return parts, i, nil
		case c == '\\' && i+1 < len(s):
			if s[i+1] != '\n' {
				text.WriteByte(s[i+1])
			}
			i += 2
		case c == '\'':
			end := strings.IndexByte(s[i+1:], '\'')
			if end < 0 {
				return nil, 0, fmt.Errorf("a quote that does not end: %q", s[i:])
			}
			text.WriteString(s[i+1 : i+1+end])
			i += end + 2
		case c == '"':
			i++
			for {
				if i >= len(s) {
					return nil, 0, fmt.Errorf("a double quote that does not end: %q", s)
				}
				if s[i] == '"' {
					i++
					break
				}
				switch {
				case s[i] == '\\' && i+1 < len(s) && strings.IndexByte("\"\\$`\n", s[i+1]) >= 0:
					if s[i+1] != '\n' {
						text.WriteByte(s[i+1])
					}
					i += 2
				case s[i] == '$':
					next, err := expand(i)
					if err != nil {
						return nil, 0, err
					}
					i = next
				case s[i] == '`':
					return nil, 0, fmt.Errorf("a backquote, which the reader does not read: %q", s)
				default:
					text.WriteByte(s[i])
					i++
				}
			}
		case c == '$':
			next, err := expand(i)
			if err != nil {
				return nil, 0, err
			}
			i = next
		default:
			text.WriteByte(c)
			i++
		}
	}
	flush()
	return parts, i, nil
}

var parameterName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*|^[0-9?#@*$!-]`)

// lexExpansion reads the expansion that starts with the $ at i: $NAME, ${NAME} or $(script). A $ that starts none is itself.
func lexExpansion(s string, i int) (wordPart, int, error) {
	rest := s[i+1:]
	switch {
	case strings.HasPrefix(rest, "("):
		depth, j := 0, i+1
		for j < len(s) {
			switch s[j] {
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 {
					return wordPart{substitution: s[i+2 : j], isSubstitution: true}, j + 1, nil
				}
			case '\'':
				end := strings.IndexByte(s[j+1:], '\'')
				if end < 0 {
					return wordPart{}, 0, fmt.Errorf("a quote that does not end in %q", s[i:])
				}
				j += end + 1
			case '\\':
				j++
			}
			j++
		}
		return wordPart{}, 0, fmt.Errorf("a command substitution that does not end: %q", s[i:])
	case strings.HasPrefix(rest, "{"):
		end := strings.IndexByte(rest, '}')
		if end < 0 || !parameterName.MatchString(rest[1:end]) || len(parameterName.FindString(rest[1:end])) != end-1 {
			return wordPart{}, 0, fmt.Errorf("a parameter that the reader does not read: %q", s[i:])
		}
		return wordPart{param: rest[1:end], isParam: true}, i + end + 2, nil
	default:
		name := parameterName.FindString(rest)
		if name == "" {
			return wordPart{text: "$"}, i + 1, nil
		}
		return wordPart{param: name, isParam: true}, i + 1 + len(name), nil
	}
}

// scriptCommand is a command that a script runs: the variables that it is given, its words, and where its input comes from.
type scriptCommand struct {
	dir    string
	assign []string
	argv   []string
	stdin  string
}

// scriptReader reads the scripts of a step.
type scriptReader struct {
	vars map[string]string
	// evaluate gives the output of a command that a script substitutes, and whether it knows it.
	evaluate func(command scriptCommand) (string, bool)
	dir      string
	commands []scriptCommand
}

var assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// keywords are the words of the language that start a command, and are no program.
var keywords = map[string]bool{"if": true, "then": true, "else": true, "elif": true, "fi": true, "do": true, "done": true, "!": true}

// read reads a script, and appends the commands that it runs.
func (r *scriptReader) read(script string) error {
	tokens, err := lexScript(script)
	if err != nil {
		return err
	}
	return r.run(tokens)
}

// commandStart reports whether the token at i starts a command: it is the first one, or follows an operator.
func commandStart(tokens []shellToken, i int) bool {
	return i == 0 || tokens[i-1].operator != ""
}

func (r *scriptReader) run(tokens []shellToken) error {
	for i := 0; i < len(tokens); {
		if word, ok := tokens[i].literal(); ok && word == "for" && commandStart(tokens, i) {
			next, err := r.loop(tokens, i)
			if err != nil {
				return err
			}
			i = next
			continue
		}
		end := i
		for end < len(tokens) && tokens[end].operator == "" {
			end++
		}
		if err := r.command(tokens[i:end]); err != nil {
			return err
		}
		i = end + 1
	}
	return nil
}

// loop runs `for NAME in WORDS; do BODY; done`, which starts at i, for each word, and returns the token after done.
func (r *scriptReader) loop(tokens []shellToken, i int) (int, error) {
	if i+2 >= len(tokens) {
		return 0, fmt.Errorf("a for loop that the reader does not read")
	}
	name, _ := tokens[i+1].literal()
	if in, _ := tokens[i+2].literal(); in != "in" || name == "" {
		return 0, fmt.Errorf("a for loop that the reader does not read")
	}
	var items []string
	j := i + 3
	for ; j < len(tokens) && tokens[j].isWord(); j++ {
		items = append(items, r.expand(tokens[j].parts))
	}
	for j < len(tokens) && tokens[j].operator != "" {
		j++
	}
	if j >= len(tokens) {
		return 0, fmt.Errorf("a for loop without do")
	}
	if do, _ := tokens[j].literal(); do != "do" {
		return 0, fmt.Errorf("a for loop without do")
	}
	start, depth := j+1, 1
	for j = start; j < len(tokens); j++ {
		if word, ok := tokens[j].literal(); ok && commandStart(tokens, j) {
			switch word {
			case "for", "while", "until":
				depth++
			case "done":
				depth--
			}
			if depth == 0 {
				break
			}
		}
	}
	if j >= len(tokens) {
		return 0, fmt.Errorf("a for loop without done")
	}
	for _, item := range items {
		r.vars[name] = item
		if err := r.run(tokens[start:j]); err != nil {
			return 0, err
		}
	}
	delete(r.vars, name)
	return j + 1, nil
}

// command reads one simple command, which has no operator in it.
func (r *scriptReader) command(tokens []shellToken) error {
	var words []shellToken
	stdin := ""
	for _, t := range tokens {
		switch {
		case t.redirect == "<":
			stdin = r.expand(t.parts)
		case t.redirect != "":
			r.expand(t.parts) // Its substitutions run.
		default:
			words = append(words, t)
		}
	}
	for len(words) > 0 {
		if word, ok := words[0].literal(); ok && keywords[word] {
			words = words[1:]
			continue
		}
		break
	}
	var assign []string
	for len(words) > 0 && len(words[0].parts) > 0 && !words[0].parts[0].isParam && !words[0].parts[0].isSubstitution &&
		assignment.MatchString(words[0].parts[0].text) {
		assign = append(assign, r.expand(words[0].parts))
		words = words[1:]
	}
	if len(words) == 0 {
		for _, a := range assign {
			name, value, _ := strings.Cut(a, "=")
			r.vars[name] = value
		}
		return nil
	}
	command := scriptCommand{dir: r.dir, assign: assign, stdin: stdin}
	for _, w := range words {
		command.argv = append(command.argv, r.expand(w.parts))
	}
	r.commands = append(r.commands, command)
	return nil
}

// expand gives the text of a word: the variables that the reader knows, and the output of the substitutions that it can
// evaluate, whose commands it records too.
func (r *scriptReader) expand(parts []wordPart) string {
	var b strings.Builder
	for _, p := range parts {
		switch {
		case p.isParam:
			if value, ok := r.vars[p.param]; ok {
				b.WriteString(value)
			} else {
				b.WriteString(unknownValue)
			}
		case p.isSubstitution:
			inner := &scriptReader{vars: maps.Clone(r.vars), evaluate: r.evaluate, dir: r.dir}
			if err := inner.read(p.substitution); err != nil {
				b.WriteString(unknownValue)
				continue
			}
			r.commands = append(r.commands, inner.commands...)
			if len(inner.commands) == 1 && r.evaluate != nil {
				if value, ok := r.evaluate(inner.commands[0]); ok {
					b.WriteString(value)
					continue
				}
			}
			b.WriteString(unknownValue)
		default:
			b.WriteString(p.text)
		}
	}
	return b.String()
}

// The reader reads the forms that the steps of the workflows are written in.
func TestTheReaderOfScriptsReadsTheFormsOfTheWorkflows(t *testing.T) {
	read := func(script string) []string {
		t.Helper()
		r := &scriptReader{vars: map[string]string{"RUNNER_TEMP": "/temp"}, dir: ".", evaluate: func(c scriptCommand) (string, bool) {
			if len(c.argv) == 2 && c.argv[0] == "echo" {
				return c.argv[1], true
			}
			return "", false
		}}
		if err := r.read(script); err != nil {
			t.Fatalf("%q: %v", script, err)
		}
		var said []string
		for _, c := range r.commands {
			line := strings.Join(append(append([]string{}, c.assign...), c.argv...), " ")
			if c.stdin != "" {
				line += " < " + c.stdin
			}
			said = append(said, strings.ReplaceAll(line, unknownValue, "?"))
		}
		return said
	}
	for _, c := range []struct {
		script string
		want   []string
	}{
		{`go vet ./...`, []string{"go vet ./..."}},
		{`echo 'a "b" $c' "d"'e'`, []string{`echo a "b" $c de`}},
		{`"$RUNNER_TEMP/vfxtool" prepare --root mygo`, []string{"/temp/vfxtool prepare --root mygo"}},
		{"a \\\n  b # a comment\nc; d && e || f | g", []string{"a b", "c", "d", "e", "f", "g"}},
		{`grep -hE '^[A-Z0-9_]+=' mygo/versions.env >> "$GITHUB_ENV"`, []string{"grep -hE ^[A-Z0-9_]+= mygo/versions.env"}},
		{`go test ./ui -v 2>&1 | tee "$RUNNER_TEMP/out.txt"`, []string{"go test ./ui -v", "tee /temp/out.txt"}},
		{`x="$RUNNER_TEMP/a" ; run "$x/b" "${x}" $unknown`, []string{"run /temp/a/b /temp/a ?"}},
		{`V=1 W="$(echo two)" go build -o "$(echo out)" .`, []string{"echo two", "echo out", "V=1 W=two go build -o out ."}},
		{`test "$(tr -d '[:space:]' < mygo/VERSION)" = 1`, []string{"tr -d [:space:] < mygo/VERSION", "test ? = 1"}},
		{`--depends "$("$RUNNER_TEMP/vfxtool" runtask print-depends)"`, []string{"/temp/vfxtool runtask print-depends", "--depends ?"}},
		{"for s in a b; do\n  run \"$s\" x\ndone\nafter", []string{"run a x", "run b x", "after"}},
		{"for arch in amd64 arm64; do\n  dir=\"$RUNNER_TEMP/$arch\"\n  build \"$dir/x\"\ndone", []string{"build /temp/amd64/x", "build /temp/arm64/x"}},
		{"if ! grep -q -- '=== RUN .*/' f; then\n  echo no\n  exit 1\nfi", []string{"grep -q -- === RUN .*/ f", "echo no", "exit 1"}},
		{`echo "a \"b\" \$c"`, []string{`echo a "b" $c`}},
	} {
		if got := read(c.script); !slices.Equal(got, c.want) {
			t.Errorf("%q reads as %q, want %q", c.script, got, c.want)
		}
	}
	for _, script := range []string{"echo 'open", `echo "open`, "echo `x`", "( cd x )", "echo $(open"} {
		r := &scriptReader{vars: map[string]string{}, dir: "."}
		if err := r.read(script); err == nil {
			t.Errorf("%q reads as %q, want an error", script, r.commands)
		}
	}
}
