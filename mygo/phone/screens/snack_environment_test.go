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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// pressBeside presses the button named action of the snack bar that says said: that one of the buttons of the name which is on
// the line of the words.
func pressBeside(t *testing.T, root *Root, tt *ui.Tester, said, action string) {
	t.Helper()
	shown := nodes(root, tt)
	var text, button *kit.Node
	for _, n := range shown {
		if n.Role == kit.RoleText && n.Text == said {
			text = n
		}
	}
	if text == nil {
		t.Fatalf("no snack bar says %q; the frame shows %q", said, tt.Texts())
	}
	apart := func(n *kit.Node) float32 {
		by := (n.Rect.Y + n.Rect.H/2) - (text.Rect.Y + text.Rect.H/2)
		return max(by, -by)
	}
	for _, n := range shown {
		if n.Role == kit.RoleButton && n.Name == action && (button == nil || apart(n) < apart(button)) {
			button = n
		}
	}
	if button == nil {
		t.Fatalf("the snack bar that says %q has no %q; the frame shows %q", said, action, tt.Texts())
	}
	clickNode(t, tt, button)
}

// namedElsewhere has the phone show the distribution, the environment of the computer, and the distribution again, and checks
// that the snack bar that says said is named after the computer's own environment while the phone shows the distribution, and
// not while it shows its own. It leaves the phone on the distribution.
func namedElsewhere(t *testing.T, root *Root, tt *ui.Tester, said string) {
	t.Helper()
	named := "This computer: " + said
	for _, shows := range []struct{ environment, want, not string }{
		{envUbuntu, named, said}, {remote.LocalEnvironment, said, named}, {envUbuntu, named, said},
	} {
		root.Service().SelectEnvironment(shows.environment)
		tt.Frame()
		tt.Frame()
		if !sdkHasText(tt, shows.want) || sdkHasText(tt, shows.not) {
			t.Errorf("with %s shown the snack bar does not say %q: the frame shows %q", shows.environment, shows.want, tt.Texts())
		}
	}
}

// How a task ended on the only environment that the computer listed then is named once the phone shows another one, as what stays
// of a failure may long have: the name comes and goes as the phone shows one and the other.
func TestHowATaskEndedIsNamedOnceThePhoneShowsAnotherEnvironment(t *testing.T) {
	fake := sdkDetailFake(t)
	fake.Environments = &remote.Environments{Environments: withUbuntu()[:1]}
	tasks := []remote.Task{
		{ID: 1, Operation: remote.OperationInstall, Sdk: "go", Version: "1.22.0", Status: remote.TaskRunning},
		{ID: 2, Operation: remote.OperationInstall, Sdk: "go", Version: "1.23.0", Status: remote.TaskRunning},
	}
	fake.Tasks = slices.Clone(tasks)
	// The overview has no dock, which would say the failure in place of a snack bar.
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	sdkWait(t, tt, "the tasks are not listed", func() bool { return len(root.tasks.Peek().Tasks) == 2 })
	tasks[0].Status, tasks[0].ErrorMessage = remote.TaskFailed, "disk full"
	tasks[1].Status = remote.TaskSucceeded
	fake.mu.Lock()
	fake.Tasks = slices.Clone(tasks)
	fake.mu.Unlock()
	fake.events <- [2]string{remote.EventTask, "{}"}
	said := []string{taskInfoBy(once, tasks[0]).Ended(once), taskInfoBy(once, tasks[1]).Ended(once)}
	for _, one := range said {
		sdkWaitText(t, tt, one)
	}
	fake.mu.Lock()
	fake.Environments = &remote.Environments{Environments: withUbuntu()}
	fake.mu.Unlock()
	fake.events <- [2]string{remote.EventEnvironments, "{}"}
	sdkWait(t, tt, "the distribution is not listed", func() bool {
		list, _ := root.Service().Environments().Value()
		return len(list.Environments) == 2
	})
	for _, one := range said {
		namedElsewhere(t, root, tt, one)
	}
}

// What offers to undo something of one environment stays as the phone shows another one, and says then which one it is of before
// its words; the name goes as the phone shows that one again, and the button does what it does there.
func TestAnOfferOfAnotherEnvironmentIsNamedAfterItAndGoesThere(t *testing.T) {
	t.Run("a global version given up", func(t *testing.T) {
		fake := sdkDetailFake(t)
		twoPlaces(fake)
		root, tt := sdkActionsPage(t, fake)
		versionMenu(t, root, tt, "1.22.0")
		if err := tt.Click("Stop using"); err != nil {
			t.Fatalf("Click(Stop using): %v", err)
		}
		acted(t, tt, fake, func() {
			finished(fake)
			goGone(fake)
		})
		const said = "go has no global version now"
		namedElsewhere(t, root, tt, said)
		pressBeside(t, root, tt, "This computer: "+said, "Undo")
		sdkWait(t, tt, "the version is not set again", func() bool { return len(sdkTaskRequests(t, fake)) > 1 })
		if got := elsewhere(fake); len(got) != 0 {
			t.Errorf("the Undo wrote in the environment that the phone shows: %+v", got)
		}
	})

	t.Run("a project removed", func(t *testing.T) {
		fake := projectFake(t)
		twoPlaces(fake)
		root, tt := projectWindow(t, fake)
		projectOpen(t, root, tt, "/home/me/app")
		sdkWaitText(t, tt, "nodejs 22")
		root.removeProject("/home/me/app")
		const said = "Removed app"
		sdkWaitText(t, tt, said)
		namedElsewhere(t, root, tt, said)
		pressBeside(t, root, tt, "This computer: "+said, "Undo")
		sdkWait(t, tt, "the project is not put back", func() bool { return len(fake.Requests("POST", "/api/projects")) == 1 })
		if got := elsewhere(fake); len(got) != 0 {
			t.Errorf("the Undo wrote in the environment that the phone shows: %+v", got)
		}
	})

	t.Run("a setting reset", func(t *testing.T) {
		f := tsNewFake(t)
		f.environments = []remote.Environment{
			{ID: remote.LocalEnvironment, Kind: remote.EnvironmentLocal, Running: true},
			{ID: envUbuntu, Kind: remote.EnvironmentWSL, Name: "Ubuntu", Running: true},
		}
		root, tt := configWindow(t, f, remote.ConfigEntry{Key: "proxy.url", Value: "http://proxy:3128"})
		root.settingsResetConfig("proxy.url", "http://proxy:3128")
		const said = "proxy.url is back to its default"
		tsWaitText(t, tt, said)
		namedElsewhere(t, root, tt, said)
		pressBeside(t, root, tt, "This computer: "+said, "Undo")
		tsWaitCall(t, tt, f, `PUT /api/config {"key":"proxy.url","value":"http://proxy:3128"}`)
	})

	t.Run("a finding ignored", func(t *testing.T) {
		fd := newPairDesktop(t)
		fd.doctor = reportOf(t, drifted("zig", "error"))
		fd.environments = []remote.Environment{
			{ID: remote.LocalEnvironment, Kind: remote.EnvironmentLocal, Running: true},
			{ID: envUbuntu, Kind: remote.EnvironmentWSL, Name: "Ubuntu", Running: true},
		}
		root, tt := noticesPaired(t, fd)
		pairWaitFor(t, tt, "zig@1.0.0 changed")
		envClick(t, tt, "Ignore: zig@1.0.0 changed")
		const said = "Ignored: zig@1.0.0 changed"
		pairWaitFor(t, tt, said)
		namedElsewhere(t, root, tt, said)
		pressBeside(t, root, tt, "This computer: "+said, "Undo")
		pairWaitUntil(t, tt, "the finding to be shown again", func() bool {
			return slices.Contains(fd.ignored(), "DELETE sdk.drift:zig@1.0.0")
		})
	})

	t.Run("notices marked as read", func(t *testing.T) {
		fd := newPairDesktop(t)
		fd.doctor = reportOf(t, drifted("zig", "error"), drifted("deno", "warn"))
		fd.environments = []remote.Environment{
			{ID: remote.LocalEnvironment, Kind: remote.EnvironmentLocal, Running: true},
			{ID: envUbuntu, Kind: remote.EnvironmentWSL, Name: "Ubuntu", Running: true},
		}
		root, tt := noticesPaired(t, fd)
		pairWaitFor(t, tt, "zig@1.0.0 changed")
		envClick(t, tt, "Mark all as read")
		const said = "2 marked as read"
		pairWaitFor(t, tt, said)
		namedElsewhere(t, root, tt, said)
		pressBeside(t, root, tt, "This computer: "+said, "Undo")
		pairWaitUntil(t, tt, "the notices to be new again", func() bool {
			return slices.ContainsFunc(fd.desk.marked(), func(mark string) bool { return strings.HasPrefix(mark, "unread ") })
		})
	})

	// The plan is waited for by the tasks of every environment of the computer, so that what it did is offered back also
	// where the phone shows another one by then, and its Cancel goes to the environment where it was applied.
	planned := func(t *testing.T) (*availComputer, *Root, *ui.Tester) {
		t.Helper()
		f := availNewComputer(t)
		f.environments = []remote.Environment{
			{ID: remote.LocalEnvironment, Kind: remote.EnvironmentLocal, Running: true},
			{ID: envUbuntu, Kind: remote.EnvironmentWSL, Name: "Ubuntu", Running: true},
		}
		f.tasks = []remote.Task{{ID: 1, Status: remote.TaskRunning}, {ID: 2, Status: remote.TaskRunning}}
		root, tt := planApplied(t, f)
		availWaitText(t, tt, "Queued 2 commands.")
		return f, root, tt
	}

	t.Run("a plan that is queued", func(t *testing.T) {
		f, root, tt := planned(t)
		namedElsewhere(t, root, tt, "Queued 2 commands.")
		pressBeside(t, root, tt, "This computer: Queued 2 commands.", "Cancel")
		tsWaitUntil(t, tt, "the computer to be asked to cancel the plan", func() bool {
			return slices.ContainsFunc(f.recorded(), func(call availCall) bool { return call.Path == "/api/plan/cancel" })
		})
	})

	t.Run("a plan that ends while another environment shows", func(t *testing.T) {
		f, root, tt := planned(t)
		root.Service().SelectEnvironment(envUbuntu)
		tt.UseScreenReader()
		f.planSetTasks(remote.Task{ID: 1, Status: remote.TaskSucceeded}, remote.Task{ID: 2, Status: remote.TaskSucceeded})
		root.Service().Refresh()
		const said = "This computer: 2 commands done."
		tsWaitText(t, tt, said)
		if told := tt.Announcements(); !slices.Contains(told, said) {
			t.Errorf("a screen reader was told %q, want %q among it", told, said)
		}
		root.Service().SelectEnvironment(remote.LocalEnvironment)
		tsWaitText(t, tt, "2 commands done.")
		root.Service().SelectEnvironment(envUbuntu)
		tsWaitText(t, tt, said)
		// What the Undo left as it is is said of the environment of the plan too.
		f.undoes(remote.PlanTasks{})
		pressBeside(t, root, tt, said, "Undo")
		tsWaitText(t, tt, "This computer: Nothing was left to undo.")
		got := f.recorded()
		if last := got[len(got)-1]; last.Path != "/api/plan/undo" {
			t.Errorf("the undo went to %s, want the environment of the plan", last.Path)
		}
	})
}

