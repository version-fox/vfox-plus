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

// The page of the SDKs of the system of the phone and its page of the notices are awake as they are touched (docs/en/dev/design-system.md
// #awake-on-touch), as those of the desktop are: the parts that a page is made of settle in one after another as it is shown
// (pages.Arrival), the first eight of them, from kit.StaggerRise dp below their places, and the others are where they are; with less motion
// nothing moves, and none of it asks for a frame once it has settled. The tests step the clock 16 ms at a time and read where the parts are as
// the box that they are drawn in has them.

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// systemTitle is the title of the bar of the page of the SDKs of the system, which the router moves with the page and the parts are
// measured from.
const systemTitle = "SDKs on the computer"

// systemParts are the texts that show the parts of the page of the SDKs of the system that come in on their turns, in the order of the page:
// what the page says of itself, the chips of the sources, the note of the shared folders, the title of what is ready to link, and the
// first SDKs, each with its installs. The page that follows them (the SDKs to install with vfox, the plugins to add and the plugins that
// failed) are the ninth part and the others: they are where they are.
var systemParts = []string{
	"SDKs that other tools installed, which vfox can use where they are", "All",
	"Shared folders hold other programs too: install their versions with vfox instead of linking them.", "Ready to link", "golang", "nodejs",
}

// systemAfter are the parts after the eighth: the plugins to add and the plugins that failed to look, which are in their places from the start.
var systemAfter = []string{"Plugins to add", "Looking failed"}

// systemOnTheWay opens the page of the SDKs of the system of a computer that lists them by SDK, in a window of 480 by 2000 dp that has them
// all in view, with the preferences o, and draws it until it shows: the computer is read before the page is opened, as it is where the page
// is opened a second time, so that the page is made whole in the frame that brings it in.
func systemOnTheWay(t *testing.T, o ui.TesterOptions) (*Root, *ui.Tester) {
	t.Helper()
	fd := systemDesktopWith(t, outsideSystem())
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	root.env.Reg.CollectText = true
	pairStartService(t, root)
	tt := newTesterWith(t, root, 480, 2000, o)
	pairWaitUntil(t, tt, "the connection", func() bool { return root.Service().Status().Session == app.Paired })
	pairWaitUntil(t, tt, "the SDKs of the system", func() bool {
		_, loaded := root.Service().System().Value()
		return loaded
	})
	settle(tt)
	if !root.App().Push(app.Page{Kind: app.PageSystem}) {
		t.Fatal("the page of the system was refused")
	}
	sdkWaitText(t, tt, "Ready to link")
	return root, tt
}

// staysAtPlace says that the part was at its place in each frame: it does not come in, as the parts after the eighth do not.
func staysAtPlace(t *testing.T, row string, path []float32, rest float32) {
	t.Helper()
	for i, at := range path {
		if math.Abs(float64(at-rest)) > 0.01 {
			t.Errorf("%s is %.2f dp from its place in frame %d: it moved where nothing moves (%.1f)", row, at-rest, i, path)
			return
		}
	}
}

func TestThePartsOfThePageOfTheSystemOfThePhoneSettleInOneAfterAnother(t *testing.T) {
	root, tt := systemOnTheWay(t, ui.TesterOptions{})
	rows := append(slices.Clone(systemParts), systemAfter...)
	paths, rest, layers := pluginPaths(t, root, tt, rows, systemTitle, boxY)
	// The first eight rise from kit.StaggerRise dp below their places, one after another.
	pluginStagger(t, systemParts, paths, rest, kit.StaggerRise)
	for _, row := range systemAfter {
		staysAtPlace(t, row, paths[row], rest[row])
	}
	pluginNoLayers(t, layers, routerSlide, "the page of the SDKs of the system")
	pluginQuiet(t, tt, "the page of the SDKs of the system")
}

func TestThePageOfTheSystemOfThePhoneIsInItsPlaceAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	root, tt := systemOnTheWay(t, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	rows := append(slices.Clone(systemParts), systemAfter...)
	paths, rest, _ := pluginPaths(t, root, tt, rows, systemTitle, boxY)
	for _, row := range rows {
		staysAtPlace(t, row, paths[row], rest[row])
	}
	pluginQuiet(t, tt, "the page of the SDKs of the system, where nothing moves")
}

