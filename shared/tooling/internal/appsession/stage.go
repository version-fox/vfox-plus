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

package appsession

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/fakelaunch"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/fakevfox"
)

// The variables of the end-to-end build of the application that a Stage sets (see mygo/ui/e2e.go and mygo/ui/update_e2e.go).
const (
	// ClipboardVariable names the file that the application writes what it copies to.
	ClipboardVariable = "VFOX_PLUS_E2E_CLIPBOARD"
	// ChooserVariable names the directory in which the application asks the scenario what file to choose.
	ChooserVariable = "VFOX_PLUS_E2E_CHOOSER"
	// UpdateVariable names the address that the application asks for the newest release.
	UpdateVariable = "VFOX_PLUS_E2E_UPDATE_API"
)

// EditorProgram is the name of the stand-in for the editor of the person (with the extension of Windows where it has one).
func EditorProgram() string {
	if runtime.GOOS == "windows" {
		return "fake-editor.exe"
	}
	return "fake-editor"
}

// TerminalProgram is the name of the stand-in for the terminal of the person, which the application finds first of the
// terminals of Linux (x-terminal-emulator). Only Linux has one: the terminal of Windows and of macOS is started by a program of
// the system (cmd and osascript) that no stand-in takes the place of.
const TerminalProgram = "x-terminal-emulator"

// Stage is what a scenario sets around the application, outside of its window, to see what the application does there. The
// programs that it starts are stand-ins that note how they were started (a terminal, an editor), the fake vfox notes what it was
// asked to do and remembers what it was asked to install, uninstall, add and remove (so that what the undo of a plan takes back
// is what the plan did), the clipboard is written to a file, the file chooser asks the scenario for the file to choose, and the
// newest release is the one that the scenario serves. Give the stage as Config.Stage, and read what it recorded through the
// session (Calls, Listed, Launches, Clipboard, AwaitChooser and the like).
//
// Nothing of it is in the other builds of the application: the variables only take effect in the end-to-end build, and the
// stand-ins are copies of vfxtool that are put in the sandbox of the session.
type Stage struct {
	// UpdateAPI is the address that the application asks for the newest release, which answers as the API of GitHub does.
	// Without one the application asks GitHub.
	UpdateAPI string

	// dir holds the files of the stage: it is made by Setup.
	dir string
}

// Directory is the folder of the files of the stage, in the sandbox of the session.
func (g *Stage) Directory() string { return g.dir }

// Bin is the folder of the stand-ins, which comes first on the PATH of the application.
func (g *Stage) Bin() string { return filepath.Join(g.dir, "bin") }

// Editor is the command that names the stand-in for the editor, as it is written in the settings: quoted where its path has a
// space, which the words of the command are split at.
func (g *Stage) Editor() string {
	path := filepath.Join(g.Bin(), EditorProgram())
	if strings.ContainsAny(path, " \t") {
		return `"` + path + `"`
	}
	return path
}

func (g *Stage) calls() string     { return filepath.Join(g.dir, "vfox-calls.jsonl") }
func (g *Stage) state() string     { return filepath.Join(g.dir, "vfox-state.jsonl") }
func (g *Stage) launches() string  { return filepath.Join(g.dir, "launches.jsonl") }
func (g *Stage) clipboard() string { return filepath.Join(g.dir, "clipboard.txt") }
func (g *Stage) chooser() string   { return filepath.Join(g.dir, "chooser") }

// Setup makes the files of the stage in the sandbox of the home directory and gives the variables that the application is to
// have: it is what Config.Stage has the session call, after the settings are written and before the application starts.
func (g *Stage) Setup(home string) ([]string, error) {
	g.dir = filepath.Join(filepath.Dir(home), "stage")
	for _, dir := range []string{g.Bin(), g.chooser()} {
		if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // The sandbox of the session.
			return nil, err
		}
	}
	programs := []string{EditorProgram()}
	if runtime.GOOS == "linux" {
		programs = append(programs, TerminalProgram)
	}
	for _, program := range programs {
		if err := installStandIn(filepath.Join(g.Bin(), program)); err != nil {
			return nil, fmt.Errorf("install the stand-in for %s: %w", program, err)
		}
	}
	env := []string{
		"PATH=" + g.Bin() + string(os.PathListSeparator) + os.Getenv("PATH"),
		fakevfox.LogVariable + "=" + g.calls(),
		// The state is of the stage, which is made for each session: what an application installed is not there for the next.
		fakevfox.StateVariable + "=" + g.state(),
		fakelaunch.EnvLog + "=" + g.launches(),
		ClipboardVariable + "=" + g.clipboard(),
		ChooserVariable + "=" + g.chooser(),
	}
	if runtime.GOOS != "windows" {
		// The shell that a terminal opens is the one of the person: the same on every computer, for the line to check.
		env = append(env, "SHELL=/bin/sh")
	}
	if g.UpdateAPI != "" {
		env = append(env, UpdateVariable+"="+g.UpdateAPI)
	}
	return env, nil
}

