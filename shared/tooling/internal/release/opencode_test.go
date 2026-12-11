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

package release

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

// opencode.jsonc lets an agent push its branch, open the pull request and comment on it, and refuses a push that forces,
// deletes, reaches main or sends tags (a tag v* starts the release). The tests below read its rules as OpenCode reads them.

// openCodeRule is a rule of the permissions of OpenCode.
type openCodeRule struct {
	Action   string `json:"action"`
	Resource string `json:"resource"`
	Effect   string `json:"effect"`
}

// readOpenCodeRules reads the permissions of opencode.jsonc, a JSON file with comments and trailing commas.
func readOpenCodeRules(t *testing.T) []openCodeRule {
	t.Helper()
	data, err := os.ReadFile(repositoryFile("opencode.jsonc"))
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Permissions []openCodeRule `json:"permissions"`
	}
	if err := json.Unmarshal([]byte(withoutComments(string(data))), &config); err != nil {
		t.Fatalf("opencode.jsonc: %v", err)
	}
	if len(config.Permissions) == 0 {
		t.Fatal("opencode.jsonc has no permissions")
	}
	return config.Permissions
}

// withoutComments makes JSON of JSON with comments: it drops what follows // outside of a string, and a comma before ] or }.
func withoutComments(text string) string {
	var out strings.Builder
	inString := false
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case inString:
			out.WriteByte(c)
			if c == '\\' && i+1 < len(text) {
				i++
				out.WriteByte(text[i])
			} else if c == '"' {
				inString = false
			}
		case c == '"':
			inString = true
			out.WriteByte(c)
		case c == '/' && i+1 < len(text) && text[i+1] == '/':
			for i < len(text) && text[i] != '\n' {
				i++
			}
			out.WriteByte('\n')
		default:
			out.WriteByte(c)
		}
	}
	return regexp.MustCompile(`,(\s*[\]}])`).ReplaceAllString(out.String(), "$1")
}

