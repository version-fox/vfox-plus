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

package state_test

import (
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/fakemachine"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// noticeClock is a clock that the notices of a test are stamped by, which moves a minute at each reading.
type noticeClock struct{ now atomic.Int64 }

func newNoticeClock() *noticeClock {
	c := &noticeClock{}
	c.now.Store(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC).Unix())
	return c
}

func (c *noticeClock) Now() time.Time { return time.Unix(c.now.Add(60), 0).UTC() }

func noticeStates(snapshot notice.Snapshot) []string {
	var listed []string
	for _, n := range snapshot.Notices {
		listed = append(listed, n.ID+"="+string(n.State))
	}
	return listed
}

// told counts the changes that the notices tell of.
func told(m *state.EnvModel) (count func() int) {
	var n atomic.Int32
	m.Notices.AddListener(func() { n.Add(1) })
	return func() int { return int(n.Load()) }
}

// modelInOwn is a model of the machine whose workspace the test disposes of itself, as a run of the application ends.
func modelInOwn(t *testing.T, runner *testsupport.FakeProcessRunner, options state.WorkspaceOptions) *state.EnvModel {
	t.Helper()
	options.Runner = runner
	options.Environment = map[string]string{"HOME": "/home/u"}
	options.Locator = vfox.NewVfoxLocator(map[string]string{}, func(path string) bool { return path == "/usr/bin/vfox" })
	options.FindInstalls = fakemachine.None
	return state.NewWorkspace(options).Local
}

// The findings of the health check of vfox are the notices of the environment, from the moment that the report is in; a
// finding that the person marked as read is no longer new, and what is marked tells the listeners.
func TestTheNoticesAreTheFindingsOfTheHealthCheck(t *testing.T) {
	runner := systemRunner()
	m, _ := healthModel(t, runner)
	if got := m.Notices.Snapshot(); len(got.Notices) != 0 || got.Unread != 0 {
		t.Fatalf("before the report is read: %+v", got)
	}
	count := told(m)

	<-m.RefreshDoctor()
	m.Notices.Refresh()
	report, _ := m.Doctor.Value()
	attention := report.Attention()
	snapshot := m.Notices.Snapshot()
	if len(attention) < 3 || len(snapshot.Notices) != len(attention) || snapshot.Unread != len(attention) {
		t.Fatalf("%d findings, %+v", len(attention), snapshot)
	}
	if count() == 0 {
		t.Error("the listeners were not told of the notices that appeared")
	}
	for i, n := range snapshot.Notices {
		if n.Kind != notice.KindFinding || n.Finding == nil || n.State != notice.StateNew || n.First.IsZero() {
			t.Errorf("notice %d: %+v", i, n)
		}
	}
	// The worst findings come first.
	for i := 1; i < len(snapshot.Notices); i++ {
		if notice.SeverityRank(snapshot.Notices[i-1].Severity) > notice.SeverityRank(snapshot.Notices[i].Severity) {
			t.Errorf("%s comes before %s", snapshot.Notices[i-1].Severity, snapshot.Notices[i].Severity)
		}
	}

	before := count()
	first := snapshot.Notices[0].ID
	if got := m.Notices.Read(first, "no-such-notice"); !slices.Equal(got, []string{first}) {
		t.Fatalf("it marked %q", got)
	}
	if count() != before+1 || m.Notices.Snapshot().Unread != len(attention)-1 {
		t.Errorf("%d tellings after %d, %+v", count(), before, m.Notices.Snapshot())
	}
	if got := m.Notices.Read(first); len(got) != 0 || count() != before+1 {
		t.Errorf("a notice that was read is read again: %q, told %d times", got, count())
	}
	marked := m.Notices.ReadAll()
	if len(marked) != len(attention)-1 || m.Notices.Snapshot().Unread != 0 {
		t.Errorf("%q %+v", marked, m.Notices.Snapshot())
	}
	// What undoes it puts back what it marked and nothing else.
	if got := m.Notices.Unread(marked...); !slices.Equal(got, marked) || m.Notices.Snapshot().Unread != len(marked) {
		t.Errorf("%q %+v", got, m.Notices.Snapshot())
	}
}

