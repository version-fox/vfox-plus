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

// The settings are awake on touch (settings_motion.go): the sections of the tab come in one after another as it is shown, and the icon of
// a row whose setting changed pulses once, on the numbers of the desktop (mygo/ui/settings_motion_test.go). The tests step the clock 16 ms
// at a time and read where each section is, and the scale that moves each icon, as the icons of the application are not drawn in them;
// what a window asks for once it is at rest, and what it costs, are held to the budgets of docs/en/dev/design-system.md#motion.

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport/frametime"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// saWindow is the window of a phone paired with f, on the settings tab, 360 by 800 dp, whose springs move unless reduced says that the
// system asks for less motion.
func saWindow(t *testing.T, f *tsFake, reduced bool) (*Root, *ui.Tester) {
	t.Helper()
	root := tsRoot(t, f)
	// The connection runs, as the app runs it: a phone that is still connecting shows a spinner that asks for a frame of every refresh.
	pairStartService(t, root)
	root.App().SelectTab(app.TabSettings)
	tt := newTesterWith(t, root, 360, 800, ui.TesterOptions{ReduceMotion: reduced, Preferences: ui.Preferences{TextScale: 1, ReduceMotion: reduced}})
	tt.SetFocused(true)
	return root, tt
}

// saRise has the sections of the tab made with their rise, or without it, as a tab is made that comes in without them, until the test ends.
func saRise(t *testing.T, on bool) {
	t.Helper()
	settingsRises = on
	t.Cleanup(func() { settingsRises = true })
}

// saTitles are the titles of the sections that the tab is made with, in the order of the tab, as it says them in English.
var saTitles = []string{"This phone", "Connections", "Application", "vfox config", "About"}

// saShownAgain shows the settings tab anew, once its sections have what they hold: the window goes to another tab and comes back, and the
// first frame after the click is the first of the tab. It returns the tops of the titles of the sections, and where they end.
func saShownAgain(t *testing.T, root *Root, tt *ui.Tester) {
	t.Helper()
	settingsWaitSections(t, tt)
	tabGoes(t, root, tt, app.TabProjects)
	tt.Advance(time.Second)
	tabGoes(t, root, tt, app.TabSettings)
}

// saOffsets draws frames, a 16 ms apart, from the one that shows the tab first, and says in each how far below its place each title of the
// sections is (it is where it ends once the springs have come to rest, which is where the tab ends): the rise of the section that the
// title heads, as the tab slides in from the side and no title moves up or down with it. The last of the rows is at rest, 2 s later.
func saOffsets(t *testing.T, tt *ui.Tester, frames int) [][]float64 {
	t.Helper()
	read := func() []float64 {
		tops := make([]float64, len(saTitles))
		for i, title := range saTitles {
			top := settingsTop(tt, title)
			if top < 0 {
				t.Fatalf("the frame shows no %q; it shows %q", title, tt.Texts())
			}
			tops[i] = float64(top)
		}
		return tops
	}
	var tops [][]float64
	for range frames {
		tops = append(tops, read())
		tt.Advance(0)
	}
	tt.Advance(2 * time.Second)
	rest := read()
	var rows [][]float64
	for _, row := range tops {
		offsets := make([]float64, len(row))
		for i := range row {
			offsets[i] = row[i] - rest[i]
		}
		rows = append(rows, offsets)
	}
	return rows
}

// The sections of the tab rise into their places one after another as it is shown: each starts kit.StaggerRise dp below its place and holds
// there until its turn, kit.StaggerStep after the one before, and goes up on the default spatial spring, which gives a little; nothing
// is a layer, and the window then asks for no frame.
func TestTheSectionsOfTheSettingsRiseInOneAfterAnother(t *testing.T) {
	f := settingsServer(t)
	settingsListening(f)
	root, tt := saWindow(t, f, false)
	saShownAgain(t, root, tt)
	layers := tt.Stats().Layers
	rows := saOffsets(t, tt, 48)
	for i, row := range rows {
		t.Logf("frame %2d: %.2f", i, row)
	}
	// The first frame has every section where it starts, and the tab never moves up or down as a whole.
	for i, offset := range rows[0] {
		if math.Abs(offset-kit.StaggerRise) > 0.05 {
			t.Errorf("%s is %.2f dp below its place in the first frame, and sections start %d dp below it", saTitles[i], offset, kit.StaggerRise)
		}
	}
	for i, title := range saTitles {
		turn := time.Duration(i) * kit.StaggerStep
		moved := -1
		for frame, row := range rows {
			at := time.Duration(frame) * 16 * time.Millisecond
			if moved < 0 && row[i] < kit.StaggerRise-0.1 {
				moved = frame
			}
			// A section holds where it starts until its turn (one frame of slack, as it is set off in the frame after the first).
			if at+16*time.Millisecond <= turn && row[i] < kit.StaggerRise-0.05 {
				t.Errorf("%s has moved to %.2f dp at %v, before its turn at %v", title, row[i], at, turn)
			}
		}
		if moved < 0 {
			t.Fatalf("%s never moved: %.2f", title, rows[len(rows)-1])
		}
		if at := time.Duration(moved) * 16 * time.Millisecond; at < turn || at > turn+48*time.Millisecond {
			t.Errorf("%s starts to move at %v, and its turn is at %v", title, at, turn)
		}
		// Up all the way to its place, with no step back until the spring gives its little.
		low := math.Inf(1)
		for frame := moved; frame < len(rows); frame++ {
			offset := rows[frame][i]
			if offset > low+0.02 && low > 0.4 {
				t.Errorf("%s goes back, from %.2f to %.2f dp in frame %d, before it came to its place", title, low, offset, frame)
			}
			low = min(low, offset)
		}
		if low < -1 {
			t.Errorf("%s goes %.2f dp past its place, further than a spring that gives a little does", title, -low)
		}
		if got := rows[len(rows)-1][i]; math.Abs(got) > 0.05 {
			t.Errorf("%s is %.2f dp from its place after %d frames", title, got, len(rows))
		}
	}
	// The section after is behind the one before in each frame, while the one before has not come to its place.
	for frame, row := range rows {
		for i := 1; i < len(row); i++ {
			if row[i-1] > 0.3 && row[i] < row[i-1]-0.01 {
				t.Errorf("frame %d: %s is %.2f dp below its place, and %s, which is first, %.2f: the sections do not come in their order", frame, saTitles[i], row[i], saTitles[i-1], row[i-1])
			}
		}
	}
	if got := tt.Stats().Layers - layers; got != 0 {
		t.Errorf("the sections made %d layers as they came in, and the phone draws none: they rise without a fade", got)
	}
	motionRest(t, tt, "the settings once their sections came in")
}

