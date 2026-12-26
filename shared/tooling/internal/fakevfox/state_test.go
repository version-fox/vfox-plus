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

package fakevfox

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
)

// theMachine is a capture of `vfox list` with a plugin that has no version (mvn2), as the real captures have.
const theMachine = "All installed sdk versions\n" +
	"├─┬maven\n│ ├──3.9.16\n│ └──3.8.9\n" +
	"├──mvn2\n" +
	"└─┬nodejs\n  ├──24.11.1\n  └──22.21.0\n\n"

// remembering sets up a fake vfox that remembers, on a machine that the capture list describes, and gives what it is asked as the
// application asks it: the output and the exit code of each command, and the file that holds the state.
func remembering(t *testing.T, list string) (ask func(command string) (stdout, stderr string, code int), state string) {
	t.Helper()
	dir := t.TempDir()
	writeFixture(t, dir, "list", list, "")
	writeFixture(t, dir, "list-empty", "", "you don't have any sdk installed yet\n")
	writeFixture(t, dir, "current", "maven -> 3.9.16\nnodejs -> 24.11.1\n", "")
	fixtureEnv(t, dir)
	state = filepath.Join(t.TempDir(), "state.jsonl")
	t.Setenv(StateVariable, state)
	return func(command string) (string, string, int) {
		var out, errOut strings.Builder
		code := runCommand(strings.Fields(command), &out, &errOut)
		return out.String(), errOut.String(), code
	}, state
}

// The machine of every inventory is a tree that is parsed and drawn again to what it was: the captures of every version of vfox, and
// those of the machine of every official plugin, so that a change is the only difference between what the fake says with and
// without it.
func TestEveryCaptureOfTheListIsDrawnAsItWasParsed(t *testing.T) {
	_, source, _, _ := runtime.Caller(0)
	captures, err := filepath.Glob(filepath.Join(filepath.Dir(source), "..", "..", "..", "fixtures", "vfox-*", "list*.stdout"))
	if err != nil || len(captures) == 0 {
		t.Fatalf("the captures of the list: %v, %v", captures, err)
	}
	trees := 0
	for _, capture := range captures {
		content, err := os.ReadFile(capture)
		if err != nil {
			t.Fatal(err)
		}
		text := string(DecodePercentB(string(content)))
		name := filepath.Base(filepath.Dir(capture)) + "/" + filepath.Base(capture)
		if !strings.HasPrefix(text, treeHeader) {
			// The output of `vfox list SDK` and of a machine that has nothing, which are no tree.
			if base := filepath.Base(capture); base != "list-empty.stdout" && !strings.HasPrefix(base, "list-sdk") {
				t.Errorf("%s is no tree and none of the others that the list captures are: %.80q", name, text)
			}
			continue
		}
		trees++
		machine, err := parseTree(text)
		if err != nil {
			t.Errorf("%s is not parsed: %v", name, err)
			continue
		}
		if drawn := machine.String(); drawn != text {
			t.Errorf("%s is not drawn as it was captured:\n%s\nwant\n%s", name, drawn, text)
		}
	}
	if trees < 10 {
		t.Errorf("only %d of the %d captures of the list are trees: the glob does not find those of every version", trees, len(captures))
	}
}

func TestParsingATreeRefusesWhatIsNoTreeOfTheList(t *testing.T) {
	for name, text := range map[string]string{
		"plain text":                       "plain list\n",
		"a header with no newline":         "All installed sdk versions",
		"a line that is no item":           "All installed sdk versions\nmaven\n",
		"a version with no plugin":         "All installed sdk versions\n│ ├──3.9.16\n",
		"a plugin that is a branch of one": "All installed sdk versions\n├─┬maven\n│ ├─┬3.9.16\n",
		"a level that is too deep":         "All installed sdk versions\n├─┬maven\n│ │ ├──3.9.16\n",
		"a last line with no newline":      "All installed sdk versions\n├─┬maven\n│ └──3.9.16",
	} {
		if machine, err := parseTree(text); err == nil {
			t.Errorf("%s: parsed as %+v, want a refusal", name, machine.plugins)
		}
	}
	for name, text := range map[string]string{"nothing": "", "blank": " \n"} {
		machine, err := parseTree(text)
		if err != nil || len(machine.plugins) != 0 {
			t.Errorf("%s: %+v, %v, want a machine with no plugin", name, machine, err)
		}
	}
}

