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
	"reflect"
	"testing"
)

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
	errNoProgram = errors.New("not found")
	realLookPath = lookPath
)