// What one environment offers to take back is not taken away by the same of another one.
func TestTheOffersOfTwoEnvironmentsStayBoth(t *testing.T) {
	fake := sdkDetailFake(t)
	twoPlaces(fake)
	root, tt := sdkActionsPage(t, fake)
	here := root.Service().Place()
	there := here
	there.Environment = envUbuntu
	root.saysMarked(here, true)([]string{"a"})
	sdkWaitText(t, tt, "Marked as read")
	root.saysMarked(there, true)([]string{"b"})
	sdkWaitText(t, tt, "Ubuntu: Marked as read")
	if !sdkHasText(tt, "Marked as read") {
		t.Errorf("the mark of the computer is taken away by that of the distribution: %q", tt.Texts())
	}
}

// A phone that has another computer cannot send an Undo of the one before, so that the offers of it go; what is not of any
// computer stays.
func TestTheOffersOfAComputerThatThePhoneLeftGo(t *testing.T) {
	fake := sdkDetailFake(t)
	twoPlaces(fake)
	root, tt := sdkActionsPage(t, fake)
	versionMenu(t, root, tt, "1.22.0")
	if err := tt.Click("Stop using"); err != nil {
		t.Fatalf("Click(Stop using): %v", err)
	}
	acted(t, tt, fake, func() {
		finished(fake)
		goGone(fake)
	})
	root.saysMarked(root.Service().Place(), true)([]string{"a"})
	sdkWaitText(t, tt, "Marked as read")
	if err := root.Service().Disconnect(); err != nil {
		t.Fatal(err)
	}
	// As the bar of an offer leaves it says what it said before: it is not named after the computer on its way out.
	tt.Frame()
	var leaving []string
	for _, n := range nodes(root, tt) {
		if n.Role == kit.RoleText && strings.HasSuffix(n.Text, "go has no global version now") {
			leaving = append(leaving, n.Text)
		}
	}
	if !slices.Equal(leaving, []string{"go has no global version now"}) {
		t.Errorf("on its way out the offer says %q", leaving)
	}
	sdkSettle(tt)
	for _, text := range []string{"go has no global version now", "Marked as read", "Undo"} {
		if sdkHasText(tt, text) {
			t.Errorf("%q stays once the phone has left the computer: %q", text, tt.Texts())
		}
	}
}

// A request about an environment that fails once the phone shows another one says which environment it was of before what failed,
// and the name goes as the phone shows that one again.
func TestAFailureOfAnotherEnvironmentIsNamedAfterIt(t *testing.T) {
	// asked asks for a task that the computer refuses with status, and has the phone show the distribution before it answers.
	asked := func(t *testing.T, status int) (*Root, *ui.Tester) {
		t.Helper()
		fake := sdkDetailFake(t)
		twoPlaces(fake)
		fake.Fail["POST /api/tasks"] = sdkFailure{Status: status, Message: "boom"}
		release := fake.HoldRequest("POST", "/api/tasks")
		root, tt := sdkActionsPage(t, fake)
		root.startTask(remote.TaskRequest{Operation: remote.RequestUse, Sdk: "go", Version: "1.22.0", Scope: remote.ScopeGlobal}, "")
		sdkWait(t, tt, "the task is not asked for", func() bool { return len(fake.Requests("POST", "/api/tasks")) == 1 })
		root.Service().SelectEnvironment(envUbuntu)
		release()
		sdkWaitText(t, tt, "This computer: boom")
		return root, tt
	}

	t.Run("a failure", func(t *testing.T) {
		root, tt := asked(t, http.StatusInternalServerError)
		namedElsewhere(t, root, tt, "boom")
	})

	t.Run("a refusal", func(t *testing.T) {
		root, tt := asked(t, http.StatusBadRequest)
		namedElsewhere(t, root, tt, "boom")
	})

	t.Run("a folder that the plugin reports none of", func(t *testing.T) {
		fake := sdkDetailFake(t)
		twoPlaces(fake)
		fake.Directories["go@1.22.0"] = remote.Directories{}
		release := fake.HoldPath("/api/sdks/go/directories")
		root, tt := sdkActionsPage(t, fake)
		root.sdkCopyDirectory("go", "1.22.0", false)
		sdkWait(t, tt, "the folders are not asked for", func() bool { return len(fake.Requests("GET", "/api/sdks/go/directories")) == 1 })
		root.Service().SelectEnvironment(envUbuntu)
		release()
		const said = "The plugin reports no such folder for this version."
		sdkWaitText(t, tt, "This computer: "+said)
		namedElsewhere(t, root, tt, said)
	})

	// The computer keeps the tasks of every environment, so that the routes that cancel them say nothing of one.
	t.Run("a task of it that cannot be cancelled", func(t *testing.T) {
		fake := sdkDetailFake(t)
		twoPlaces(fake)
		fake.Tasks = []remote.Task{{ID: 1, Status: remote.TaskRunning, Operation: "install", Sdk: "go", Environment: envUbuntu}}
		fake.Fail["POST /api/tasks/1/cancel"] = sdkFailure{Status: http.StatusInternalServerError, Message: "boom"}
		root, tt := sdkActionsPage(t, fake)
		sdkWait(t, tt, "the task is not listed", func() bool { return len(root.tasks.Peek().Tasks) == 1 })
		root.taskCancel(1)
		sdkWaitText(t, tt, "Ubuntu: boom")
	})

	t.Run("a link that was refused", func(t *testing.T) {
		fake := sdkDetailFake(t)
		twoPlaces(fake)
		root, tt := sdkActionsPage(t, fake)
		here := root.Service().Place()
		root.Service().SelectEnvironment(envUbuntu)
		sdkSettle(tt)
		root.refuse(linkRefusal{place: here, reason: "the name is taken"})
		sdkWaitText(t, tt, "This computer: the name is taken")
	})

	t.Run("a dialog that closed", func(t *testing.T) {
		f := tsNewFake(t)
		f.environments = []remote.Environment{
			{ID: remote.LocalEnvironment, Kind: remote.EnvironmentLocal, Running: true},
			{ID: envUbuntu, Kind: remote.EnvironmentWSL, Name: "Ubuntu", Running: true},
		}
		root, tt := configWindow(t, f, remote.ConfigEntry{Key: "proxy.url", Value: "http://proxy:3128"})
		press(t, root, tt, "Proxy URL", "Actions: Proxy URL")
		tsSettle(tt)
		if err := tt.Click("Edit"); err != nil {
			t.Fatalf("Click(Edit): %v; the frame shows %q", err, tt.Texts())
		}
		tsSettle(tt)
		f.mu.Lock()
		f.configRefused = "the computer does not take it"
		f.mu.Unlock()
		arrived, release := f.tsHoldReply(t, http.MethodPut, "/api/config", nil)
		if err := tt.Click("Save"); err != nil {
			t.Fatalf("Click(Save): %v", err)
		}
		tsWaitUntil(t, tt, "the computer to handle the change", func() bool { return closed(arrived) })
		root.Service().SelectEnvironment(envUbuntu)
		tsSettle(tt)
		release()
		tsWaitText(t, tt, "This computer: the computer does not take it")
	})
}

