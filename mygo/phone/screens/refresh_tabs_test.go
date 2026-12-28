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

// The four tabs let a finger pull their list down to read what they show again (docs/en/dev/design-system.md#phone-app): the overview, the
// projects, the toolchain and the settings. A window of a test has no overscroll to pull with (refresh_test.go), so the tests take the pull
// that each tab made (pullsMade) and have it do what a pull far enough does: the tab asks the computer for what it shows, as the button of
// its title does where it has one, and the indicator spins for as long as that is being read.

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// tabPulls shows the tab of a computer with ten projects and a few plugins, and returns the pulls that it made, the computer and the window.
func tabPulls(t *testing.T, tab app.Tab, wait func(t *testing.T, tt *ui.Tester)) ([]*pull, *sdkFake, *ui.Tester) {
	t.Helper()
	return tabPullsOf(t, tenProjectsFake(t), tab, wait)
}

// tabPullsOf is tabPulls for the computer that the test made.
func tabPullsOf(t *testing.T, fake *sdkFake, tab app.Tab, wait func(t *testing.T, tt *ui.Tester)) ([]*pull, *sdkFake, *ui.Tester) {
	t.Helper()
	return tabPullsAt(t, fake, tab, 1, wait)
}

// tabPullsAt is tabPullsOf with the text of the window at a size of its own.
func tabPullsAt(t *testing.T, fake *sdkFake, tab app.Tab, textScale float32, wait func(t *testing.T, tt *ui.Tester)) ([]*pull, *sdkFake, *ui.Tester) {
	t.Helper()
	var made []*pull
	pullsMade = func(p *pull) { made = append(made, p) }
	t.Cleanup(func() { pullsMade = nil })
	root := sdkRoot(t, fake)
	root.App().SelectTab(tab)
	tt := newTesterWith(t, root, 480, 900, ui.TesterOptions{Preferences: ui.Preferences{TextScale: textScale}})
	wait(t, tt)
	sdkSettle(tt)
	if len(made) != 1 {
		t.Fatalf("the tab made %d pulls, want one", len(made))
	}
	return made, fake, tt
}

// requestsOf counts the requests of the computer to a path that starts with prefix.
func requestsOf(fake *sdkFake, prefix string) int { return len(fake.Requests("GET", prefix)) }

// waitRequests draws frames until the computer got more requests of the path than before, and fails after a few seconds.
func waitRequests(t *testing.T, tt *ui.Tester, fake *sdkFake, prefix string, before int) {
	t.Helper()
	sdkWait(t, tt, "the computer did not get a new request for "+prefix, func() bool { return requestsOf(fake, prefix) > before })
}

// holdPath makes the computer wait with the answer to GET path until the function that it returns is called, as the time that it takes to
// read what the path says (sdkFake.Hold does it for the inventory). The requests that came before are answered.
func holdPath(fake *sdkFake, path string) (release func()) {
	gate := make(chan struct{})
	inner := fake.server.Config.Handler
	fake.server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == path {
			<-gate
		}
		inner.ServeHTTP(w, r)
	})
	var once sync.Once
	return func() { once.Do(func() { close(gate) }) }
}

func TestAPullOfTheProjectsReadsThemAgainAndSpinsWhileTheyAreRead(t *testing.T) {
	made, fake, tt := tabPulls(t, app.TabProjects, func(t *testing.T, tt *ui.Tester) { untilShown(t, tt, "alpha") })
	before := requestsOf(fake, "/api/projects?refresh=true")
	release := holdPath(fake, "/api/projects")
	t.Cleanup(release)
	pullFarEnough(made[0], tt)
	// The computer is being asked, and has not answered: the projects are being read.
	sdkWait(t, tt, "the projects are not being read", func() bool { return ui.Untrack(made[0].busy) })
	tt.Advance(3 * refreshHold)
	if !made[0].refreshing.Peek() {
		t.Error("the indicator went while the projects were still being read")
	}
	// The projects were read; the indicator goes with them.
	release()
	sdkWait(t, tt, "the indicator is still spinning", func() bool {
		tt.Advance(100 * time.Millisecond)
		return !made[0].refreshing.Peek()
	})
	if got := requestsOf(fake, "/api/projects?refresh=true"); got <= before {
		t.Errorf("the computer got %d requests to read the projects anew, had %d before the pull", got, before)
	}
}

