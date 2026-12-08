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

package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// placeholder is a value that a message names: {name}.
var placeholder = regexp.MustCompile(`\{(\w+)\}`)

// codesOfTheComputer are the codes of the refusals that the computer answers with, which are the constants Code…
// of mygo/pair/refusal.go, each with the values that its comment says that the message names, {name}, sorted.
func codesOfTheComputer(t *testing.T) map[string][]string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "../../pair/refusal.go", nil, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	codes := map[string][]string{}
	ast.Inspect(file, func(node ast.Node) bool {
		spec, ok := node.(*ast.ValueSpec)
		if !ok {
			return true
		}
		for i, name := range spec.Names {
			if !strings.HasPrefix(name.Name, "Code") || i >= len(spec.Values) {
				continue
			}
			literal, ok := spec.Values[i].(*ast.BasicLit)
			if !ok {
				continue
			}
			code, err := strconv.Unquote(literal.Value)
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			if spec.Doc != nil {
				for _, found := range placeholder.FindAllStringSubmatch(spec.Doc.Text(), -1) {
					names = append(names, found[1])
				}
			}
			slices.Sort(names)
			codes[code] = slices.Compact(names)
		}
		return true
	})
	return codes
}

// valuesOf are the values that the message of key names in lang, its arguments, sorted.
func valuesOf(t *testing.T, lang Language, key string) []string {
	t.Helper()
	names, ok := arguments(lang, key)
	if !ok {
		t.Fatalf("the catalogues have no message %q that parses", key)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// The phone says every code that the computer answers with, in both languages, as the web interface does: a code that is
// new in the computer fails here until it has its words, and a code that the computer has not any more has no words left.
func TestThePhoneSaysEveryCodeOfTheComputer(t *testing.T) {
	codes := codesOfTheComputer(t)
	if len(codes) < 30 {
		t.Fatalf("only %d codes were found: %v", len(codes), slices.Sorted(maps.Keys(codes)))
	}
	for code := range codes {
		if _, ok := refusalWords[code]; !ok {
			t.Errorf("the phone has no words for the code %q (mygo/phone/i18n/refusals.go)", code)
		}
	}
	for code, key := range refusalWords {
		if _, ok := codes[code]; !ok {
			t.Errorf("the phone says the code %q, which the computer does not answer with", code)
		}
		if key == "" {
			// The message of the computer says all there is to say: it is the message of what another program said.
			if code != "serverFailed" {
				t.Errorf("the code %q has no words, and is not the one whose message says it all", code)
			}
			continue
		}
		for _, lang := range []Language{English, Chinese} {
			if text := TextIn(lang, key); !Has(lang, key) || text == "" {
				t.Errorf("the code %q has no %s text under %q", code, lang, key)
			}
		}
	}
}

// The words of a code name the values that the computer sends with it, and no other: a value that the words name and the
// computer does not send would leave the words unsaid, and one that they leave out would be lost.
func TestTheWordsOfARefusalNameTheValuesThatTheComputerSends(t *testing.T) {
	for code, sent := range codesOfTheComputer(t) {
		key := refusalWords[code]
		if key == "" {
			if len(sent) != 0 {
				t.Errorf("the code %q has values (%v) and no words", code, sent)
			}
			continue
		}
		for _, lang := range []Language{English, Chinese} {
			if named := valuesOf(t, lang, key); !slices.Equal(named, sent) {
				t.Errorf("the %s words of %q name %v, the computer sends %v", lang, code, named, sent)
			}
		}
	}
}

func TestARefusalIsSaidInTheLanguageOfTheApp(t *testing.T) {
	t.Cleanup(func() { SetLanguage(English) })
	port := map[string]string{"min": "1024", "max": "65535"}
	SetLanguage(English)
	if got, ok := Refusal("invalidPort", port); !ok || got != "Choose a port between 1024 and 65535." {
		t.Errorf("in English: %q, %v", got, ok)
	}
	SetLanguage(Chinese)
	if got, ok := Refusal("invalidPort", port); !ok || got != "请选择 1024 到 65535 之间的端口。" {
		t.Errorf("in Chinese: %q, %v", got, ok)
	}
	if got, ok := Refusal("linkNameInstalled", map[string]string{"sdk": "nodejs", "name": "24.11.1"}); !ok || got != "已安装了名为 24.11.1 的 nodejs 版本。" {
		t.Errorf("a refusal of a link in Chinese: %q, %v", got, ok)
	}
	if got, ok := Refusal("pluginSourceRefused", nil); !ok || got != "只能从插件库或网址添加插件，不能使用电脑上的文件。" {
		t.Errorf("a refusal with no values in Chinese: %q, %v", got, ok)
	}
	if got, ok := Refusal("changeOnComputer", nil); !ok || got != "vfox 可执行文件和环境变量只能在电脑上修改。" {
		t.Errorf("a change of what runs in Chinese: %q, %v", got, ok)
	}
	SetLanguage(English)
	if got, ok := Refusal("changeOnComputer", nil); !ok || got != "The vfox executable and the environment variables can only be changed on the computer." {
		t.Errorf("a change of what runs in English: %q, %v", got, ok)
	}
}

// The words of a refusal come as the key of their message and its arguments too, for a view
// that says them again in another language: they say in each language what Refusal says in it,
// and they are not there where Refusal leaves the message to the computer.
func TestTheWordsOfARefusalComeAsTheirMessage(t *testing.T) {
	t.Cleanup(func() { SetLanguage(English) })
	port := map[string]string{"min": "1024", "max": "65535", "extra": "x"}
	key, args, ok := RefusalMessage("invalidPort", port)
	if !ok || !slices.Equal(args, []any{"max", "65535", "min", "1024"}) && !slices.Equal(args, []any{"min", "1024", "max", "65535"}) {
		t.Fatalf("the message is %q with %v, %v", key, args, ok)
	}
	for _, lang := range []Language{English, Chinese} {
		SetLanguage(lang)
		said, _ := Refusal("invalidPort", port)
		if got := TextIn(lang, key, args...); got != said {
			t.Errorf("in %s the message says %q, the refusal %q", lang, got, said)
		}
	}
	for _, code := range []string{"", "somethingNew", "serverFailed"} {
		if key, args, ok := RefusalMessage(code, nil); ok || key != "" || args != nil {
			t.Errorf("%q: %q with %v, %v; want the message of the computer to be shown", code, key, args, ok)
		}
	}
	if _, _, ok := RefusalMessage("invalidPort", map[string]string{"min": "1024"}); ok {
		t.Error("a refusal that lacks a value that its words name has no message")
	}
}

// A value is put as it is, whatever it looks like: a path of Windows, a dollar, a brace.
func TestTheValuesOfARefusalAreNotTakenForWhatTheyLookLike(t *testing.T) {
	SetLanguage(English)
	path := `C:\Users\$1\$&{path}{x}`
	if got, ok := Refusal("noDirectory", map[string]string{"path": path}); !ok || got != "The folder "+path+" does not exist." {
		t.Errorf("%q, %v", got, ok)
	}
	// What the computer sends more than the words name is no harm.
	if got, ok := Refusal("noSuchTask", map[string]string{"id": "7"}); !ok || got != "There is no such task." {
		t.Errorf("%q, %v", got, ok)
	}
}

// Where the words cannot be said, the message of the computer is: no code, a code that is new, one whose message says all of it,
// and one that lacks a value that the words need.
func TestARefusalThatTheAppHasNoWordsForIsLeftToTheMessageOfTheComputer(t *testing.T) {
	for name, tc := range map[string]struct {
		code   string
		params map[string]string
	}{
		"no code":                  {"", nil},
		"a code that is new":       {"somethingNew", map[string]string{"x": "1"}},
		"a code of what vfox said": {"serverFailed", nil},
		"a value that is lacking":  {"invalidPort", map[string]string{"min": "1024"}},
		"no values at all":         {"invalidPort", nil},
		"a name that is no code":   {"constructor", nil},
		"a name of a key":          {"refusalInvalidPort", map[string]string{"min": "1", "max": "2"}},
	} {
		if got, ok := Refusal(tc.code, tc.params); ok || got != "" {
			t.Errorf("%s: %q, %v; want the message of the computer to be shown", name, got, ok)
		}
	}
}