// A failure of an environment that the computer lists no longer is named as that environment was, as the desktop names it.
func TestAnEnvironmentThatIsGoneIsStillCalledByItsName(t *testing.T) {
	fake := sdkDetailFake(t)
	twoPlaces(fake)
	fake.Tasks = []remote.Task{{ID: 1, Status: remote.TaskRunning, Operation: "install", Sdk: "go", Environment: envUbuntu}}
	fake.Fail["POST /api/tasks/1/cancel"] = sdkFailure{Status: http.StatusInternalServerError, Message: "boom"}
	root, tt := sdkActionsPage(t, fake)
	sdkWait(t, tt, "the task is not listed", func() bool { return len(root.tasks.Peek().Tasks) == 1 })
	fake.mu.Lock()
	fake.Environments = &remote.Environments{Environments: []remote.Environment{
		{ID: remote.LocalEnvironment, Kind: remote.EnvironmentLocal, Running: true},
	}}
	fake.mu.Unlock()
	fake.events <- [2]string{remote.EventEnvironments, "{}"}
	sdkWait(t, tt, "the environment is still listed", func() bool {
		list, _ := root.Service().Environments().Value()
		return len(list.Environments) == 1
	})
	root.taskCancel(1)
	sdkWaitText(t, tt, "Ubuntu: boom")
}

// pairsWith has the phone pair with the computer of after, as a pairing link does, in place of the computer that it has.
func pairsWith(t *testing.T, root *Root, tt *ui.Tester, after *pairDesktop) {
	t.Helper()
	root.OpenURL(after.deepLink())
	pairWaitFor(t, tt, "Trust and pair")
	press(t, root, tt, "", "Trust and pair")
	pairWaitUntil(t, tt, "the pairing with the new computer", func() bool {
		return root.Service().Status().Server.Base == after.server.URL
	})
}

// What a computer that the phone has left answers is named after that computer, as the phone paired it, and after the environment
// where that was another than its own: it would pass for what comes of the computer that the phone has now.
func TestWhatAComputerThatThePhoneLeftAnswersIsNamedAfterIt(t *testing.T) {
	use := func(root *Root) {
		root.startTask(remote.TaskRequest{Operation: remote.RequestUse, Sdk: "go", Version: "1.22.0", Scope: remote.ScopeGlobal}, "")
	}
	inUbuntu := "/api/environments/" + envUbuntu + "/tasks"
	for _, c := range []struct {
		name, environment, path string
		status                  int
		ask                     func(root *Root)
		pair                    bool
		said                    string
	}{
		{"a failure in a distribution", envUbuntu, inUbuntu, http.StatusInternalServerError, use, false, "fake · Ubuntu: boom"},
		{"a failure, paired anew", envUbuntu, inUbuntu, http.StatusInternalServerError, use, true, "fake · Ubuntu: boom"},
		{"a refusal in a distribution", envUbuntu, inUbuntu, http.StatusBadRequest, use, false, "fake · Ubuntu: boom"},
		{"a failure in the computer's own environment", remote.LocalEnvironment, "/api/tasks", http.StatusInternalServerError, use, false, "fake: boom"},
		{"a refusal there", remote.LocalEnvironment, "/api/tasks", http.StatusBadRequest, use, true, "fake: boom"},
		{"a task that cannot be cancelled", remote.LocalEnvironment, "/api/tasks/1/cancel", http.StatusInternalServerError,
			func(root *Root) { root.taskCancel(1) }, false, "fake · Ubuntu: boom"},
		{"a failure about no environment", remote.LocalEnvironment, "/api/environments/refresh", http.StatusInternalServerError,
			func(root *Root) { root.refreshEnvironments() }, false, "fake: boom"},
	} {
		t.Run(c.name, func(t *testing.T) {
			// Made before the phone connects to a computer, so that the test closes it after the phone has let go of it.
			after := newPairDesktop(t)
			fake := sdkDetailFake(t)
			twoPlaces(fake)
			fake.Tasks = []remote.Task{{ID: 1, Status: remote.TaskRunning, Operation: "install", Sdk: "go", Environment: envUbuntu}}
			fake.Fail["POST "+c.path] = sdkFailure{Status: c.status, Message: "boom"}
			release := fake.HoldRequest("POST", c.path)
			root, tt := sdkActionsPage(t, fake)
			sdkWait(t, tt, "the task is not listed", func() bool { return len(root.tasks.Peek().Tasks) == 1 })
			root.Service().SelectEnvironment(c.environment)
			sdkSettle(tt)
			c.ask(root)
			sdkWait(t, tt, "the computer is not asked", func() bool { return len(fake.Requests("POST", c.path)) == 1 })
			if c.pair {
				pairsWith(t, root, tt, after)
			} else if err := root.Service().Disconnect(); err != nil {
				t.Fatal(err)
			}
			sdkSettle(tt)
			release()
			sdkWaitText(t, tt, c.said)
		})
	}

	// The computer answers while the phone has it, and the phone leaves it before the answer is said.
	t.Run("an answer that is said once the phone has left", func(t *testing.T) {
		fake := sdkDetailFake(t)
		twoPlaces(fake)
		fake.Fail["POST /api/tasks"] = sdkFailure{Status: http.StatusInternalServerError, Message: "boom"}
		root, tt := sdkActionsPage(t, fake)
		here := root.Service().Place()
		root.Do(func(ctx context.Context) error {
			_, err := root.Service().StartTaskAt(ctx, here, remote.TaskRequest{Operation: remote.RequestInstall, Sdk: "go", Version: "1.22.0"})
			return errors.Join(err, root.Service().Disconnect())
		}, "")
		sdkWaitText(t, tt, "fake: boom")
	})
}

