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

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/assets"
	"github.com/version-fox/vfox-plus/mygo/phone/internal/androidnotices"
)

// showsLine reports whether a text of the frame has the line in it: the licenses are
// shown in pieces of several lines.
func showsLine(tt *ui.Tester, line string) bool {
	return slices.ContainsFunc(tt.Texts(), func(text string) bool { return strings.Contains(text, line) })
}

// The app is given to people with the licenses of what it is built from, and shows them
// where the settings are, as the desktop application does: the notice of a module that
// no screen shows reaches nobody. After those of the Go modules come those of the Java
// and Kotlin libraries that Gradle builds into the app.
func TestTheSettingsShowTheLicensesOfEverythingTheAppIsBuiltFrom(t *testing.T) {
	embedded, err := assets.Files.ReadFile("licenses.txt")
	if err != nil {
		t.Fatal(err)
	}
	// The notices say that the text of the Apache License is above them.
	if !strings.Contains(string(embedded), "Version 2.0, January 2004") {
		t.Fatal("licenses.txt has no text of the Apache License, to which the notices of the Android libraries refer")
	}
	notices := strings.Split(strings.TrimRight(androidnotices.Text, "\n"), "\n")
	first, last := strings.Split(strings.ReplaceAll(string(embedded), "\r", ""), "\n")[0], notices[len(notices)-1]

	f := settingsServer(t)
	root, tt := settingsWindow(t, f)
	settingsWaitSections(t, tt)
	// The group is the last of the tab.
	tt.Scroll(ui.Point{X: 240, Y: 450}, 0, 6000)
	settle(tt)
	for _, want := range []string{"About", "Open-source licenses"} {
		if !tsHas(tt, want) {
			t.Fatalf("the settings have no %q; the frame shows %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Open-source licenses"); err != nil {
		t.Fatalf("Click(Open-source licenses): %v", err)
	}
	settle(tt)
	if !root.env.HasDialog() {
		t.Fatalf("the row opened no dialog; the frame shows %q", tt.Texts())
	}
	if !showsLine(tt, first) {
		t.Errorf("the licenses do not start with %q; the frame shows %q", first, tt.Texts())
	}
	tsShot(t, tt, "settings-licenses")

	// Scrolled to the end, the dialog shows the end of the file: nothing is left out of its pieces.
	for range 40 {
		tt.Scroll(ui.Point{X: 240, Y: 450}, 0, 100000)
		settle(tt)
		if showsLine(tt, last) {
			break
		}
	}
	if !showsLine(tt, last) {
		t.Errorf("the licenses do not end with %q; the frame shows %q", last, tt.Texts())
	}

	if !pressDialog(t, root, tt, "Close") {
		t.Fatalf("the dialog has no Close; the frame shows %q", tt.Texts())
	}
	settle(tt)
	if root.env.HasDialog() {
		t.Errorf("the licenses stay after Close; the frame shows %q", tt.Texts())
	}
}

// The settings say which version of the app this is, as the desktop's do.
func TestTheSettingsSayTheVersionOfTheApp(t *testing.T) {
	f := settingsServer(t)
	previous := mygo.App.Version()
	mygo.App.SetVersion("2.3.4")
	t.Cleanup(func() { mygo.App.SetVersion(previous) })
	_, tt := settingsWindow(t, f)
	settingsWaitSections(t, tt)
	tt.Scroll(ui.Point{X: 240, Y: 450}, 0, 6000)
	settle(tt)
	if !tsHas(tt, "Version 2.3.4") {
		t.Errorf("the settings do not say the version; the frame shows %q", tt.Texts())
	}
}
