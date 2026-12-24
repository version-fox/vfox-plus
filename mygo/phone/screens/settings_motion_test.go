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

// What comes to the settings and goes from them moves on a spring, as the rows of a list do: the group of the paired devices grows in
// under the groups above it once the computer has named them, and collapses out as the last is revoked; the notice of a license grows
// under its name as it opens and collapses into it as it shuts; and the line that says that nothing matches a search grows and
// collapses the same way (kit.CollapseRoom, docs/en/dev/design-system.md#motion). The phone draws no transition (Theme.Transitions), so
// none of it makes a layer: only the room that a part takes moves, and the parts after it follow. The tests step the clock 16 ms at a
// time and read where the part that follows is, as the test of the notices does.

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/assets"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/internal/androidnotices"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// settingsTop is where the text is, in dp from the top of the window as it shows (moved by what its ancestors move), or -1 where
// the frame has none.
func settingsTop(tt *ui.Tester, text string) float32 {
	box, ok := tt.Find(text)
	if !ok {
		return -1
	}
	return box.Y
}

// settingsPath steps the clock 16 ms at a time, as what a change did takes its way, and says where the part that follows it is in
// each frame, and where it ends once the springs have come to rest.
func settingsPath(tt *ui.Tester, top func() float32) (path []float32, end float32) {
	for range 60 {
		tt.Advance(16 * time.Millisecond)
		path = append(path, top())
	}
	tt.Advance(2 * time.Second)
	return path, top()
}

// settingsPathFrom is settingsPath for a change that waits for the computer: with a moment between the frames for it to answer, until
// the part that follows has left where it was, which is the first frame of its way.
func settingsPathFrom(t *testing.T, tt *ui.Tester, top func() float32) (path []float32, end float32) {
	t.Helper()
	from := top()
	for range 500 {
		time.Sleep(2 * time.Millisecond)
		tt.Advance(16 * time.Millisecond)
		if y := top(); math.Abs(float64(y-from)) > 0.01 {
			path = append(path, y)
			for range 59 {
				tt.Advance(16 * time.Millisecond)
				path = append(path, top())
			}
			tt.Advance(2 * time.Second)
			return path, top()
		}
	}
	t.Fatalf("the part that follows the change never left %.1f; the frame shows %q", from, tt.Texts())
	return nil, 0
}

// settingsWay holds a part that follows a change to its way from where it was to where it ends: in no frame outside it, nearer to its
// end from one frame to the next, seen between its places in more than one frame, and in its place by the end of the frames.
func settingsWay(t *testing.T, what string, path []float32, from, end float32) {
	t.Helper()
	if math.Abs(float64(end-from)) < 20 {
		t.Fatalf("%s: the part that follows is at %.1f, from %.1f: it did not move with the change", what, end, from)
	}
	low, high := min(from, end)-0.5, max(from, end)+0.5
	way := float32(1)
	if end < from {
		way = -1
	}
	between := 0
	for i, y := range path {
		if y < low || y > high {
			t.Errorf("%s, frame %d: the part that follows is at %.1f, outside its way from %.1f to %.1f", what, i, y, from, end)
		}
		if (y-from)*way > 0.5 && (end-y)*way > 0.5 {
			between++
		}
		if i > 0 && (y-path[i-1])*way < -0.5 {
			t.Errorf("%s, frame %d: the part that follows went back, from %.1f to %.1f", what, i, path[i-1], y)
		}
	}
	if between < 2 {
		t.Errorf("%s: the part that follows was seen between its places in %d frames only: %.1f", what, between, path)
	}
	if got := path[len(path)-1]; math.Abs(float64(got-end)) > 0.01 {
		t.Errorf("%s: the part that follows is at %.2f after 60 frames, and at %.2f once the springs came to rest", what, got, end)
	}
}

// settingsAtRest holds the window at rest: nothing is animating, and no layer was made since the layers were counted. (The page of the
// settings in the tests asks for a frame of every refresh, 63 a second, with or without the groups that these tests have come and go: what
// it asks for is no spring, so Animating, which says that a spring or a transition is on its way, is what tells that these came to rest.)
func settingsAtRest(t *testing.T, tt *ui.Tester, layers int) {
	t.Helper()
	tt.Advance(time.Second)
	if tt.Animating() {
		t.Error("the settings are in their places and a spring is still on its way")
	}
	if got := tt.Stats().Layers - layers; got != 0 {
		t.Errorf("the settings made %d layers, and none may be made: the phone draws no transition", got)
	}
}