// Where the system asks for less motion the sections are in their places from the first frame, and the window asks for no frame.
func TestTheSectionsOfTheSettingsAreInPlaceWhereTheSystemAsksForLessMotion(t *testing.T) {
	f := settingsServer(t)
	settingsListening(f)
	root, tt := saWindow(t, f, true)
	saShownAgain(t, root, tt)
	rows := saOffsets(t, tt, 12)
	for frame, row := range rows {
		for i, offset := range row {
			if math.Abs(offset) > 0.001 {
				t.Errorf("frame %d: %s is %.3f dp from its place where the system asks for less motion", frame, saTitles[i], offset)
			}
		}
	}
	motionRest(t, tt, "the settings with less motion")
}

// The group of the paired devices is not one of the sections that come in as the tab is shown: the computer names the devices later, and
// the group grows in where it is, as the rows of a list do (settings_motion_test.go). It takes no turn of the sections after it, which come
// in as they do where the computer has no devices to name.
func TestTheGroupOfThePairedDevicesTakesNoTurnOfTheSections(t *testing.T) {
	rise := func(t *testing.T, devices []remote.Device) [][]float64 {
		t.Helper()
		f := settingsServer(t)
		f.devices = devices
		root, tt := saWindow(t, f, false)
		saShownAgain(t, root, tt)
		if got := tsHas(tt, "Paired devices"); got != (len(devices) > 0) {
			t.Fatalf("the group of the devices is shown: %v, and the computer names %d devices; the frame shows %q", got, len(devices), tt.Texts())
		}
		rows := saOffsets(t, tt, 40)
		return rows
	}
	without := rise(t, nil)
	with := rise(t, []remote.Device{firefox()})
	for frame := range without {
		for i := range saTitles {
			if math.Abs(with[frame][i]-without[frame][i]) > 0.05 {
				t.Errorf("frame %d: %s is %.2f dp below its place with the group of the devices above it, and %.2f without it: the group took a turn that is not its own",
					frame, saTitles[i], with[frame][i], without[frame][i])
			}
		}
	}
}

// saIcons are the scales of the icons of the settings that pulse, by the name of the icon, as the rows are made.
type saIcons map[string]*ui.Animated

// saRecord has the icons of the rows that are made while the test runs told, as the scale that moves each.
func saRecord(t *testing.T) saIcons {
	t.Helper()
	icons := saIcons{}
	kit.PulsingIconSeen = func(icon string, scale *ui.Animated) { icons[icon] = scale }
	t.Cleanup(func() { kit.PulsingIconSeen = nil })
	return icons
}

// scale is how large the icon is: 1 for one that no row has made.
func (icons saIcons) scale(name string) float64 {
	if scale := icons[name]; scale != nil {
		return float64(scale.Peek())
	}
	return 1
}

// swollen is the most that an icon other than the named has swollen to, which is 1 where none has.
func (icons saIcons) swollen(except string) (most float64, name string) {
	most = 1
	for each := range icons {
		if each != except && icons.scale(each) > most {
			most, name = icons.scale(each), each
		}
	}
	return most, name
}

// saSwell draws the frames that the pulse of the icon takes, a 16 ms apart, from the first in which it has swollen, as a touch sets it off
// (the computer may answer a few frames later), and says its scale in each of 60, and the most that any other icon swelled to.
func saSwell(t *testing.T, tt *ui.Tester, icons saIcons, icon string) (scales []float64, others float64) {
	t.Helper()
	others = 1
	note := func() {
		if most, _ := icons.swollen(icon); most > others {
			others = most
		}
	}
	for range 600 {
		if icons.scale(icon) > 1.002 {
			break
		}
		time.Sleep(2 * time.Millisecond)
		tt.Advance(0)
		note()
	}
	if icons.scale(icon) <= 1.002 {
		t.Fatalf("the icon %q never swelled; the frame shows %q", icon, tt.Texts())
	}
	for range 60 {
		scales = append(scales, icons.scale(icon))
		tt.Advance(0)
		note()
	}
	return scales, others
}

