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

package screens

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// configWindow is the settings of a computer whose configuration is entries, scrolled to the configuration.
func configWindow(t *testing.T, f *tsFake, entries ...remote.ConfigEntry) (*Root, *ui.Tester) {
	t.Helper()
	f.config = entries
	root, tt := settingsWindow(t, f)
	tsWaitText(t, tt, "Quit")
	tsWaitText(t, tt, "vfox config")
	tsSettle(tt)
	return root, tt
}

// switchOf is the switch of the key's row, and whether it is on.
func switchOf(t *testing.T, root *Root, tt *ui.Tester, name string) (*kit.Node, bool) {
	t.Helper()
	for _, n := range nodes(root, tt) {
		if n.Role == kit.RoleSwitch && n.Name == name {
			return n, n.Selected
		}
	}
	t.Fatalf("no switch %q; the frame shows %q", name, tt.Texts())
	return nil, false
}

// configCalls are the changes of the configuration that the computer was asked for.
func configCalls(f *tsFake) []string {
	var calls []string
	for _, call := range f.tsRecorded() {
		if strings.Contains(call, "/api/config") {
			calls = append(calls, call)
		}
	}
	return calls
}

// A key that is on or off is a switch, which shows what was chosen at once and goes back where the computer refuses it.
func TestAKeyThatIsOnOrOffIsASwitch(t *testing.T) {
	f := settingsServer(t)
	root, tt := configWindow(t, f, remote.ConfigEntry{Key: "legacyVersionFile.enable", Value: "true"})
	const name = "Read legacy version files"
	n, on := switchOf(t, root, tt, name)
	if !on {
		t.Fatalf("the switch of a key that is on is off; the frame shows %q", tt.Texts())
	}
	clickNode(t, tt, n)
	tsWaitCall(t, tt, f, `PUT /api/config {"key":"legacyVersionFile.enable","value":"false"}`)
	tsWaitUntil(t, tt, "the switch to be off", func() bool { _, on := switchOf(t, root, tt, name); return !on })

	f.mu.Lock()
	f.configRefused = "the computer does not take it"
	f.mu.Unlock()
	n, _ = switchOf(t, root, tt, name)
	clickNode(t, tt, n)
	tsWaitText(t, tt, "the computer does not take it")
	tsWaitUntil(t, tt, "the switch to go back", func() bool { _, on := switchOf(t, root, tt, name); return !on })
}

// A key that takes one of a few values is chosen in a dropdown, which names them.
func TestAKeyThatTakesOneOfAFewValuesIsADropdown(t *testing.T) {
	f := settingsServer(t)
	root, tt := configWindow(t, f, remote.ConfigEntry{Key: "path.mode", Value: "baseline"})
	press(t, root, tt, "PATH order", "Baseline")
	tsSettle(tt)
	if err := tt.Click("Aggressive"); err != nil {
		t.Fatalf("Click(Aggressive): %v; the frame shows %q", err, tt.Texts())
	}
	tsWaitCall(t, tt, f, `PUT /api/config {"key":"path.mode","value":"aggressive"}`)
}

// A value is reset to its default and offered back with Undo.
func TestAResetValueIsOfferedBack(t *testing.T) {
	f := settingsServer(t)
	root, tt := configWindow(t, f, remote.ConfigEntry{Key: "proxy.url", Value: "http://proxy:3128"})
	press(t, root, tt, "Proxy URL", "Actions: Proxy URL")
	tsSettle(tt)
	if err := tt.Click("Reset"); err != nil {
		t.Fatalf("Click(Reset): %v", err)
	}
	tsWaitText(t, tt, "proxy.url is back to its default")
	if err := tt.Click("Undo"); err != nil {
		t.Fatalf("Click(Undo): %v", err)
	}
	tsWaitCall(t, tt, f, `PUT /api/config {"key":"proxy.url","value":"http://proxy:3128"}`)
	if want := []string{"DELETE /api/config proxy.url", `PUT /api/config {"key":"proxy.url","value":"http://proxy:3128"}`}; !slices.Equal(configCalls(f), want) {
		t.Errorf("the computer was asked %q, want %q", configCalls(f), want)
	}
}

// Where the versions are installed is only read: the computer says it, and a move that was interrupted with it.
func TestTheFolderOfTheVersionsIsOnlyRead(t *testing.T) {
	f := settingsServer(t)
	f.storage = &remote.Storage{Path: "/srv/sdks", Pending: "/data/sdks"}
	root, tt := configWindow(t, f, remote.ConfigEntry{Key: "storage.sdkPath", Value: "/srv/sdks"})
	tsWaitText(t, tt, "/srv/sdks")
	for _, text := range []string{
		"SDK storage directory", "A move to /data/sdks was interrupted: finish it before you install.",
		"Move the installed versions in vfox+ on the computer.",
	} {
		if !tsHas(tt, text) {
			t.Errorf("the row has no %q; the frame shows %q", text, tt.Texts())
		}
	}
	for _, n := range nodes(root, tt) {
		if n.Scope == "SDK storage directory" && pressable(n) {
			t.Errorf("the row of the folder offers %q", n.Name)
		}
	}
	tsShot(t, tt, "settings-storage")
}