// What was still to be sent to a computer that the phone has left, and what it refused of a choice of links, is named after it too.
func TestWhatWasStillToBeSaidOfAComputerThatThePhoneLeftIsNamedAfterIt(t *testing.T) {
	install := remote.TaskRequest{Operation: remote.RequestInstall, Sdk: "go", Version: "1.22.0"}
	for _, c := range []struct {
		name string
		pair bool
		say  func(root *Root, here app.Place)
		said string
	}{
		{"not sent, paired anew", true, func(root *Root, here app.Place) {
			root.Do(func(ctx context.Context) error {
				_, err := root.Service().StartTaskAt(ctx, here, install)
				return err
			}, "")
		}, "fake: " + leftUndone},
		{"not sent, disconnected", false, func(root *Root, here app.Place) {
			root.Do(func(ctx context.Context) error {
				_, err := root.Service().StartTaskAt(ctx, here, install)
				return err
			}, "")
		}, "fake: " + leftUndone},
		{"the write of an Undo, disconnected", false, func(root *Root, here app.Place) {
			subject := root.subjectAt(here, "the setting")
			root.Do(func(ctx context.Context) error {
				return root.writeFailed(subject, root.Service().PutConfigAt(ctx, here, "legacyVersionFile.enable", "true"))
			}, "")
		}, "fake: " + leftAs("the setting", undoUnread)},
		{"a link that was refused", false, func(root *Root, here app.Place) {
			root.refuse(linkRefusal{place: here, reason: "the name is taken"})
		}, "fake: the name is taken"},
		{"a link that was refused in a distribution", true, func(root *Root, here app.Place) {
			here.Environment = envUbuntu
			root.refuse(linkRefusal{place: here, reason: "the name is taken"})
		}, "fake · Ubuntu: the name is taken"},
	} {
		t.Run(c.name, func(t *testing.T) {
			after := newPairDesktop(t)
			fake := sdkDetailFake(t)
			twoPlaces(fake)
			root, tt := sdkActionsPage(t, fake)
			here := root.Service().Place()
			if c.pair {
				pairsWith(t, root, tt, after)
			} else if err := root.Service().Disconnect(); err != nil {
				t.Fatal(err)
			}
			sdkSettle(tt)
			c.say(root, here)
			sdkWaitText(t, tt, c.said)
		})
	}
}

// A file that is chosen once the phone shows another place is not uploaded, and says so, after the environment that the dialog
// was of, or after the computer once the phone has it no longer: the dialog has closed. Where the computer let the phone go
// meanwhile, it says that the computer does not accept it.
func TestAFileChosenForAnEnvironmentThatIsLeftSaysSo(t *testing.T) {
	for _, c := range []struct {
		name  string
		leave func(f *availComputer, root *Root) error
		said  string
	}{
		{"the distribution is shown", func(_ *availComputer, root *Root) error {
			root.Service().SelectEnvironment(envUbuntu)
			return nil
		}, "This computer: " + leftUndone},
		{"the phone disconnects", func(_ *availComputer, root *Root) error { return root.Service().Disconnect() }, "computer: " + leftUndone},
		{"the computer revokes the pairing", func(f *availComputer, root *Root) error {
			f.mu.Lock()
			f.refusals = map[string]availRefusal{"POST /api/quit": {status: http.StatusUnauthorized, body: `{"error":"not paired"}`}}
			f.mu.Unlock()
			if err := root.Service().Quit(context.Background()); app.KindOf(err) != app.KindUnpaired {
				return fmt.Errorf("the computer did not refuse the phone: %w", err)
			}
			return nil
		}, "computer: " + noticeTextBy(once, app.KindUnpaired)},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := availNewComputer(t)
			f.inventory = pluginRegistry()
			f.environments = withUbuntu()
			root := availRoot(t, f)
			path := pluginFile(t, "demo.lua", "-- a plugin\n")
			root.pickFile = func(context.Context) (string, error) { return path, c.leave(f, root) }
			tt := newTester(t, root, 480, 900)
			pluginOpenPage(t, root, tt)
			pluginOpenAddDialog(t, tt)
			if err := tt.Click("Choose a file"); err != nil {
				t.Fatalf("Click(Choose a file): %v", err)
			}
			tsWaitText(t, tt, c.said)
			if calls := f.recorded(); slices.ContainsFunc(calls, func(call availCall) bool { return call.Path == "/api/plugins" && call.Method == "POST" }) {
				t.Errorf("the file was uploaded: %+v", calls)
			}
		})
	}
}

// leftUndone is what the phone says of the rest of what a person asked for in an environment that the phone shows no longer.
const leftUndone = "Meanwhile you switched to another environment or computer, or disconnected, so the rest of this was left undone."

// withUbuntu lists the environments of a computer that has a distribution besides its own.
func withUbuntu() []remote.Environment {
	return []remote.Environment{
		{ID: remote.LocalEnvironment, Kind: remote.EnvironmentLocal, Running: true},
		{ID: envUbuntu, Kind: remote.EnvironmentWSL, Name: "Ubuntu", Running: true},
	}
}

// A batch of links that the person leaves half way asks the computer for no more of them, in neither environment, and says with
// what it had done that the rest was left undone, named after the environment that it was in.
func TestABatchOfLinksThatIsLeftStopsAndSaysSo(t *testing.T) {
	install := func(plugin string, added bool, version, path string) systemPick {
		return systemPick{plugin: plugin, added: added, install: remote.OutsideInstall{Version: version, Name: version, Path: path}}
	}
	node := install("nodejs", true, "22.12.0", "/home/u/.nvm/versions/node/v22.12.0")
	older := install("nodejs", true, "18.20.4", "/home/u/.nvm/versions/node/v18.20.4")
	python := install("python", false, "3.13.1", "/home/u/.pyenv/versions/3.13.1")
	ruby := install("ruby", false, "3.4.1", "/home/u/.rbenv/versions/3.4.1")
	showsUbuntu := func(root *Root) error {
		root.Service().SelectEnvironment(envUbuntu)
		return nil
	}
	// halfway has the computer take the links with ask, holding the first request, and the phone leave their place before the
	// computer answers it.
	halfway := func(t *testing.T, refused map[string]string, leave func(*Root) error, ask func(*Root, *ui.Tester)) (*pairDesktop, *Root, *ui.Tester) {
		t.Helper()
		fd := systemDesktopWith(t, outsideSystem())
		fd.environments = withUbuntu()
		fd.refused = refused
		release := fd.holdsTheFirstTask()
		root, tt := outsidePage(t, fd)
		ask(root, tt)
		pairWaitUntil(t, tt, "the first link", func() bool { return len(fd.tasksStarted()) == 1 })
		if err := leave(root); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		release()
		return fd, root, tt
	}
	asksOnce := func(t *testing.T, fd *pairDesktop, tt *ui.Tester) {
		t.Helper()
		settle(tt)
		if got := fd.tasksMadeFor(); len(got) != 1 || got[0] != "/api/tasks" {
			t.Errorf("the computer was asked for %q: one link of its own environment only", got)
		}
		if hasText(tt, "Link existing SDK") {
			t.Errorf("a dialog that links by hand opens in the environment that was not asked: %q", tt.Texts())
		}
	}

	t.Run("links of a plugin that is added", func(t *testing.T) {
		fd, root, tt := halfway(t, nil, showsUbuntu, func(root *Root, tt *ui.Tester) {
			press(t, root, tt, "", "Link all")
			press(t, root, tt, "", "Link")
		})
		const said = "1 link queued · " + leftUndone
		sdkWaitText(t, tt, "This computer: "+said)
		asksOnce(t, fd, tt)
		namedElsewhere(t, root, tt, said)
	})

	t.Run("the plugin that comes after the links", func(t *testing.T) {
		fd, _, tt := halfway(t, nil, showsUbuntu, func(root *Root, _ *ui.Tester) { root.linkPicks([]systemPick{node, python}, "phoneStatusQueued") })
		sdkWaitText(t, tt, "This computer: 1 link queued · "+leftUndone)
		asksOnce(t, fd, tt)
	})

	t.Run("links that a disconnection stops", func(t *testing.T) {
		disconnects := func(root *Root) error { return root.Service().Disconnect() }
		fd, _, tt := halfway(t, nil, disconnects, func(root *Root, _ *ui.Tester) {
			root.linkPicks([]systemPick{node, older}, "phoneStatusQueued")
		})
		sdkWaitText(t, tt, "127.0.0.1: 1 link queued · "+leftUndone)
		asksOnce(t, fd, tt)
	})

	t.Run("a link that was refused before", func(t *testing.T) {
		const reason = "22.12.0 is an alias of nodejs@22.12.0"
		fd, _, tt := halfway(t, map[string]string{node.install.Path: reason}, showsUbuntu, func(root *Root, _ *ui.Tester) {
			root.linkPicks([]systemPick{node, older}, "phoneStatusQueued")
		})
		sdkWaitText(t, tt, "This computer: "+reason+" · "+leftUndone)
		asksOnce(t, fd, tt)
	})

	t.Run("a plugin that was refused before", func(t *testing.T) {
		const reason = "Only plugins of the registry can be added from the browser with their SDKs."
		fd, _, tt := halfway(t, map[string]string{"python": reason}, showsUbuntu, func(root *Root, _ *ui.Tester) {
			root.linkPicks([]systemPick{python, ruby}, "phoneStatusQueued")
		})
		sdkWaitText(t, tt, "This computer: "+reason+" · "+leftUndone)
		asksOnce(t, fd, tt)
	})
}