// What the health check finds no more is resolved when the report that does not have it is in, and not while the report is
// read again.
func TestAFindingThatGoesIsResolvedOnceTheReportSaysSo(t *testing.T) {
	runner := systemRunner()
	m, reports := healthModel(t, runner)
	<-m.RefreshDoctor()
	m.Notices.Refresh()
	all := len(m.Notices.Snapshot().Notices)
	read := m.Notices.Snapshot().Notices[0].ID
	m.Notices.Read(read)

	// A report that is being read again leaves the notices as they are.
	release := make(chan struct{})
	runner.OnDynamic("doctor --json", func() core.ProcessOutput {
		<-release
		return testsupport.FixtureOutput("doctor-json", 0)
	})
	loading := m.Doctor.Load()
	waitFor(t, "the report to be read again", func() bool { return m.Doctor.IsLoading() })
	m.Notices.Refresh()
	if got := m.Notices.Snapshot(); len(got.Notices) != all || got.Unread != all-1 {
		t.Errorf("while it is read again: %+v", got)
	}
	close(release)
	<-loading
	m.Notices.Refresh()
	got := m.Notices.Snapshot()
	if len(got.Notices) != all || got.Unread != 0 {
		t.Fatalf("%+v", got)
	}
	for _, n := range got.Notices {
		if n.State != notice.StateResolved || n.Resolved.IsZero() {
			t.Errorf("%+v", n)
		}
	}
	if reports() < 2 {
		t.Errorf("%d reports", reports())
	}
}

// The notices of the projects that miss versions are those that vfox cannot put in effect, from the moment that vfox has
// said it, and they go with the project.
func TestAProjectThatMissesVersionsIsANotice(t *testing.T) {
	runner := projectRunner()
	store := settings.NewMemorySettingsStore(settings.DefaultSettings())
	workspace := containerWorkspace(t, runner, store)
	model := workspace.Local
	model.Vfox.Check()
	folder := projectFolder(t, "[tools]\nnodejs = \"22\"\nmaven = \"3.9.16\"\n")
	if _, err := model.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	// Until vfox says how the project is, it is not known to be right.
	model.Notices.Refresh()
	if got := model.Notices.Snapshot(); len(got.Notices) != 0 {
		t.Fatalf("%+v", got)
	}
	<-model.Projects.Status(folder).EnsureLoaded()
	model.Notices.Refresh()
	got := model.Notices.Snapshot().Notices
	if len(got) != 1 || got[0].ID != "project:"+folder || got[0].Name != "my app" || got[0].Severity != notice.SeverityError ||
		len(got[0].Missing) != 1 || got[0].Missing[0] != (notice.Missing{Sdk: "nodejs", Required: "22"}) {
		t.Fatalf("%+v", got)
	}
	// A project that goes takes its notice with it.
	model.Projects.Remove(folder)
	model.Notices.Refresh()
	if got := noticeStates(model.Notices.Snapshot()); !slices.Equal(got, []string{"project:" + folder + "=resolved"}) {
		t.Errorf("%q", got)
	}
}

// What the person marked is kept, and found again by the next run once the sources say it: the notices of the run before
// do not show until then, and one that was put right meanwhile is resolved.
// The system may end the process once the application was asked to quit: a mark that was just made is written then, not
// once its delay has passed.
func TestQuittingKeepsWhatWasJustMarked(t *testing.T) {
	store := &notice.FileStore{Path: filepath.Join(t.TempDir(), "notices.json")}
	runner := systemRunner().On("doctor --json", testsupport.FixtureOutput("doctor-json-system-not-activated", 1))
	options := state.WorkspaceOptions{NoticesStore: store, Clock: newNoticeClock().Now, Runner: runner,
		SettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings())}
	model := modelInOwn(t, runner, options)
	model.Workspace().Start()
	model.Vfox.Check()
	waitFor(t, "the installed SDKs", func() bool { return model.Installed.HasValue() && !model.Installed.IsLoading() })
	<-model.RefreshDoctor()
	model.Notices.Refresh()
	read := model.Notices.Snapshot().Notices[0].ID
	model.Notices.Read(read)
	model.Workspace().Quit()
	entries := store.Load("local")
	if !slices.ContainsFunc(entries, func(entry notice.Entry) bool { return entry.ID == read && !entry.Read.IsZero() }) {
		t.Errorf("the mark was not written: %+v", entries)
	}
}

