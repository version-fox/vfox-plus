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
	"maps"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// environmentField is the field of the environment variables of the settings.
func (ta *testApp) environmentField() *kit.Node {
	ta.t.Helper()
	field, ok := ta.find(kit.RoleTextField, "VFOX_NODEJS_MIRROR=https://npmmirror.com/mirrors/node")
	if !ok {
		ta.t.Fatalf("no field of the environment variables: %q", ta.texts())
	}
	return field
}

// storedEnvironment are the variables that the settings keep for the computer.
func (ta *testApp) storedEnvironment() map[string]string {
	return ta.app.model().Preference().ExtraEnvironment
}

// A variable that was set elsewhere, as the mirror of a plugin in its options, is in the field of
// the settings when the person returns to it, and stays when they save what they add to it.
func TestSavingTheEnvironmentKeepsTheVariablesSetElsewhere(t *testing.T) {
	ta := defaultApp(t)
	ta.button("Settings")
	if got := ta.environmentField().Value(); got != "" {
		t.Fatalf("the field holds %q", got)
	}
	// The options of Node.js set its mirror.
	ta.button("Toolchain")
	ta.item("nodejs")
	ta.openTab("Options")
	ta.until("the configuration", func() bool { return ta.app.model().VfoxConfig.HasValue() })
	ta.loaded()
	ta.button("Change")
	ta.button("npmmirror")
	ta.button("Save")
	const mirror = "VFOX_NODEJS_MIRROR=https://npmmirror.com/mirrors/node"
	ta.button("Settings")
	field := ta.environmentField()
	if got := field.Value(); got != mirror {
		t.Fatalf("the field holds %q, want %q", got, mirror)
	}
	ta.fill(field, field.Value()+"\nHTTP_PROXY=http://proxy.example:8080", false)
	ta.button("Save")
	want := map[string]string{
		"VFOX_NODEJS_MIRROR": "https://npmmirror.com/mirrors/node", "HTTP_PROXY": "http://proxy.example:8080",
	}
	if got := ta.storedEnvironment(); !maps.Equal(got, want) {
		t.Errorf("stored %v, want %v", got, want)
	}
}

// A change made elsewhere while the person has typed something that they have not saved is added to
// what they typed, and neither is lost.
func TestWhatIsTypedInTheEnvironmentStaysWhenItChangesElsewhere(t *testing.T) {
	ta := defaultApp(t)
	ta.button("Settings")
	ta.fill(ta.environmentField(), "# the proxy\nHTTP_PROXY=http://proxy.example:8080\nHTTPS_PR", false)
	// Another device sets a variable while the text is not saved.
	ta.app.model().UpdatePreference(func(current settings.EnvironmentSettings) settings.EnvironmentSettings {
		current.ExtraEnvironment["GOPROXY"] = "https://goproxy.cn"
		return current
	})
	ta.settle()
	want := "# the proxy\nHTTP_PROXY=http://proxy.example:8080\nHTTPS_PR\nGOPROXY=https://goproxy.cn"
	if got := ta.environmentField().Value(); got != want {
		t.Fatalf("the field holds %q, want %q", got, want)
	}
	// The line that is not finished is what stops the save, as before.
	ta.button("Save")
	ta.mustText("Line 3 is not KEY=VALUE.")
	ta.fill(ta.environmentField(), "# the proxy\nHTTP_PROXY=http://proxy.example:8080\nGOPROXY=https://goproxy.cn", false)
	ta.button("Save")
	wanted := map[string]string{"HTTP_PROXY": "http://proxy.example:8080", "GOPROXY": "https://goproxy.cn"}
	if got := ta.storedEnvironment(); !maps.Equal(got, wanted) {
		t.Errorf("stored %v, want %v", got, wanted)
	}
}

