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

package fakelaunch

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestTheNameOfAProgramHasNeitherItsFolderNorItsExtension(t *testing.T) {
	for program, want := range map[string]string{
		"x-terminal-emulator":                      "x-terminal-emulator",
		"/tmp/home/fake-bin/x-terminal-emulator":   "x-terminal-emulator",
		`C:\Users\runner\fake-bin\fake-editor.exe`: "fake-editor",
		`C:\Users\runner\fake-bin\Fake-Editor.EXE`: "Fake-Editor",
		"/usr/bin/vfxtool":                         "vfxtool",
		"vfxtool.exe":                              "vfxtool",
		"/tmp/code-1.2.3":                          "code-1.2.3",
		"/tmp/fake.editor.exe":                     "fake.editor",
	} {
		if got := Name(program); got != want {
			t.Errorf("Name(%q) = %q, want %q", program, got, want)
		}
	}
}

// vfxtool is a stand-in for a terminal or an editor only where the scenario says so, for the application that it starts, and
// never under its own name: the tool that runs the scenarios has not the variable, and a vfxtool that was told it has is still
// vfxtool.
func TestOnlyAProgramThatIsNotVfxtoolIsAStandInWhereTheVariableIsSet(t *testing.T) {
	t.Setenv(EnvLog, "")
	if IsStandIn("x-terminal-emulator") {
		t.Error("a program is a stand-in with no file to record in")
	}
	t.Setenv(EnvLog, filepath.Join(t.TempDir(), "launched.jsonl"))
	for program, want := range map[string]bool{
		"x-terminal-emulator":         true,
		"/tmp/fake-bin/fake-editor":   true,
		`C:\fake-bin\fake-editor.exe`: true,
		"vfxtool":                     false,
		"/usr/local/bin/vfxtool":      false,
		`C:\tools\vfxtool.exe`:        false,
	} {
		if got := IsStandIn(program); got != want {
			t.Errorf("IsStandIn(%q) = %t, want %t", program, got, want)
		}
	}
}

func TestALaunchIsRecordedWithItsArgumentsAndItsFolder(t *testing.T) {
	log := filepath.Join(t.TempDir(), "launched.jsonl")
	t.Setenv(EnvLog, log)
	folder := t.TempDir()
	t.Chdir(folder)

	if launches, err := Read(log); err != nil || len(launches) != 0 {
		t.Fatalf("a record that is not there holds %+v (%v), want no launch", launches, err)
	}
	if err := Run("/tmp/fake-bin/x-terminal-emulator", []string{"-e", "/tmp/vfox", "exec", "nodejs@22.21.0", "--", "/bin/sh"}); err != nil {
		t.Fatal(err)
	}
	if err := Run(`C:\fake-bin\fake-editor.exe`, []string{"--reuse-window", folder}); err != nil {
		t.Fatal(err)
	}

	launches, err := Read(log)
	if err != nil {
		t.Fatal(err)
	}
	if len(launches) != 2 {
		t.Fatalf("the record holds %d launches, want 2: %+v", len(launches), launches)
	}
	if launches[0].Program != "x-terminal-emulator" || !slices.Equal(launches[0].Args, []string{"-e", "/tmp/vfox", "exec", "nodejs@22.21.0", "--", "/bin/sh"}) {
		t.Errorf("the first launch is %+v", launches[0])
	}
	if launches[1].Program != "fake-editor" || !slices.Equal(launches[1].Args, []string{"--reuse-window", folder}) {
		t.Errorf("the second launch is %+v", launches[1])
	}
	for _, launch := range launches {
		if want, err := filepath.EvalSymlinks(folder); err != nil {
			t.Fatal(err)
		} else if got, err := filepath.EvalSymlinks(launch.Dir); err != nil || got != want {
			t.Errorf("%s ran in %q (%v), want %q", launch.Program, launch.Dir, err, want)
		}
	}
}

func TestRunNeedsAFileToRecordIn(t *testing.T) {
	t.Setenv(EnvLog, "")
	if err := Run("x-terminal-emulator", nil); err == nil {
		t.Error("Run recorded without a file")
	}
}

func TestReadRefusesALineThatIsNoLaunch(t *testing.T) {
	log := filepath.Join(t.TempDir(), "launched.jsonl")
	if err := os.WriteFile(log, []byte(`{"program":"xterm","args":["-e"],"dir":"/"}`+"\n[]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	launches, err := Read(log)
	if err == nil || len(launches) != 1 || launches[0].Program != "xterm" {
		t.Fatalf("Read = %+v, %v, want the first launch and the failure of the second line", launches, err)
	}
}