func TestTheNoticesAreKeptBetweenRuns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notices.json")
	run := func(t *testing.T, runner *testsupport.FakeProcessRunner, work func(m *state.EnvModel)) {
		t.Helper()
		options := state.WorkspaceOptions{NoticesStore: &notice.FileStore{Path: path}, Clock: newNoticeClock().Now}
		options.Runner = runner
		options.SettingsStore = settings.NewMemorySettingsStore(settings.DefaultSettings())
		model := modelInOwn(t, runner, options)
		model.Workspace().Start()
		model.Vfox.Check()
		waitFor(t, "the installed SDKs", func() bool { return model.Installed.HasValue() && !model.Installed.IsLoading() })
		work(model)
		model.Workspace().Dispose()
	}

	var first, readOne string
	run(t, systemRunner().On("doctor --json", testsupport.FixtureOutput("doctor-json-system-not-activated", 1)), func(m *state.EnvModel) {
		<-m.RefreshDoctor()
		m.Notices.Refresh()
		snapshot := m.Notices.Snapshot()
		first, readOne = snapshot.Notices[0].ID, snapshot.Notices[1].ID
		m.Notices.Read(readOne)
	})
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("what the person marked was not kept: %v", err)
	}

	run(t, systemRunner().On("doctor --json", testsupport.FixtureOutput("doctor-json-system-not-activated", 1)), func(m *state.EnvModel) {
		if got := m.Notices.Snapshot(); len(got.Notices) != 0 {
			t.Fatalf("what the run before kept shows before a source says it: %+v", got)
		}
		<-m.RefreshDoctor()
		m.Notices.Refresh()
		got := m.Notices.Snapshot()
		var states = map[string]notice.State{}
		for _, n := range got.Notices {
			states[n.ID] = n.State
		}
		if states[first] != notice.StateNew || states[readOne] != notice.StateRead {
			t.Errorf("%q", noticeStates(got))
		}
		// The time that it appeared is the time of the run before.
		for _, n := range got.Notices {
			if n.ID == readOne && (n.First.IsZero() || n.Read.IsZero() || !n.Read.After(n.First)) {
				t.Errorf("%+v", n)
			}
		}
	})

	// The next run finds that the person put it right.
	run(t, systemRunner().On("doctor --json", testsupport.FixtureOutput("doctor-json", 0)), func(m *state.EnvModel) {
		<-m.RefreshDoctor()
		m.Notices.Refresh()
		got := m.Notices.Snapshot()
		if got.Unread != 0 || len(got.Notices) == 0 {
			t.Fatalf("%+v", got)
		}
		for _, n := range got.Notices {
			if n.State != notice.StateResolved {
				t.Errorf("%+v", n)
			}
		}
	})
}