func TestTheStoredEnvironmentIsAddedToWhatIsTyped(t *testing.T) {
	for _, c := range []struct {
		name   string
		text   string
		before map[string]string
		after  map[string]string
		want   string
	}{
		{
			name: "a field that says what was stored says what is stored",
			text: "B=2", before: map[string]string{"B": "2"}, after: map[string]string{"B": "2", "A": "1"}, want: "A=1\nB=2",
		},
		{
			name: "an added variable goes after the lines",
			text: "# mine\nC=3\n\n", before: nil, after: map[string]string{"A": "1"}, want: "# mine\nC=3\nA=1\n\n",
		},
		{
			name: "a variable that changed elsewhere changes in its line",
			text: "A=1\nB=2\nC=new", before: map[string]string{"A": "1", "B": "2"}, after: map[string]string{"A": "9", "B": "2"},
			want: "A=9\nB=2\nC=new",
		},
		{
			name: "a variable that was taken away elsewhere is taken out",
			text: "A=1\nB=2\nC=new", before: map[string]string{"A": "1", "B": "2"}, after: map[string]string{"B": "2"},
			want: "B=2\nC=new",
		},
		{
			name: "what the person changed stays",
			text: "A=mine\n", before: map[string]string{"A": "1"}, after: map[string]string{"A": "2"}, want: "A=mine\n",
		},
		{
			name: "what the person took out stays out",
			text: "B=2", before: map[string]string{"A": "1", "B": "2"}, after: map[string]string{"A": "3", "B": "2"}, want: "B=2",
		},
		{
			name: "what the person added stays, though added elsewhere too",
			text: "A=mine\nZ=1", before: nil, after: map[string]string{"A": "theirs"}, want: "A=mine\nZ=1",
		},
		{
			name: "what the person saved is left as they typed it",
			text: "# proxy\nB=2\nA=1", before: nil, after: map[string]string{"A": "1", "B": "2"}, want: "# proxy\nB=2\nA=1",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := mergeEnvironment(c.text, c.before, c.after); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// tallSettings is the application on the page of the settings, in a window tall enough to show
// all of them.
func tallSettings(t *testing.T, runner *testsupport.FakeProcessRunner) *testApp {
	t.Helper()
	ta := newTestApp(t, runner, windowWidth, 3000, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.button("Settings")
	ta.until("the vfox configuration", func() bool { return ta.app.model().VfoxConfig.HasValue() })
	ta.loaded()
	return ta
}

// A value that vfox refuses does not stay in its field, which shows what vfox kept, and the same
// value can be submitted again.
func TestARejectedSettingOfVfoxGivesItsFieldTheStoredValueBack(t *testing.T) {
	const refused = "config plugin.http.timeout 5"
	runner := testsupport.FixtureRunner().On(refused, core.ProcessOutput{Stderr: "invalid duration\n", ExitCode: 1})
	ta := tallSettings(t, runner)
	field, ok := ta.fieldIn("Request timeout")
	if !ok {
		t.Fatalf("no field of the timeout: %q", ta.texts())
	}
	stored := field.Value()
	for attempt := 1; attempt <= 2; attempt++ {
		field, _ = ta.fieldIn("Request timeout")
		ta.fill(field, "5", true)
		ta.until("vfox to be asked", func() bool { return len(ta.runner.Calls(refused)) == attempt })
		ta.until("the stored value to come back", func() bool {
			field, _ = ta.fieldIn("Request timeout")
			return field.Value() == stored
		})
	}
}

// What the person types while vfox is asked, and what vfox refuses of it is not in the way of, stays.
func TestARefusalDoesNotTakeWhatWasTypedSince(t *testing.T) {
	const refused = "config plugin.http.timeout 5"
	answer := make(chan struct{})
	runner := testsupport.FixtureRunner().OnDynamic(refused, func() core.ProcessOutput {
		<-answer
		return core.ProcessOutput{Stderr: "invalid duration\n", ExitCode: 1}
	})
	ta := tallSettings(t, runner)
	field, _ := ta.fieldIn("Request timeout")
	ta.fill(field, "5", true)
	ta.until("vfox to be asked", func() bool { return len(ta.runner.Calls(refused)) == 1 })
	field, _ = ta.fieldIn("Request timeout")
	ta.fill(field, "5s", false)
	close(answer)
	ta.until("vfox to answer", func() bool { return !ta.app.model().VfoxConfig.IsSaving("plugin.http.timeout") })
	ta.settle()
	if field, _ = ta.fieldIn("Request timeout"); field.Value() != "5s" {
		t.Errorf("the field holds %q", field.Value())
	}
}

// clickInto gives the field the focus, as a click on it does.
func (ta *testApp) clickInto(n *kit.Node) {
	ta.t.Helper()
	ta.tester.ClickAt(n.Rect.X+n.Rect.W/2, n.Rect.Y+n.Rect.H/2)
	ta.settle()
}

// leave takes the focus from the field that has it, as the Tab key does.
func (ta *testApp) leave() {
	ta.t.Helper()
	ta.tester.Key(0, mui.KeyTab)
	ta.settle()
	ta.tester.Advance(time.Second)
}

// updateMirrorField is the field of the mirror of the updates.
func (ta *testApp) updateMirrorField() *kit.Node {
	ta.t.Helper()
	field, ok := ta.find(kit.RoleTextField, "https://gh-proxy.org/")
	if !ok {
		ta.t.Fatalf("no field of the mirror: %q", ta.texts())
	}
	return field
}

// The mirror of the updates is saved when its field is left, as the other fields of the settings
// are, and not only on Enter.
func TestTheUpdateMirrorIsSavedWhenItsFieldIsLeft(t *testing.T) {
	ta := tallSettings(t, testsupport.FixtureRunner())
	mirror := func() string { return ta.app.workspace.Settings.Settings().UpdateMirror }
	// Leaving it as it was saves nothing, and says nothing.
	ta.clickInto(ta.updateMirrorField())
	ta.leave()
	if ta.text("Saved") {
		t.Errorf("a field that was left as it was says it saved: %q", ta.texts())
	}
	ta.clickInto(ta.updateMirrorField())
	ta.tester.Type("https://gh-proxy.org/")
	ta.settle()
	ta.leave()
	if got := mirror(); got != "https://gh-proxy.org/" {
		t.Fatalf("the mirror is %q", got)
	}
	ta.mustText("Saved")
	// The field shows the mirror that another device set, and leaving it does not undo that.
	ta.updateSettings(func(s *settings.AppSettings) { s.UpdateMirror = "https://mirror.example/" })
	field := ta.updateMirrorField()
	if got := field.Value(); got != "https://mirror.example/" {
		t.Fatalf("the field holds %q", got)
	}
	ta.clickInto(field)
	ta.leave()
	if got := mirror(); got != "https://mirror.example/" {
		t.Errorf("the mirror is %q", got)
	}
}