// Each of the four commands changes what the list says, and the three of them that ask for something that is already so, or
// for what is not there, do nothing. The list is the capture with the changes made to it in the order that they were asked.
func TestTheListSaysWhatWasAddedRemovedInstalledAndUninstalled(t *testing.T) {
	for _, c := range []struct {
		name     string
		commands []string
		want     string
	}{
		{
			"a version is installed, the newest first",
			[]string{"install --yes nodejs@26.15.0"},
			"All installed sdk versions\n├─┬maven\n│ ├──3.9.16\n│ └──3.8.9\n├──mvn2\n└─┬nodejs\n  ├──26.15.0\n  ├──24.11.1\n  └──22.21.0\n\n",
		},
		{
			"a version between two others goes between them",
			[]string{"install --yes nodejs@23.0.0"},
			"All installed sdk versions\n├─┬maven\n│ ├──3.9.16\n│ └──3.8.9\n├──mvn2\n└─┬nodejs\n  ├──24.11.1\n  ├──23.0.0\n  └──22.21.0\n\n",
		},
		{
			"an older version goes last",
			[]string{"install --yes nodejs@18.20.8"},
			"All installed sdk versions\n├─┬maven\n│ ├──3.9.16\n│ └──3.8.9\n├──mvn2\n└─┬nodejs\n  ├──24.11.1\n  ├──22.21.0\n  └──18.20.8\n\n",
		},
		{
			"a plugin that has none gets its first version",
			[]string{"install --yes mvn2@2.0.0"},
			"All installed sdk versions\n├─┬maven\n│ ├──3.9.16\n│ └──3.8.9\n├─┬mvn2\n│ └──2.0.0\n└─┬nodejs\n  ├──24.11.1\n  └──22.21.0\n\n",
		},
		{
			"a version is uninstalled",
			[]string{"uninstall maven@3.9.16"},
			"All installed sdk versions\n├─┬maven\n│ └──3.8.9\n├──mvn2\n└─┬nodejs\n  ├──24.11.1\n  └──22.21.0\n\n",
		},
		{
			"a plugin that has no version left stays, as a leaf",
			[]string{"uninstall nodejs@24.11.1", "uninstall nodejs@22.21.0"},
			"All installed sdk versions\n├─┬maven\n│ ├──3.9.16\n│ └──3.8.9\n├──mvn2\n└──nodejs\n\n",
		},
		{
			"a plugin is added as a leaf, after the others",
			[]string{"add golang"},
			"All installed sdk versions\n├─┬maven\n│ ├──3.9.16\n│ └──3.8.9\n├──mvn2\n├─┬nodejs\n│ ├──24.11.1\n│ └──22.21.0\n└──golang\n\n",
		},
		{
			"a plugin is removed with its versions",
			[]string{"remove --yes maven"},
			"All installed sdk versions\n├──mvn2\n└─┬nodejs\n  ├──24.11.1\n  └──22.21.0\n\n",
		},
		{
			"the last plugin is removed, and the one before it is the last",
			[]string{"remove --yes nodejs"},
			"All installed sdk versions\n├─┬maven\n│ ├──3.9.16\n│ └──3.8.9\n└──mvn2\n\n",
		},
		{
			"a plugin that is not in the tree is added, with the version, after the others",
			[]string{"install --yes golang@1.25.0"},
			"All installed sdk versions\n├─┬maven\n│ ├──3.9.16\n│ └──3.8.9\n├──mvn2\n├─┬nodejs\n│ ├──24.11.1\n│ └──22.21.0\n└─┬golang\n  └──1.25.0\n\n",
		},
		{
			"a plugin is added and installed from",
			[]string{"add golang", "install --yes golang@1.25.0"},
			"All installed sdk versions\n├─┬maven\n│ ├──3.9.16\n│ └──3.8.9\n├──mvn2\n├─┬nodejs\n│ ├──24.11.1\n│ └──22.21.0\n└─┬golang\n  └──1.25.0\n\n",
		},
		{
			"a copy is listed with the version that it is a copy of",
			[]string{"install --yes --as 3.9-copy maven@3.9.16"},
			"All installed sdk versions\n├─┬maven\n│ ├──3.9.16\n│ ├──3.9-copy (3.9.16)\n│ └──3.8.9\n├──mvn2\n└─┬nodejs\n  ├──24.11.1\n  └──22.21.0\n\n",
		},
		{
			"a version, with the options that the application gives it",
			[]string{"install --yes --reinstall --use nodejs@26.15.0"},
			"All installed sdk versions\n├─┬maven\n│ ├──3.9.16\n│ └──3.8.9\n├──mvn2\n└─┬nodejs\n  ├──26.15.0\n  ├──24.11.1\n  └──22.21.0\n\n",
		},
		{
			"several versions are installed with one command",
			[]string{"install --yes nodejs@26.15.0 golang@1.25.0"},
			"All installed sdk versions\n├─┬maven\n│ ├──3.9.16\n│ └──3.8.9\n├──mvn2\n├─┬nodejs\n│ ├──26.15.0\n│ ├──24.11.1\n│ └──22.21.0\n└─┬golang\n  └──1.25.0\n\n",
		},
		{
			"a plugin is added under its alias",
			[]string{"add --source https://example.test/golang.zip --alias go golang"},
			"All installed sdk versions\n├─┬maven\n│ ├──3.9.16\n│ └──3.8.9\n├──mvn2\n├─┬nodejs\n│ ├──24.11.1\n│ └──22.21.0\n└──go\n\n",
		},
		{
			"a version is installed and uninstalled again: the machine is as it was",
			[]string{"install --yes nodejs@26.15.0", "uninstall nodejs@26.15.0"},
			theMachine,
		},
		{
			"a plugin is added and removed again: the machine is as it was",
			[]string{"add golang", "install --yes golang@1.25.0", "uninstall golang@1.25.0", "remove --yes golang"},
			theMachine,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			ask, _ := remembering(t, theMachine)
			for _, command := range c.commands {
				if _, stderr, code := ask(command); code != 0 {
					t.Fatalf("%s: exit %d, %q", command, code, stderr)
				}
			}
			if stdout, stderr, code := ask("list"); stdout != c.want || stderr != "" || code != 0 {
				t.Errorf("after %v the list says (exit %d, %q):\n%s\nwant\n%s", c.commands, code, stderr, stdout, c.want)
			}
		})
	}
}