// saPulseOnce holds the scales of an icon that pulsed to what a pulse is: it swelled to kit.PulseScale and a little past, once, was held,
// and went back to its size.
func saPulseOnce(t *testing.T, what string, scales []float64) {
	t.Helper()
	peak, at := 0.0, 0
	for i, scale := range scales {
		if scale > peak {
			peak, at = scale, i
		}
	}
	if peak < kit.PulseScale-0.03 || peak > kit.PulseScale+0.05 {
		t.Errorf("%s: the icon swelled to %.3f at the most, and it swells to %.2f; the scales: %.3f", what, peak, kit.PulseScale, scales)
	}
	for i := 1; i <= at; i++ {
		if scales[i] < scales[i-1]-0.0005 {
			t.Errorf("%s: frame %d: the icon shrank from %.4f to %.4f on its way to the peak", what, i, scales[i-1], scales[i])
		}
	}
	runs, run := 0, 0
	for _, scale := range scales {
		if scale > 1.05 {
			if run == 0 {
				runs++
			}
			run++
		} else {
			run = 0
		}
	}
	if runs != 1 {
		t.Errorf("%s: the icon swelled %d times, and a change pulses once", what, runs)
	}
	if last := scales[len(scales)-1]; math.Abs(last-1) > 0.002 {
		t.Errorf("%s: the icon is %.4f of its size at the end, and it goes back to it", what, last)
	}
}

// saStand holds a window of the settings after a pulse to what rest is: no frame asked for, no timer kept, no frame drawn in the next second.
func saStand(t *testing.T, tt *ui.Tester, what string) {
	t.Helper()
	tt.Advance(time.Second)
	if tt.Animating() || tt.FrameRequested() {
		t.Errorf("%s: the window still asks for frames (animating %v, requested %v)", what, tt.Animating(), tt.FrameRequested())
	}
	if n := framesIn(tt, time.Second); n != 0 {
		t.Errorf("%s: %d frames were drawn at rest", what, n)
	}
}

// saAnswered waits, in real time and without moving the clock of the window, until the computer has the change that starts with prefix
// and the window has taken in its answer, which follows the change at once but in real time: an answer that comes while a test counts
// the frames of a window asks for one at a time of its own, which is no motion of the settings.
func saAnswered(t *testing.T, tt *ui.Tester, f *tsFake, prefix string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		for _, call := range f.tsRecorded() {
			if strings.HasPrefix(call, prefix) {
				for range 25 {
					time.Sleep(2 * time.Millisecond)
					tt.Advance(0)
				}
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("the computer did not receive %s", prefix)
		}
		time.Sleep(time.Millisecond)
	}
}

