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

// The rows of the mirror of GitHub and of the folder of the versions pulse as their settings change, as the rows of the other settings
// do (docs/en/dev/design-system.md#settings-in-motion): the icon swells to kit.PulseScale and goes back, and the row swells to
// kit.PulseRowScale round its middle, whoever changes the setting (the person, a terminal, another device). They do not for the value
// that they are made with, for the folder that is read after the row is made (vfox says where it puts the versions where the setting is
// not set), nor for a value that is read again as it was. The icons are not drawn in the tests, so what is read of them is the scale
// that moves each (kit.PulsingIconSeen).

import (
	"strings"
	"sync"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The titles of the two rows, and what the other rows of the configuration that a change must not move are called.
const (
	cpGithub  = "GitHub mirror of vfox"
	cpStorage = "SDK storage directory"
	cpOther   = "Plugin registry"

	cpMirror = "https://gh-proxy.org/https://github.com"
	cpFolder = "/data/sdks"
)

// vfoxConfig is a vfox whose configuration the test changes as a terminal, another device or the application does: what `vfox config
// --list` says of the mirror of GitHub and of the folder of the versions, and the folder that vfox puts them in, which it says for
// itself where the setting is not set.
type vfoxConfig struct {
	mu                      sync.Mutex
	github, storage, folder string
}

// say is what the configuration holds of the two settings, as vfox lists them.
func (c *vfoxConfig) say() core.ProcessOutput {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := testsupport.FixtureOutput("config-list", 0)
	out.Stdout = strings.Replace(out.Stdout, "github.baseUrl = ", "github.baseUrl = "+c.github, 1)
	out.Stdout = strings.Replace(out.Stdout, "storage.sdkPath = ", "storage.sdkPath = "+c.storage, 1)
	return out
}

// change sets what the configuration holds, from the next time that it is read.
func (c *vfoxConfig) change(github, storage, folder string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.github, c.storage, c.folder = github, storage, folder
}

// runner is the vfox of the fixtures that says what the configuration holds, and sets the mirror of GitHub as the person is asked to.
func (c *vfoxConfig) runner() *testsupport.FakeProcessRunner {
	return testsupport.FixtureRunner().
		OnDynamic("config --list", c.say).
		OnDynamic("config storage.sdkPath", func() core.ProcessOutput {
			c.mu.Lock()
			defer c.mu.Unlock()
			return core.ProcessOutput{Stdout: c.folder + "\n"}
		}).
		OnDynamic("config github.baseUrl "+cpMirror, func() core.ProcessOutput {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.github = cpMirror
			return core.ProcessOutput{}
		})
}

// cpScales are the scales of the icons that pulse, by name and as a whole, in the order that they were made in: the icon of the mirror of
// GitHub is the second of the two that are called `mirror` (the mirror of the updates, which the page makes with its groups, is the first).
type cpScales struct {
	named map[string][]*mui.Animated
	order []cpMade
}

// cpMade is an icon that pulses, as the page made it.
type cpMade struct {
	name  string
	scale *mui.Animated
}

// count is how many icons called name were made.
func (s *cpScales) count(name string) int { return len(s.named[name]) }

// at is the scale of the first icon called name that pulses, or of the last where last is set; nil where there is none.
func (s *cpScales) at(name string, last bool) *mui.Animated {
	icons := s.named[name]
	if len(icons) == 0 {
		return nil
	}
	if last {
		return icons[len(icons)-1]
	}
	return icons[0]
}

// cpRecord has the icons that pulse tell the test of their scales, from now until the test ends.
func cpRecord(t *testing.T) *cpScales {
	t.Helper()
	scales := &cpScales{named: map[string][]*mui.Animated{}}
	kit.PulsingIconSeen = func(name string, scale *mui.Animated) {
		scales.named[name] = append(scales.named[name], scale)
		scales.order = append(scales.order, cpMade{name, scale})
	}
	t.Cleanup(func() { kit.PulsingIconSeen = nil })
	return scales
}

// cpApp is the application on the page of the settings, with the configuration of vfox loaded and the folder of the versions read, and
// its springs moving unless reduced says that the desktop asks for less motion. The rows made after the page was shown are those that
// the configuration brings.
func cpApp(t *testing.T, reduced bool, config *vfoxConfig) (*testApp, *cpScales) {
	t.Helper()
	scales := cpRecord(t)
	prefs := settings.DefaultSettings()
	prefs.Theme = settings.ThemeLight
	ta := newTestApp(t, config.runner(), 1280, 3400, settings.NewMemorySettingsStore(prefs))
	ta.start()
	ta.tester.SetPreferences(mui.Preferences{TextScale: 1, ReduceMotion: reduced})
	return ta, scales
}

// cpSteps draws frames, 16 ms apart, with a moment of real time between them for what vfox answers, until done says that the page shows
// what it waits for, and then for 700 ms of the clock, and has read say what the window shows after each of them.
func (ta *testApp) cpSteps(what string, done func() bool, read func()) {
	ta.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			ta.t.Fatalf("timed out waiting for %s (on screen: %q)", what, ta.tester.Texts())
		}
		time.Sleep(2 * time.Millisecond)
		ta.runMain()
		ta.tester.Frame()
		read()
	}
	ta.smSteps(700*time.Millisecond, func(time.Duration) { read() })
}