// noticesOnTheWay opens the page of the notices of a computer with ten findings of the health check, in a window of 480 by 2000 dp that has
// them all in view, with the preferences o, and draws it until it shows: the notices are read before the page is opened.
func noticesOnTheWay(t *testing.T, o ui.TesterOptions) (*Root, *ui.Tester) {
	t.Helper()
	return noticesWith(t, o, 10)
}

// noticesWith is noticesOnTheWay for a computer with count findings, of at most ten.
//
// The clock of the page and that of the computer are fixed at the start of a minute: the rows say how long ago a notice was, and say it
// again as each minute of the clock turns, in a frame that draws nothing new. With the clock of the day the minute turns in the seconds
// that the test runs in one run of ten, and the window that the test holds to draw no frame once the page is in its place has one.
func noticesWith(t *testing.T, o ui.TesterOptions, count int) (*Root, *ui.Tester) {
	t.Helper()
	clock := newFakeClock()
	fd := newPairDesktop(t)
	fd.desk.clock = clock.Now
	var findings []remote.DoctorFinding
	for i, sdk := range []string{"zig", "deno", "clang", "cmake", "dart", "dotnet", "elixir", "erlang", "etcd", "groovy"}[:count] {
		severity := "warn"
		if i == 0 {
			severity = "error"
		}
		findings = append(findings, drifted(sdk, severity))
	}
	fd.doctor = reportOf(t, findings...)
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	root.clock = clock.Now
	root.env.Reg.CollectText = true
	pairStartService(t, root)
	tt := newTesterWith(t, root, 480, 2000, o)
	pairWaitUntil(t, tt, "the connection", func() bool { return root.Service().Status().Session == app.Paired })
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	settle(tt)
	if err := tt.Click("All notices"); err != nil {
		t.Fatalf("Click(All notices): %v", err)
	}
	sdkWaitText(t, tt, fmt.Sprint("New · ", count))
	return root, tt
}

// noticeTitle is the title of the bar of the page of the notices, and noticeHeader the title of its first group, which is the first part
// that comes in on its turn; the seven rows under it are the others of the first eight, the ninth is where it is from the start, and so is
// the tenth.
const (
	noticeTitle  = "Notices"
	noticeHeader = "New · 10"
)

// cardX is where the column of points that cardColumn reads is, in dp from the start of the window: it crosses the cards, which are as
// wide as the page.
const cardX = 400

// cardColumn is the colours of the frame in the column of points at cardX, from the top of the window.
func cardColumn(tt *ui.Tester) [][3]uint8 {
	img := tt.Image()
	column := make([][3]uint8, img.Bounds().Dy())
	for y := range column {
		c := img.RGBAAt(cardX, y)
		column[y] = [3]uint8{c.R, c.G, c.B}
	}
	return column
}

// cardTops are the places, in dp from the top of the window, where a card begins in a column of colours: where the colour of the page goes
// over to another, which lasts for 40 dp at least (the rows of a group are 2 dp apart, which a gap of the colour of the page tells). The
// box that a row is drawn in is not where its pose has it while the router slides the page in, as the box of a part that comes in on its turn
// (Find) is: the row is read as it is drawn.
func cardTops(column [][3]uint8, page [3]uint8) []float32 {
	same := func(a, b [3]uint8) bool {
		d := func(x, y uint8) int { return max(int(x)-int(y), int(y)-int(x)) }
		return d(a[0], b[0])+d(a[1], b[1])+d(a[2], b[2]) < 12
	}
	var tops []float32
	for y := 100; y < len(column)-40; y++ {
		if !same(column[y-1], page) || same(column[y], page) {
			continue
		}
		run := 0
		for run < 40 && !same(column[y+run], page) {
			run++
		}
		if run >= 40 {
			tops = append(tops, float32(y))
		}
	}
	return tops
}

// cardNear is the top of the card that is drawn at the place that the card has at rest or at most StaggerRise dp below it, and whether there
// is one: the card that comes next to the one that rises, which is in its place, is hidden under it while it is below its own, the two being
// of the colour of one another.
func cardNear(tops []float32, rest float32) (float32, bool) {
	for _, top := range tops {
		if top >= rest-1 && top <= rest+kit.StaggerRise+1 {
			return top, true
		}
	}
	return 0, false
}