// saQuiet draws frames until the window has asked for none for 60 ms of real time, for 5 s at the most, so that what a refresh asked of
// the computer, and which answers in real time, is all in before a test says that the window is at rest.
func saQuiet(t *testing.T, tt *ui.Tester) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for quiet := 0; quiet < 6; {
		tt.Advance(100 * time.Millisecond)
		if tt.Animating() || tt.FrameRequested() {
			quiet = 0
		} else {
			quiet++
		}
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// saPulseWindow is a window of 480 by 200 dp whose view is build, with the theme of the kit: one whose springs move, or where reduced is set
// a system that asks for less motion.
func saPulseWindow(t *testing.T, reduced bool, build func(k kit.Ctx)) *ui.Tester {
	t.Helper()
	env := kit.NewEnv(kit.NewTheme(settings.DefaultSeedColor, false, false, 1))
	k := kit.Ctx{Env: env}
	tt := ui.NewTesterWith(func() { build(k) }, 480, 200, ui.TesterOptions{
		ReduceMotion: reduced, Preferences: ui.Preferences{ReduceMotion: reduced, TextScale: 1},
	})
	t.Cleanup(func() {
		checkReactive(t, tt)
		tt.Close()
	})
	return tt
}

// saIcon is the box that an icon would be, with the pulse that value asks for.
func saIcon[T comparable](k kit.Ctx, name string, value func() T, when func(now, before T) bool) {
	kit.PulseIconOn(k, name, ui.Box().Style(s.Width(24), s.Height(24)), value, when)
}

// A setting that changes pulses once: its icon swells to kit.PulseScale on the fast spatial spring, is held for kit.PulseHold and goes back on
// the same spring, is the size that it was after, and no timer and no frame is left. What the row is made with is no change.
func TestThePulseOfAnIconOfTheSettingsSwellsOnceAndGoesBack(t *testing.T) {
	icons := saRecord(t)
	value := ui.NewSignal("system")
	tt := saPulseWindow(t, false, func(k kit.Ctx) { saIcon(k, "language", value.Get, nil) })
	tt.Frame()
	if icons["language"] == nil {
		t.Fatal("a window that moves has no pulse")
	}
	for range 20 {
		tt.Frame()
		if got := icons.scale("language"); got != 1 {
			t.Fatalf("the icon is %.3f of its size before anything changed: what the row is made with is no change", got)
		}
	}
	value.Set("english")
	var scales []float64
	for range 56 {
		tt.Frame()
		scales = append(scales, icons.scale("language"))
	}
	t.Logf("the scale of the icon, a frame at a time: %.3f", scales)
	saPulseOnce(t, "a setting that changed", scales)
	// It is held for kit.PulseHold before it goes back: swollen for at least that, less a frame or two, and not for ever.
	held := 0
	for _, scale := range scales {
		if scale > 1.05 {
			held++
		}
	}
	if hold := time.Duration(held) * 16 * time.Millisecond; hold < kit.PulseHold-32*time.Millisecond || hold > 480*time.Millisecond {
		t.Errorf("the icon stayed swollen for %v: it is held for %v and goes back on a fast spring", hold, kit.PulseHold)
	}
	saStand(t, tt, "the icon once it pulsed")
	if tt.Timers() != 0 {
		t.Errorf("the pulse keeps %d timers once it is over", tt.Timers())
	}
}

// A change that comes while the icon pulses takes over from where it is: the size does not jump, and the icon goes back after the last
// change. A change that the pulse is not asked for (when) pulses nothing, and the first thing that a card says of what the computer has is
// no change, as the card is made before the computer answers.
func TestAPulseThatIsAskedAgainTakesOverFromWhereItIsAndTheOnesNotAskedForAreNone(t *testing.T) {
	icons := saRecord(t)
	value := ui.NewSignal("a")
	tt := saPulseWindow(t, false, func(k kit.Ctx) { saIcon(k, "options", value.Get, nil) })
	tt.Frame()
	value.Set("b")
	var scales []float64
	for i := range 90 {
		tt.Frame()
		if i == 6 {
			value.Set("c")
		}
		scales = append(scales, icons.scale("options"))
	}
	for i := 1; i < len(scales); i++ {
		if math.Abs(scales[i]-scales[i-1]) > 0.06 {
			t.Errorf("frame %d: the icon jumped from %.3f to %.3f where a change took over from another", i, scales[i-1], scales[i])
		}
	}
	// The icon is swollen once, from the first change to a while after the second: the pulse of the second takes over from the first.
	runs, run := 0, 0
	for _, scale := range scales {
		if scale > 1.05 {
			if run == 0 {
				runs++
			}
			run++
		} else {
			run = 0
		}
	}
	if runs != 1 {
		t.Errorf("two changes in a row swelled the icon %d times, and the second takes over from the first: %.3f", runs, scales)
	}
	if last := scales[len(scales)-1]; math.Abs(last-1) > 0.002 {
		t.Errorf("the icon is %.4f of its size at the end", last)
	}
	saStand(t, tt, "the icon once it pulsed twice")

	// What the computer says: nothing, then the setting, then another.
	says := ui.NewSignal(settingsSaid{})
	tt = saPulseWindow(t, false, func(k kit.Ctx) { saIcon(k, "terminal", says.Get, settingsChanged) })
	tt.Frame()
	says.Set(settingsSaid{text: "/usr/bin/vfox", said: true})
	for range 40 {
		tt.Frame()
		if got := icons.scale("terminal"); got != 1 {
			t.Fatalf("the icon is %.3f of its size as the computer says the setting for the first time: that is the setting that the card is made to show", got)
		}
	}
	says.Set(settingsSaid{text: "/usr/bin/vfox", said: true})
	says.Set(settingsSaid{text: "/opt/vfox", said: false})
	tt.Advance(time.Second)
	if got := icons.scale("terminal"); got != 1 {
		t.Fatalf("the icon is %.3f of its size where the computer says nothing, which is no setting that changed", got)
	}
	says.Set(settingsSaid{text: "/opt/vfox", said: true})
	says.Set(settingsSaid{text: "/usr/local/bin/vfox", said: true})
	scales = nil
	for range 40 {
		tt.Frame()
		scales = append(scales, icons.scale("terminal"))
	}
	saPulseOnce(t, "another thing that the computer says", scales)
}

// Where the system asks for less motion the icon does not pulse, and the row shows what changed in one frame, and no more.
func TestThePulseMovesNothingWhereTheSystemAsksForLessMotion(t *testing.T) {
	icons := saRecord(t)
	value := ui.NewSignal("a")
	tt := saPulseWindow(t, true, func(k kit.Ctx) { saIcon(k, "options", value.Get, nil) })
	tt.Advance(time.Second)
	value.Set("b")
	for range 40 {
		tt.Frame()
		if got := icons.scale("options"); got != 1 {
			t.Fatalf("the icon is %.3f of its size where the system asks for less motion", got)
		}
	}
	if tt.Animating() || tt.FrameRequested() {
		t.Errorf("a change asked for frames where the system asks for less motion")
	}
}

// The icon of a row that is made pulses once its setting changes, and not as the page is made and its data comes: none swells as the tab
// loads what the computer says, whichever row is made after the answer.
func TestTheIconsOfTheSettingsDoNotPulseAsTheTabLoads(t *testing.T) {
	icons := saRecord(t)
	f := settingsServer(t)
	settingsListening(f)
	f.web.Lightweight = true
	root, tt := saWindow(t, f, false)
	most := 1.0
	deadline := time.Now().Add(5 * time.Second)
	for !tsHas(tt, "Quit") || !tsHas(tt, "legacyVersionFile.enable") || !tsHas(tt, "/usr/bin/vfox") {
		if time.Now().After(deadline) {
			t.Fatalf("the settings were not loaded; the frame shows %q", tt.Texts())
		}
		time.Sleep(2 * time.Millisecond)
		tt.Advance(0)
		for name := range icons {
			most = max(most, icons.scale(name))
		}
	}
	for range 60 {
		tt.Advance(0)
		for name := range icons {
			most = max(most, icons.scale(name))
		}
	}
	settingsWaitLoaded(t, root)
	if most != 1 {
		t.Errorf("an icon swelled to %.3f as the settings loaded", most)
	}
	for _, icon := range []string{"otherDevices", "lightweight", "language", "globalScope", "terminal", "environment"} {
		if icons[icon] == nil {
			t.Errorf("the icon %q has no pulse; the icons that pulse are %v", icon, slices.Sorted(func(yield func(string) bool) {
				for name := range icons {
					if !yield(name) {
						return
					}
				}
			}))
		}
	}
	motionRest(t, tt, "the settings once they loaded")
}

// The cards that show what the computer has are made before the computer has answered, and what it says first is no change: the answer of
// the settings is held until the cards are in the frame, and none of their icons swells as it comes.
func TestTheIconsOfTheCardsThatShowTheComputerDoNotPulseAsItAnswers(t *testing.T) {
	icons := saRecord(t)
	f := settingsServer(t)
	release := f.tsHold(t, "/api/settings")
	_, tt := saWindow(t, f, false)
	tsWaitText(t, tt, "Quit")
	tsWaitText(t, tt, "legacyVersionFile.enable")
	tsSettle(tt)
	for _, icon := range []string{"language", "terminal", "environment"} {
		if icons[icon] == nil {
			t.Fatalf("the card of %q is not made before the computer answered; the frame shows %q", icon, tt.Texts())
		}
	}
	if tsHas(tt, "/usr/bin/vfox") {
		t.Fatal("the computer's executable is shown before it answered")
	}
	release()
	most := 1.0
	deadline := time.Now().Add(5 * time.Second)
	for !tsHas(tt, "/usr/bin/vfox") {
		if time.Now().After(deadline) {
			t.Fatalf("the answer of the settings did not come; the frame shows %q", tt.Texts())
		}
		time.Sleep(2 * time.Millisecond)
		tt.Advance(0)
		for name := range icons {
			most = max(most, icons.scale(name))
		}
	}
	for range 60 {
		tt.Advance(0)
		for name := range icons {
			most = max(most, icons.scale(name))
		}
	}
	if most != 1 {
		t.Errorf("an icon swelled to %.3f as the computer said what it has for the first time", most)
	}
}

// swollenOnce touches the settings with touch, which a person does, and holds the pulse of the icon that it says to what a pulse is, and
// the others to none.
func swollenOnce(t *testing.T, tt *ui.Tester, icons saIcons, icon, what string, touch func()) {
	t.Helper()
	touch()
	scales, others := saSwell(t, tt, icons, icon)
	t.Logf("%s: the scale of the icon %q, a frame at a time: %.3f", what, icon, scales)
	saPulseOnce(t, what, scales)
	if others > 1.0005 {
		t.Errorf("%s: another icon swelled to %.3f: only the icon of the row that changed pulses", what, others)
	}
}

// A setting that changes pulses the icon of its row once: the switch of the lightweight mode and that of the access of other devices, as
// they are chosen, which the row shows before the computer has answered; the language of the application, as it is chosen; and the language
// of the screens, which the phone keeps. A setting that the computer changes pulses the icon of its card once the phone reads it. (Keeping
// other devices out, and another port, end the session of this phone, which leaves the settings for the pairing: no icon pulses then.)
func TestAChangedSettingPulsesTheIconOfItsRowOnce(t *testing.T) {
	setup := func(t *testing.T, listening bool) (*tsFake, *Root, *ui.Tester, saIcons) {
		t.Helper()
		icons := saRecord(t)
		f := settingsServer(t)
		if listening {
			settingsListening(f)
		}
		root, tt := saWindow(t, f, false)
		settingsWaitLoaded(t, root)
		settingsWaitSections(t, tt)
		return f, root, tt, icons
	}
	// changeOnComputer changes what the computer has and has the phone read it, as a person does at the computer.
	changeOnComputer := func(root *Root, f *tsFake, change func()) func() {
		return func() {
			f.mu.Lock()
			change()
			f.mu.Unlock()
			root.service.Refresh()
		}
	}
	choice := func(t *testing.T, root *Root, tt *ui.Tester, name string, which int) *kit.Node {
		t.Helper()
		tt.Scroll(ui.Point{X: 180, Y: 400}, 0, 900)
		settle(tt)
		var found []*kit.Node
		for _, n := range nodes(root, tt) {
			if n.Choice && n.Name == name {
				found = append(found, n)
			}
		}
		if len(found) <= which {
			t.Fatalf("%d choices of %s, and one at %d is wanted; the frame shows %q", len(found), name, which, tt.Texts())
		}
		return found[which]
	}
	t.Run("the lightweight mode", func(t *testing.T) {
		f, root, tt, icons := setup(t, true)
		n, on := switchOf(t, root, tt, "Lightweight mode")
		if on {
			t.Fatal("the lightweight mode is on before it is chosen")
		}
		swollenOnce(t, tt, icons, "lightweight", "the lightweight mode chosen", func() { clickNode(t, tt, n) })
		settingsWaitCall(t, tt, f, `PUT /api/web {"lightweight":true}`)
		saStand(t, tt, "the settings after the lightweight mode was chosen")
	})
	t.Run("the access of other devices", func(t *testing.T) {
		f, _, tt, icons := setup(t, false)
		if err := tt.Click("Other devices"); err != nil {
			t.Fatalf("Click(Other devices): %v", err)
		}
		tsWaitText(t, tt, "Allow other devices?")
		swollenOnce(t, tt, icons, "otherDevices", "the access of other devices allowed", func() {
			if err := tt.Click("Allow"); err != nil {
				t.Fatalf("Click(Allow): %v", err)
			}
		})
		settingsWaitCall(t, tt, f, `PUT /api/web {"remote":true}`)
		saStand(t, tt, "the settings after other devices were allowed")
	})
	t.Run("the language of the application", func(t *testing.T) {
		f, root, tt, icons := setup(t, false)
		chinese := choice(t, root, tt, "简体中文", 0)
		swollenOnce(t, tt, icons, "language", "the language of the application chosen", func() { clickNode(t, tt, chinese) })
		settingsWaitCall(t, tt, f, "PUT /api/settings")
		saStand(t, tt, "the settings after the language of the application was chosen")
	})
	t.Run("the language of the screens", func(t *testing.T) {
		_, root, tt, icons := setup(t, false)
		chinese := choice(t, root, tt, "简体中文", 1)
		swollenOnce(t, tt, icons, "globalScope", "the language of the screens chosen", func() { clickNode(t, tt, chinese) })
	})
	t.Run("the language of the application, changed on the computer", func(t *testing.T) {
		f, root, tt, icons := setup(t, false)
		swollenOnce(t, tt, icons, "language", "the language changed on the computer", changeOnComputer(root, f, func() { f.settings.Language = remote.LanguageSimplifiedChinese }))
		saStand(t, tt, "the settings after the language was changed on the computer")
	})
	t.Run("the vfox executable, changed on the computer", func(t *testing.T) {
		f, root, tt, icons := setup(t, false)
		swollenOnce(t, tt, icons, "terminal", "the executable changed on the computer", changeOnComputer(root, f, func() { f.settings.VfoxExecutable = "/opt/vfox/bin/vfox" }))
		saStand(t, tt, "the settings after the executable was changed on the computer")
	})
	t.Run("the environment variables, changed on the computer", func(t *testing.T) {
		f, root, tt, icons := setup(t, false)
		swollenOnce(t, tt, icons, "environment", "the environment changed on the computer", changeOnComputer(root, f, func() { f.settings.ExtraEnvironment["VFOX_HOME"] = "/data/vfox" }))
		saStand(t, tt, "the settings after the environment was changed on the computer")
	})
	t.Run("a read that finds what it found before", func(t *testing.T) {
		_, root, tt, icons := setup(t, true)
		most := 1.0
		root.service.Refresh()
		for range 80 {
			time.Sleep(2 * time.Millisecond)
			tt.Advance(0)
			for name := range icons {
				most = max(most, icons.scale(name))
			}
		}
		if most != 1 {
			t.Errorf("an icon swelled to %.3f where the computer says what it said before", most)
		}
	})
}

// Where the system asks for less motion no icon pulses as a setting changes, and nothing asks for a frame once the change is shown.
func TestNoIconOfTheSettingsPulsesWhereTheSystemAsksForLessMotion(t *testing.T) {
	icons := saRecord(t)
	f := settingsServer(t)
	root, tt := saWindow(t, f, true)
	settingsWaitLoaded(t, root)
	settingsWaitSections(t, tt)
	n, _ := switchOf(t, root, tt, "Lightweight mode")
	clickNode(t, tt, n)
	settingsWaitCall(t, tt, f, `PUT /api/web {"lightweight":true}`)
	f.mu.Lock()
	f.settings.VfoxExecutable = "/opt/vfox/bin/vfox"
	f.mu.Unlock()
	root.service.Refresh()
	tsWaitText(t, tt, "/opt/vfox/bin/vfox")
	saQuiet(t, tt)
	// The icons are told as the rows are made, and the pulse of each reads the preference as its value changes, not as it is made
	// (kit.NewPulse): what is kept is that none swells.
	if most, name := icons.swollen(""); most > 1 {
		t.Errorf("the icon %q swelled to %.3f where the system asks for less motion", name, most)
	}
	motionRest(t, tt, "the settings with less motion once a setting changed")
}

// A window that has lost the focus, or is hidden, is asked for no frame by what a touch woke: the springs that were moving end (they ask
// for no more than the second that they need), and no timer is left that would wake them again.
func TestTheMotionOfTheSettingsAsksForNothingWhereTheWindowLosesTheFocus(t *testing.T) {
	asleep := map[string]func(tt *ui.Tester){
		"loses the focus": func(tt *ui.Tester) { tt.SetWindowActive(false) },
		"is hidden":       func(tt *ui.Tester) { tt.SetWindowHidden(true) },
	}
	for name, sleep := range asleep {
		t.Run("the sections, as the window "+name, func(t *testing.T) {
			f := settingsServer(t)
			root, tt := saWindow(t, f, false)
			saShownAgain(t, root, tt)
			tt.Advance(48 * time.Millisecond)
			if !tt.Animating() {
				t.Fatal("the sections are not awake 48 ms after the tab was shown")
			}
			sleep(tt)
			tt.Advance(time.Second)
			if n := framesIn(tt, 2*time.Second); n != 0 || tt.Animating() || tt.FrameRequested() || tt.Timers() != 0 {
				t.Errorf("the window %s, and 1 s later it drew %d frames in 2 s (animating %v, requested %v, %d timers)", name, n, tt.Animating(), tt.FrameRequested(), tt.Timers())
			}
		})
		t.Run("the icon, as the window "+name, func(t *testing.T) {
			icons := saRecord(t)
			f := settingsServer(t)
			root, tt := saWindow(t, f, false)
			settingsWaitLoaded(t, root)
			settingsWaitSections(t, tt)
			n, _ := switchOf(t, root, tt, "Lightweight mode")
			clickNode(t, tt, n)
			for range 3 {
				tt.Advance(0)
			}
			if icons.scale("lightweight") <= 1.002 {
				t.Fatalf("the icon has not swollen three frames after the choice: %.4f", icons.scale("lightweight"))
			}
			saAnswered(t, tt, f, `PUT /api/web {"lightweight":true}`)
			sleep(tt)
			tt.Advance(time.Second)
			if n := framesIn(tt, 2*time.Second); n != 0 || tt.Animating() || tt.FrameRequested() || tt.Timers() != 0 {
				t.Errorf("the window %s, and 1 s later it drew %d frames in 2 s (animating %v, requested %v, %d timers)", name, n, tt.Animating(), tt.FrameRequested(), tt.Timers())
			}
		})
	}
}

// A frame of the window at rest allocates nothing, and one in which an icon pulses allocates what the toolkit allocates to move a pose.
func TestThePulseOfAnIconOfTheSettingsAllocatesNothingPerFrameOfItsOwn(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector allocates more")
	}
	icons := saRecord(t)
	value := ui.NewSignal(0)
	tt := saPulseWindow(t, false, func(k kit.Ctx) { saIcon(k, "language", value.Get, nil) })
	tt.Advance(time.Second)
	rest := testing.AllocsPerRun(40, func() { tt.Advance(motionFrame) })
	value.Set(1)
	tt.Advance(motionFrame)
	before := tt.Stats().Frames
	awake := testing.AllocsPerRun(10, func() { tt.Advance(motionFrame) })
	if drawn := tt.Stats().Frames - before; drawn < 10 {
		t.Fatalf("the icon is not awake: %d frames were drawn in 11 steps (scale %.3f)", drawn, icons.scale("language"))
	}
	t.Logf("allocations per frame: %.0f at rest, %.0f with an icon pulsing", rest, awake)
	if rest != 0 {
		t.Errorf("a frame of a window at rest allocates %.0f times", rest)
	}
	if awake > 6 {
		t.Errorf("a frame with an icon pulsing allocates %.0f times", awake)
	}
}