// A batch whose links were all sent before the phone left their place says in one snack bar how many the computer queued and why
// it refused the rest: a second bar would take the place of the first.
func TestABatchOfLinksAnsweredElsewhereSaysInOneBarWhatWasQueuedAndRefused(t *testing.T) {
	install := func(version, path string) systemPick {
		return systemPick{plugin: "nodejs", added: true, install: remote.OutsideInstall{Version: version, Name: version, Path: path}}
	}
	node := install("22.12.0", "/home/u/.nvm/versions/node/v22.12.0")
	older := install("18.20.4", "/home/u/.nvm/versions/node/v18.20.4")
	const reason = "22.12.0 is an alias of nodejs@22.12.0"
	const said = "1 link queued · " + reason
	for _, c := range []struct {
		name, named string
		leave       func(*Root) error
	}{
		{"another environment", "This computer: ", func(root *Root) error {
			root.Service().SelectEnvironment(envUbuntu)
			return nil
		}},
		{"a disconnection", "127.0.0.1: ", func(root *Root) error { return root.Service().Disconnect() }},
	} {
		t.Run(c.name, func(t *testing.T) {
			fd := systemDesktopWith(t, outsideSystem())
			fd.environments = withUbuntu()
			fd.refused = map[string]string{node.install.Path: reason}
			release := fd.holdsTheTaskAfter(1)
			root, tt := outsidePage(t, fd)
			root.linkPicks([]systemPick{node, older}, "phoneStatusQueued")
			pairWaitUntil(t, tt, "the second link", func() bool { return len(fd.tasksStarted()) == 2 })
			if err := c.leave(root); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			release()
			sdkWaitText(t, tt, c.named+said)
			settle(tt)
			if hasText(tt, c.named+reason) {
				t.Errorf("the reason is said a second time: %q", tt.Texts())
			}
			if hasText(tt, "Link existing SDK") {
				t.Errorf("a dialog that links by hand opens where the link was not asked: %q", tt.Texts())
			}
		})
	}
}

// A link of a batch that the computer fails at is said in the bar that says what was queued before it, which would take the
// place of a bar of the failure's own.
func TestABatchOfLinksThatFailsHalfWaySaysSoWithWhatWasQueued(t *testing.T) {
	install := func(version, path string) systemPick {
		return systemPick{plugin: "nodejs", added: true, install: remote.OutsideInstall{Version: version, Name: version, Path: path}}
	}
	node := install("22.12.0", "/home/u/.nvm/versions/node/v22.12.0")
	older := install("18.20.4", "/home/u/.nvm/versions/node/v18.20.4")
	const said = "1 link queued · the disk is full"
	for _, c := range []struct {
		name, named string
		shows       string
	}{
		{"where it was asked", "", remote.LocalEnvironment},
		{"once another environment is shown", "This computer: ", envUbuntu},
	} {
		t.Run(c.name, func(t *testing.T) {
			fd := systemDesktopWith(t, outsideSystem())
			fd.environments = withUbuntu()
			fd.broken = map[string]string{older.install.Path: "the disk is full"}
			release := fd.holdsTheTaskAfter(1)
			root, tt := outsidePage(t, fd)
			root.linkPicks([]systemPick{node, older}, "phoneStatusQueued")
			pairWaitUntil(t, tt, "the second link", func() bool { return len(fd.tasksStarted()) == 2 })
			root.Service().SelectEnvironment(c.shows)
			settle(tt)
			release()
			sdkWaitText(t, tt, c.named+said)
			settle(tt)
			for _, other := range []string{"Queued", "the disk is full", c.named + "the disk is full"} {
				if hasText(tt, other) {
					t.Errorf("more than one bar is shown, with %q: %q", other, tt.Texts())
				}
			}
		})
	}
}

// A link that waits for the person to choose its name is not asked about once the phone shows another environment, which is said
// of it, and not about the one where it was chosen as the phone comes back.
func TestALinkThatWaitsForANameAsTheEnvironmentIsLeftSaysSo(t *testing.T) {
	fd := systemDesktopWith(t, outsideSystem())
	fd.environments = withUbuntu()
	root, tt := outsidePage(t, fd)
	unnamed := func(path string) systemPick {
		return systemPick{plugin: "nodejs", added: true, install: remote.OutsideInstall{Version: "22.12.0", Path: path}}
	}
	root.linkPicks([]systemPick{unnamed("/opt/node-a"), unnamed("/opt/node-b")}, "phoneStatusQueued")
	root.refuse(linkRefusal{place: root.Service().Place(), pick: unnamed("/opt/node-c"), reason: "the name is taken"})
	root.Service().SelectEnvironment(envUbuntu)
	// One snack bar says both: another would take its place.
	sdkWaitText(t, tt, "This computer: the name is taken · "+leftUndone)
	if hasText(tt, "Link existing SDK") {
		t.Errorf("the dialog that links by hand opens in the distribution: %q", tt.Texts())
	}
	root.Service().SelectEnvironment(remote.LocalEnvironment)
	settle(tt)
	settle(tt)
	if hasText(tt, "Link existing SDK") {
		t.Errorf("a link that was said to be left undone is asked about later: %q", tt.Texts())
	}
	if got := fd.tasksStarted(); len(got) != 0 {
		t.Errorf("the computer was asked for %+v", got)
	}
}

// What was not sent because the phone had left its environment is said with the name of that environment, whatever asked for it.
func TestWhatWasNotSentToAnEnvironmentThatWasLeftIsNamedAfterIt(t *testing.T) {
	fake := sdkDetailFake(t)
	twoPlaces(fake)
	root, tt := sdkActionsPage(t, fake)
	here := root.Service().Place()
	root.Service().SelectEnvironment(envUbuntu)
	sdkSettle(tt)
	root.Do(func(ctx context.Context) error {
		_, err := root.Service().StartTaskAt(ctx, here, remote.TaskRequest{Operation: remote.RequestInstall, Sdk: "go", Version: "1.22.0"})
		return err
	}, "")
	sdkWaitText(t, tt, "This computer: "+leftUndone)
	namedElsewhere(t, root, tt, leftUndone)
	if got := fake.Requests("POST", "/api/tasks"); len(got) != 0 {
		t.Errorf("the computer was asked: %+v", got)
	}
}

// What the computer refuses once the phone shows another environment than the one it was asked of says which one that was,
// whatever asked for it: a switch of the settings of vfox or of a variable of a plugin, or an installation from a project.
func TestWhatIsRefusedOnceItsEnvironmentIsLeftIsNamedAfterIt(t *testing.T) {
	for _, c := range []struct {
		name, path, method string
		ask                func(root *Root)
	}{
		{"a switch of a variable of a plugin", "/api/sdks/go/variables", http.MethodPut, func(root *Root) {
			root.sdkChangeVariable(root.env, "go", remote.Variable{Key: "GO_MIRROR"}, "https://mirror")
		}},
		{"a tool of a project installed with one press", "/api/tasks", http.MethodPost, func(root *Root) {
			root.installTool(pages.Tool{Sdk: "golang", Required: "1.28.1"})
		}},
		{"what a project misses", "/api/projects/install", http.MethodPost, func(root *Root) {
			root.installProject(remote.Project{Path: "/work/app", Tools: []remote.ProjectTool{{Sdk: "golang", Required: "1.28.1"}}}, "")
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			fake := sdkDetailFake(t)
			twoPlaces(fake)
			fake.Fail[c.method+" "+c.path] = sdkFailure{Status: http.StatusBadRequest, Message: "boom"}
			release := fake.HoldRequest(c.method, c.path)
			root, tt := sdkActionsPage(t, fake)
			c.ask(root)
			sdkWait(t, tt, "the computer is not asked", func() bool { return len(fake.Requests(c.method, c.path)) == 1 })
			root.Service().SelectEnvironment(envUbuntu)
			release()
			sdkWaitText(t, tt, "This computer: boom")
			namedElsewhere(t, root, tt, "boom")
		})
	}

	t.Run("a switch of the settings of vfox", func(t *testing.T) {
		f := tsNewFake(t)
		f.environments = withUbuntu()
		root, tt := configWindow(t, f, remote.ConfigEntry{Key: "proxy.enable", Value: "false"})
		f.mu.Lock()
		f.configRefused = "the computer does not take it"
		f.mu.Unlock()
		arrived, release := f.tsHoldReply(t, http.MethodPut, "/api/config", nil)
		root.settingsAsk(ui.NewSignal(asked[string]{}), "proxy.enable", "false", "true")
		tsWaitUntil(t, tt, "the computer to handle the change", func() bool { return closed(arrived) })
		root.Service().SelectEnvironment(envUbuntu)
		tsSettle(tt)
		release()
		tsWaitText(t, tt, "This computer: the computer does not take it")
	})
}

