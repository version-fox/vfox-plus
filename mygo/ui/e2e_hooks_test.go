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

//go:build e2e

package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// askChooser starts the chooser of the application with the options, and returns what it answers when it has.
func askChooser(a *App, options chooseOptions) <-chan string {
	answered := make(chan string, 1)
	go func() { answered <- a.desktop.choose(options) }()
	return answered
}

// waitForFile returns what the file holds once it is there.
func waitForFile(t *testing.T, path string) []byte {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if data, err := os.ReadFile(path); err == nil { //nolint:gosec // A file of the folder of this test.
			return data
		}
	}
	t.Fatalf("%s did not appear", path)
	return nil
}

// The chooser of the end-to-end build asks the tools instead of the desktop: its options are the question that it writes, the
// path that the tools write as the answer is what the person chose, an empty answer is a chooser that they closed, and it
// takes both files away once it has the answer, so that the next question is not read as the answer to this one.
func TestTheChooserOfTheEndToEndBuildAsksTheToolsAndTakesTheirAnswer(t *testing.T) {
	asked := chooseOptions{
		Title: "Export settings", Initial: "/home/person/vfox-plus-settings.json",
		FilterLabel: "JSON", Extensions: []string{"json"}, Save: true,
	}
	for name, test := range map[string]struct{ answer, want string }{
		"a path":                     {"/tmp/export.json", "/tmp/export.json"},
		"a path that ends in a line": {"/tmp/export.json\n", "/tmp/export.json"},
		"a chooser that was closed":  {"", ""},
	} {
		t.Run(name, func(t *testing.T) {
			directory := t.TempDir()
			a := &App{environment: map[string]string{"VFOX_PLUS_E2E_CHOOSER": directory}}
			a.answerChooser()
			answered := askChooser(a, asked)

			var got chooseOptions
			if err := json.Unmarshal(waitForFile(t, filepath.Join(directory, chooserQuestion)), &got); err != nil {
				t.Fatalf("the question is no JSON of the options: %v", err)
			}
			if got.Title != asked.Title || got.Initial != asked.Initial || got.FilterLabel != asked.FilterLabel ||
				got.Directory || !got.Save || !slices.Equal(got.Extensions, asked.Extensions) {
				t.Errorf("the question is %+v, want the options %+v", got, asked)
			}
			select {
			case path := <-answered:
				t.Fatalf("the chooser answered %q before the tools did", path)
			case <-time.After(150 * time.Millisecond):
			}

			if err := os.WriteFile(filepath.Join(directory, chooserAnswer), []byte(test.answer), 0o600); err != nil {
				t.Fatal(err)
			}
			select {
			case path := <-answered:
				if path != test.want {
					t.Errorf("the chooser answered %q, want %q", path, test.want)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("the chooser did not take the answer")
			}
			for _, name := range []string{chooserQuestion, chooserAnswer} {
				if _, err := os.Stat(filepath.Join(directory, name)); err == nil {
					t.Errorf("%s was left in the folder of the chooser", name)
				}
			}
		})
	}
}

// Each question is answered by itself: the second chooser of a run does not take the answer of the first, which is gone.
func TestTheChooserOfTheEndToEndBuildAnswersEachQuestionOnce(t *testing.T) {
	directory := t.TempDir()
	a := &App{environment: map[string]string{"VFOX_PLUS_E2E_CHOOSER": directory}}
	a.answerChooser()
	for _, path := range []string{"/tmp/one.json", "/tmp/two.json"} {
		answered := askChooser(a, chooseOptions{Title: "Import settings"})
		waitForFile(t, filepath.Join(directory, chooserQuestion))
		if err := os.WriteFile(filepath.Join(directory, chooserAnswer), []byte(path), 0o600); err != nil {
			t.Fatal(err)
		}
		select {
		case got := <-answered:
			if got != path {
				t.Fatalf("the chooser answered %q, want %q", got, path)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("the chooser did not take the answer %q", path)
		}
	}
}

// Without the variables the desktop is the desktop: the buttons copy to the clipboard and open the chooser of the system, as in
// the builds that are released.
func TestTheEndToEndBuildLeavesTheDesktopAloneWithoutTheVariables(t *testing.T) {
	a := &App{environment: map[string]string{}}
	var copied []string
	a.desktop.copy = func(text string) { copied = append(copied, text) }
	a.desktop.choose = func(chooseOptions) string { return "/chosen/by/the/desktop" }
	a.recordClipboard()
	a.answerChooser()

	a.desktop.copy("vfox exec nodejs@22.21.0 -- ")
	if !slices.Equal(copied, []string{"vfox exec nodejs@22.21.0 -- "}) {
		t.Errorf("the desktop copied %q", copied)
	}
	if got := a.desktop.choose(chooseOptions{Title: "Import settings"}); got != "/chosen/by/the/desktop" {
		t.Errorf("the chooser answered %q, want what the desktop's does", got)
	}
}