// saCost draws frames of the window, in each of which something moves, and says what each costs the software renderer, drawn as a frame
// that is shown is (Image): the median and the 95th percentile of the best of five attempts, which is the one that came nearest the
// budgets, as a frame that waited for a core is no frame of the page. The budgets of an attempt are those of the machine as it was in it
// (frametime.Machine.Budget), which is measured in each, as the processor may have been busy at one moment and not at the next: the
// machine of the attempt that is kept is the third thing that it gives.
func saCost(t *testing.T, attempt func() []time.Duration) (median, p95 time.Duration, machine frametime.Machine) {
	t.Helper()
	budgetMedian, budgetP95 := 8*time.Millisecond, 16*time.Millisecond
	var best float64
	for i := range 5 {
		now := frameMachine(t)
		times := attempt()
		slices.Sort(times)
		m, p := times[len(times)/2], times[min(len(times)*95/100, len(times)-1)]
		if sc := max(float64(m)/float64(now.Budget(budgetMedian)), float64(p)/float64(now.Budget(budgetP95))); i == 0 || sc < best {
			median, p95, best, machine = m, p, sc, now
		}
		if best <= 0.5 {
			break
		}
	}
	return median, p95, machine
}

// The frames of the settings coming in, and those of an icon that pulses, cost the software renderer what the budgets say: 8 ms at the
// median and 16 ms at the 95th percentile (docs/en/dev/design-system.md#motion), in a window of the phone's size, and no more than 2.5
// times what a frame costs where nothing moves, unless it costs a millisecond or less. The two times are those of the machine that the
// budgets were set on, and stretch where the machine that draws is slower (frametime.Machine.Budget, up to three times), as the
// millisecond does: the ratio is the same on every machine.
func TestTheFramesOfTheSettingsAreWithinTheBudgets(t *testing.T) {
	frametime.Skip(t)
	const ratio = 2.5
	still := func(tt *ui.Tester) (median, p95 time.Duration) {
		median, p95, _ = saCost(t, func() []time.Duration {
			var times []time.Duration
			for range 60 {
				start := time.Now()
				tt.Advance(0)
				tt.Image()
				times = append(times, time.Since(start))
			}
			return times
		})
		return median, p95
	}
	check := func(t *testing.T, what string, moves, rest [2]time.Duration, m frametime.Machine) {
		t.Helper()
		medianBudget, p95Budget := m.Budget(8*time.Millisecond), m.Budget(16*time.Millisecond)
		t.Logf("a frame of %s: %v at the median and %v at the 95th percentile; %v and %v where nothing moves (%v, so that the budgets are %v and %v)",
			what, moves[0], moves[1], rest[0], rest[1], m, medianBudget, p95Budget)
		if moves[0] > medianBudget {
			t.Errorf("a frame of %s costs %v at the median, over the %v of the budget", what, moves[0], medianBudget)
		}
		if moves[1] > p95Budget && float64(moves[1]) > ratio*float64(rest[1]) {
			t.Errorf("a frame of %s costs %v at the 95th percentile (budget %v), more than %.1f times the %v that it costs where nothing moves", what, moves[1], p95Budget, ratio, rest[1])
		}
		if moves[0] > m.Budget(time.Millisecond) && float64(moves[0]) > ratio*float64(rest[0]) {
			t.Errorf("a frame of %s costs %v at the median, more than %.1f times the %v that it costs where nothing moves", what, moves[0], ratio, rest[0])
		}
	}
	// A tab does not come in alone: it slides in from the side as a whole, as every tab does, for 0.7 s, which costs 7 to 8 ms of each
	// frame with the sections rising and without them. The rise is a pose that has the processor paint the sections again where they are,
	// which the slide has it do as it is, so that it adds nothing to a frame of it: the frames of the tab coming in are those of two
	// windows, the one whose sections rise and the one whose sections do not, drawn one after the other, so that whatever else the machine
	// does falls on both, and they cost the same. The second section is where it is, 6 frames in, so that the two flows are known to differ
	// in what they should: the one with the rise has it on its way.
	coming := func(t *testing.T) (with, without time.Duration, topWith, topWithout float32) {
		t.Helper()
		window := func(rise bool) (*Root, *ui.Tester) {
			saRise(t, rise)
			f := settingsServer(t)
			settingsListening(f)
			root, tt := saWindow(t, f, false)
			settingsWaitSections(t, tt)
			tabGoes(t, root, tt, app.TabProjects)
			tt.Advance(time.Second)
			return root, tt
		}
		rootWith, ttWith := window(true)
		rootWithout, ttWithout := window(false)
		saRise(t, true)
		tabGoes(t, rootWith, ttWith, app.TabSettings)
		saRise(t, false)
		tabGoes(t, rootWithout, ttWithout, app.TabSettings)
		draw := func(tt *ui.Tester) time.Duration {
			start := time.Now()
			tt.Advance(0)
			tt.Image()
			return time.Since(start)
		}
		top := func(tt *ui.Tester) float32 {
			box, ok := tt.Find(saTitles[1])
			if !ok {
				t.Fatalf("the tab does not show %q: %q", saTitles[1], tt.Texts())
			}
			return box.Y
		}
		var timesWith, timesWithout []time.Duration
		for frame := range 40 {
			timesWith = append(timesWith, draw(ttWith))
			timesWithout = append(timesWithout, draw(ttWithout))
			if frame == 6 {
				topWith, topWithout = top(ttWith), top(ttWithout)
			}
		}
		slices.Sort(timesWith)
		slices.Sort(timesWithout)
		return timesWith[len(timesWith)/2], timesWithout[len(timesWithout)/2], topWith, topWithout
	}
	t.Run("the sections coming in", func(t *testing.T) {
		// The attempt that came nearest, of five: a frame that waited for a core is no frame of the page.
		var with, without time.Duration
		var topWith, topWithout float32
		for attempt := range 5 {
			w, wo, tw, two := coming(t)
			if attempt == 0 || float64(w)/float64(wo) < float64(with)/float64(without) {
				with, without, topWith, topWithout = w, wo, tw, two
			}
			if float64(with)/float64(without) <= 1.1 {
				break
			}
		}
		t.Logf("a frame of the settings tab sliding in, at the median: %v without the rise of its sections, %v with it", without, with)
		if topWith-topWithout < 1 {
			t.Fatalf("the second section is %.2f dp from its place 6 frames in with the rise and %.2f dp without it: the rise is not what differs", topWith, topWithout)
		}
		if ratio := float64(with) / float64(without); ratio > 1.25 {
			t.Errorf("a frame of the tab coming in costs %v with the sections rising and %v without them: %.2f times, where the rise adds nothing to a frame that is painted again whole", with, without, ratio)
		}
	})
	// The sections rising alone, in a window that holds the tab and nothing else, so that nothing slides: this is what the rise costs of
	// itself, which no flow of the application shows, and is logged and held to nothing.
	t.Run("the sections rising alone", func(t *testing.T) {
		f := settingsServer(t)
		settingsListening(f)
		root := tsRoot(t, f)
		pairStartService(t, root)
		part := func() *ui.Tester { return newPartTester(t, root, func(k kit.Ctx) { root.settingsTab(k) }) }
		loaded := part()
		tsWaitText(t, loaded, "Quit")
		tsWaitText(t, loaded, "legacyVersionFile.enable")
		tsSettle(loaded)
		restMedian, restP95 := still(loaded)
		median, p95, _ := saCost(t, func() []time.Duration {
			tt := part()
			var times []time.Duration
			for range 40 {
				start := time.Now()
				tt.Advance(0)
				tt.Image()
				times = append(times, time.Since(start))
			}
			return times
		})
		t.Logf("a frame of the settings as their sections rise alone: %v at the median and %v at the 95th percentile; %v and %v at rest", median, p95, restMedian, restP95)
	})
	t.Run("an icon pulsing", func(t *testing.T) {
		icons := saRecord(t)
		f := settingsServer(t)
		settingsListening(f)
		root, tt := saWindow(t, f, false)
		settingsWaitLoaded(t, root)
		settingsWaitSections(t, tt)
		restMedian, restP95 := still(tt)
		on := false
		median, p95, machine := saCost(t, func() []time.Duration {
			f.mu.Lock()
			on = !on
			f.settings.VfoxExecutable = map[bool]string{true: "/opt/vfox/bin/vfox", false: "/usr/bin/vfox"}[on]
			f.mu.Unlock()
			root.service.Refresh()
			var times []time.Duration
			for range 200 {
				time.Sleep(time.Millisecond)
				start := time.Now()
				tt.Advance(0)
				tt.Image()
				if icons.scale("terminal") > 1.002 {
					times = append(times, time.Since(start))
				}
				if len(times) == 24 {
					break
				}
			}
			if len(times) < 12 {
				t.Fatalf("the icon swelled in %d frames only", len(times))
			}
			tt.Advance(time.Second)
			return times
		})
		check(t, "the settings as an icon pulses", [2]time.Duration{median, p95}, [2]time.Duration{restMedian, restP95}, machine)
	})
}