// What is asked for first is done first: a version that is uninstalled before it is installed is still there, and one that is
// installed before it is uninstalled is not, and so for a plugin that is removed and one that is added.
func TestTheChangesAreMadeInTheOrderThatTheyWereAsked(t *testing.T) {
	const head = "All installed sdk versions\n├─┬maven\n│ ├──3.9.16\n│ └──3.8.9\n"
	for _, c := range []struct {
		commands []string
		want     string
	}{
		{[]string{"uninstall nodejs@26.15.0", "install --yes nodejs@26.15.0"}, head + "├──mvn2\n└─┬nodejs\n  ├──26.15.0\n  ├──24.11.1\n  └──22.21.0\n\n"},
		{[]string{"install --yes nodejs@26.15.0", "uninstall nodejs@26.15.0"}, theMachine},
		{[]string{"remove --yes nodejs", "install --yes nodejs@26.15.0"}, head + "├──mvn2\n└─┬nodejs\n  └──26.15.0\n\n"},
		{[]string{"install --yes nodejs@26.15.0", "remove --yes nodejs"}, head + "└──mvn2\n\n"},
		{[]string{"remove --yes nodejs", "add nodejs"}, head + "├──mvn2\n└──nodejs\n\n"},
		{[]string{"add nodejs", "remove --yes nodejs"}, head + "└──mvn2\n\n"},
	} {
		ask, _ := remembering(t, theMachine)
		for _, command := range c.commands {
			ask(command)
		}
		if stdout, _, _ := ask("list"); stdout != c.want {
			t.Errorf("after %v the machine is\n%s\nwant\n%s", c.commands, stdout, c.want)
		}
	}
}

// A change that does nothing is left out, and the capture is what the fake says then, as it is: one that is drawn otherwise than
// vfox draws it too, which it would put right if it drew it again.
func TestAChangeThatDoesNothingLeavesTheCaptureAsItIs(t *testing.T) {
	odd := "All installed sdk versions\n├─┬maven\n│ ├──3.9.16\n│ ├──3.8.9\n├──mvn2\n└─┬nodejs\n  ├──24.11.1\n  ├──22.21.0\n"
	for _, command := range []string{
		"uninstall nodejs@1.0.0",
		"uninstall nosuch@1.0.0",
		"uninstall nodejs",
		"add maven",
		"add nodejs",
		"remove --yes nosuch",
		"install --yes nodejs@24.11.1",
		"install --yes nodejs",
		"add --source https://example.test/plugin.zip",
	} {
		ask, state := remembering(t, odd)
		if _, stderr, code := ask(command); code != 0 {
			t.Fatalf("%s: exit %d, %q", command, code, stderr)
		}
		changes, err := ReadChanges(state)
		if err != nil {
			t.Fatal(err)
		}
		if stdout, stderr, code := ask("list"); stdout != odd || stderr != "" || code != 0 {
			t.Errorf("after %q, which does nothing (%d changes remembered), the list says (exit %d, %q):\n%s\nwant the capture", command, len(changes), code, stderr, stdout)
		}
	}
}