// cpShows says whether the window shows the text, as it was drawn in the last frame.
func (ta *testApp) cpShows(text string) func() bool {
	return func() bool {
		_, ok := ta.tester.Find(text)
		return ok
	}
}

// cpLeft is where the title of a row is drawn, the pose of the row included.
func (ta *testApp) cpLeft(title string) (float32, bool) {
	box, ok := ta.tester.Find(title)
	return box.X, ok
}

// cpWatch is what a test of rows that pulse follows while the window is drawn: where the title of each row is, the scale of its icon
// (icons says which one, as the row has it now: a row that goes and comes back has another), how far each row went to the left of where
// it was first drawn (swell) and to the right of it (past: the spring of the pulse goes a little past its end as the row goes back), and
// how far each icon swelled, at the most.
type cpWatch struct {
	t      *testing.T
	ta     *testApp
	titles []string
	// only are rows that are told by their icons alone, as the title of one is the words of another text of the page too.
	only  []string
	icons func(title string) *mui.Animated
	first map[string]float32
	swell map[string]float32
	past  map[string]float32
	peak  map[string]float32
}

// newRowWatch follows the rows of the titles, whose icons are the ones that icons gives (nil for a row whose icon is not made yet).
func newRowWatch(t *testing.T, ta *testApp, titles []string, icons func(title string) *mui.Animated) *cpWatch {
	t.Helper()
	return &cpWatch{
		t: t, ta: ta, titles: titles, icons: icons,
		first: map[string]float32{}, swell: map[string]float32{}, past: map[string]float32{}, peak: map[string]float32{},
	}
}

func newCPWatch(t *testing.T, ta *testApp, scales *cpScales) *cpWatch {
	t.Helper()
	if got := scales.count("mirror"); got != 2 {
		t.Fatalf("the page made %d icons of a mirror that pulse: the mirror of the updates and that of GitHub make two", got)
	}
	if got := scales.count("storage"); got != 1 {
		t.Fatalf("the page made %d icons of the folder of the versions that pulse, and makes one", got)
	}
	icons := map[string]*mui.Animated{cpGithub: scales.at("mirror", true), cpStorage: scales.at("storage", false)}
	return newRowWatch(t, ta, []string{cpGithub, cpStorage, cpOther}, func(title string) *mui.Animated { return icons[title] })
}

// reads is what is read after each frame.
func (w *cpWatch) read() {
	for _, title := range w.titles {
		left, ok := w.ta.cpLeft(title)
		if !ok {
			continue
		}
		if _, seen := w.first[title]; !seen {
			w.first[title] = left
		}
		w.swell[title] = max(w.swell[title], w.first[title]-left)
		w.past[title] = max(w.past[title], left-w.first[title])
		if icon := w.icons(title); icon != nil {
			w.peak[title] = max(w.peak[title], icon.Peek())
		}
	}
	for _, title := range w.only {
		if icon := w.icons(title); icon != nil {
			w.peak[title] = max(w.peak[title], icon.Peek())
		}
	}
}

// forget starts a new count of how far the rows and the icons went.
func (w *cpWatch) forget() {
	clear(w.swell)
	clear(w.past)
	clear(w.peak)
}

// swelled says whether the row of the title went a few dp to the left of its place, which the swell of a row round its middle does: the
// row is 1280 dp wide less its margins, so 2 per cent of the way from its middle to its title is a few dp, and never the 12 per cent of an
// icon.
func (w *cpWatch) swelled(title string) bool {
	return w.swell[title] >= 1 && w.swell[title] <= 25
}

// pulsed says whether the icon of the row swelled to the scale of a pulse.
func (w *cpWatch) pulsed(title string) bool { return w.peak[title] >= kit.PulseScale-0.02 }

// stays says that neither the row of the title nor its icon moved.
func (w *cpWatch) stays(what, title string) {
	w.t.Helper()
	if w.swell[title] > 0.01 || w.past[title] > 0.01 || w.peak[title] > 1.001 {
		w.t.Errorf("%s: the row of %q swelled by %.2f dp (and went %.2f dp past its place) and its icon to %.3f, and its setting did not change",
			what, title, w.swell[title], w.past[title], w.peak[title])
	}
}

