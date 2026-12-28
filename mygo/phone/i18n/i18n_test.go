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
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core/i18n"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
)

// The phone reads the catalogues of shared/i18n, which the desktop reads, and no other: the copies compiled into
// the app have the messages of those files, every one of them. A copy that is not the file of the repository, as
// one that `vfxtool prepare` did not collect again after a change, fails here.
func TestTheMessagesAreThoseOfTheSharedCatalogues(t *testing.T) {
	for _, lang := range []Language{English, Chinese} {
		t.Run(string(lang), func(t *testing.T) {
			content, err := os.ReadFile(filepath.Join(testsupport.SharedDir(), "i18n", "app_"+string(lang)+".arb")) //nolint:gosec // A catalogue of the repository.
			if err != nil {
				t.Fatal(err)
			}
			shared, err := core.ParseMessages(content)
			if err != nil {
				t.Fatal(err)
			}
			read := catalogueOf(lang).messages
			if !maps.Equal(read, shared) {
				t.Fatalf("the phone reads %d messages, shared/i18n has %d, and they differ: run vfxtool prepare --root mygo",
					len(read), len(shared))
			}
			if len(read) < 600 {
				t.Fatalf("only %d messages", len(read))
			}
		})
	}
}

// What the phone says is what the catalogues say: every message of shared/i18n without arguments, in both
// languages, as it is written there, the messages of the desktop among them. A text that the phone kept apart
// would stay wrong where the catalogue is corrected.
func TestThePhoneSaysTheMessagesOfTheSharedCatalogues(t *testing.T) {
	for _, lang := range []Language{English, Chinese} {
		content, err := os.ReadFile(filepath.Join(testsupport.SharedDir(), "i18n", "app_"+string(lang)+".arb")) //nolint:gosec // A catalogue of the repository.
		if err != nil {
			t.Fatal(err)
		}
		shared, err := core.ParseMessages(content)
		if err != nil {
			t.Fatal(err)
		}
		said := 0
		for _, key := range slices.Sorted(maps.Keys(shared)) {
			text, _ := shared[key].(string)
			if strings.ContainsAny(text, "{}'#") {
				continue
			}
			said++
			if got := TextIn(lang, key); got != text {
				t.Errorf("%s: the phone says %q for %s, the catalogue %q", lang, got, key, text)
			}
		}
		if said < 500 {
			t.Errorf("%s: only %d messages without arguments", lang, said)
		}
	}
}

func TestTextAnswersInTheCurrentLanguage(t *testing.T) {
	t.Cleanup(func() { SetLanguage(English) })
	SetLanguage(English)
	if got := Text("navOverview"); got != "Overview" {
		t.Errorf("Text(navOverview) in English = %q, want Overview", got)
	}
	SetLanguage(Chinese)
	if got := Text("navOverview"); got != "总览" {
		t.Errorf("Text(navOverview) in Chinese = %q, want 总览", got)
	}
	if Current() != Chinese {
		t.Errorf("Current() = %q, want %q", Current(), Chinese)
	}
}

// The arguments of a message are names and values in turns, as the desktop gives them; a number is written the
// way of the language and chooses the case of a plural, and a text is put as it is.
func TestTheArgumentsOfAMessageArePutInTheWayOfTheLanguage(t *testing.T) {
	for _, tc := range []struct {
		lang Language
		key  string
		args []any
		want string
	}{
		{English, "tasksDockRunning", []any{"count", 2}, "2 more running"},
		{Chinese, "tasksDockRunning", []any{"count", 2}, "另有 2 个运行中"},
		{English, "projectsTools", []any{"count", 1}, "1 tool"},
		{English, "projectsTools", []any{"count", 3}, "3 tools"},
		{English, "projectsTools", []any{"count", 1234}, "1,234 tools"},
		{Chinese, "projectsTools", []any{"count", 1}, "1 个工具"},
		{English, "availableCount", []any{"count", 1}, "1 version"},
		{English, "availableCount", []any{"count", 24}, "24 versions"},
		{English, "webPortConfirmTitle", []any{"port", "9000"}, "Use port 9000?"},
		{English, "phonePairOtherComputer", []any{"address", "{x} $1 'a'"},
			"This is not the computer that this phone is paired with ({x} $1 'a'). Pairing replaces that one."},
	} {
		if got := TextIn(tc.lang, tc.key, tc.args...); got != tc.want {
			t.Errorf("TextIn(%s, %s, %v) = %q, want %q", tc.lang, tc.key, tc.args, got, tc.want)
		}
	}
}

func TestSetLanguageRefusesALanguageTheAppDoesNotHave(t *testing.T) {
	t.Cleanup(func() { SetLanguage(English) })
	SetLanguage(Chinese)
	SetLanguage(Language("fr"))
	if Current() != English {
		t.Errorf("Current() after an unknown language = %q, want %q", Current(), English)
	}
	if got := TextIn(Language("fr"), "navOverview"); got != "Overview" {
		t.Errorf("TextIn in a language that the app does not have = %q, want the English Overview", got)
	}
}

func TestAMessageThatChineseLacksIsSaidInEnglish(t *testing.T) {
	chinese := catalogueOf(Chinese).messages
	const key = "phoneNoTasks"
	saved := chinese[key]
	delete(chinese, key)
	t.Cleanup(func() { chinese[key] = saved })
	if got := TextIn(Chinese, key); got != "No tasks yet." {
		t.Errorf("TextIn(Chinese, %s) without a Chinese message = %q, want the English one", key, got)
	}
	if slices.Contains(Missing(), key) {
		t.Errorf("%s, which English has, is listed as missing", key)
	}
}

