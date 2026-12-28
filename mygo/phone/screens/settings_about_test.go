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
	notices := []string{}
	_ = notices

	f := settingsServer(t)
	root, tt := settingsWindow(t, f)
	settingsWaitSections(t, tt)
	// The group is the last of the tab.
	tt.Scroll(ui.Point{X: 240, Y: 450}, 0, 6000)
	settle(tt)
	for _, want := range []string{"About", "Open-source licenses", "Source code", "vfox documentation"} {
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
	// The licenses are a list of the works, each folded under its name, which the search narrows.
	entries := licenseEntries(string(embedded) + "\n\n" + androidnotices.Text)
	if len(entries) < 5 {
		t.Fatalf("the licenses fall into %d entries, which is too few to be grouped by work", len(entries))
	}
	if !showsLine(tt, entries[0].title) {
		t.Errorf("the licenses do not start with %q; the frame shows %q", entries[0].title, tt.Texts())
	}
	if showsLine(tt, "Permission is hereby granted") {
		t.Errorf("the licenses show the text of a work before it is opened: %q", tt.Texts())
	}
	tsShot(t, tt, "settings-licenses")

	// A search finds the work by what its notice says, and shows the notice.
	if err := tt.Click("Search licenses"); err != nil {
		t.Fatalf("Click(Search licenses): %v; the frame shows %q", err, tt.Texts())
	}
	tt.Type("lit-html")
	settle(tt)
	if !showsLine(tt, "lit-html") {
		t.Errorf("the search lit-html finds no lit-html; the frame shows %q", tt.Texts())
	}
	if showsLine(tt, entries[0].title) {
		t.Errorf("the search lit-html leaves %q in the list; the frame shows %q", entries[0].title, tt.Texts())
	}
	for range 12 {
		tt.Key(0, ui.KeyBackspace)
	}
	tt.Type("zzzz no such work")
	settle(tt)
	if !showsLine(tt, "Nothing matches “zzzz no such work”.") {
		t.Errorf("a search that finds nothing is not said; the frame shows %q", tt.Texts())
	}
	// Clearing the search goes back to the first work: the list kept the row that a match had put at its top, which hid
	// the works before it.
	for range len("zzzz no such work") {
		tt.Key(0, ui.KeyBackspace)
	}
	settle(tt)
	if !showsLine(tt, entries[0].title) {
		t.Errorf("clearing the search leaves the list scrolled past %q; the frame shows %q", entries[0].title, tt.Texts())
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