// moves checks that the row of the title and its icon pulsed once, as the setting that it holds changed, and that those of the others did not.
func (w *cpWatch) moves(what, title string, others ...string) {
	w.t.Helper()
	if !w.swelled(title) {
		w.t.Errorf("%s: the row of %q swelled by %.2f dp at the most: the row swells to %.2f round its middle, which is a few dp", what, title, w.swell[title], kit.PulseRowScale)
	}
	if !w.pulsed(title) {
		w.t.Errorf("%s: the icon of %q swelled to %.3f, and a pulse is %.2f", what, title, w.peak[title], kit.PulseScale)
	}
	// A spring goes a little past its end as the row goes back: by half a dp, where it swelled by seven.
	if w.past[title] > 1.5 {
		w.t.Errorf("%s: the row of %q went %.2f dp to the right of its place as it went back", what, title, w.past[title])
	}
	for _, other := range others {
		w.stays(what, other)
	}
}

// iconMoves is moves for a row that is told by its icon alone (cpWatch.only): the icon pulsed, and the rows of the others did not.
func (w *cpWatch) iconMoves(what, title string, others ...string) {
	w.t.Helper()
	if !w.pulsed(title) {
		w.t.Errorf("%s: the icon of %q swelled to %.3f, and a pulse is %.2f", what, title, w.peak[title], kit.PulseScale)
	}
	for _, other := range others {
		w.stays(what, other)
	}
}

// openConfig shows the settings, once the configuration of vfox is on them and the folder of the versions has been read, and watches
// what the window draws from there, which is the page as it is made: the rows must not move for what they are made with.
func openConfig(t *testing.T, reduced bool, config *vfoxConfig) (*testApp, *cpWatch) {
	t.Helper()
	ta, scales := cpApp(t, reduced, config)
	// The page is shown and nothing runs until the first frame, so that what the rows do as they are made is seen from the first.
	ta.smTouch("Settings")
	var w *cpWatch
	ta.cpSteps("the configuration and the folder of the versions", func() bool {
		return ta.cpShows(cpGithub)() && ta.cpShows(cpStorage)() && ta.cpShows(config.folder)() && scales.count("storage") == 1
	}, func() {
		if w == nil && scales.count("storage") == 1 {
			w = newCPWatch(t, ta, scales)
		}
		if w != nil {
			w.read()
		}
	})
	if w == nil {
		t.Fatalf("the page made no rows of the configuration: %q", ta.tester.Texts())
	}
	w.stays("the page as it is made", cpGithub)
	w.stays("the page as it is made", cpStorage)
	w.stays("the page as it is made", cpOther)
	smRests(t, ta, -1, "the page as it is made")
	return ta, w
}

// reload reads the configuration of vfox again, as the page does when a terminal or another device changed it, and draws frames until
// it is read and the window shows what it waits for.
func (ta *testApp) reload(what string, shows string, w *cpWatch) {
	ta.t.Helper()
	read := ta.app.model().VfoxConfig.Load()
	loaded := false
	ta.cpSteps(what, func() bool {
		select {
		case <-read:
			loaded = true
		default:
		}
		return loaded && (shows == "" || ta.cpShows(shows)())
	}, w.read)
}

// A setting that is changed on the computer pulses its row, the icon of it and the row as a whole, and the other rows do not; the page
// does not, as it is made, for the folder that is read after it or for a value that is read again as it was; and with less motion the
// new value is shown at once and nothing moves.
func TestTheRowsOfTheMirrorOfGitHubAndOfTheFolderPulseAsTheirSettingsChange(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		name := "moving"
		if reduced {
			name = "still"
		}
		t.Run(name, func(t *testing.T) {
			config := &vfoxConfig{folder: "/srv/sdks"}
			ta, w := openConfig(t, reduced, config)

			// The same value that is read again is no change.
			ta.reload("the configuration to be read again", "", w)
			w.stays("the configuration was read again as it was", cpGithub)
			w.stays("the configuration was read again as it was", cpStorage)
			w.stays("the configuration was read again as it was", cpOther)

			// The mirror of GitHub is set on the computer.
			config.change(cpMirror, "", "/srv/sdks")
			ta.reload("the mirror", cpMirror, w)
			if reduced {
				w.stays("the mirror was set where the desktop asks for less motion", cpGithub)
			} else {
				w.moves("the mirror was set", cpGithub, cpStorage, cpOther)
			}
			smRests(t, ta, -1, "the mirror was set")
			w.forget()

			// The folder is moved: the setting changes, and the folder that vfox says goes with it.
			config.change(cpMirror, cpFolder, cpFolder)
			ta.reload("the folder", cpFolder, w)
			if reduced {
				w.stays("the versions were moved where the desktop asks for less motion", cpStorage)
			} else {
				w.moves("the versions were moved", cpStorage, cpGithub, cpOther)
			}
			smRests(t, ta, -1, "the versions were moved")
			w.forget()

			// A mirror that is set to what it was is no change either.
			ta.reload("the configuration to be read once more", "", w)
			w.stays("the configuration was read once more as it was", cpGithub)
			w.stays("the configuration was read once more as it was", cpStorage)
			smRests(t, ta, -1, "the configuration was read once more")
		})
	}
}