// Without a change that was asked, or without the file that holds them, the capture is what the fake says, whatever the capture
// is: the machine of every inventory, as it has always been.
func TestTheListIsTheCaptureWhereNothingWasChanged(t *testing.T) {
	dir := t.TempDir()
	inventories := map[string]string{
		"": "list", "profiles": "list-profiles", "plugins": "list-plugins", "python": "list-python", "system": "list-system",
		"official": "list-official", "other": "list",
	}
	for _, name := range inventories {
		writeFixture(t, dir, name, "the capture "+name+" is no tree of the list\n", "stderr of "+name+"\n")
	}
	fixtureEnv(t, dir)
	state := filepath.Join(t.TempDir(), "state.jsonl")
	for _, remembers := range []bool{false, true} {
		t.Setenv(StateVariable, "")
		if remembers {
			t.Setenv(StateVariable, state)
		}
		for inventory, name := range inventories {
			t.Setenv("VFOX_PLUS_FAKE_INVENTORY", inventory)
			var out, errOut strings.Builder
			code := runCommand([]string{"list"}, &out, &errOut)
			if want := "the capture " + name + " is no tree of the list\n"; code != 0 || out.String() != want || errOut.String() != "stderr of "+name+"\n" {
				t.Errorf("inventory %q, remembering %t: exit %d, %q and %q, want the capture %s", inventory, remembers, code, out.String(), errOut.String(), name)
			}
		}
	}
	if _, err := os.Stat(state); err == nil {
		t.Errorf("the fake made the file of the state by listing")
	}
}

// Every inventory says the changes, the one of the machine of every official plugin too, which `vfox list` answers in a place of
// its own.
func TestEveryInventoryListsWhatWasChanged(t *testing.T) {
	_, source, _, _ := runtime.Caller(0)
	fixtures := filepath.Join(filepath.Dir(source), "..", "..", "..", "fixtures", "vfox-1.1.1")
	fixtureEnv(t, fixtures)
	state := filepath.Join(t.TempDir(), "state.jsonl")
	t.Setenv(StateVariable, state)
	for inventory, name := range map[string]string{
		"": "list", "profiles": "list-profiles", "plugins": "list-plugins", "python": "list-python", "system": "list-system",
		"official": "list-official", "other": "list",
	} {
		t.Setenv("VFOX_PLUS_FAKE_INVENTORY", inventory)
		if err := os.Remove(state); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		ask := func(command string) string {
			var out, errOut strings.Builder
			if code := runCommand(strings.Fields(command), &out, &errOut); code != 0 {
				t.Fatalf("inventory %q, %s: exit %d, %q %q", inventory, command, code, out.String(), errOut.String())
			}
			return out.String()
		}
		capture := readCapture(filepath.Join(fixtures, name+".stdout"))
		if got := ask("list"); got != capture {
			t.Fatalf("inventory %q lists %q before any change, want the capture", inventory, got)
		}
		machine, err := parseTree(capture)
		if err != nil || len(machine.plugins) == 0 {
			t.Fatalf("the capture %s is no tree: %v", name, err)
		}
		first := machine.plugins[0].name

		ask("install --yes nosuchplugin@1.0.0")
		ask("install --yes " + first + "@99.0.0")
		listed := ask("list")
		after, err := parseTree(listed)
		if err != nil {
			t.Fatalf("inventory %q lists no tree after an installation: %v\n%s", inventory, err, listed)
		}
		if last := after.plugins[len(after.plugins)-1]; last.name != "nosuchplugin" || len(last.versions) != 1 || last.versions[0].name != "1.0.0" {
			t.Errorf("inventory %q: a plugin that is installed from is not the last, with its version: %+v", inventory, last)
		}
		if got := after.find(first); got == nil || len(got.versions) == 0 || got.versions[0].name != "99.0.0" {
			t.Errorf("inventory %q: the version that was installed is not the newest of %s: %+v", inventory, first, got)
		}
		if len(after.plugins) != len(machine.plugins)+1 {
			t.Errorf("inventory %q lists %d plugins, want %d", inventory, len(after.plugins), len(machine.plugins)+1)
		}

		ask("uninstall " + first + "@99.0.0")
		ask("remove --yes nosuchplugin")
		if got := ask("list"); got != capture {
			t.Errorf("inventory %q: what was installed and uninstalled, added and removed leaves\n%s\nwant the capture\n%s", inventory, got, capture)
		}
	}
}

