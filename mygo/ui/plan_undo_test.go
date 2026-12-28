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
	"sync"
	"sync/atomic"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// planUndoApp is an app with a plan applied that uses nodejs 24.11.1 globally over 22.21.0, whose `vfox current` says the version
// that the last use put in effect, and waits for the test to let go once holding is set.
type planUndoApp struct {
	*testApp
	model *state.EnvModel
	// done is what the snack bar says when the plan has run.
	done    string
	holding atomic.Bool
	reading chan struct{}
	release func()
	current atomic.Value
}

func newPlanUndoApp(t *testing.T, language settings.LanguagePreference) *planUndoApp {
	t.Helper()
	p := &planUndoApp{reading: make(chan struct{}, 1)}
	p.current.Store("22.21.0")
	released := make(chan struct{})
	var once sync.Once
	p.release = func() { once.Do(func() { close(released) }) }
	t.Cleanup(p.release)
	runner := projectRunner().
		OnRun("current", func(core.ProcessOptions) (core.ProcessOutput, error) {
			if p.holding.Load() {
				select {
				case p.reading <- struct{}{}:
				default:
				}
				// The limit is for a test that fails: one that does not lets go long before it.
				select {
				case <-released:
				case <-time.After(20 * time.Second):
				}
			}
			return core.ProcessOutput{Stdout: "nodejs -> " + p.current.Load().(string) + "\nmaven -> 3.9.16\n"}, nil
		})
	for _, version := range []string{"24.11.1", "22.21.0"} {
		runner.OnDynamic("use --global nodejs@"+version, func() core.ProcessOutput {
			p.current.Store(version)
			return core.ProcessOutput{}
		})
	}
	p.testApp = newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	p.start()
	p.model = p.app.model()
	p.inLanguage(language)
	plan := state.ComputePlan(state.PlanInput{
		Cli:            p.model.Cli,
		Installed:      []core.InstalledSdk{{Name: "nodejs", Versions: []string{"24.11.1", "22.21.0"}, Current: "22.21.0", HasCurrent: true}},
		InstalledKnown: true,
	}, []state.PlanEntry{{Sdk: "nodejs", Version: "24.11.1", Scope: core.UseScopeGlobal}})
	p.app.applyPlan(p.model, plan)
	p.done = p.app.T("planDone", "count", 1)
	p.until("the plan to be done", func() bool { return p.text(p.done) })
	return p
}

func (p *planUndoApp) restores() int { return len(p.runner.Calls("use --global nodejs@22.21.0")) }

// The undo of a plan reads what is in effect before it puts anything back, which asks vfox: the window does not wait for it, says
// that the undo goes on, offers no second press, and runs the use that puts back what was there once vfox answers.
func TestTheUndoOfAPlanReadsWhatIsInEffectWhileTheWindowGoesOnAndSaysSo(t *testing.T) {
	for _, c := range []struct {
		language      settings.LanguagePreference
		running, undo string
	}{
		{settings.LanguageEnglish, "Undoing…", "Undo"},
		{settings.LanguageSimplifiedChinese, "正在撤销…", "撤销"},
	} {
		t.Run(string(c.language), func(t *testing.T) {
			p := newPlanUndoApp(t, c.language)
			queued := len(p.model.Tasks.Tasks())
			p.holding.Store(true)
			p.undoBeside(p.done)
			select {
			case <-p.reading:
			case <-time.After(20 * time.Second):
				t.Fatal("vfox was not asked what is in effect")
			}
			if got := len(p.model.Tasks.Tasks()); got != queued {
				t.Errorf("the undo queued %d tasks before what is in effect was read", got-queued)
			}
			p.mustText(c.running)
			if _, offered := p.find(kit.RoleButton, c.undo); offered {
				t.Errorf("the undo can be pressed again while it runs")
			}
			p.release()
			p.until("the version to be put back", func() bool { return p.restores() == 1 })
			p.until("the message that the undo goes on to go", func() bool { return !p.text(c.running) })
		})
	}
}

// The press closes the message before it runs the undo, so that a second press that comes before the screen is drawn again finds no
// button: nothing is queued twice and nothing is said of its own.
func TestTheUndoOfAPlanPressedTwiceTakesItBackOnce(t *testing.T) {
	p := newPlanUndoApp(t, settings.LanguageEnglish)
	var at mui.Point
	for _, n := range p.nodes() {
		if n.Role == kit.RoleButton && n.Name == "Undo" {
			at = pressPoint(n)
		}
	}
	if at == (mui.Point{}) {
		t.Fatalf("no Undo: %q", p.texts())
	}
	p.tester.ClickAt(at)
	p.tester.ClickAt(at)
	p.until("the version to be put back", func() bool { return p.restores() == 1 })
	p.settle()
	p.tester.Advance(time.Second)
	if p.text("Nothing was left to undo.") {
		t.Errorf("the second press says that there is nothing to undo: %q", p.texts())
	}
	if got := p.restores(); got != 1 {
		t.Errorf("%d uses put back what was there", got)
	}
}

// What the plan set and was changed since is left as it is, and the message says which command and why.
func TestTheUndoOfAPlanSaysThatWhatWasChangedSinceIsNotTakenBack(t *testing.T) {
	for _, c := range []struct {
		language settings.LanguagePreference
		left     string
	}{
		{settings.LanguageEnglish, "Not undone: vfox use --global nodejs@24.11.1: it was changed since"},
		{settings.LanguageSimplifiedChinese, "未撤销：vfox use --global nodejs@24.11.1：这期间它又被改过"},
	} {
		t.Run(string(c.language), func(t *testing.T) {
			p := newPlanUndoApp(t, c.language)
			// The person used another version since, in a terminal.
			p.current.Store("20.19.0")
			p.undoBeside(p.done)
			p.until("why the use is left as it is", func() bool { return p.text(c.left) })
			if got := p.restores(); got != 0 {
				t.Errorf("%d uses put back what was there over what came after", got)
			}
		})
	}
}

// Why a use that could not be checked, and a version that a use may still point at, are left is said in the words of the window.
func TestTheUndoOfAPlanSaysWhyAVersionThatIsStillInUseStays(t *testing.T) {
	skipped := &state.UndoSkippedError{Skipped: []state.UndoSkip{
		{Line: "vfox use --global nodejs@24.11.1", Reason: state.UndoReason("unread")},
		{Line: "vfox install --yes nodejs@24.11.1", Reason: state.UndoReason("inUse")},
	}}
	ta := defaultApp(t)
	for _, c := range []struct {
		language settings.LanguagePreference
		said     string
	}{
		{settings.LanguageEnglish, "Not undone: vfox use --global nodejs@24.11.1: it could not be checked, vfox install --yes nodejs@24.11.1: it is still in use"},
		{settings.LanguageSimplifiedChinese, "未撤销：vfox use --global nodejs@24.11.1：无法核对、vfox install --yes nodejs@24.11.1：它还在被使用"},
	} {
		ta.inLanguage(c.language)
		if got := ta.app.describeError(skipped); got != c.said {
			t.Errorf("%s: %q, want %q", c.language, got, c.said)
		}
	}
}
