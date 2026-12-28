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
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// withMotion turns on the springs of the desktop, which the tests turn off to be short: a dialog that is dismissed then goes at the
// next frame, and not after the quarter of a second in which the pointer and the keys reach it.
func (ta *testApp) withMotion() {
	ta.t.Helper()
	ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
	ta.settle()
}

// centreOf is the middle of the button, which a click on it goes to.
func (ta *testApp) centreOf(role kit.Role, name string) (x, y float32) {
	ta.t.Helper()
	n, ok := ta.find(role, name)
	if !ok {
		ta.t.Fatalf("no %s %q (on screen %q)", role, name, ta.texts())
	}
	return n.Rect.X + n.Rect.W/2, n.Rect.Y + n.Rect.H/2
}

// A dialog that is dismissed fades out for about a quarter of a second, and reacts to nothing in that time: a double click on the
// button that adds an SSH host saved the host twice, each with an ID of its own, and so did a second press of Enter.
func TestAnSSHHostIsAddedOnceWhateverTheClicksAndKeysThatAddIt(t *testing.T) {
	for _, way := range []struct {
		name string
		// first adds the host, and again tries to add it once more, wait later, while the dialog fades out; x and y are the middle
		// of the button.
		first, again func(ta *testApp, x, y float32)
		wait         time.Duration
	}{
		{
			"a double click", func(ta *testApp, x, y float32) { ta.tester.ClickAt(mui.Point{X: x, Y: y}) },
			func(ta *testApp, x, y float32) { ta.tester.ClickAt(mui.Point{X: x, Y: y}) }, 100 * time.Millisecond,
		},
		{
			"Enter twice", func(ta *testApp, _, _ float32) { ta.tester.Key(0, mui.KeyEnter) },
			func(ta *testApp, _, _ float32) { ta.tester.Key(0, mui.KeyEnter) }, 60 * time.Millisecond,
		},
	} {
		t.Run(way.name, func(t *testing.T) {
			ta := sshApp(t, windowWidth, windowHeight)
			ta.withMotion()
			ta.app.addSSHHost()
			ta.settle()
			ta.mustText("Add SSH host")
			ta.fill(ta.field("Destination"), "ci@build.example.com", false)
			x, y := ta.centreOf(kit.RoleButton, "Add")
			way.first(ta, x, y)
			ta.tester.Advance(way.wait)
			// The dialog is still on the screen, and it is that which the second try reaches.
			ta.mustText("Add SSH host")
			way.again(ta, x, y)
			ta.settle()
			if hosts := ta.app.workspace.Settings.Settings().SSHHosts; len(hosts) != 1 || hosts[0].Destination != "ci@build.example.com" {
				t.Fatalf("%s saved %d hosts, want one: %+v", way.name, len(hosts), hosts)
			}
		})
	}
}

// The confirmation of a removal runs once for a double click on its button. The queue does not run a command that waits or runs
// already (#112), but one that has finished is no such command: the first uninstall is over by the second click.
func TestAVersionIsUninstalledOnceWhateverTheClicksOnTheConfirmation(t *testing.T) {
	ta := defaultApp(t)
	ta.withMotion()
	ta.button("Toolchain")
	ta.item("nodejs")
	ta.settle()
	ta.click(kit.RoleButton, "More actions for 22.21.0")
	ta.click(kit.RoleMenuItem, "Uninstall")
	ta.mustText("Uninstall nodejs 22.21.0?")
	x, y := ta.centreOf(kit.RoleButton, "Uninstall")
	ta.tester.ClickAt(mui.Point{X: x, Y: y})
	ta.until("the first uninstallation to be over", func() bool {
		return len(ta.runner.Calls("uninstall")) == 1 && ta.app.model().Tasks.ActiveCount() == 0
	})
	ta.tester.Advance(100 * time.Millisecond)
	ta.mustText("Uninstall nodejs 22.21.0?")
	ta.tester.ClickAt(mui.Point{X: x, Y: y})
	ta.settle()
	if calls := ta.runner.Calls("uninstall"); len(calls) != 1 {
		t.Errorf("a double click ran vfox uninstall %d times: %v", len(calls), calls)
	}
	// What the second click reaches behind the dialog, where it has closed, is the page: only the uninstallations are counted.
	uninstalls := 0
	for _, task := range ta.app.model().Tasks.Tasks() {
		if task.Command.Operation == vfox.OperationUninstall {
			uninstalls++
		}
	}
	if uninstalls != 1 {
		t.Errorf("a double click queued %d uninstallations, want one", uninstalls)
	}
}

// dialogWidth is how wide the dialog that is open is drawn, 0 where none is.
func (ta *testApp) dialogWidth() float32 {
	ta.t.Helper()
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleDialog && n.Visible() {
			return n.Rect.W
		}
	}
	return 0
}

// A dialog is as wide as what it holds, up to its widest: a List of mygo gives it no width of its own, and the dialogs that hold
// one were at their least, 280 dp, where mygo 0.11 had them wider. The choices of a search are as wide as the widest of them,
// whose details go on one line; the licenses, whose lines are wider than any window, as wide as the dialog can be.
func TestTheDialogsOfListsAreAsWideAsWhatTheyHold(t *testing.T) {
	ta := javaApp(t)
	ta.openAvailable("java")
	ta.button("Distribution: OpenJDK")
	ta.mustText("All distributions")
	if width := ta.dialogWidth(); width <= 280 {
		t.Errorf("the dialog of the choices is %v dp wide, its least", width)
	}
	const widest = "Every distribution at once, about 2,500 versions · all"
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleText && n.Text == widest && n.Rect.H > 1.5*kit.Type(kit.BodyMedium).Line {
			t.Errorf("the details of the widest choice take %v dp, more than a line", n.Rect.H)
		}
	}
	ta.button("Close")
	ta.settle()

	ta.app.showLicenses()
	ta.settle()
	if width := ta.dialogWidth(); width != licensesWidth {
		t.Errorf("the dialog of the licenses is %v dp wide in a window of %v, want %v", width, ta.width, float32(licensesWidth))
	}
	ta.tester.Resize(400, windowHeight)
	ta.settle()
	if width := ta.dialogWidth(); width != 400-2*24 {
		t.Errorf("the dialog of the licenses is %v dp wide in a window of 400, want the window less its edges", width)
	}
}