// The plan of the phone adds a plugin that the small machine does not have (deno, in measureapk) and undoes it. The undo of a plan
// removes a plugin only where the list that was read before its addition does not have it and the one after does, so the list has
// to say deno once it is added, as the last plugin with no version, and to be as it was once it is removed.
func TestThePluginThatThePlanOfThePhoneAddsIsListedUntilItIsRemoved(t *testing.T) {
	_, source, _, _ := runtime.Caller(0)
	fixtures := filepath.Join(filepath.Dir(source), "..", "..", "..", "fixtures", "vfox-1.1.1")
	fixtureEnv(t, fixtures)
	t.Setenv("VFOX_PLUS_FAKE_INVENTORY", "profiles")
	t.Setenv(StateVariable, filepath.Join(t.TempDir(), "state.jsonl"))
	ask := func(command string) string {
		t.Helper()
		var out, errOut strings.Builder
		if code := runCommand(strings.Fields(command), &out, &errOut); code != 0 {
			t.Fatalf("%s: exit %d, %q %q", command, code, out.String(), errOut.String())
		}
		return out.String()
	}
	capture := readCapture(filepath.Join(fixtures, "list-profiles.stdout"))
	before, err := parseTree(capture)
	if err != nil {
		t.Fatal(err)
	}
	if before.find("deno") != nil {
		t.Fatal("the small machine has deno, which the plan of the phone is to add")
	}
	if got := ask("list"); got != capture {
		t.Fatalf("the small machine lists %q before the plan, want the capture", got)
	}

	ask("add deno")
	added := ask("list")
	after, err := parseTree(added)
	if err != nil {
		t.Fatalf("the list after the addition is no tree: %v\n%s", err, added)
	}
	if len(after.plugins) != len(before.plugins)+1 {
		t.Fatalf("the list has %d plugins after the addition, want %d:\n%s", len(after.plugins), len(before.plugins)+1, added)
	}
	if last := after.plugins[len(after.plugins)-1]; last.name != "deno" || len(last.versions) != 0 {
		t.Errorf("the plugin that the plan added is %+v, want deno with no version, the last", last)
	}
	for i, plugin := range before.plugins {
		if got := after.plugins[i]; got.name != plugin.name || len(got.versions) != len(plugin.versions) {
			t.Errorf("the addition changed %s: %+v, was %+v", plugin.name, got, plugin)
		}
	}
	// The undo asks for the removal of the plugin, which takes what the plan added away and nothing else.
	ask("remove --yes deno")
	if got := ask("list"); got != capture {
		t.Errorf("the small machine lists\n%s\nafter the undo, want the capture\n%s", got, capture)
	}
}

// A machine that has no plugin left is the empty one: vfox prints nothing, says so on its standard error, and exits with 1.
func TestARemovedPluginIsNoMoreOfTheMachineThatHasNone(t *testing.T) {
	ask, _ := remembering(t, "All installed sdk versions\n├──maven\n└─┬nodejs\n  └──24.11.1\n\n")
	ask("remove --yes maven")
	if stdout, stderr, code := ask("list"); stdout == "" || stderr != "" || code != 0 {
		t.Fatalf("one plugin left: exit %d, %q %q", code, stdout, stderr)
	}
	ask("remove --yes nodejs")
	if stdout, stderr, code := ask("list"); stdout != "" || stderr != "you don't have any sdk installed yet\n" || code != 1 {
		t.Errorf("no plugin left: exit %d, %q %q, want the answer of an empty machine", code, stdout, stderr)
	}
	// And a plugin that is added to it is the first.
	ask("add golang")
	want := "All installed sdk versions\n└──golang\n\n"
	if stdout, _, code := ask("list"); stdout != want || code != 0 {
		t.Errorf("a plugin added to the empty machine: exit %d, %q, want %q", code, stdout, want)
	}
}

// The commands answer as they have always done, with the state and without it.
func TestTheCommandsAnswerTheSameWhetherTheFakeRemembersOrNot(t *testing.T) {
	commands := []string{
		"install --yes maven@3.9.16", "install --yes --as 3.9-copy maven@3.9.16", "uninstall maven@3.9.16", "add golang",
		"add --source https://example.test/go.zip --alias go", "remove --yes golang", "update golang", "current",
		"install maven@3.9.16", "remove golang", "use --global nodejs@24.11.1",
	}
	answers := func(state string) []string {
		ask, _ := remembering(t, theMachine)
		t.Setenv(StateVariable, state)
		var answered []string
		for _, command := range commands {
			stdout, stderr, code := ask(command)
			answered = append(answered, fmt.Sprintf("%s: exit %d, %q, %q", command, code, stdout, stderr))
		}
		return answered
	}
	if without, with := answers(""), answers(filepath.Join(t.TempDir(), "state.jsonl")); !slices.Equal(without, with) {
		t.Errorf("the commands answer without the state:\n%s\nand with it:\n%s", strings.Join(without, "\n"), strings.Join(with, "\n"))
	}
	// And one that the fake does not know is still refused, and left out of the state.
	ask, state := remembering(t, theMachine)
	if _, stderr, code := ask("install maven@3.9.16"); code != exitUnexpected || !strings.HasPrefix(stderr, "unexpected command") {
		t.Errorf("install without --yes: exit %d, %q", code, stderr)
	}
	if changes, err := ReadChanges(state); err != nil || len(changes) != 0 {
		t.Errorf("a command that was refused is remembered: %+v, %v", changes, err)
	}
}

