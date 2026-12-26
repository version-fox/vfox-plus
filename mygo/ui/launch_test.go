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

package ui

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// hostileWords are the names that a plugin that is not trusted could give a version, or a person a folder: each is what a shell would
// run, expand or split if it were written as it is.
var hostileWords = []string{
	"1.0&calc", "1.0|calc", "1.0^calc", "1.0<x", "1.0>x", "(1.0)", "100%", "%PATH%", "hi!", `say "hi" & go`, `"`, `""`, `a"&"b`,
	"it's", "a b", "a\tb", "1.0;touch x", "$(touch x)", "`touch x`", "$HOME", "a\nb", "-", "", "'", `\`, `C:\Program Files (x86)\vfox`,
}

func TestAWordIsQuotedForTheShellItIsCopiedTo(t *testing.T) {
	for _, test := range []struct{ goos, word, want string }{
		{"linux", "22.21.0", "22.21.0"},
		{"linux", "", "''"},
		{"linux", "a b", "'a b'"},
		{"linux", "1.0;touch x", "'1.0;touch x'"},
		{"linux", "$(calc)", "'$(calc)'"},
		{"darwin", "&calc", "'&calc'"},
		{"linux", "it's", `'it'\''s'`},
		{"windows", "nodejs@22.21.0", "nodejs@22.21.0"},
		{"windows", "--", "--"},
		{"windows", "", `""`},
		{"windows", "21 x", `"21 x"`},
		{"windows", "1.0&calc", `"1.0&calc"`},
		{"windows", "1.0|calc", `"1.0|calc"`},
		// What is between quotes is taken as it is: the caret is not written twice, which would hand the program two of them.
		{"windows", "1.0^calc", `"1.0^calc"`},
		{"windows", "a<b>c", `"a<b>c"`},
		{"windows", "(1.0)", `"(1.0)"`},
		{"windows", "100%", `"100%"`},
		{"windows", "hi!", `"hi!"`},
		{"windows", `say "hi" & go`, `"say ""hi"" & go"`},
		{"windows", "it's", `"it's"`},
	} {
		if got := quoteWord(test.goos, test.word); got != test.want {
			t.Errorf("%s %q: %q, want %q", test.goos, test.word, got, test.want)
		}
	}
}

// The shell of Unix reads the quoted word back as the word, whatever it holds, and runs nothing that it holds.
func TestAWordQuotedForAShellOfUnixIsReadBackAsItIs(t *testing.T) {
	shell, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("there is no shell of Unix here")
	}
	canary := filepath.Join(t.TempDir(), "ran")
	for _, word := range append([]string{"$(touch " + canary + ")", "`touch " + canary + "`", "x;touch " + canary, "x&touch " + canary}, hostileWords...) {
		// The word is printed by the shell, without a line break of its own.
		line := "printf %s " + quoteWord("linux", word)
		out, err := exec.Command(shell, "-c", line).Output() //nolint:gosec // The shell of the machine, with the word that the test quotes.
		if err != nil || string(out) != word {
			t.Errorf("%q is quoted as %q, which the shell reads as %q (%v)", word, quoteWord("linux", word), out, err)
		}
	}
	if _, err := os.Stat(canary); err == nil {
		t.Error("the shell ran what the words held")
	}
}

// What cmd.exe reads as more than text is held back by the quotes: nothing of it is left outside of them, and the quotes that a word
// has close as they open.
func TestAWordQuotedForCmdHasNoOperatorOutsideOfQuotes(t *testing.T) {
	for _, word := range hostileWords {
		quoted := quoteWord("windows", word)
		inside, outside := false, ""
		for _, r := range quoted {
			switch {
			case r == '"':
				inside = !inside
			case !inside:
				outside += string(r)
			}
		}
		if inside {
			t.Errorf("%q: the quotes of %q do not close", word, quoted)
		}
		if strings.ContainsAny(outside, cmdSpecials) || strings.ContainsAny(outside, " \t") {
			t.Errorf("%q: %q leaves %q outside of its quotes", word, quoted, outside)
		}
		if quoted != word && !strings.HasPrefix(quoted, `"`) {
			t.Errorf("%q is changed to %q, which is not quoted", word, quoted)
		}
	}
	// A plain word is as it was: what is copied for a person is no worse for a version that has nothing in it.
	for _, word := range []string{"nodejs@22.21.0", "java@21.0.5+11", "--", "exec", "C:/tools/vfox.exe"} {
		if got := quoteWord("windows", word); got != word {
			t.Errorf("%q is quoted as %q", word, got)
		}
	}
}