// The mirror of GitHub is an address of http or https, which is confirmed, as vfox checks nothing of what comes through it, and an
// emptied one goes back to github.com itself.
func TestTheMirrorOfGithubIsConfirmed(t *testing.T) {
	f := settingsServer(t)
	root, tt := configWindow(t, f, remote.ConfigEntry{Key: "github.baseUrl", Value: ""})
	tsWaitText(t, tt, "github.com itself")
	open := func() {
		t.Helper()
		press(t, root, tt, "GitHub mirror of vfox", "Change: GitHub mirror of vfox")
		tsSettle(tt)
		tsWaitText(t, tt, "vfox upgrade and plugin downloads come through it, and are not checked: use only a mirror that you trust.")
	}
	address := func(text string) {
		t.Helper()
		for _, n := range nodes(root, tt) {
			if n.Role == kit.RoleTextField && n.Name == "GitHub mirror of vfox" {
				fillNode(t, tt, n, text, false)
				tsSettle(tt)
				return
			}
		}
		t.Fatalf("no field of the address; the frame shows %q", tt.Texts())
	}
	save := func() {
		t.Helper()
		if err := tt.Click("Save"); err != nil {
			t.Fatalf("Click(Save): %v", err)
		}
		tsSettle(tt)
	}
	open()
	address("ftp://mirror.example")
	save()
	tsWaitText(t, tt, "Enter an address that starts with https:// or http://.")
	if got := configCalls(f); len(got) != 0 {
		t.Fatalf("an address that is no mirror was sent: %q", got)
	}
	if err := tt.Click("https://gh-proxy.org/https://github.com"); err != nil {
		t.Fatalf("Click(the preset): %v", err)
	}
	tsSettle(tt)
	save()
	tsWaitText(t, tt, "Use this mirror?")
	if got := configCalls(f); len(got) != 0 {
		t.Fatalf("a mirror was saved before it was confirmed: %q", got)
	}
	// The question is over the dialog, whose own Save is under it.
	var confirm *kit.Node
	for _, n := range nodes(root, tt) {
		if n.Role == kit.RoleButton && n.Name == "Save" && n.Visible() {
			confirm = n
		}
	}
	if confirm == nil {
		t.Fatalf("no button of the question; the frame shows %q", tt.Texts())
	}
	clickNode(t, tt, confirm)
	tsWaitCall(t, tt, f, `PUT /api/config {"key":"github.baseUrl","value":"https://gh-proxy.org/https://github.com"}`)
	tsWaitText(t, tt, "Saved")
	// The preset says the address too: the row says it once the dialogs have closed.
	tsWaitUntil(t, tt, "the dialogs to close", func() bool { return !root.env.HasDialog() })
	tsSettle(tt)
	tsWaitText(t, tt, "https://gh-proxy.org/https://github.com")

	open()
	address("")
	save()
	tsWaitCall(t, tt, f, "DELETE /api/config github.baseUrl")
}

// Where what a reset left cannot be read, no Undo is offered, as it could not tell whether the value was set again since.
func TestAResetWhoseValueCannotBeReadOffersNoUndo(t *testing.T) {
	for name, breaks := range map[string]string{
		"the computer does not answer the read": "read",
		"the configuration cannot be read":      "config",
	} {
		t.Run(name, func(t *testing.T) {
			f := settingsServer(t)
			f.resetBreaks = breaks
			root, tt := configWindow(t, f, remote.ConfigEntry{Key: "proxy.url", Value: "http://proxy:3128"})
			press(t, root, tt, "Proxy URL", "Actions: Proxy URL")
			tsSettle(tt)
			if err := tt.Click("Reset"); err != nil {
				t.Fatalf("Click(Reset): %v", err)
			}
			tsWaitText(t, tt, "proxy.url is back to its default")
			if tsHas(tt, "Undo") {
				t.Errorf("an Undo is offered that could not tell what it writes over; the frame shows %q", tt.Texts())
			}
		})
	}
}