// `vfox current` follows the global versions that are set and taken away, as vfox does, and nothing else: in every form that the
// application asks it, on the machine of every inventory. The undo of a plan puts a global version back only where it still says
// what the plan set.
func TestCurrentFollowsOnlyTheGlobalUses(t *testing.T) {
	ask, _ := remembering(t, theMachine)
	before, _, _ := ask("current")
	ask("install --yes nodejs@26.15.0")
	ask("uninstall nodejs@24.11.1")
	t.Setenv("__VFOX_SHELL", "bash")
	ask("use --project nodejs@22.21.0")
	says := func(command, want string) {
		t.Helper()
		if stdout, stderr, code := ask(command); stdout != want || code != 0 {
			t.Errorf("%s says %q (exit %d, %q), want %q", command, stdout, code, stderr, want)
		}
	}
	says("current", before)

	ask("use --global nodejs@22.21.0")
	says("current", "maven -> 3.9.16\nnodejs -> 22.21.0\n")
	// A plugin that the capture does not have, which was added since.
	ask("add golang")
	ask("use --global golang@1.25.0")
	says("current", "maven -> 3.9.16\nnodejs -> 22.21.0\ngolang -> 1.25.0\n")
	stdout, _, _ := ask("current --json")
	var said struct{ Sdks []sdkJSON }
	if err := json.Unmarshal([]byte(stdout), &said); err != nil {
		t.Fatalf("current --json: %v: %s", err, stdout)
	}
	versions := map[string]string{}
	for _, sdk := range said.Sdks {
		if sdk.Active != nil {
			versions[sdk.Sdk] = *sdk.Active
		}
	}
	if !maps.Equal(versions, map[string]string{"maven": "3.9.16", "nodejs": "22.21.0", "golang": "1.25.0"}) {
		t.Errorf("current --json says %v", versions)
	}

	ask("unuse --global nodejs")
	ask("unuse --global golang")
	says("current", "maven -> 3.9.16\nnodejs -> N/A \n")
	// The plugin of a global version that is removed is said no more.
	ask("use --global golang@1.25.0")
	ask("remove --yes golang")
	says("current", "maven -> 3.9.16\nnodejs -> N/A \n")
	ask("use --global nodejs@24.11.1")
	says("current", before)

	// The machine of every official plugin answers from captures of its own, in a project too.
	t.Setenv("VFOX_PLUS_FAKE_INVENTORY", officialInventory)
	writeFixture(t, os.Getenv("VFOX_PLUS_FIXTURES"), "current-official", "golang -> N/A \nnodejs -> 24.11.1\n", "")
	writeFixture(t, os.Getenv("VFOX_PLUS_FIXTURES"), "list-official", theMachine, "")
	ask("use --global golang@1.25.0")
	says("current", "golang -> 1.25.0\nnodejs -> 24.11.1\n")
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, ".vfox.toml"), []byte("[tools]\nnodejs = \"22.21.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// PWD is trusted only where it says "/": the folder is the working directory.
	t.Setenv("PWD", "")
	t.Chdir(project)
	says("current", "golang -> 1.25.0\nnodejs -> 22.21.0\n")
}

// The state is a file of lines, one for each change that is asked for, in the form that the commands have.
func TestTheStateHoldsALineForEachChange(t *testing.T) {
	ask, state := remembering(t, theMachine)
	t.Setenv("__VFOX_SHELL", "bash") // So that use is not refused.
	for _, command := range []string{
		"add golang",
		"add --source https://example.test/groovy.zip --alias gv groovy",
		"add --source https://example.test/unnamed.zip",
		"install --yes --reinstall --use nodejs@26.15.0",
		"install --yes --as 3.9-copy maven@3.9.16",
		"install --yes golang@1.25.0 nodejs@25.0.0",
		"uninstall nodejs@26.15.0",
		"remove --yes golang",
		"update golang",
		"use --global nodejs@24.11.1",
		"use --project nodejs@22.21.0",
		"unuse --global golang",
		"unuse --project nodejs",
	} {
		if _, stderr, code := ask(command); code != 0 {
			t.Fatalf("%s: exit %d, %q", command, code, stderr)
		}
	}
	want := []Change{
		{Op: "add", Sdk: "golang"},
		{Op: "add", Sdk: "gv"},
		{Op: "install", Sdk: "nodejs", Version: "26.15.0"},
		{Op: "install", Sdk: "maven", Version: "3.9-copy", Of: "3.9.16"},
		{Op: "install", Sdk: "golang", Version: "1.25.0"},
		{Op: "install", Sdk: "nodejs", Version: "25.0.0"},
		{Op: "uninstall", Sdk: "nodejs", Version: "26.15.0"},
		{Op: "remove", Sdk: "golang"},
		{Op: "use", Sdk: "nodejs", Version: "24.11.1"},
		{Op: "unuse", Sdk: "golang"},
	}
	got, err := ReadChanges(state)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("the state holds %+v (%v), want %+v", got, err, want)
	}
	content, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Count(string(content), "\n"); lines != len(want) || !strings.HasSuffix(string(content), "\n") {
		t.Errorf("the file has %d whole lines, want %d:\n%s", lines, len(want), content)
	}
}