// openCodeMatch is how OpenCode matches a pattern of a rule against an action or a resource (the function of its permissions in
// OpenCode 2.4.3, and https://opencode.ai/docs/permissions/#matching): the whole value, with * for any characters, / included, ?
// for one, and every other character for itself; a backslash is a slash on both sides; and a pattern that ends in " *" matches
// the value without what follows as well, so that "git push *" matches "git push".
func openCodeMatch(pattern, value string) bool {
	value = strings.ReplaceAll(value, `\`, "/")
	var expression strings.Builder
	for _, r := range strings.ReplaceAll(pattern, `\`, "/") {
		switch r {
		case '*':
			expression.WriteString(".*")
		case '?':
			expression.WriteString(".")
		default:
			expression.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	text := expression.String()
	if head, ok := strings.CutSuffix(text, " .*"); ok {
		text = head + "( .*)?"
	}
	return regexp.MustCompile("(?s)^" + text + "$").MatchString(value)
}

// openCodeEffect is what the rules decide for a shell command, which OpenCode checks as it is typed: the effect of the last rule
// that matches it, or "" when none does, and the rules of the user decide.
func openCodeEffect(rules []openCodeRule, command string) (effect, pattern string) {
	for i := len(rules) - 1; i >= 0; i-- {
		if openCodeMatch(rules[i].Action, "shell") && openCodeMatch(rules[i].Resource, command) {
			return rules[i].Effect, rules[i].Resource
		}
	}
	return "", ""
}

// The matching of OpenCode, as these tests have it, on the examples of its documentation.
func TestOpenCodeMatchesAsItsDocumentationSays(t *testing.T) {
	for _, c := range []struct {
		pattern, value string
		want           bool
	}{
		{"git status *", "git status", true},
		{"git status *", "git status --short", true},
		{"git status *", "git statusx", false},
		{"packages/docs/*.mdx", "packages/docs/a/b.mdx", true},
		{"*.env", "config/.env", true},
		{"*.env", "config/.env.example", false},
		{"a?c", "abc", true},
		{"a?c", "ac", false},
		{"a.c", "abc", false},
		{"a+c", "a+c", true},
		{`dir\*`, "dir/x", true},
	} {
		if got := openCodeMatch(c.pattern, c.value); got != c.want {
			t.Errorf("%q against %q: %t, want %t", c.pattern, c.value, got, c.want)
		}
	}
}

// An agent pushes its branch, and opens and comments on the pull request; a push that does more is refused, whatever the rules
// of the user say, because the last rule that matches is the project's. A command that the rules do not name (want "") is left to
// the rules of the user.
func TestOpenCodeLetsAnAgentPushItsBranchAndNothingMore(t *testing.T) {
	rules := readOpenCodeRules(t)
	allowed := []string{
		"git push",
		"git push -u origin wp/release-rehearsal",
		"git push --set-upstream origin fix/the-release",
		"git push origin HEAD",
		"git push origin HEAD:wp/x",
		"git push origin HEAD:refs/heads/wp/x",
		"git push origin develop",
		"git push origin fix/main",
		"git push origin main-fixes",
		"git push origin HEAD:maintenance",
		"git push origin HEAD:refs/heads/main-backup",
		"git push --dry-run origin wp/x",
		"git push -n origin wp/x",
		"git push -v -u origin wp/x",
		"git push -vu origin wp/x",
		"git push --no-verify origin wp/x",
		"git push --no-force-with-lease origin wp/x",
		"git push origin vfox-fix",
		"git push origin c++-fix",
		"git push -4 origin wp/x",
		"git push -quv origin wp/x",
		"git push -vnu origin wp/x",
		"gh pr create --fill",
		"gh pr comment 223 --body x",
	}
	refused := map[string][]string{
		"forces": {
			"git push --force origin wp/x",
			"git push origin wp/x --force",
			"git push --force-with-lease origin wp/x",
			"git push --force-with-lease=wp/x:abc123 origin wp/x",
			"git push --force-if-includes --force-with-lease origin wp/x",
			"git push -f origin wp/x",
			"git push -f",
			"git push origin wp/x -f",
			"git push -uf origin wp/x",
			"git push -fu origin wp/x",
			"git push -uvf origin wp/x",
			"git push -fqu origin wp/x",
			"git push origin wp/x -vfu",
			"git push origin +wp/x",
			"git push origin +HEAD:wp/x",
			"git push origin wp/y +HEAD:wp/x",
		},
		"deletes": {
			"git push --delete origin wp/x",
			"git push origin --delete wp/x",
			"git push origin --de wp/x",
			"git push -d origin wp/x",
			"git push origin -d wp/x",
			"git push -ud origin wp/x",
			"git push -uqd origin wp/x",
			"git push -dvq origin wp/x",
			"git push origin wp/x -qdv",
			"git push origin :wp/x",
			"git push origin :",
			"git push --prune origin",
			"git push --mirror origin",
			"git push --m origin",
		},
		"reaches main": {
			"git push origin main",
			"git push origin main --dry-run",
			"git push origin HEAD:main",
			"git push origin wp/x:main",
			"git push origin main:main",
			"git push origin HEAD:refs/heads/main",
			"git push origin HEAD:heads/main",
			"git push origin refs/heads/main",
			"git push --all origin",
			"git push --al origin",
			"git push --branches origin",
		},
		"sends tags": {
			"git push --tags",
			"git push origin --tags",
			"git push --follow-tags origin wp/x",
			"git push origin v1.0.0",
			"git push origin v10.2.3",
			"git push origin refs/tags/v1.0.0",
			"git push origin HEAD:refs/tags/v1.0.0",
		},
		"has words that the rules cannot read": {
			`git push origin "HEAD:main"`,
			`git push origin 'HEAD:main'`,
			`git push origin "+wp/x"`,
			`git push origin $BRANCH`,
			`git push -u origin "$(git branch --show-current)"`,
			"git push origin `git branch --show-current`",
		},
	}
	unnamed := []string{
		"gh pr merge 223",
		// OpenCode reads the words as typed, and this is no "git push": it is left to the user, as OpenCode's documentation says
		// of every pattern of a shell command.
		"git -C mygo push --force",
	}
	for _, command := range allowed {
		if effect, pattern := openCodeEffect(rules, command); effect != "allow" {
			t.Errorf("%q: %q (by %q), want allow", command, effect, pattern)
		}
	}
	for what, commands := range refused {
		for _, command := range commands {
			if effect, pattern := openCodeEffect(rules, command); effect != "deny" {
				t.Errorf("%q %s: %q (by %q), want deny", command, what, effect, pattern)
			}
		}
	}
	for _, command := range unnamed {
		if effect, pattern := openCodeEffect(rules, command); effect != "" {
			t.Errorf("%q: %q (by %q), want no rule of the project", command, effect, pattern)
		}
	}
}