// A terminal of Windows is started by cmd, which reads the line before the program does: a word that holds what cmd reads as an
// operator starts nothing, and is left to be copied. The words that hold none, with the spaces and the parentheses of a folder of
// programs, are started as they were.
func TestATerminalOfWindowsIsNotStartedWithWhatCmdWouldRun(t *testing.T) {
	none := func(string) bool { return false }
	for _, word := range []string{"nodejs@1.0&calc", "nodejs@1.0|calc", "nodejs@1.0^x", "nodejs@1.0>x", "nodejs@%PATH%", "nodejs@1!", `nodejs@1"&calc&"`, "nodejs@1\ncalc"} {
		program := []string{`C:\vfox\vfox.exe`, "exec", word, "--", "cmd"}
		if got, ok := terminalLaunch("windows", none, program); ok || got.name != "" {
			t.Errorf("%q: a terminal is started with %+v", word, got)
		}
		// The words are what the other systems start with, which no shell of Windows reads.
		if _, ok := terminalLaunch("linux", func(name string) bool { return name == "xterm" }, program); !ok {
			t.Errorf("%q: the terminal of Linux is not started", word)
		}
	}
	program := []string{`C:\Program Files (x86)\vfox\vfox.exe`, "exec", "java@21 x", "--", "cmd"}
	got, ok := terminalLaunch("windows", none, program)
	if want := (launch{"cmd", append([]string{"/c", "start", "vfox exec"}, program...)}); !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("%+v %v, want %+v", got, ok, want)
	}
	// Nothing is started, and the application is told so, which has it copy the command.
	var started []launch
	startProgram = func(l launch, _ string) error { started = append(started, l); return nil }
	defer func() { startProgram = realStartProgram }()
	if err := openTerminalIn("windows", `C:\vfox\vfox.exe`, "nodejs", "1.0&calc", t.TempDir()); err == nil || len(started) != 0 {
		t.Errorf("a version with an operator of cmd starts a terminal: %v %+v", err, started)
	}
	if err := openTerminalIn("windows", `C:\vfox\vfox.exe`, "nodejs", "1.0", t.TempDir()); err != nil || len(started) != 1 {
		t.Errorf("a version that has none does not: %v %+v", err, started)
	}
}

func TestTheExecCommandIsOneThatATerminalTakes(t *testing.T) {
	if got := execCommandLine("linux", "nodejs", "22.21.0"); got != "vfox exec nodejs@22.21.0 -- " {
		t.Errorf("%q", got)
	}
	if got := execCommandLine("linux", "java", "21 x"); got != "vfox exec 'java@21 x' -- " {
		t.Errorf("a version with a space is quoted: %q", got)
	}
	if got := execCommandLine("windows", "java", "21 x"); got != `vfox exec "java@21 x" -- ` {
		t.Errorf("%q", got)
	}
	if got := quoteWord("linux", "it's"); got != `'it'\''s'` {
		t.Errorf("%q", got)
	}
}

func TestATerminalIsStartedTheWayOfEachSystem(t *testing.T) {
	program := []string{"/usr/bin/vfox", "exec", "nodejs@22", "--", "/bin/zsh"}
	has := func(names ...string) func(string) bool {
		return func(name string) bool {
			for _, one := range names {
				if one == name {
					return true
				}
			}
			return false
		}
	}
	tests := []struct {
		goos  string
		found func(string) bool
		want  launch
		ok    bool
	}{
		{"linux", has("xterm", "konsole"), launch{"konsole", append([]string{"-e"}, program...)}, true},
		{"linux", has("gnome-terminal", "xterm"), launch{"gnome-terminal", append([]string{"--"}, program...)}, true},
		{"linux", has("kitty"), launch{"kitty", program}, true},
		{"linux", has(), launch{}, false},
		{"windows", has(), launch{"cmd", append([]string{"/c", "start", "vfox exec"}, program...)}, true},
	}
	for _, test := range tests {
		got, ok := terminalLaunch(test.goos, test.found, program)
		if ok != test.ok || (ok && !reflect.DeepEqual(got, test.want)) {
			t.Errorf("%s: %+v %v, want %+v", test.goos, got, ok, test.want)
		}
	}
	got, ok := terminalLaunch("darwin", has(), []string{"/Users/a b/vfox", "exec", "x@1", "--", "/bin/zsh"})
	if !ok || got.name != "osascript" || got.args[1] != `tell application "Terminal" to do script "'/Users/a b/vfox' exec x@1 -- /bin/zsh"` {
		t.Errorf("%+v", got)
	}
}

func TestATerminalThatCannotBeStartedLeavesTheCommandToCopy(t *testing.T) {
	lookPath = func(string) (string, error) { return "", errNoProgram }
	defer func() { lookPath = realLookPath }()
	if err := openTerminalIn("linux", "vfox", "nodejs", "22", t.TempDir()); err == nil {
		t.Error("there is no terminal to start")
	}
}

func TestTheEditorOpensTheFolderAsItsLastArgument(t *testing.T) {
	got, err := editorLaunch(`code --new-window "--folder-uri x"`, "/work/app")
	if err != nil || got.name != "code" || !reflect.DeepEqual(got.args, []string{"--new-window", "--folder-uri x", "/work/app"}) {
		t.Errorf("%+v %v", got, err)
	}
	if _, err := editorLaunch("  ", "/x"); err == nil {
		t.Error("no editor")
	}
	if _, err := editorLaunch(`code "open`, "/x"); err == nil {
		t.Error("a quote that is not closed")
	}
	if words, _ := splitCommand(`a '' b`); !reflect.DeepEqual(words, []string{"a", "", "b"}) {
		t.Errorf("an empty word is one: %q", words)
	}
}

var (
	errNoProgram     = errors.New("not found")
	realLookPath     = lookPath
	realStartProgram = startProgram
)