// installStandIn makes the file at dest the running vfxtool, which acts as the program it is named after when the application
// starts it (see package fakelaunch and cmd/vfxtool). It is a link to the file where the system allows one, which costs no copy
// of a program of 40 MB.
func installStandIn(dest string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	_ = os.Remove(dest)
	if os.Link(self, dest) == nil {
		return nil
	}
	return materializeFakeVfox(dest, self)
}

// Stage is the stage of the session, nil where it has none.
func (s *Session) Stage() *Stage { return s.stage }

// need is the stage that the scenario asked for; a scenario that did not, fails here, which says so.
func (s *Session) need() *Stage {
	if s.stage == nil {
		s.Fail("the scenario needs a stage (Config.Stage) to see what the application does outside of its window")
	}
	return s.stage
}

// Calls are the commands that the fake vfox was asked for since the start, as it recorded them, in the order they were made.
func (s *Session) Calls() []fakevfox.Call {
	calls, err := fakevfox.ReadCalls(s.need().calls())
	if err != nil {
		s.Fail("read the commands of the fake vfox: %v", err)
	}
	return calls
}

// CallsAfter are the commands from the one at index on: the scenario notes how many there were (len(s.Calls())), does
// something, and reads what that did.
func (s *Session) CallsAfter(index int) []fakevfox.Call {
	calls := s.Calls()
	if index >= len(calls) {
		return nil
	}
	return calls[index:]
}

// WaitForCalls waits until the commands from the one at index on hold the number of commands that match, and returns those
// commands. The fake vfox is run by the application, off the window, so what it was asked for shows a moment after what the
// window says.
func (s *Session) WaitForCalls(description string, index, count int, match func(fakevfox.Call) bool) []fakevfox.Call {
	var found []fakevfox.Call
	s.WaitFor(description, taskWait, func() bool {
		found = found[:0]
		for _, call := range s.CallsAfter(index) {
			if match(call) {
				found = append(found, call)
			}
		}
		return len(found) >= count
	})
	return found
}

// Listed is what `vfox list` says on the machine of the session: the capture that the fake vfox replays, with what the application
// installed, uninstalled, added and removed since the start made to it. A scenario that compares it before and after sees what
// the commands in between left behind, and so whether the undo of a plan took back all of the plan and nothing else.
func (s *Session) Listed() string {
	state := s.need().state()
	fixtures := lastValue(s.env, "VFOX_PLUS_FIXTURES")
	if fixtures == "" {
		s.Fail("the session has no fixtures, so its vfox is no fake that remembers what the application installed")
	}
	listed, err := fakevfox.Listed(fixtures, lastValue(s.env, "VFOX_PLUS_FAKE_INVENTORY"), state)
	if err != nil {
		s.Fail("read what the fake vfox lists: %v", err)
	}
	return listed
}

// lastValue is the value of the variable in the environment of a program, where the last of the same name is the one that it gets;
// empty where there is none.
func lastValue(env []string, name string) string {
	value := ""
	for _, entry := range env {
		if rest, ok := strings.CutPrefix(entry, name+"="); ok {
			value = rest
		}
	}
	return value
}

// Launches are the programs that the application started and the stand-ins noted, in the order they were started.
func (s *Session) Launches() []fakelaunch.Launch {
	launches, err := fakelaunch.Read(s.need().launches())
	if err != nil {
		s.Fail("read the programs that the application started: %v", err)
	}
	return launches
}

// WaitForLaunch waits until the application has started a program that matches, and returns it.
func (s *Session) WaitForLaunch(description string, match func(fakelaunch.Launch) bool) fakelaunch.Launch {
	var found fakelaunch.Launch
	s.WaitFor(description, defaultWait, func() bool {
		for _, launch := range s.Launches() {
			if match(launch) {
				found = launch
				return true
			}
		}
		return false
	})
	return found
}

// Clipboard is what the application last put on the clipboard, as it reads back from it; empty where it has put nothing.
func (s *Session) Clipboard() string {
	data, err := os.ReadFile(s.need().clipboard())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		s.Fail("read what the application copied: %v", err)
	}
	return string(data)
}

// WaitForClipboard waits until the clipboard holds the text, which the application writes as it copies.
func (s *Session) WaitForClipboard(want string) {
	var last string
	s.WaitFor(fmt.Sprintf("the clipboard to hold %q", want), defaultWait, func() bool {
		last = s.Clipboard()
		return last == want
	})
}