func TestAKeyThatNoCatalogueHasIsSaidAsItIsAndListed(t *testing.T) {
	if got := TextIn(Chinese, "noSuchKeyOfTheTests"); got != "noSuchKeyOfTheTests" {
		t.Errorf("TextIn for a key that no catalogue has = %q, want the key", got)
	}
	if !slices.Contains(Missing(), "noSuchKeyOfTheTests") {
		t.Errorf("Missing() = %q lacks the key that no catalogue has", Missing())
	}
	if Has(English, "noSuchKeyOfTheTests") || !Has(Chinese, "phoneNoTasks") {
		t.Error("Has does not say which keys the catalogues have")
	}
}

func TestResolveFollowsThePreference(t *testing.T) {
	tests := []struct {
		name      string
		pref      Preference
		languages []string
		want      Language
	}{
		{"system Chinese", PreferenceSystem, []string{"zh-Hans-CN", "en-GB"}, Chinese},
		{"system Chinese in capitals", PreferenceSystem, []string{"ZH-cn"}, Chinese},
		{"system English", PreferenceSystem, []string{"en-US"}, English},
		{"system without languages", PreferenceSystem, nil, English},
		{"system prefers English first", PreferenceSystem, []string{"en-US", "zh-CN"}, English},
		{"the app chose Chinese", PreferenceChinese, []string{"en-US"}, Chinese},
		{"the app chose English", PreferenceEnglish, []string{"zh-CN"}, English},
		{"an unknown preference is the system's", Preference("fr"), []string{"zh"}, Chinese},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Resolve(tt.pref, tt.languages); got != tt.want {
				t.Errorf("Resolve(%q, %q) = %q, want %q", tt.pref, tt.languages, got, tt.want)
			}
		})
	}
}

// TestTheCodeAsksForMessagesThatTheCataloguesHave reads the code of the phone app with the parser, and checks every
// call of Text and TextIn whose key is written as a literal, and of the functions of the screens that say a message
// with Text (tr, msg and once, and a sayer that is called say): the catalogues have the key, and where the names of
// the arguments are literals too, they are the names that the message has, all of them and no other. A key that
// the catalogues lack would show as its name, and an argument that the call leaves out would show as {name}.
// Keys and arguments computed at run time are not checked here: the tests of the screens fail on a key that is
// missing (Missing). Nor does the phone ask for a message of its own where the desktop and the web interface
// have one for the same words (replaced): a message that is kept twice is corrected in one of the two.
func TestTheCodeAsksForMessagesThatTheCataloguesHave(t *testing.T) {
	// replaced are the keys that the phone had for what the desktop and the web interface say, which it says with theirs now.
	replaced := map[string]string{"phoneSystemSourceChip": "systemSourceChip", "phoneVersionCount": "availableCount"}
	root := ".."
	checked := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case "i18n", "dist", ".mygo", "resources", "testdata":
				if path != root {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		screens := file.Name.Name == "screens"
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			keyArg := -1
			switch fun := call.Fun.(type) {
			case *ast.SelectorExpr:
				if pkg, ok := fun.X.(*ast.Ident); !ok || pkg.Name != "i18n" {
					return true
				}
				switch fun.Sel.Name {
				case "Text":
					keyArg = 0
				case "TextIn":
					keyArg = 1
				}
			case *ast.Ident:
				switch fun.Name {
				case "tr", "msg", "once", "say":
					if screens {
						keyArg = 0
					}
				}
			}
			if keyArg < 0 || len(call.Args) <= keyArg {
				return true
			}
			key, ok := stringLiteral(call.Args[keyArg])
			if !ok {
				return true
			}
			checked++
			if by, ok := replaced[key]; ok {
				t.Errorf("%s: the key %q says what %q says for the desktop and the web interface, which the phone says it with", path, key, by)
				return true
			}
			if !Has(English, key) {
				t.Errorf("%s: the key %q is not in the catalogues", path, key)
				return true
			}
			given, literal := argumentNames(call.Args[keyArg+1:], call.Ellipsis.IsValid())
			if !literal {
				return true
			}
			names, _ := arguments(English, key)
			slices.Sort(names)
			names = slices.Compact(names)
			if !slices.Equal(given, names) {
				t.Errorf("%s: %q is given the arguments %v, its message has %v", path, key, given, names)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 500 {
		t.Fatalf("only %d message keys were found in the code: the scan is looking in the wrong place", checked)
	}
}

// stringLiteral returns the value of a string literal.
func stringLiteral(expr ast.Expr) (string, bool) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(lit.Value)
	return value, err == nil
}

// argumentNames returns the names of the arguments of a call, sorted, which come in turns with their values; it
// is false when a name is not a literal, or the arguments are a slice spread into the call.
func argumentNames(pairs []ast.Expr, spread bool) ([]string, bool) {
	if spread || len(pairs)%2 != 0 {
		return nil, false
	}
	var names []string
	for i := 0; i < len(pairs); i += 2 {
		name, ok := stringLiteral(pairs[i])
		if !ok {
			return nil, false
		}
		names = append(names, name)
	}
	slices.Sort(names)
	return slices.Compact(names), true
}