// firefox is a device of the computer that is not this phone.
func firefox() remote.Device {
	return remote.Device{ID: "aaaa", Kind: "browser", Name: "Firefox", Address: "10.0.0.7", PairedAt: "2026-12-01T09:00:00Z", LastSeenAt: "2026-12-01T10:15:00Z"}
}

// The group of the paired devices is there once the computer has named them, which is after the settings were shown: it grows in under
// the groups above it, and the group below follows, a step at a time to its place; and it collapses out as the last device is revoked.
func TestThePairedDevicesGrowInAndCollapseOutOfTheSettingsOnASpringAndMakeNoLayer(t *testing.T) {
	f := settingsServer(t)
	f.devices = []remote.Device{firefox()}
	// The computer names the devices after everything else, so that the groups above are in their places by then.
	release := f.tsHold(t, "/api/devices")
	root, tt := settingsWindow(t, f)
	settingsWaitSections(t, tt)
	top := func() float32 { return settingsTop(tt, "Application") }
	none, layers := top(), tt.Stats().Layers
	if none < 0 || tsHas(tt, "Paired devices") {
		t.Fatalf("the settings show the devices before the computer named them; the frame shows %q", tt.Texts())
	}
	release()
	path, with := settingsPathFrom(t, tt, top)
	settingsWay(t, "the group of the devices coming", path, none, with)
	if !tsHas(tt, "Paired devices") || !showsLine(tt, "Browser · Firefox") {
		t.Errorf("the group is not there once it grew in; the frame shows %q", tt.Texts())
	}
	settingsAtRest(t, tt, layers)

	// Revoking the last device ends the list, and with it the group. The computer answers the list that is read again after it.
	release = f.tsHold(t, "/api/devices")
	if err := tt.Click("Revoke: Browser · Firefox"); err != nil {
		t.Fatalf("Click(Revoke Firefox): %v; the frame shows %q", err, tt.Texts())
	}
	settle(tt)
	if !pressDialog(t, root, tt, "Revoke") {
		t.Fatalf("the question has no Revoke; the frame shows %q", tt.Texts())
	}
	tsWaitCall(t, tt, f, "DELETE /api/devices/aaaa")
	settle(tt)
	if !tsHas(tt, "Paired devices") {
		t.Fatalf("the group is gone before the computer answered the list; the frame shows %q", tt.Texts())
	}
	// The question is a dialog, which has layers of its own; the group has none.
	layers = tt.Stats().Layers
	release()
	path, gone := settingsPathFrom(t, tt, top)
	settingsWay(t, "the group of the devices going", path, with, gone)
	if math.Abs(float64(gone-none)) > 0.5 {
		t.Errorf("the group below is at %.1f once the devices went, where it was at %.1f before they came", gone, none)
	}
	if tsHas(tt, "Paired devices") {
		t.Errorf("the group is still there once it collapsed out; the frame shows %q", tt.Texts())
	}
	settingsAtRest(t, tt, layers)
}

// licensedWorks are the works of the licenses of the app, as the dialog lists them.
func licensedWorks(t *testing.T) []licenseEntry {
	t.Helper()
	embedded, err := assets.Files.ReadFile("licenses.txt")
	if err != nil {
		t.Fatal(err)
	}
	entries := licenseEntries(string(embedded) + "\n\n" + androidnotices.Text)
	if len(entries) < 5 {
		t.Fatalf("the licenses fall into %d entries, which is too few", len(entries))
	}
	return entries
}

// openLicenses opens the dialog of the licenses over the settings, which are in tt.
func openLicenses(t *testing.T, tt *ui.Tester) {
	t.Helper()
	tt.Scroll(ui.Point{X: 240, Y: 450}, 0, 6000)
	settle(tt)
	if err := tt.Click("Open-source licenses"); err != nil {
		t.Fatalf("Click(Open-source licenses): %v", err)
	}
	settle(tt)
}