// Question is what the application asks of the file chooser, which the stage answers in place of a person: the options of the
// chooser, as the application gives them.
type Question struct {
	// Title is the title of the chooser.
	Title string
	// Initial is the folder or the file that it starts at.
	Initial string
	// Directory is true for a chooser of folders.
	Directory bool
	// FilterLabel and Extensions limit the files that it offers.
	FilterLabel string
	Extensions  []string
	// Save is true for a chooser that asks where to write a file.
	Save bool
}

// Chooser reads the question that the application is asking, and says whether it is asking one.
func (s *Session) Chooser() (Question, bool) {
	data, err := os.ReadFile(filepath.Join(s.need().chooser(), "question.json"))
	if err != nil {
		return Question{}, false
	}
	var question Question
	if err := json.Unmarshal(data, &question); err != nil {
		return Question{}, false
	}
	return question, true
}

// AwaitChooser waits until the application asks what file to choose, and returns the question. Answer it with Answer.
func (s *Session) AwaitChooser() Question {
	var question Question
	s.WaitFor("the application to ask for a file", defaultWait, func() bool {
		var asked bool
		question, asked = s.Chooser()
		return asked
	})
	return question
}

// Answer gives the file chooser the path that the person chooses; an empty path is a person who closes the chooser. The answer
// is written whole or not at all, as the application does not read half of one.
func (s *Session) Answer(path string) {
	directory := s.need().chooser()
	temporary := filepath.Join(directory, "answer.tmp")
	if err := os.WriteFile(temporary, []byte(path), 0o600); err != nil {
		s.Fail("answer the file chooser: %v", err)
	}
	var err error
	for attempt := 0; attempt < 20; attempt++ {
		if err = os.Rename(temporary, filepath.Join(directory, "answer")); err == nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	s.Fail("answer the file chooser: %v", err)
}

// AnswerChooser waits for the question of the file chooser, checks it with check (nil to accept any), and answers it with the path.
func (s *Session) AnswerChooser(path string, check func(Question) string) Question {
	question := s.AwaitChooser()
	if check != nil {
		if problem := check(question); problem != "" {
			s.Fail("the file chooser was asked %+v: %s", question, problem)
		}
	}
	s.Answer(path)
	return question
}

// dumpStage reports what the stage recorded, to say what the application did outside of its window when a scenario failed.
func (s *Session) dumpStage() {
	if s.stage == nil || s.stage.dir == "" {
		return
	}
	var lines []string
	if calls, err := fakevfox.ReadCalls(s.stage.calls()); err != nil {
		lines = append(lines, "the commands of the fake vfox cannot be read: "+err.Error())
	} else {
		const last = 40
		shown := calls
		if len(shown) > last {
			shown = shown[len(shown)-last:]
			lines = append(lines, fmt.Sprintf("the fake vfox was asked, the last %d of %d commands:", last, len(calls)))
		} else {
			lines = append(lines, fmt.Sprintf("the fake vfox was asked %d commands:", len(calls)))
		}
		for _, call := range shown {
			lines = append(lines, fmt.Sprintf("  in %s: vfox %s", call.Dir, strings.Join(call.Args, " ")))
		}
	}
	if changes, err := fakevfox.ReadChanges(s.stage.state()); err != nil {
		lines = append(lines, "what the fake vfox remembers cannot be read: "+err.Error())
	} else if len(changes) > 0 {
		lines = append(lines, fmt.Sprintf("the fake vfox remembers %d changes of what it lists:", len(changes)))
		for _, change := range changes {
			lines = append(lines, "  "+strings.TrimSpace(change.Op+" "+change.Sdk+" "+change.Version))
		}
	}
	if launches, err := fakelaunch.Read(s.stage.launches()); err != nil {
		lines = append(lines, "the programs that the application started cannot be read: "+err.Error())
	} else {
		lines = append(lines, fmt.Sprintf("the application started %d programs:", len(launches)))
		for _, launch := range launches {
			lines = append(lines, fmt.Sprintf("  in %s: %s %q", launch.Dir, launch.Program, launch.Args))
		}
	}
	if clipboard, err := os.ReadFile(s.stage.clipboard()); err == nil {
		lines = append(lines, fmt.Sprintf("the clipboard holds %q", string(clipboard)))
	}
	if question, asked := s.Chooser(); asked {
		lines = append(lines, fmt.Sprintf("the file chooser is waiting for an answer to %+v", question))
	}
	Report("%s", strings.Join(lines, "\n"))
}