// A change of a source is read again after a moment, with no call to Refresh: the notices follow the models.
func TestTheNoticesFollowTheirSources(t *testing.T) {
	runner := systemRunner()
	m, _ := healthModel(t, runner)
	changed := make(chan struct{}, 16)
	m.Notices.AddListener(func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	<-m.RefreshDoctor()
	select {
	case <-changed:
	case <-time.After(5 * time.Second):
		t.Fatal("the notices were not told of the findings")
	}
	if got := m.Notices.Snapshot(); len(got.Notices) == 0 {
		t.Errorf("%+v", got)
	}
}

// foundByTheSystem is what the plugin of nodejs finds where the notice of the SDKs of the system has one to count: an
// install that vfox can link, as that of /usr/local, which many programs share, is not.
var foundByTheSystem = core.ProcessOutput{ExitCode: 1, Stdout: "Found:\n  nodejs@system  /opt/node  (of the system)\n",
	Stderr: "Use the -y flag to link what was found in non-interactive environments\n"}

func noticeRunner() *testsupport.FakeProcessRunner {
	return systemRunner().On("link --detect nodejs", foundByTheSystem)
}

// A look for the SDKs of the system that fails says nothing of what is there: what the plugin found before still counts, so
// the notice stays as it was, read, and is not new once the look works again.
func TestALookThatFailsDoesNotResolveTheNoticeOfTheSystem(t *testing.T) {
	runner := noticeRunner()
	m := systemModel(t, runner, state.WorkspaceOptions{Clock: newNoticeClock().Now}, "/home/u")
	look := func() []string {
		<-m.System.Rescan()
		m.Notices.Refresh()
		return noticeStates(m.Notices.Snapshot())
	}
	if got := look(); !slices.Equal(got, []string{"system=new"}) {
		t.Fatalf("%q", got)
	}
	m.Notices.Read("system")
	runner.On("link --detect nodejs", core.ProcessOutput{ExitCode: 1, Stderr: "exit status 1"})
	if got := look(); !slices.Equal(got, []string{"system=read"}) {
		t.Errorf("after a look that failed: %q", got)
	}
	runner.On("link --detect nodejs", foundByTheSystem)
	if got := look(); !slices.Equal(got, []string{"system=read"}) {
		t.Errorf("after the look works again: %q", got)
	}
	// What the plugin finds no more, once its look says so, is resolved.
	runner.On("link --detect nodejs", core.ProcessOutput{Stdout: "No new nodejs installations found.\n"})
	if got := look(); !slices.Equal(got, []string{"system=resolved"}) {
		t.Errorf("after nothing is found: %q", got)
	}
}

// Where no look of a run has said anything of a plugin, that nothing is found is not known: the notice that the run before
// kept is neither shown nor resolved, and is as it was once the look works.
func TestAFirstLookThatFailsLeavesTheNoticeOfTheSystemAsItWas(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notices.json")
	run := func(t *testing.T, runner *testsupport.FakeProcessRunner, work func(look func() []string, m *state.EnvModel)) {
		t.Helper()
		m := systemModel(t, runner, state.WorkspaceOptions{NoticesStore: &notice.FileStore{Path: path}, Clock: newNoticeClock().Now}, "/home/u")
		work(func() []string {
			<-m.System.Rescan()
			m.Notices.Refresh()
			return noticeStates(m.Notices.Snapshot())
		}, m)
		m.Workspace().Dispose()
	}
	run(t, noticeRunner(), func(look func() []string, m *state.EnvModel) {
		look()
		m.Notices.Read("system")
	})
	run(t, noticeRunner().On("link --detect nodejs", core.ProcessOutput{ExitCode: 1, Stderr: "exit status 1"}),
		func(look func() []string, _ *state.EnvModel) {
			if got := look(); len(got) != 0 {
				t.Errorf("with the look that failed: %q", got)
			}
		})
	run(t, noticeRunner(), func(look func() []string, _ *state.EnvModel) {
		if got := look(); !slices.Equal(got, []string{"system=read"}) {
			t.Errorf("with the look that works: %q", got)
		}
	})
}

// A plugin whose look always fails does not keep the notice once what the others found is gone.
func TestALookThatAlwaysFailsDoesNotKeepTheNoticeOfTheSystem(t *testing.T) {
	runner := noticeRunner().On("link --detect maven", core.ProcessOutput{ExitCode: 1, Stderr: "exit status 1"})
	m := systemModel(t, runner, state.WorkspaceOptions{Clock: newNoticeClock().Now}, "/home/u")
	look := func() []string {
		<-m.System.Rescan()
		m.Notices.Refresh()
		return noticeStates(m.Notices.Snapshot())
	}
	if got := look(); !slices.Equal(got, []string{"system=new"}) {
		t.Fatalf("%q", got)
	}
	runner.On("link --detect nodejs", core.ProcessOutput{Stdout: "No new nodejs installations found.\n"})
	if got := look(); !slices.Equal(got, []string{"system=resolved"}) {
		t.Errorf("after nothing is found: %q", got)
	}
}

// The times of the notices are in UTC, as the protocol gives them, whatever zone the clock of the machine is in.
func TestTheTimesOfTheNoticesAreInUTC(t *testing.T) {
	zone := time.FixedZone("UTC+8", 8*60*60)
	m := systemModel(t, noticeRunner(), state.WorkspaceOptions{Clock: func() time.Time { return time.Now().In(zone) }}, "/home/u")
	<-m.System.Rescan()
	m.Notices.Refresh()
	m.Notices.Read("system")
	for _, n := range m.Notices.Snapshot().Notices {
		if n.First.Location() != time.UTC || n.Read.Location() != time.UTC {
			t.Errorf("%s: first %s, read %s", n.ID, n.First, n.Read)
		}
	}
}

// A finding that the person ignores leaves the notices, whatever their state, and comes back as a new one once it is not
// ignored any more.
func TestAnIgnoredFindingLeavesTheNotices(t *testing.T) {
	m, _ := healthModel(t, systemRunner())
	<-m.RefreshDoctor()
	m.Notices.Refresh()
	report, _ := m.Doctor.Value()
	finding := report.Attention()[0]
	id := notice.FindingItem(finding).ID
	has := func() bool {
		return slices.ContainsFunc(m.Notices.Snapshot().Notices, func(n notice.Notice) bool { return n.ID == id })
	}
	m.Notices.Read(id)
	rule := m.IgnoreFinding(finding)
	m.Notices.Refresh()
	if has() {
		t.Errorf("the notice of an ignored finding is listed: %+v", m.Notices.Snapshot())
	}
	m.RestoreFinding(rule)
	m.Notices.Refresh()
	snapshot := m.Notices.Snapshot()
	if i := slices.IndexFunc(snapshot.Notices, func(n notice.Notice) bool { return n.ID == id }); i < 0 || snapshot.Notices[i].State != notice.StateNew {
		t.Errorf("the finding did not come back as new: %+v", snapshot)
	}
}
