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
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/automation"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/fakelaunch"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/fakevfox"
)

// staged is a session of a fake application that has a stage, which Setup has made.
func staged(t *testing.T, nodes ...automation.Node) (*Session, *fakeApp, []string) {
	t.Helper()
	s, app := newSession(t, nodes...)
	s.stage = &Stage{UpdateAPI: "http://127.0.0.1:9/releases"}
	env, err := s.stage.Setup(s.Home)
	if err != nil {
		t.Fatal(err)
	}
	return s, app, env
}

// valueOf is the value of the variable in the environment, where the last of the same name is the one that the program gets.
func valueOf(env []string, name string) (string, bool) {
	value, found := "", false
	for _, entry := range env {
		if rest, ok := strings.CutPrefix(entry, name+"="); ok {
			value, found = rest, true
		}
	}
	return value, found
}

func TestTheStageMakesTheStandInsAndNamesWhatTheApplicationWritesTo(t *testing.T) {
	s, _, env := staged(t)
	stage := s.Stage()
	if stage == nil || stage.Directory() != filepath.Join(s.Sandbox, "stage") {
		t.Fatalf("the stage is in %v, want the folder stage of the sandbox", stage)
	}
	programs := []string{EditorProgram()}
	if runtime.GOOS == "linux" {
		programs = append(programs, TerminalProgram)
	}
	self, err := os.Stat(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, program := range programs {
		info, err := os.Stat(filepath.Join(stage.Bin(), program))
		if err != nil || info.Size() != self.Size() {
			t.Errorf("%s is %v (%v), want the running program", program, info, err)
		} else if runtime.GOOS != "windows" && info.Mode().Perm()&0o100 == 0 {
			t.Errorf("%s is not executable: %v", program, info.Mode())
		}
	}
	if runtime.GOOS != "linux" {
		if _, err := os.Stat(filepath.Join(stage.Bin(), TerminalProgram)); err == nil {
			t.Errorf("a stand-in for the terminal was made where the terminal is started by a program of the system")
		}
	}
	path, _ := valueOf(env, "PATH")
	if first, _, _ := strings.Cut(path, string(os.PathListSeparator)); first != stage.Bin() {
		t.Errorf("the PATH of the application starts with %q, want the folder of the stand-ins %q", first, stage.Bin())
	}
	for name, want := range map[string]string{
		fakevfox.LogVariable:   filepath.Join(stage.Directory(), "vfox-calls.jsonl"),
		fakevfox.StateVariable: filepath.Join(stage.Directory(), "vfox-state.jsonl"),
		fakelaunch.EnvLog:      filepath.Join(stage.Directory(), "launches.jsonl"),
		ClipboardVariable:      filepath.Join(stage.Directory(), "clipboard.txt"),
		ChooserVariable:        filepath.Join(stage.Directory(), "chooser"),
		UpdateVariable:         "http://127.0.0.1:9/releases",
	} {
		if got, _ := valueOf(env, name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if info, err := os.Stat(filepath.Join(stage.Directory(), "chooser")); err != nil || !info.IsDir() {
		t.Errorf("the folder of the file chooser is not there: %v", err)
	}
	if runtime.GOOS != "windows" {
		if shell, _ := valueOf(env, "SHELL"); shell != "/bin/sh" {
			t.Errorf("SHELL = %q, want the shell that is the same on every computer", shell)
		}
	}
}

// Without an address for the releases the application asks GitHub, as the other builds do, so the variable is not set at all.
func TestTheStageSetsTheAddressOfTheReleasesOnlyWhenItHasOne(t *testing.T) {
	s, _ := newSession(t)
	env, err := (&Stage{}).Setup(s.Home)
	if err != nil {
		t.Fatal(err)
	}
	if value, found := valueOf(env, UpdateVariable); found {
		t.Errorf("%s = %q, want it left out", UpdateVariable, value)
	}
}

// The words of the command that names the editor are split at spaces, so a path that has one is quoted.
func TestTheCommandOfTheEditorIsQuotedWhereItsPathHasASpace(t *testing.T) {
	plain := &Stage{dir: filepath.Join("sandbox", "stage")}
	if got, want := plain.Editor(), filepath.Join("sandbox", "stage", "bin", EditorProgram()); got != want {
		t.Errorf("Editor() = %q, want %q", got, want)
	}
	spaced := &Stage{dir: filepath.Join("my sandbox", "stage")}
	if got := spaced.Editor(); !strings.HasPrefix(got, `"`) || !strings.HasSuffix(got, `"`) || !strings.Contains(got, "my sandbox") {
		t.Errorf("Editor() = %q, want the path in quotes", got)
	}
}

func TestTheSessionReadsTheCommandsOfTheFakeVfox(t *testing.T) {
	s, _, _ := staged(t)
	if calls := s.Calls(); len(calls) != 0 {
		t.Fatalf("the calls before the fake ran are %+v", calls)
	}
	log := filepath.Join(s.Stage().Directory(), "vfox-calls.jsonl")
	lines := `{"dir":"/work/alpha","args":["use","--project","nodejs@22.21.0"]}` + "\n" +
		`{"dir":"/","args":["list"]}` + "\n" +
		`{"dir":"/work/beta","args":["use","--project","nodejs@22.21.0"]}` + "\n"
	if err := os.WriteFile(log, []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := len(s.Calls()); got != 3 {
		t.Fatalf("the session read %d calls, want 3", got)
	}
	if got := s.CallsAfter(2); len(got) != 1 || got[0].Dir != "/work/beta" {
		t.Errorf("the calls after the second are %+v, want the last one", got)
	}
	if got := s.CallsAfter(7); got != nil {
		t.Errorf("the calls after the end are %+v, want none", got)
	}
	found := s.WaitForCalls("both uses", 0, 2, func(call fakevfox.Call) bool { return call.Is("use", "--project", "nodejs@22.21.0") })
	if len(found) != 2 || found[0].Dir != "/work/alpha" || found[1].Dir != "/work/beta" {
		t.Errorf("the calls that match are %+v, want alpha's and beta's in order", found)
	}
	shortWaits(t)
	message, failed := failsWith(t, func() {
		s.WaitForCalls("three uses", 0, 3, func(call fakevfox.Call) bool { return call.Is("use", "--project", "nodejs@22.21.0") })
	})
	if !failed || !strings.Contains(message, "three uses") {
		t.Errorf("waiting for a third use ended with %q (failed: %t), want a failure that names what was waited for", message, failed)
	}
}

// The stage has the fake vfox remember what it is asked to install and add, in a file of the stage that each session makes anew, so
// that what the session lists is what the application did in it and not what an earlier one did.
func TestTheSessionListsWhatTheApplicationInstalledAndAdded(t *testing.T) {
	root, err := FindRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	s, _, env := staged(t)
	s.env = append(env, "VFOX_PLUS_FIXTURES="+FixturesDir(root))
	capture, err := fakevfox.Listed(FixturesDir(root), "", "")
	if err != nil || !strings.HasPrefix(capture, "All installed sdk versions\n") {
		t.Fatalf("the capture of the list is %q (%v)", capture, err)
	}
	if got := s.Listed(); got != capture {
		t.Errorf("the session lists %q before the application changed anything, want the capture", got)
	}

	state := filepath.Join(s.Stage().Directory(), "vfox-state.jsonl")
	changes := `{"op":"add","sdk":"golang"}` + "\n" + `{"op":"install","sdk":"golang","version":"1.25.0"}` + "\n"
	if err := os.WriteFile(state, []byte(changes), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := s.Listed(); !strings.HasSuffix(got, "└─┬golang\n  └──1.25.0\n\n") || got == capture {
		t.Errorf("the session lists %q after golang was added and installed from", got)
	}
	// The machine that the session plays is the one that the application was given: that of every official plugin has golang
	// already, which gets the version below the ones that it has.
	s.env = append(s.env, "VFOX_PLUS_FAKE_INVENTORY=official")
	if got := s.Listed(); !strings.HasPrefix(got, "All installed sdk versions\n├─┬clang\n") || !strings.Contains(got, "│ ├──1.25.9\n│ └──1.25.0\n") {
		t.Errorf("the session lists %q for the machine of every official plugin", got)
	}

	// The next session starts with none of it, and a session that has no fake vfox has nothing to list.
	next, _, _ := staged(t)
	next.env = []string{"VFOX_PLUS_FIXTURES=" + FixturesDir(root)}
	if got := next.Listed(); got != capture {
		t.Errorf("the next session lists %q, want the capture", got)
	}
	message, failed := failsWith(t, func() { (&Session{stage: next.stage}).Listed() })
	if !failed || !strings.Contains(message, "no fixtures") {
		t.Errorf("a session that has no fixtures ended with %q (failed: %t)", message, failed)
	}
}

func TestTheSessionReadsWhatTheApplicationStartedAndCopied(t *testing.T) {
	s, _, _ := staged(t)
	if got := s.Clipboard(); got != "" {
		t.Fatalf("the clipboard before anything was copied holds %q", got)
	}
	if launches := s.Launches(); len(launches) != 0 {
		t.Fatalf("the launches before anything started are %+v", launches)
	}
	directory := s.Stage().Directory()
	if err := os.WriteFile(filepath.Join(directory, "clipboard.txt"), []byte("vfox exec nodejs@22.21.0 -- "), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := s.Clipboard(); got != "vfox exec nodejs@22.21.0 -- " {
		t.Errorf("the clipboard holds %q, want the text with its trailing space", got)
	}
	s.WaitForClipboard("vfox exec nodejs@22.21.0 -- ")

	lines := `{"program":"x-terminal-emulator","args":["-e","/vfox","exec"],"dir":"/home"}` + "\n" +
		`{"program":"fake-editor","args":["/work/alpha"],"dir":"/work/alpha"}` + "\n"
	if err := os.WriteFile(filepath.Join(directory, "launches.jsonl"), []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}
	launch := s.WaitForLaunch("the editor", func(launch fakelaunch.Launch) bool { return launch.Program == "fake-editor" })
	if !slices.Equal(launch.Args, []string{"/work/alpha"}) || launch.Dir != "/work/alpha" {
		t.Errorf("the editor was started as %+v", launch)
	}
	if got := len(s.Launches()); got != 2 {
		t.Errorf("%d programs were started, want 2", got)
	}

	shortWaits(t)
	message, failed := failsWith(t, func() { s.WaitForClipboard("something else") })
	if !failed || !strings.Contains(message, "something else") {
		t.Errorf("waiting for text that is not there ended with %q (failed: %t)", message, failed)
	}
}

// The scenario answers the file chooser of the application through the files of its folder: the question is a file that the
// application writes, and the answer one that the scenario does, which the application removes once it has taken it.
func TestTheScenarioAnswersTheFileChooserOfTheApplication(t *testing.T) {
	s, _, _ := staged(t)
	directory := filepath.Join(s.Stage().Directory(), "chooser")
	if _, asked := s.Chooser(); asked {
		t.Fatal("the chooser asks a question before the application did")
	}
	question := `{"Title":"Export settings","Initial":"/home/vfox-plus-settings.json","Directory":false,"FilterLabel":"JSON","Extensions":["json"],"Save":true}`
	if err := os.WriteFile(filepath.Join(directory, "question.json"), []byte(question), 0o644); err != nil {
		t.Fatal(err)
	}
	got := s.AwaitChooser()
	if got.Title != "Export settings" || got.Initial != "/home/vfox-plus-settings.json" || !got.Save || got.Directory ||
		!slices.Equal(got.Extensions, []string{"json"}) || got.FilterLabel != "JSON" {
		t.Errorf("the question is %+v", got)
	}

	checked := s.AnswerChooser("/tmp/export.json", func(q Question) string {
		if q.Save {
			return ""
		}
		return "the chooser is not for saving"
	})
	if !checked.Save {
		t.Errorf("AnswerChooser returned %+v, want the question", checked)
	}
	answer, err := os.ReadFile(filepath.Join(directory, "answer"))
	if err != nil || string(answer) != "/tmp/export.json" {
		t.Errorf("the answer is %q (%v), want the path that was chosen", answer, err)
	}
	if _, err := os.Stat(filepath.Join(directory, "answer.tmp")); err == nil {
		t.Error("the answer was left in the file that it is written to first")
	}

	message, failed := failsWith(t, func() {
		s.AnswerChooser("/tmp/other.json", func(q Question) string { return "the chooser is not for opening" })
	})
	if !failed || !strings.Contains(message, "the chooser is not for opening") || !strings.Contains(message, "Export settings") {
		t.Errorf("a question that is not the one that was expected ended with %q (failed: %t), want what was asked and what was wrong", message, failed)
	}
}

func TestAScenarioThatNeededNoStageSaysSoWhenItAsksForOne(t *testing.T) {
	s, _ := newSession(t)
	for name, ask := range map[string]func(){
		"calls":     func() { s.Calls() },
		"listed":    func() { s.Listed() },
		"launches":  func() { s.Launches() },
		"clipboard": func() { s.Clipboard() },
		"chooser":   func() { s.Chooser() },
	} {
		message, failed := failsWith(t, ask)
		if !failed || !strings.Contains(message, "needs a stage") {
			t.Errorf("asking for the %s of no stage ended with %q (failed: %t)", name, message, failed)
		}
	}
	if s.Stage() != nil {
		t.Error("a session without a stage has one")
	}
}

func TestTheFailureReportSaysWhatTheApplicationDidOutsideOfItsWindow(t *testing.T) {
	s, _, _ := staged(t, node("1", "", "button", "Save"))
	directory := s.Stage().Directory()
	for name, content := range map[string]string{
		"vfox-calls.jsonl": `{"dir":"/work/alpha","args":["use","--project","nodejs@22.21.0"]}` + "\n",
		"vfox-state.jsonl": `{"op":"add","sdk":"golang"}` + "\n" + `{"op":"install","sdk":"golang","version":"1.25.0"}` + "\n",
		"launches.jsonl":   `{"program":"fake-editor","args":["/work/alpha"],"dir":"/work/alpha"}` + "\n",
		"clipboard.txt":    "copied text",
	} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(directory, "chooser", "question.json"), []byte(`{"Title":"Import settings"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	reports := captureReports(t)
	s.dump()
	for _, want := range []string{
		"the fake vfox was asked 1 commands", "in /work/alpha: vfox use --project nodejs@22.21.0",
		"the fake vfox remembers 2 changes of what it lists", "  add golang", "  install golang 1.25.0",
		"the application started 1 programs", `fake-editor ["/work/alpha"]`, `the clipboard holds "copied text"`,
		"the file chooser is waiting for an answer", "Import settings",
	} {
		if !strings.Contains(reports.String(), want) {
			t.Errorf("the report lacks %q:\n%s", want, reports)
		}
	}
}

func TestPressShortcutSendsTheKeysToTheWindow(t *testing.T) {
	s, app := newSession(t)
	s.PressShortcut("Alt+P")
	if events := app.events(); len(events) != 1 || events[0].Type != "key" || events[0].Key != "Alt+P" {
		t.Fatalf("the window got %+v, want the key Alt+P", events)
	}
}

func TestChooseMenuItemOfOpensTheMenuOfTheKeyAndChoosesFromIt(t *testing.T) {
	s, app := newSession(t,
		keyed(node("1", "", "button", "More", press...), "group-add-project"),
		node("2", "", "button", "alpha", press...),
		node("3", "", "popup", ""),
		node("4", "3", "menuItem", "alpha", press...),
		node("5", "3", "menuItem", "beta", press...),
	)
	s.ChooseMenuItemOf("group-add-project", "beta")
	expectPressed(t, app, "1", "5")
}

func TestKeysAndSnackBarsAreFoundByTheirKeyAndTheirText(t *testing.T) {
	s, app := newSession(t,
		keyed(node("1", "", "text", "backend"), "member:/work/alpha"),
		keyed(node("2", "", "text", "frontend"), "member:/work/beta"),
		keyed(node("3", "", "text", "22.21.0"), "version:nodejs"),
		node("4", "", "status", "alpha joined backend.", "focus"),
		node("5", "4", "button", "Undo", press...),
	)
	tree := s.Tree()
	if got := KeysWith(tree, "member:"); !slices.Equal(got, []string{"member:/work/alpha", "member:/work/beta"}) {
		t.Errorf("KeysWith = %v", got)
	}
	if !HasKey(tree, "version:nodejs") || HasKey(tree, "version:maven") {
		t.Error("HasKey does not tell the keys that are there from the ones that are not")
	}
	if got := ValueOf(tree, "version:nodejs"); got != "22.21.0" {
		t.Errorf("ValueOf = %q", got)
	}
	if got := ValueOf(tree, "none"); got != "" {
		t.Errorf("ValueOf of a key that is not there = %q, want nothing", got)
	}
	s.WaitUntilKeys("two members", "member:", 2)
	s.WaitForKey("version:nodejs")
	if said := s.WaitForSnack("alpha joined"); said != "alpha joined backend." {
		t.Errorf("the snack bar says %q", said)
	}
	s.ClickSnackAction("alpha joined", "Undo")
	expectPressed(t, app, "5")

	shortWaits(t)
	message, failed := failsWith(t, func() { s.WaitForSnack("beta joined") })
	if !failed || !strings.Contains(message, "beta joined") {
		t.Errorf("waiting for a message that never comes ended with %q (failed: %t)", message, failed)
	}
	// An action of another message, or of none, is not the one asked for.
	message, failed = failsWith(t, func() { s.ClickSnackAction("beta joined", "Undo") })
	if !failed || !strings.Contains(message, "beta joined") {
		t.Errorf("pressing the action of a message that is not there ended with %q (failed: %t)", message, failed)
	}
	app.set()
	s.WaitForKeyGone("version:nodejs")
}

// A dialog has buttons that others have the key of (close), which the page behind it or a snack bar may come before.
func TestPressDialogKeyPressesTheButtonThatIsInTheDialog(t *testing.T) {
	s, app := newSession(t,
		keyed(node("1", "", "button", "Close", press...), "close"),
		node("2", "", "dialog", "Group"),
		keyed(node("3", "2", "button", "Close", press...), "close"),
	)
	s.PressDialogKey("close")
	expectPressed(t, app, "3")
}