// What told how the tasks of a computer ended goes once the phone has that computer no longer, as when it is paired with another
// one, whose tasks its View would show instead: that of a failure would stay until it was dismissed. What an Undo could not take
// back there stays.
func TestWhatToldOfTheTasksOfAComputerThatThePhoneLeftGoes(t *testing.T) {
	ended := []remote.Task{
		{ID: 1, Operation: remote.OperationInstall, Sdk: "go", Version: "1.22.0", Status: remote.TaskFailed, ErrorMessage: "disk full"},
		{ID: 2, Operation: remote.OperationInstall, Sdk: "nodejs", Version: "22.21.0", Status: remote.TaskSucceeded},
	}
	running := slices.Clone(ended)
	for i := range running {
		running[i].Status, running[i].ErrorMessage = remote.TaskRunning, ""
	}
	listed := func(t *testing.T, tasks []remote.Task) string {
		t.Helper()
		data, err := json.Marshal(tasks)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	for _, c := range []struct {
		name  string
		leave func(t *testing.T, root *Root, tt *ui.Tester, before, after *pairDesktop)
	}{
		{"paired with another computer", func(t *testing.T, root *Root, tt *ui.Tester, _, after *pairDesktop) {
			root.OpenURL(after.deepLink())
			pairWaitFor(t, tt, "Trust and pair")
			press(t, root, tt, "", "Trust and pair")
			pairWaitUntil(t, tt, "the pairing with the new computer", func() bool {
				return root.Service().Status().Server.Base == after.server.URL
			})
		}},
		{"disconnected", func(t *testing.T, root *Root, _ *ui.Tester, _, _ *pairDesktop) {
			if err := root.Service().Disconnect(); err != nil {
				t.Fatal(err)
			}
		}},
		{"no longer accepted", func(t *testing.T, root *Root, tt *ui.Tester, before, _ *pairDesktop) {
			before.mu.Lock()
			before.inventoryStatus = http.StatusUnauthorized
			before.mu.Unlock()
			root.Service().Refresh()
			pairWaitUntil(t, tt, "the end of the session", func() bool { return root.Service().Status().Session == app.NeedsPairing })
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			// Both computers are made before the phone connects to one, so that the test closes them after it has let go of them.
			before, after := newPairDesktop(t), newPairDesktop(t)
			before.taskList = listed(t, running)
			root := pairSavedRoot(t, before.server.URL, before.certificate, true)
			pairStartService(t, root)
			tt := newTester(t, root, 480, 900)
			pairWaitUntil(t, tt, "the tasks", func() bool {
				tasks := root.tasks.Peek()
				return tasks.Loaded && len(tasks.Tasks) == len(running)
			})
			before.mu.Lock()
			before.taskList = listed(t, ended)
			before.mu.Unlock()
			before.events <- [2]string{remote.EventTask, "{}"}
			told := []string{taskInfoBy(once, ended[0]).Ended(once), taskInfoBy(once, ended[1]).Ended(once)}
			for _, text := range told {
				pairWaitFor(t, tt, text)
			}
			root.sayLeft(root.subjectOf("go"), once("undoChangedSince"))
			left := once("undoAbout", "name", "go", "reason", once("undoChangedSince"))
			pairWaitFor(t, tt, left)

			c.leave(t, root, tt, before, after)
			settle(tt)

			// Whatever stands before the words, such as the name of an environment.
			shows := func(text string) bool {
				return slices.ContainsFunc(tt.Texts(), func(shown string) bool { return strings.Contains(shown, text) })
			}
			for _, text := range told {
				if shows(text) {
					t.Errorf("%q stays once the phone has left the computer: %q", text, tt.Texts())
				}
			}
			// The computer has one environment, which was not named while the phone had it.
			if said := "127.0.0.1: " + left; !sdkHasText(tt, said) {
				t.Errorf("no snack bar says %q: the frame shows %q", said, tt.Texts())
			}
		})
	}
}

// What an Undo left on a computer that the phone has left is named after that computer, by the name under which the phone paired
// it, and after the environment where it was another than the computer's own: the name of the environment alone would be taken
// for one of the computer that the phone has now. That goes for what was shown before the phone left it, and for what is said after.
func TestWhatAnUndoLeftOnAComputerThatThePhoneLeftIsNamedAfterIt(t *testing.T) {
	for _, c := range []struct {
		name  string
		leave func(t *testing.T, root *Root, tt *ui.Tester, fake *sdkFake, after *pairDesktop)
	}{
		{"paired with another computer", func(t *testing.T, root *Root, tt *ui.Tester, _ *sdkFake, after *pairDesktop) {
			root.OpenURL(after.deepLink())
			pairWaitFor(t, tt, "Trust and pair")
			press(t, root, tt, "", "Trust and pair")
			pairWaitUntil(t, tt, "the pairing with the new computer", func() bool {
				return root.Service().Status().Server.Base == after.server.URL
			})
		}},
		{"disconnected", func(t *testing.T, root *Root, _ *ui.Tester, _ *sdkFake, _ *pairDesktop) {
			if err := root.Service().Disconnect(); err != nil {
				t.Fatal(err)
			}
		}},
		{"no longer accepted", func(t *testing.T, root *Root, tt *ui.Tester, fake *sdkFake, _ *pairDesktop) {
			fake.mu.Lock()
			fake.Fail["GET /api/inventory"] = sdkFailure{Status: http.StatusUnauthorized}
			fake.mu.Unlock()
			root.Service().Refresh()
			sdkWait(t, tt, "the session does not end", func() bool { return root.Service().Status().Session == app.NeedsPairing })
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			// Made before the phone connects to a computer, so that the test closes it after the phone has let go of it.
			after := newPairDesktop(t)
			fake := sdkDetailFake(t)
			twoPlaces(fake)
			root, tt := sdkActionsPage(t, fake)
			kept := once("undoChangedSince")
			ubuntu := app.Place{Computer: root.Service().Place().Computer, Environment: envUbuntu}
			later := root.subjectOf("java")
			root.sayLeft(root.subjectOf("go"), kept)
			root.sayLeft(root.subjectAt(ubuntu, "nodejs"), kept)
			sdkWaitText(t, tt, leftAs("go", kept))
			sdkWaitText(t, tt, "Ubuntu: "+leftAs("nodejs", kept))

			c.leave(t, root, tt, fake, after)
			root.sayLeft(later, kept)
			sdkSettle(tt)

			for _, said := range []string{
				"fake: " + leftAs("go", kept), "fake · Ubuntu: " + leftAs("nodejs", kept), "fake: " + leftAs("java", kept),
			} {
				if !sdkHasText(tt, said) {
					t.Errorf("no snack bar says %q; the frame shows %q", said, tt.Texts())
				}
			}
		})
	}
}

// What is said of the computer's own environment while that is all that the computer lists names it all the same once the phone
// shows another one, as one that the computer has found since.
func TestWhatIsSaidOfTheOnlyEnvironmentIsNamedOnceAnotherShows(t *testing.T) {
	fake := sdkDetailFake(t)
	fake.Environments = &remote.Environments{Environments: withUbuntu()[:1]}
	root, tt := sdkActionsPage(t, fake)
	versionMenu(t, root, tt, "1.22.0")
	if err := tt.Click("Stop using"); err != nil {
		t.Fatalf("Click(Stop using): %v", err)
	}
	acted(t, tt, fake, func() {
		finished(fake)
		goGone(fake)
	})
	const offered = "go has no global version now"
	sdkWaitText(t, tt, offered)
	left := leftAs("go", once("undoChangedSince"))
	root.sayLeft(root.subjectOf("go"), once("undoChangedSince"))
	sdkWaitText(t, tt, left)

	fake.mu.Lock()
	twoPlaces(fake)
	fake.mu.Unlock()
	fake.events <- [2]string{remote.EventEnvironments, "{}"}
	sdkWait(t, tt, "the distribution is not listed", func() bool {
		list, _ := root.Service().Environments().Value()
		return len(list.Environments) == 2
	})
	root.Service().SelectEnvironment(envUbuntu)
	sdkSettle(tt)
	for _, said := range []string{"This computer: " + offered, "This computer: " + left} {
		if !sdkHasText(tt, said) {
			t.Errorf("no snack bar says %q; the frame shows %q", said, tt.Texts())
		}
	}
}

// How a task of the computer's own environment ended names it while the phone still shows another one that the computer lists no
// longer, as while the computer looks for its environments again.
func TestATaskThatEndsWhileTheShownEnvironmentIsNotListedNamesItsOwn(t *testing.T) {
	fake := sdkDetailFake(t)
	twoPlaces(fake)
	task := remote.Task{ID: 1, Operation: remote.OperationInstall, Sdk: "go", Version: "1.22.0", Status: remote.TaskRunning}
	fake.Tasks = []remote.Task{task}
	root, tt := sdkActionsPage(t, fake)
	sdkWait(t, tt, "the task is not listed", func() bool { return len(root.tasks.Peek().Tasks) == 1 })
	root.Service().SelectEnvironment(envUbuntu)
	sdkSettle(tt)
	fake.mu.Lock()
	fake.Environments = &remote.Environments{Environments: withUbuntu()[:1], Discovering: true}
	fake.mu.Unlock()
	fake.events <- [2]string{remote.EventEnvironments, "{}"}
	sdkWait(t, tt, "the distribution is still listed", func() bool {
		list, _ := root.Service().Environments().Value()
		return len(list.Environments) == 1
	})
	if got := root.Service().Selected(); got != envUbuntu {
		t.Fatalf("the phone shows %q, not the distribution that went", got)
	}
	task.Status = remote.TaskSucceeded
	fake.mu.Lock()
	fake.Tasks = []remote.Task{task}
	fake.mu.Unlock()
	fake.events <- [2]string{remote.EventTask, "{}"}
	info := taskInfoBy(once, task)
	info.Place = once("environmentLocal")
	sdkWaitText(t, tt, info.Ended(once))
}

// What says that an Undo of a clearing put nothing back names the computer of the clearing once the phone has left it, also where
// that one answers then: the clearing is of none of its environments, which are not named.
func TestUndoOfAClearingOfAComputerThatThePhoneLeftNamesIt(t *testing.T) {
	f := tsNewFake(t)
	f.tsSetTasks(tsTask(1, "install", "nodejs", "24.11.0", remote.TaskSucceeded))
	root, tt := tasksWindow(t, f)
	tsWaitText(t, tt, "Done")
	tsWaitInventory(t, root, tt)
	if err := tt.Click("Clear finished"); err != nil {
		t.Fatalf("Click(Clear finished): %v", err)
	}
	tsWaitText(t, tt, "1 task cleared")
	f.mu.Lock()
	f.clearing++
	f.mu.Unlock()
	arrived, release := f.tsHoldReply(t, http.MethodPost, "/api/tasks/finished/restore", nil)
	if err := tt.Click("Undo"); err != nil {
		t.Fatalf("Click(Undo): %v", err)
	}
	tsWaitUntil(t, tt, "the answer to be held", func() bool { return closed(arrived) })
	if err := root.Service().Disconnect(); err != nil {
		t.Fatal(err)
	}
	tsSettle(tt)
	release()
	tsWaitText(t, tt, "desktop: The tasks were cleared again since, so they could not be put back.")
}

// A link that still waited for the person to choose its name as the computer let the phone go is not said to have been left by the
// person.
func TestALinkThatStillWaitedAsThePairingWasRevokedSaysSo(t *testing.T) {
	fake := sdkDetailFake(t)
	root, tt := sdkActionsPage(t, fake)
	here := root.Service().Place()
	fake.mu.Lock()
	fake.Fail["POST /api/quit"] = sdkFailure{Status: http.StatusUnauthorized}
	fake.mu.Unlock()
	if err := root.Service().Quit(t.Context()); app.KindOf(err) != app.KindUnpaired {
		t.Fatalf("the computer did not refuse the phone: %v", err)
	}
	sdkSettle(tt)
	root.refuse(linkRefusal{place: here, pick: systemPick{plugin: "go", install: remote.OutsideInstall{Name: "1.22.0", Path: "/usr/local/go"}}})
	sdkWaitText(t, tt, "fake: "+noticeTextBy(once, app.KindUnpaired))
}

// Why an SSH host could not be connected to, which the computer says once the phone has left it, names that computer: the phone
// has another one by then, or none, and a host of the same name there would be taken for it.
func TestAFailedSSHConnectionOfAComputerThatThePhoneLeftNamesIt(t *testing.T) {
	const said = "127.0.0.1: Cannot connect to Build box: Connection failed"
	for _, c := range []struct {
		name  string
		leave func(t *testing.T, root *Root, tt *ui.Tester, after *pairDesktop)
	}{
		{"disconnected", func(t *testing.T, root *Root, _ *ui.Tester, _ *pairDesktop) {
			if err := root.Service().Disconnect(); err != nil {
				t.Fatal(err)
			}
		}},
		{"on the host of the same name of another computer", func(t *testing.T, root *Root, tt *ui.Tester, after *pairDesktop) {
			pairsWith(t, root, tt, after)
			pairWaitFor(t, tt, "go")
			chooseEnvironment(t, tt, "Build box")
			pairWaitUntil(t, tt, "the host of the new computer", func() bool { return root.Service().Selected() == envBuild })
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			// Made before the phone connects to a computer, so that the test closes it after the phone has let go of it.
			after := newPairDesktop(t).withSSHHosts()
			fd := newPairDesktop(t).withSSHHosts()
			fd.holdStart, fd.startHeld = make(chan struct{}), make(chan struct{}, 1)
			root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
			pairStartService(t, root)
			tt := newTester(t, root, 480, 900)
			pairWaitUntil(t, tt, "the connection", func() bool { return root.Service().Status().Session == app.Paired })
			pairWaitFor(t, tt, "go")
			envClick(t, tt, i18n.TextIn(i18n.English, "environmentSwitch"))
			pairWaitFor(t, tt, "Build box")
			// The first host of the dialog is the one that the computer cannot reach.
			envClick(t, tt, "Connect")
			pairWaitUntil(t, tt, "the request to connect", func() bool { return len(fd.startHeld) == 1 })
			c.leave(t, root, tt, after)
			settle(tt)
			close(fd.holdStart)
			pairWaitFor(t, tt, said)
		})
	}
}

// What says that a computer did what was asked of it, said once the phone has left that computer, names the computer, and the
// environment where that was another than its own: it would pass for what was done on the computer that the phone has then.
func TestWhatSaysThatSomethingWasDoneOnAComputerThatThePhoneLeftNamesIt(t *testing.T) {
	english := func(key string, pairs ...any) string { return i18n.TextIn(i18n.English, key, pairs...) }
	variable := remote.Variable{Key: "GO_MIRROR", Label: remote.Text{EN: "Mirror"}, Kind: remote.VariableText, Value: "https://mirror"}
	finding := remote.DoctorFinding{ID: "sdk.drift", Sdk: "go", Rule: "sdk.drift:go"}
	project := remote.Project{Path: "/work/app", Tools: []remote.ProjectTool{{Sdk: "golang", Required: "1.28.1"}}}
	saved, copied := english("settingsSaved"), english("phoneCopied")
	for _, c := range []struct {
		name, method, path string
		ask                func(t *testing.T, root *Root, tt *ui.Tester)
		said               func() string
	}{
		{"a task that is queued", http.MethodPost, "/tasks", func(_ *testing.T, root *Root, _ *ui.Tester) {
			root.queueTask(remote.TaskRequest{Operation: remote.RequestInstall, Sdk: "go", Version: "1.22.0"})
		}, func() string { return english("phoneStatusQueued") }},
		{"what a project misses", http.MethodPost, "/projects/install", func(_ *testing.T, root *Root, _ *ui.Tester) {
			root.installProject(project, "phoneStatusQueued")
		}, func() string { return english("phoneStatusQueued") }},
		{"a link that is queued", http.MethodPost, "/tasks", func(_ *testing.T, root *Root, _ *ui.Tester) {
			root.linkPicks([]systemPick{{plugin: "go", added: true, install: remote.OutsideInstall{
				Name: "1.22.0-system", Path: "/usr/local/go",
			}}}, "phoneStatusQueued")
		}, func() string { return english("phoneStatusQueued") }},
		{"a plugin that is added to link", http.MethodPost, "/tasks", func(_ *testing.T, root *Root, _ *ui.Tester) {
			root.linkPicks([]systemPick{{plugin: "python", install: remote.OutsideInstall{
				Version: "3.12.0", Path: "/usr/local/python",
			}}}, "phoneStatusQueued")
		}, func() string { return english("systemAdding", "name", "python") }},
		{"a switch of a variable", http.MethodPut, "/sdks/go/variables", func(_ *testing.T, root *Root, _ *ui.Tester) {
			root.sdkChangeVariable(root.env, "go", variable, "https://other")
		}, func() string { return saved }},
		{"the dialog of a variable", http.MethodPut, "/sdks/go/variables", func(t *testing.T, root *Root, tt *ui.Tester) {
			root.sdkOpenVariable("go", variable)
			sdkSettle(tt)
			pressDialog(t, root, tt, english("actionSave"))
		}, func() string { return saved }},
		{"the dialog of a setting of vfox", http.MethodPut, "/config", func(t *testing.T, root *Root, tt *ui.Tester) {
			root.settingsEditConfig(kit.Ctx{Env: root.env}, "proxy.url", "http://proxy.example")
			sdkSettle(tt)
			pressDialog(t, root, tt, english("actionSave"))
		}, func() string { return saved }},
		{"the dialog of the mirror of GitHub", http.MethodPut, "/config", func(t *testing.T, root *Root, tt *ui.Tester) {
			root.settingsAskGithub("")
			sdkSettle(tt)
			if err := tt.Click(githubMirrorPreset); err != nil {
				t.Fatal(err)
			}
			sdkSettle(tt)
			pressDialog(t, root, tt, english("actionSave"))
			// The question about the mirror is asked over the dialog: its button is the last of the two that agree to it.
			var agree *kit.Node
			for _, n := range nodes(root, tt) {
				if n.Role == kit.RoleButton && n.Name == english("actionSave") && n.Modal && n.Enabled && n.Visible() {
					agree = n
				}
			}
			if agree == nil {
				t.Fatalf("nothing asks about the mirror; the frame shows %q", tt.Texts())
			}
			clickNode(t, tt, agree)
		}, func() string { return saved }},
		{"the folder of a version that is copied", http.MethodGet, "/sdks/go/path", func(_ *testing.T, root *Root, _ *ui.Tester) {
			root.sdkCopyPath("go", "1.22.0")
		}, func() string { return copied }},
		{"the include folder that is copied", http.MethodGet, "/sdks/go/directories", func(_ *testing.T, root *Root, _ *ui.Tester) {
			root.sdkCopyDirectory("go", "1.22.0", false)
		}, func() string { return copied }},
		{"a finding that is ignored no longer", http.MethodDelete, "/doctor/ignore", func(_ *testing.T, root *Root, _ *ui.Tester) {
			root.stopIgnoring(finding)
		}, func() string {
			return english("findingRestored", "title", pages.FindingTitle(once, vfoxFinding(finding)))
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			fake := sdkDetailFake(t)
			twoPlaces(fake)
			fake.Mirrors = envUbuntu
			fake.Paths["go@1.22.0"] = "/home/u/go"
			fake.Directories["go@1.22.0"] = remote.Directories{Include: "/home/u/go/include"}
			fake.Projects = &remote.Projects{Projects: []remote.Project{project}}
			path := "/api/environments/" + envUbuntu + c.path
			release := fake.HoldRequest(c.method, path)
			root, tt := sdkActionsPage(t, fake)
			root.Service().SelectEnvironment(envUbuntu)
			sdkSettle(tt)
			c.ask(t, root, tt)
			sdkWait(t, tt, "the computer is not asked", func() bool { return len(fake.Requests(c.method, path)) == 1 })
			if err := root.Service().Disconnect(); err != nil {
				t.Fatal(err)
			}
			sdkSettle(tt)
			release()
			sdkWaitText(t, tt, "fake · Ubuntu: "+c.said())
		})
	}

	// A phone that only shows another environment of the computer hears that it was done without a name.
	t.Run("a link that arrives as another environment is shown", func(t *testing.T) {
		fake := sdkDetailFake(t)
		twoPlaces(fake)
		fake.Mirrors = envUbuntu
		path := "/api/environments/" + envUbuntu + "/tasks"
		release := fake.HoldRequest(http.MethodPost, path)
		root, tt := sdkActionsPage(t, fake)
		root.Service().SelectEnvironment(envUbuntu)
		sdkSettle(tt)
		root.linkPicks([]systemPick{{plugin: "python", install: remote.OutsideInstall{
			Version: "3.12.0", Path: "/usr/local/python",
		}}}, "phoneStatusQueued")
		sdkWait(t, tt, "the computer is not asked", func() bool { return len(fake.Requests(http.MethodPost, path)) == 1 })
		root.Service().SelectEnvironment(remote.LocalEnvironment)
		sdkSettle(tt)
		release()
		sdkWaitText(t, tt, english("systemAdding", "name", "python"))
	})

	// One that is still shown as the phone leaves is named then, and not before, whichever environment is shown.
	t.Run("one that is shown as the phone leaves", func(t *testing.T) {
		fake := sdkDetailFake(t)
		twoPlaces(fake)
		fake.Mirrors = envUbuntu
		root, tt := sdkActionsPage(t, fake)
		root.Service().SelectEnvironment(envUbuntu)
		sdkSettle(tt)
		root.queueTask(remote.TaskRequest{Operation: remote.RequestInstall, Sdk: "go", Version: "1.22.0"})
		queued := english("phoneStatusQueued")
		sdkWaitText(t, tt, queued)
		root.Service().SelectEnvironment(remote.LocalEnvironment)
		tt.Frame()
		tt.Frame()
		// The task dock says the same words, so that the name is looked for too.
		if !sdkHasText(tt, queued) || sdkHasText(tt, "Ubuntu: "+queued) {
			t.Errorf("on the computer that did it the message is named: the frame shows %q", tt.Texts())
		}
		if err := root.Service().Disconnect(); err != nil {
			t.Fatal(err)
		}
		sdkWaitText(t, tt, "fake · Ubuntu: "+queued)
	})

	// What was asked of the computer itself names it alone, whichever environment the phone showed.
	for _, c := range []struct {
		name, method, path string
		ask                func(t *testing.T, root *Root, tt *ui.Tester)
		said               string
	}{
		// The language is set through the environment that is shown, and is the computer's all the same.
		{"the language of the application", http.MethodPut, "/api/environments/" + envUbuntu + "/settings", func(_ *testing.T, root *Root, _ *ui.Tester) {
			root.settingsPutLanguage(remote.LanguageEnglish, func(uint64, error) {})
		}, saved},
		{"quitting", http.MethodPost, "/api/quit", func(_ *testing.T, root *Root, _ *ui.Tester) {
			root.settingsQuit()
		}, english("phoneWebQuitting")},
		{"a device that is revoked", http.MethodDelete, "/api/devices/aaaa", func(t *testing.T, root *Root, tt *ui.Tester) {
			settingsScrollTo(t, tt, "Paired devices")
			if err := tt.Click("Revoke: Browser · Firefox"); err != nil {
				t.Fatalf("Click(Revoke Firefox): %v; the frame shows %q", err, tt.Texts())
			}
			settle(tt)
			pressDialog(t, root, tt, "Revoke")
		}, english("phoneDeviceRevoked", "device", "Browser · Firefox")},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := settingsServer(t)
			f.environments, f.devices = withUbuntu(), pairedDevices()
			arrived, release := f.tsHoldReply(t, c.method, c.path, nil)
			root, tt := settingsWindow(t, f)
			settingsWaitSections(t, tt)
			root.Service().SelectEnvironment(envUbuntu)
			tsSettle(tt)
			c.ask(t, root, tt)
			tsWaitUntil(t, tt, "the computer to handle the request", func() bool { return closed(arrived) })
			if err := root.Service().Disconnect(); err != nil {
				t.Fatal(err)
			}
			tsSettle(tt)
			release()
			tsWaitText(t, tt, "desktop: "+c.said)
		})
	}
}