// Without the variable the fake writes nothing; with it, a file that is not there yet holds no change, and listing does not make it.
func TestTheStateIsKeptOnlyWhereTheFileIsNamed(t *testing.T) {
	ask, state := remembering(t, theMachine)
	if changes, err := ReadChanges(state); err != nil || changes != nil {
		t.Errorf("a file that is not there holds %+v (%v), want no change", changes, err)
	}
	if stdout, _, code := ask("list"); stdout != theMachine || code != 0 {
		t.Errorf("a file that is not there yet: exit %d, %q, want the capture", code, stdout)
	}
	if _, err := os.Stat(state); err == nil {
		t.Errorf("listing made the file of the state")
	}
	ask("install --yes nodejs@26.15.0")
	if _, err := os.Stat(state); err != nil {
		t.Errorf("the first change did not make the file of the state: %v", err)
	}

	t.Setenv(StateVariable, "")
	ask("install --yes nodejs@25.0.0")
	if changes, err := ReadChanges(state); err != nil || len(changes) != 1 {
		t.Errorf("a change that was asked without the variable was remembered: %+v, %v", changes, err)
	}
	if changes, err := ReadChanges(""); err != nil || changes != nil {
		t.Errorf("no file holds %+v (%v), want no change", changes, err)
	}
	if stdout, _, _ := ask("list"); stdout != theMachine {
		t.Errorf("without the variable the list is %q, want the capture", stdout)
	}
}

// writerFunc is a writer that calls itself for what is written to it.
type writerFunc func([]byte)

func (w writerFunc) Write(p []byte) (int, error) {
	w(p)
	return len(p), nil
}

// A version is installed once it has been downloaded: one that is cancelled while the progress is shown, as the application
// does with a task that it ends, is not listed afterwards.
func TestAVersionIsRememberedOnceItIsDownloaded(t *testing.T) {
	_, state := remembering(t, theMachine)
	var shown []string
	progress := writerFunc(func(p []byte) {
		_, err := os.Stat(state)
		shown = append(shown, fmt.Sprintf("%q: the state is there: %t", p, err == nil))
	})
	var out strings.Builder
	if code := runCommand([]string{"install", "--yes", "nodejs@26.15.0"}, &out, progress); code != 0 {
		t.Fatalf("install: exit %d, %q", code, out.String())
	}
	if len(shown) != 4 {
		t.Fatalf("the progress was shown %d times, want 4: %v", len(shown), shown)
	}
	for _, line := range shown {
		if !strings.HasSuffix(line, "false") {
			t.Errorf("the version is remembered before it is downloaded: %s", line)
		}
	}
	if changes, err := ReadChanges(state); err != nil || len(changes) != 1 {
		t.Errorf("the version is not remembered when it is installed: %+v, %v", changes, err)
	}
}

// Invocations that run together leave whole lines, and each of them is there.
func TestInvocationsThatRunTogetherLeaveWholeLines(t *testing.T) {
	ask, state := remembering(t, theMachine)
	const writers, each = 8, 40
	var wg sync.WaitGroup
	start := make(chan struct{})
	for w := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for i := range each {
				// A version that this writer alone installs, long enough to make a line that a short write could split.
				ask(fmt.Sprintf("install --yes sdk%d@%d.%d.0-%s", w, i, i, strings.Repeat("x", 2000)))
			}
		}()
	}
	close(start)
	wg.Wait()

	content, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Count(string(content), "\n"); lines != writers*each {
		t.Fatalf("the file has %d lines, want %d", lines, writers*each)
	}
	changes, err := ReadChanges(state)
	if err != nil {
		t.Fatalf("a line is not whole: %v", err)
	}
	seen := map[string]bool{}
	for _, change := range changes {
		seen[change.Sdk+"@"+change.Version] = true
	}
	for w := range writers {
		for i := range each {
			if key := fmt.Sprintf("sdk%d@%d.%d.0-%s", w, i, i, strings.Repeat("x", 2000)); !seen[key] {
				t.Errorf("%.30s is not in the state", key)
			}
		}
	}
	// And the order of each writer is the order that it asked.
	for w := range writers {
		last := -1
		for _, change := range changes {
			var n, i int
			if _, err := fmt.Sscanf(change.Sdk, "sdk%d", &n); err == nil && n == w {
				if _, err := fmt.Sscanf(change.Version, "%d.", &i); err != nil || i <= last {
					t.Fatalf("the changes of writer %d are not in the order that it asked: %d after %d (%v)", w, i, last, err)
				}
				last = i
			}
		}
	}
}