// A page that covers a tab keeps it, hidden, where a sync passes by what only hidden pages read, but for a copy that says that it loads,
// which it follows to the end of the load (source.sync): the indicator of a pull of the tab is let go there too, and does not spin, asking
// the window for frames, until the tab shows again. The page that covers the projects here is the list of the tasks, which reads none of
// them: a page that reads them, as that of a project, has the sync follow them as it follows anything that shows.
func TestTheIndicatorOfAPullOfATabThatAPageCoversGoesOnceTheTabHasLoaded(t *testing.T) {
	var made []*pull
	pullsMade = func(p *pull) { made = append(made, p) }
	t.Cleanup(func() { pullsMade = nil })
	fake := tenProjectsFake(t)
	root := sdkRoot(t, fake)
	root.App().SelectTab(app.TabProjects)
	tt := sdkWindow(t, root)
	untilShown(t, tt, "alpha")
	sdkSettle(tt)
	if len(made) != 1 {
		t.Fatalf("the tab made %d pulls, want one", len(made))
	}
	release := holdPath(fake, "/api/projects")
	t.Cleanup(release)
	pullFarEnough(made[0], tt)
	sdkWait(t, tt, "the projects are not being read", func() bool { return ui.Untrack(made[0].busy) })
	root.App().Push(app.Page{Kind: app.PageTasks})
	tt.Advance(3 * refreshHold)
	if !made[0].refreshing.Peek() {
		t.Fatal("the indicator went while the projects were still being read")
	}
	release()
	sdkWait(t, tt, "the indicator still spins on the tab that a page covers", func() bool {
		tt.Advance(100 * time.Millisecond)
		return !made[0].refreshing.Peek()
	})
}

func TestAPullOfTheToolchainReadsThePluginsAgainAndSpinsWhileTheyAreRead(t *testing.T) {
	made, fake, tt := tabPulls(t, app.TabToolchain, func(t *testing.T, tt *ui.Tester) { sdkWaitText(t, tt, "nodejs") })
	before := requestsOf(fake, "/api/inventory?refresh=")
	// The computer answers the inventory when it is let, which is the time that the plugins take to be read.
	release := fake.Hold()
	t.Cleanup(release)
	pullFarEnough(made[0], tt)
	waitRequests(t, tt, fake, "/api/inventory?refresh=", before)
	tt.Advance(3 * refreshHold)
	if !made[0].refreshing.Peek() {
		t.Error("the indicator went while the plugins were still being read")
	}
	release()
	sdkWait(t, tt, "the indicator is still spinning", func() bool {
		tt.Advance(100 * time.Millisecond)
		return !made[0].refreshing.Peek()
	})
}

func TestAPullOfTheOverviewReadsEverythingAgainAndSpinsWhileItIsRead(t *testing.T) {
	made, fake, tt := tabPulls(t, app.TabOverview, func(t *testing.T, tt *ui.Tester) { sdkWaitText(t, tt, "In use") })
	inventory, projects := requestsOf(fake, "/api/inventory?refresh="), requestsOf(fake, "/api/projects?refresh=true")
	release := fake.Hold()
	t.Cleanup(release)
	pullFarEnough(made[0], tt)
	waitRequests(t, tt, fake, "/api/inventory?refresh=", inventory)
	waitRequests(t, tt, fake, "/api/projects?refresh=true", projects)
	tt.Advance(3 * refreshHold)
	if !made[0].refreshing.Peek() {
		t.Error("the indicator went while the inventory was still being read")
	}
	release()
	sdkWait(t, tt, "the indicator is still spinning", func() bool {
		tt.Advance(100 * time.Millisecond)
		return !made[0].refreshing.Peek()
	})
}

func TestAPullOfTheSettingsReadsThemAgainAndSpinsWhileTheyAreRead(t *testing.T) {
	made, fake, tt := tabPulls(t, app.TabSettings, func(t *testing.T, tt *ui.Tester) {
		sdkWait(t, tt, "the settings are not shown", func() bool {
			for _, text := range tt.Texts() {
				if strings.Contains(text, "vfox") {
					return true
				}
			}
			return false
		})
	})
	before := requestsOf(fake, "/api/inventory?refresh=")
	release := fake.Hold()
	t.Cleanup(release)
	pullFarEnough(made[0], tt)
	waitRequests(t, tt, fake, "/api/inventory?refresh=", before)
	tt.Advance(3 * refreshHold)
	if !made[0].refreshing.Peek() {
		t.Error("the indicator went while the inventory was still being read")
	}
	release()
	sdkWait(t, tt, "the indicator is still spinning", func() bool {
		tt.Advance(100 * time.Millisecond)
		return !made[0].refreshing.Peek()
	})
}

// A pull far enough while the tab is still being read does not ask again.
func TestAPullWhileTheTabIsBeingReadDoesNotAskAgain(t *testing.T) {
	made, fake, tt := tabPulls(t, app.TabToolchain, func(t *testing.T, tt *ui.Tester) { sdkWaitText(t, tt, "nodejs") })
	release := fake.Hold()
	t.Cleanup(release)
	before := requestsOf(fake, "/api/inventory?refresh=")
	pullFarEnough(made[0], tt)
	waitRequests(t, tt, fake, "/api/inventory?refresh=", before)
	asked := requestsOf(fake, "/api/inventory?refresh=")
	pullFarEnough(made[0], tt)
	tt.Advance(time.Second)
	if got := requestsOf(fake, "/api/inventory?refresh="); got != asked {
		t.Errorf("a second pull asked the computer %d more times while it was still reading", got-asked)
	}
}