// A move of the versions that waits or runs has not been interrupted, as the computer says: the phone reads the folder again
// as a task that moves them starts or ends, which no other event tells of, so that what it said of an interrupted move does
// not stay.
func TestTheFolderOfTheVersionsIsReadAgainAsAMoveRunsOrEnds(t *testing.T) {
	const said = "A move to /data/sdks was interrupted: finish it before you install."
	f := settingsServer(t)
	f.storage = &remote.Storage{Path: "/srv/sdks", Pending: "/data/sdks"}
	root, tt := configWindow(t, f, remote.ConfigEntry{Key: "storage.sdkPath", Value: "/srv/sdks"})
	pairStartService(t, root)
	tsWaitText(t, tt, said)
	// move has the computer run, and end with status, the task that finishes the move, and tell of it.
	move := func(status, pending string) {
		f.mu.Lock()
		f.storage = &remote.Storage{Path: "/srv/sdks", Pending: pending}
		f.tasks = []remote.Task{tsTask(7, remote.OperationMigrate, "", "", status)}
		f.mu.Unlock()
		f.events <- [2]string{remote.EventTask, "{}"}
	}
	move(remote.TaskRunning, "")
	tsWaitUntil(t, tt, "the move that runs to be said to be interrupted no more", func() bool { return !tsHas(tt, said) })
	// vfox cannot undo the move that is cancelled.
	move(remote.TaskCancelled, "/data/sdks")
	tsWaitText(t, tt, said)
	move(remote.TaskRunning, "")
	tsWaitUntil(t, tt, "the move that runs again to be said to be interrupted no more", func() bool { return !tsHas(tt, said) })
	move(remote.TaskCancelled, "")
	tsSettle(tt)
	if tsHas(tt, said) {
		t.Errorf("a move that vfox undid is said to be interrupted; the frame shows %q", tt.Texts())
	}
}

// A computer with an older vfox+ cannot move the installed versions, so the phone does not send the person to it for that.
func TestAnOlderComputerIsNotSaidToMoveTheVersions(t *testing.T) {
	f := settingsServer(t)
	f.older = true
	_, tt := configWindow(t, f, remote.ConfigEntry{Key: "storage.sdkPath", Value: "/srv/sdks"})
	tsWaitText(t, tt, "/srv/sdks")
	if tsHas(tt, "Move the installed versions in vfox+ on the computer.") {
		t.Errorf("a computer that cannot move them is said to; the frame shows %q", tt.Texts())
	}
}

// An Undo writes nothing where what the computer has cannot be read as it is pressed.
func TestAnUndoOfAResetWritesNothingWhereTheValueCannotBeReadThen(t *testing.T) {
	for name, breaks := range map[string]string{
		"the computer does not answer the read": "read",
		"the configuration cannot be read":      "config",
	} {
		t.Run(name, func(t *testing.T) {
			f := settingsServer(t)
			root, tt := configWindow(t, f, remote.ConfigEntry{Key: "proxy.url", Value: "http://proxy:3128"})
			press(t, root, tt, "Proxy URL", "Actions: Proxy URL")
			tsSettle(tt)
			if err := tt.Click("Reset"); err != nil {
				t.Fatalf("Click(Reset): %v", err)
			}
			tsWaitText(t, tt, "proxy.url is back to its default")
			f.mu.Lock()
			f.broken = breaks
			f.mu.Unlock()
			if err := tt.Click("Undo"); err != nil {
				t.Fatalf("Click(Undo): %v", err)
			}
			tsWaitUntil(t, tt, "the undo to end", func() bool { return !tsHas(tt, "Undo") })
			tsSettle(tt)
			if want := []string{"DELETE /api/config proxy.url"}; !slices.Equal(configCalls(f), want) {
				t.Errorf("the computer was asked %q, want %q", configCalls(f), want)
			}
		})
	}
}

// A change of the key that the phone has asked for since the reset, which the computer has not answered yet, cannot be read:
// the Undo does not write over it.
func TestAnUndoOfAResetKeepsWhatThePhoneHasAskedForSince(t *testing.T) {
	f := settingsServer(t)
	root, tt := configWindow(t, f, remote.ConfigEntry{Key: "proxy.url", Value: "http://proxy:3128"})
	press(t, root, tt, "Proxy URL", "Actions: Proxy URL")
	tsSettle(tt)
	if err := tt.Click("Reset"); err != nil {
		t.Fatalf("Click(Reset): %v", err)
	}
	tsWaitText(t, tt, "proxy.url is back to its default")
	// The Undo stays for some seconds only, which the frames below take little of.
	brief := func() {
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
	}
	brief()
	release := f.tsHold(t, "/api/config")
	press(t, root, tt, "Proxy URL", "Actions: Proxy URL")
	brief()
	if err := tt.Click("Edit"); err != nil {
		t.Fatalf("Click(Edit): %v; the frame shows %q", err, tt.Texts())
	}
	brief()
	var field *kit.Node
	for _, n := range nodes(root, tt) {
		if n.Role == kit.RoleTextField && n.Name == "proxy.url" {
			field = n
		}
	}
	if field == nil {
		t.Fatalf("no field of the value; the frame shows %q", tt.Texts())
	}
	fillNode(t, tt, field, "http://other:8080", false)
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("Click(Save): %v", err)
	}
	brief()
	if err := tt.Click("Undo"); err != nil {
		t.Fatalf("Click(Undo): %v; the frame shows %q", err, tt.Texts())
	}
	tsWaitText(t, tt, undoKept)
	release()
	tsWaitCall(t, tt, f, `PUT /api/config {"key":"proxy.url","value":"http://other:8080"}`)
	tsSettle(tt)
	if f.tsHasCall(`PUT /api/config {"key":"proxy.url","value":"http://proxy:3128"}`) {
		t.Errorf("the undo wrote over what the phone asked for since: %q", configCalls(f))
	}
}