// A line that is still being written is not a change yet, and a line that is no change is refused.
func TestAnUnfinishedLineOfTheStateIsNotAChangeYet(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state.jsonl")
	if err := os.WriteFile(state, []byte(`{"op":"add","sdk":"golang"}`+"\n"+`{"op":"inst`), 0o644); err != nil {
		t.Fatal(err)
	}
	changes, err := ReadChanges(state)
	if err != nil || len(changes) != 1 || changes[0].Sdk != "golang" {
		t.Errorf("ReadChanges = %+v, %v, want the whole line alone", changes, err)
	}
	if err := os.WriteFile(state, []byte(`{"op":"add","sdk":"golang"}`+"\nnot json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if changes, err := ReadChanges(state); err == nil || len(changes) != 1 {
		t.Errorf("ReadChanges = %+v, %v, want the first change and the refusal of the second line", changes, err)
	}
}

// A fake that cannot remember fails the command that it was asked, and the list that it cannot read, and does not print the success
// of what it did not keep.
func TestAFakeThatCannotRememberSaysSo(t *testing.T) {
	ask, _ := remembering(t, theMachine)
	t.Setenv(StateVariable, filepath.Join(t.TempDir(), "no", "such", "folder", "state.jsonl"))
	for _, command := range []string{"install --yes nodejs@26.15.0", "uninstall nodejs@24.11.1", "add golang", "remove --yes maven"} {
		stdout, stderr, code := ask(command)
		if code != 1 || strings.Contains(stdout, "success") || !strings.Contains(stderr, "cannot remember") {
			t.Errorf("%s: exit %d, %q, %q, want a failure that says why", command, code, stdout, stderr)
		}
	}

	// A state that is not what the fake wrote makes the list fail, and so does a capture that no change can be made to.
	state := filepath.Join(t.TempDir(), "state.jsonl")
	if err := os.WriteFile(state, []byte("not json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(StateVariable, state)
	if stdout, stderr, code := ask("list"); code != 1 || stdout != "" || !strings.Contains(stderr, "cannot say what is installed") {
		t.Errorf("a state that is no state: exit %d, %q, %q", code, stdout, stderr)
	}
	plain, _ := remembering(t, "plain list\n")
	plain("add golang")
	if stdout, stderr, code := plain("list"); code != 1 || stdout != "" || !strings.Contains(stderr, "cannot take the changes") {
		t.Errorf("a capture that is no tree: exit %d, %q, %q", code, stdout, stderr)
	}
}

// What the scenarios compare is what the fake prints.
func TestListedIsWhatTheFakePrints(t *testing.T) {
	ask, state := remembering(t, theMachine)
	dir := os.Getenv("VFOX_PLUS_FIXTURES")
	for _, command := range []string{"", "install --yes nodejs@26.15.0", "add golang", "uninstall maven@3.9.16", "remove --yes nodejs"} {
		if command != "" {
			ask(command)
		}
		printed, _, _ := ask("list")
		if got, err := Listed(dir, "", state); err != nil || got != printed {
			t.Errorf("after %q Listed says %q (%v), the fake prints %q", command, got, err, printed)
		}
	}
	ask("remove --yes maven")
	ask("remove --yes mvn2")
	ask("remove --yes golang")
	if got, err := Listed(dir, "", state); err != nil || got != "" {
		t.Errorf("a machine with nothing is %q (%v), want nothing", got, err)
	}
	if got, err := Listed(dir, "", ""); err != nil || got != theMachine {
		t.Errorf("without a state the machine is %q (%v), want the capture", got, err)
	}
}

// The versions come newest first as vfox lists them in its captures, which is what a new one is put among.
func TestVersionsAreOrderedAsVfoxListsThem(t *testing.T) {
	for _, c := range []struct{ newer, older string }{
		{"26.15.0", "24.11.1"},
		{"24.11.1", "22.21.0"},
		{"3.9.16", "3.8.9"},
		{"3.10.0", "3.9.16"},
		{"3.9.16", "3.9-copy"},
		{"4.0.0-rc-7", "3.9.16"},
		{"3.11.0", "3.11.0-296.5.beta"},
		{"3.15.2", "3.15.2t"},
		{"3.16.0a2", "3.15.2"},
		{"1.19.4-otp-28", "1.18-latest"},
		{"25.0.4+9-librca-fx", "25.0.2+10"},
		{"25.0.2+10", "21.0.12.1+1-tem"},
		{"21.0.12.1+1-tem", "17-system"},
		{"1.25.0", "system"},
	} {
		if !newer(c.newer, c.older) || newer(c.older, c.newer) {
			t.Errorf("%s is not told from %s as the newer one", c.newer, c.older)
		}
	}
	for _, same := range [][2]string{{"1.0.0", "1.0.0"}, {"1.0", "1.0.0"}, {"system", "other"}, {"3.9-copy", "3.9-other"}} {
		if newer(same[0], same[1]) || newer(same[1], same[0]) {
			t.Errorf("%s and %s are told apart, and keep their order", same[0], same[1])
		}
	}
}