// swells counts how often the scale of an icon rose and fell again: a pulse is one swell, and another that begins once the first has
// started to go back is a second.
type swells struct {
	count  int
	rising bool
	// turn is the highest that the scale has been since it began to rise, or the lowest since it began to fall.
	turn float32
}

// add takes the scale of the icon as it was drawn in a frame. A rise or a fall counts past a step that the spring of a pulse does not
// wobble by, which is far less than the swell of one (kit.PulseScale).
func (s *swells) add(scale float32) {
	const step = 0.04
	if s.turn == 0 {
		s.turn = 1
	}
	switch {
	case s.rising && scale > s.turn:
		s.turn = scale
	case s.rising && s.turn-scale > step:
		s.rising, s.turn = false, scale
	case !s.rising && scale < s.turn:
		s.turn = scale
	case !s.rising && scale-s.turn > step:
		s.rising, s.turn = true, scale
		s.count++
	}
}

// The person changes the mirror: the row pulses as the value that the person saved is shown, once, and not again as what vfox says of it is
// read.
func TestTheRowOfTheMirrorOfGitHubPulsesOnceAsThePersonSavesIt(t *testing.T) {
	config := &vfoxConfig{folder: "/srv/sdks"}
	ta, w := openConfig(t, false, config)
	model := ta.app.model()
	var icon swells
	read := func() {
		w.read()
		icon.add(w.icons(cpGithub).Peek())
	}
	ta.app.saveGithubMirror(model, cpMirror, "")
	ta.cpSteps("the mirror to be saved", ta.cpShows(cpMirror), read)
	// What vfox says of the mirror comes in after it was set, within seconds: no second pulse comes with it.
	ta.smSteps(2*time.Second, func(time.Duration) { read() })
	w.moves("the mirror was saved", cpGithub, cpStorage, cpOther)
	if icon.count != 1 {
		t.Errorf("the icon of the mirror swelled %d times as the person saved it, want once", icon.count)
	}
	// The bar that says that it was saved goes by itself, and is the only thing that is left to move.
	ta.tester.Advance(10 * time.Second)
	smRests(t, ta, -1, "the mirror was saved")
	if got := len(ta.runner.Calls("config github.baseUrl " + cpMirror)); got != 1 {
		t.Errorf("vfox was asked to set the mirror %d times", got)
	}
	w.forget()
	ta.reload("the configuration to be read again", "", w)
	w.stays("what vfox says of the mirror was read", cpGithub)
}

// A window that has lost the focus is asked for no frame by the pulse of one of these rows: the springs end (they ask for no more than the
// 0.3 s that they need), and no timer is left to wake them again.
func TestThePulseOfARowOfTheConfigurationAsksForNothingWhereTheWindowLosesTheFocus(t *testing.T) {
	config := &vfoxConfig{folder: "/srv/sdks"}
	ta, w := openConfig(t, false, config)
	config.change(cpMirror, "", "/srv/sdks")
	ta.app.model().VfoxConfig.Load()
	deadline := time.Now().Add(10 * time.Second)
	for w.icons(cpGithub).Peek() < 1.05 {
		if time.Now().After(deadline) {
			t.Fatalf("the icon of the mirror did not pulse as the mirror was set (on screen: %q)", ta.tester.Texts())
		}
		time.Sleep(2 * time.Millisecond)
		ta.runMain()
		ta.tester.Frame()
	}
	ta.tester.SetWindowActive(false)
	ta.tester.Advance(time.Second)
	if n := framesIn(ta.tester, 2*time.Second); n != 0 || ta.tester.Animating() || ta.tester.FrameRequested() || ta.tester.Timers() != 0 {
		t.Errorf("the window lost the focus, and 1 s later it drew %d frames in 2 s (animating %v, requested %v, %d timers)",
			n, ta.tester.Animating(), ta.tester.FrameRequested(), ta.tester.Timers())
	}
}