// inTheMiddle checks that the message of an empty view, which has the title, is in the middle of the window, as the middle of the view
// is, and not at the top of it where a list would put it: a view that a finger pulls is a scroll container, which is no reason to move
// what it shows.
func inTheMiddle(t *testing.T, tt *ui.Tester, title string) {
	t.Helper()
	// The window is 900 dp high, as sdkWindow makes it.
	const height float32 = 900
	box, ok := tt.Find(title)
	if !ok {
		t.Fatalf("the window does not show %q; it shows %q", title, tt.Texts())
	}
	if middle := box.Y + box.H/2; middle < height*0.35 || middle > height*0.6 {
		t.Errorf("the message %q is %.0f dp from the top of a window that is %.0f dp high, which is not the middle of its view", title, middle, height)
	}
}

// A tab with nothing to list says so, and a finger pulls that down as it does a list: what the tab shows is read again, as a project that
// was added on the computer since, or a plugin that was installed in a terminal, is shown.
func TestAPullOfTheProjectsWithNoneReadsThemAgainAndShowsWhatWasAdded(t *testing.T) {
	empty := projectFake(t)
	empty.Projects = &remote.Projects{}
	made, fake, tt := tabPullsOf(t, empty, app.TabProjects, func(t *testing.T, tt *ui.Tester) { sdkWaitText(t, tt, "No projects yet") })
	inTheMiddle(t, tt, "No projects yet")
	before := requestsOf(fake, "/api/projects?refresh=true")
	release := holdPath(fake, "/api/projects")
	t.Cleanup(release)
	pullFarEnough(made[0], tt)
	sdkWait(t, tt, "the projects are not being read", func() bool { return ui.Untrack(made[0].busy) })
	tt.Advance(3 * refreshHold)
	if !made[0].refreshing.Peek() {
		t.Error("the indicator went while the projects were still being read")
	}
	release()
	sdkWait(t, tt, "the indicator is still spinning", func() bool {
		tt.Advance(100 * time.Millisecond)
		return !made[0].refreshing.Peek()
	})
	if got := requestsOf(fake, "/api/projects?refresh=true"); got <= before {
		t.Errorf("the computer got %d requests to read the projects anew, had %d before the pull", got, before)
	}
	inTheMiddle(t, tt, "No projects yet")
	// A project is added on the computer, and the next pull shows it.
	fake.mu.Lock()
	fake.Projects = &remote.Projects{Projects: []remote.Project{{Path: "/home/me/added", Name: "added", Source: remote.ProjectAdded, File: true}}}
	fake.mu.Unlock()
	pullFarEnough(made[0], tt)
	untilShown(t, tt, "added")
}

func TestAPullOfTheToolchainWithNoPluginsReadsThemAgainAndShowsWhatWasAdded(t *testing.T) {
	empty := tenProjectsFake(t)
	empty.Inventory.Installed.Value = nil
	made, fake, tt := tabPullsOf(t, empty, app.TabToolchain, func(t *testing.T, tt *ui.Tester) { sdkWaitText(t, tt, "No SDKs installed yet.") })
	inTheMiddle(t, tt, "No SDKs installed yet.")
	before := requestsOf(fake, "/api/inventory?refresh=")
	release := fake.Hold()
	t.Cleanup(release)
	pullFarEnough(made[0], tt)
	waitRequests(t, tt, fake, "/api/inventory?refresh=", before)
	tt.Advance(3 * refreshHold)
	if !made[0].refreshing.Peek() {
		t.Error("the indicator went while the plugins were still being read")
	}
	release()
	sdkWait(t, tt, "the indicator is still spinning", func() bool {
		tt.Advance(100 * time.Millisecond)
		return !made[0].refreshing.Peek()
	})
	inTheMiddle(t, tt, "No SDKs installed yet.")
	// A plugin is installed on the computer, and the next pull shows it.
	fake.mu.Lock()
	fake.Inventory.Installed.Value = []remote.InstalledSdk{{Name: "nodejs", Versions: []string{"22.21.0"}, Current: "22.21.0", HasCurrent: true}}
	fake.mu.Unlock()
	pullFarEnough(made[0], tt)
	sdkWaitText(t, tt, "nodejs")
}

// Where the text is large the message is at the top of what scrolls, as it was before it could be pulled, and a finger pulls it there
// as well.
func TestAPullOfTheProjectsWithNoneAtLargeTextReadsThemAgain(t *testing.T) {
	empty := projectFake(t)
	empty.Projects = &remote.Projects{}
	made, fake, tt := tabPullsAt(t, empty, app.TabProjects, 2, func(t *testing.T, tt *ui.Tester) { sdkWaitText(t, tt, "No projects yet") })
	// The title is where the top of the scroll puts it (348 dp), and not where the middle of the view would (440 dp).
	if box, ok := tt.Find("No projects yet"); !ok || box.Y > 400 {
		t.Errorf("the message is at %v at large text, want it at the top of what scrolls: a message that is larger than the view must be reached from its top", box)
	}
	before := requestsOf(fake, "/api/projects?refresh=true")
	pullFarEnough(made[0], tt)
	waitRequests(t, tt, fake, "/api/projects?refresh=true", before)
}