func TestTheGroupsAndTheNoticesOfThePageOfTheNoticesOfThePhoneSettleInOneAfterAnother(t *testing.T) {
	_, tt := noticesOnTheWay(t, ui.TesterOptions{})
	const frames, rows = 30, 10
	var columns [][][3]uint8
	titles := []float32{}
	layers := []int{}
	for range frames {
		columns = append(columns, cardColumn(tt))
		box, ok := tt.Find(noticeHeader)
		if !ok {
			t.Fatalf("the frame does not show %q: %q", noticeHeader, tt.Texts())
		}
		titles = append(titles, box.Y)
		before := tt.Stats().Layers
		tt.Advance(16 * time.Millisecond)
		layers = append(layers, tt.Stats().Layers-before)
	}
	tt.Advance(2 * time.Second)
	box, _ := tt.Find(noticeHeader)
	last := cardColumn(tt)
	page := last[len(last)-1]
	restTops := cardTops(last, page)
	if len(restTops) != rows {
		t.Fatalf("%d cards are drawn once the page is in its place, want %d: %v", len(restTops), rows, restTops)
	}
	// The parts: the title of the group, and the rows by their place in the list.
	names := []string{noticeHeader}
	paths := map[string][]float32{noticeHeader: titles}
	rest := map[string]float32{noticeHeader: box.Y}
	for i := range rows {
		name := fmt.Sprint("row ", i+1)
		names = append(names, name)
		rest[name] = restTops[i]
		for frame, column := range columns {
			top, ok := cardNear(cardTops(column, page), restTops[i])
			if !ok {
				// The eighth row is in its place, under the seventh, which is below its own.
				if i == 7 {
					top = restTops[i]
				} else {
					t.Fatalf("frame %d: no card is drawn at row %d's place %.0f: %v", frame, i+1, restTops[i], cardTops(column, page))
				}
			}
			paths[name] = append(paths[name], top)
		}
	}
	// The title of the group and the first seven rows rise from kit.StaggerRise dp below their places, one after another; the eighth row,
	// which is the ninth part, and the two after it are where they are.
	pluginStagger(t, names[:8], paths, rest, kit.StaggerRise)
	for _, name := range names[8:] {
		staysAtPlace(t, name, paths[name], rest[name])
	}
	pluginNoLayers(t, layers, routerSlide, "the page of the notices")
	pluginQuiet(t, tt, "the page of the notices")
}

func TestThePageOfTheNoticesOfThePhoneIsInItsPlaceAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	_, tt := noticesOnTheWay(t, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	first := cardColumn(tt)
	page := first[len(first)-1]
	tops := cardTops(first, page)
	tt.Advance(2 * time.Second)
	settled := cardTops(cardColumn(tt), page)
	if len(tops) != len(settled) || len(tops) == 0 {
		t.Fatalf("%d cards are drawn in the first frame and %d at rest", len(tops), len(settled))
	}
	for i := range tops {
		if tops[i] != settled[i] {
			t.Errorf("card %d is at %.1f dp in the first frame and at %.1f at rest: it moved where nothing moves", i, tops[i], settled[i])
		}
	}
	pluginQuiet(t, tt, "the page of the notices, where nothing moves")
}

// A notice that is marked takes its place in the group of what was read: it is made after the page was shown, and is there at once. The
// page has few parts, the number that come in on their turns (kit.StaggerMax) not being reached by them: one that is made late would be
// one of them, were it not for the window that the arrival is open for (pages.ArrivalWindow).
func TestANoticeThatTakesItsPlaceInAnotherGroupOfThePhoneIsThereAtOnce(t *testing.T) {
	_, tt := noticesWith(t, ui.TesterOptions{}, 3)
	sdkSettle(tt)
	if err := tt.Click("Mark deno@1.0.0 changed as read"); err != nil {
		t.Fatalf("Click(Mark deno@1.0.0 changed as read): %v", err)
	}
	var path []float32
	for range 40 {
		tt.Advance(16 * time.Millisecond)
		title, titled := tt.Find("Read · 1")
		box, there := tt.Find("deno@1.0.0 changed")
		if titled && there {
			path = append(path, box.Y-title.Y)
		}
		time.Sleep(time.Millisecond)
	}
	if len(path) < 10 {
		t.Fatalf("the notice and the title of its group were seen together in %d frames: %q", len(path), tt.Texts())
	}
	staysAtPlace(t, "deno@1.0.0 changed", path, path[len(path)-1])
}