// The notice of a license grows under its name as it opens, and collapses into it as it shuts; the works after it follow, a step at a
// time. The notice has the room collapse that the rows of a list and the content of a kit.Collapsible have, as the phone draws no
// transition, whose layers cost memory.
func TestTheNoticeOfALicenseOpensAndShutsOnASpringAndMakesNoLayer(t *testing.T) {
	entries := licensedWorks(t)
	f := settingsServer(t)
	_, tt := settingsWindow(t, f)
	settingsWaitSections(t, tt)
	openLicenses(t, tt)
	if showsLine(tt, entries[0].text) {
		t.Fatalf("the licenses show the notice of a work before it is opened; the frame shows %q", tt.Texts())
	}
	top := func() float32 { return settingsTop(tt, entries[1].title) }
	shut, layers := top(), tt.Stats().Layers

	if err := tt.Click(entries[0].title); err != nil {
		t.Fatalf("Click(%s): %v", entries[0].title, err)
	}
	path, open := settingsPath(tt, top)
	settingsWay(t, "a notice opening", path, shut, open)
	if !showsLine(tt, entries[0].text) {
		t.Errorf("the notice is not shown once it opened; the frame shows %q", tt.Texts())
	}

	if err := tt.Click(entries[0].title); err != nil {
		t.Fatalf("Click(%s): %v", entries[0].title, err)
	}
	path, back := settingsPath(tt, top)
	settingsWay(t, "a notice shutting", path, open, back)
	if math.Abs(float64(back-shut)) > 0.5 {
		t.Errorf("the work after the notice is at %.1f once it shut, where it was at %.1f before it opened", back, shut)
	}
	if showsLine(tt, entries[0].text) {
		t.Errorf("the notice is still shown once it collapsed into its name; the frame shows %q", tt.Texts())
	}
	settingsAtRest(t, tt, layers)
}

// settingsInk is how many pixels of the box differ from the window beside it: what of the text in the box the frame draws.
func settingsInk(tt *ui.Tester, box ui.Rect) int {
	img := tt.Image()
	ground := img.RGBAAt(int(box.X)-6, int(box.Y+box.H/2))
	ink := 0
	for y := int(box.Y); y < int(box.Y+box.H); y++ {
		for x := int(box.X); x < int(box.X+box.W); x++ {
			if img.RGBAAt(x, y) != ground {
				ink++
			}
		}
	}
	return ink
}

// The line that says that nothing matches a search collapses out as the search finds something, and the works that it finds follow it to
// their places; it grows in as the search finds nothing. Nothing comes after it then, so its growing is read in the pictures: how much
// of its text the frames draw.
func TestTheLineThatNothingMatchesGrowsInAndCollapsesOutOnASpring(t *testing.T) {
	entries := licensedWorks(t)
	found := licensesMatching(entries, "lit-html")
	if len(found) == 0 {
		t.Skip("the licenses of this build have no lit-html to search for")
	}
	f := settingsServer(t)
	_, tt := settingsWindow(t, f)
	settingsWaitSections(t, tt)
	openLicenses(t, tt)
	if err := tt.Click("Search licenses"); err != nil {
		t.Fatalf("Click(Search licenses): %v; the frame shows %q", err, tt.Texts())
	}
	layers := tt.Stats().Layers
	const none = "Nothing matches “lit-htmlx”."
	tt.Type("lit-htmlx")
	for range 3 {
		tt.Advance(16 * time.Millisecond)
	}
	settle(tt)
	box, ok := tt.Find(none)
	if !ok {
		t.Fatalf("a search that finds nothing is not said; the frame shows %q", tt.Texts())
	}
	rest := settingsInk(tt, box)
	if rest < 100 {
		t.Fatalf("the line draws %d pixels at rest: the picture does not show it", rest)
	}

	// A search that finds a work takes the line away, and the work comes to the place that the line leaves.
	row := func() float32 { return settingsTop(tt, entries[found[0]].title) }
	tt.Key(0, ui.KeyBackspace)
	path, end := settingsPath(tt, row)
	from := end + box.H
	settingsWay(t, "the line collapsing out", path, from, end)
	if end < 0 || tsHas(tt, none) {
		t.Errorf("the line is still shown once the search found %q; the frame shows %q", entries[found[0]].title, tt.Texts())
	}

	// A search that finds nothing again brings it back, a part of it at a time, from nothing to all of it.
	tt.Type("x")
	var ink []int
	for range 12 {
		tt.Advance(16 * time.Millisecond)
		ink = append(ink, settingsInk(tt, box))
	}
	tt.Advance(2 * time.Second)
	if got := settingsInk(tt, box); got != rest || ink[len(ink)-1] != rest {
		t.Errorf("the line draws %d pixels once it grew in and %d after 12 frames, from %d at rest before", got, ink[len(ink)-1], rest)
	}
	between := 0
	for i, n := range ink {
		if n > rest/20 && n < rest-rest/20 {
			between++
		}
		if i > 0 && n < ink[i-1] {
			t.Errorf("frame %d: the line draws fewer pixels, %d from %d: it went back", i, n, ink[i-1])
		}
	}
	if ink[0] >= rest/2 || between < 1 {
		t.Errorf("the line draws %d of %d pixels in the first frame, and was seen in part in %d frames only: %v", ink[0], rest, between, ink)
	}
	// The caret of the search blinks, which is not the line's.
	tt.SetFocused(false)
	settingsAtRest(t, tt, layers)
}

// Where the system asks for less motion, the group of the devices, the notice of a license and the line that says that nothing matches
// come and go at once.
func TestTheSettingsComeAndGoAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	window := func(t *testing.T, f *tsFake) *ui.Tester {
		t.Helper()
		root := tsRoot(t, f)
		root.App().SelectTab(app.TabSettings)
		tt := newTesterWith(t, root, 480, 900, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
		tt.SetFocused(true)
		return tt
	}
	t.Run("the group of the devices", func(t *testing.T) {
		f := settingsServer(t)
		f.devices = []remote.Device{firefox()}
		release := f.tsHold(t, "/api/devices")
		tt := window(t, f)
		settingsWaitSections(t, tt)
		top := func() float32 { return settingsTop(tt, "Application") }
		none := top()
		release()
		path, with := settingsPathFrom(t, tt, top)
		if with < none+20 || math.Abs(float64(path[0]-with)) > 0.01 {
			t.Errorf("the group below is at %.1f in the first frame after the group came, from %.1f, and at %.1f at rest: it moved where nothing moves", path[0], none, with)
		}
	})
	t.Run("the notice of a license", func(t *testing.T) {
		entries := licensedWorks(t)
		f := settingsServer(t)
		tt := window(t, f)
		settingsWaitSections(t, tt)
		openLicenses(t, tt)
		top := func() float32 { return settingsTop(tt, entries[1].title) }
		shut := top()
		if err := tt.Click(entries[0].title); err != nil {
			t.Fatalf("Click(%s): %v", entries[0].title, err)
		}
		tt.Frame()
		first := top()
		tt.Advance(2 * time.Second)
		if open := top(); first < shut+20 || math.Abs(float64(first-open)) > 0.01 {
			t.Errorf("the work after the notice is at %.1f in the first frame after it opened, from %.1f, and at %.1f at rest: it moved where nothing moves", first, shut, open)
		}
	})
	t.Run("the line that says that nothing matches", func(t *testing.T) {
		f := settingsServer(t)
		tt := window(t, f)
		settingsWaitSections(t, tt)
		openLicenses(t, tt)
		if err := tt.Click("Search licenses"); err != nil {
			t.Fatalf("Click(Search licenses): %v", err)
		}
		tt.Type("lit-htmlx")
		tt.Frame()
		box, ok := tt.Find("Nothing matches “lit-htmlx”.")
		if !ok {
			t.Fatalf("a search that finds nothing is not said; the frame shows %q", tt.Texts())
		}
		first := settingsInk(tt, box)
		tt.Advance(2 * time.Second)
		if rest := settingsInk(tt, box); first != rest || rest < 100 {
			t.Errorf("the line draws %d pixels in the first frame and %d at rest: it moved where nothing moves", first, rest)
		}
	})
}
