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

package screenshots

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
)

// The work area of the monitor of the pictures: the screen without the panel.
func workArea(t *testing.T) rect {
	t.Helper()
	var width, height int
	if _, err := fmt.Sscanf(Screen, "%dx%d", &width, &height); err != nil {
		t.Fatalf("the screen %q is not WIDTHxHEIGHT: %v", Screen, err)
	}
	return rect{Y: panelHeight, Width: width, Height: height - panelHeight}
}

// centered is where the shell puts a window of the size in the work area: in the middle of it.
func centered(work rect, width, height int) rect {
	return rect{X: work.X + (work.Width-width)/2, Y: work.Y + (work.Height-height)/2, Width: width, Height: height}
}

// A picture shows the window with the same margin around it on every side, within the work area, whatever the window.
func TestAPictureShowsTheWindowWithAMarginAroundIt(t *testing.T) {
	work := rect{Y: 32, Width: 1440, Height: 1268}
	for _, c := range []struct {
		window, want rect
	}{
		{rect{X: 80, Y: 88, Width: 1280, Height: 1157}, rect{X: 32, Y: 40, Width: 1376, Height: 1253}},
		{rect{X: 80, Y: 242, Width: 1280, Height: 857}, rect{X: 32, Y: 194, Width: 1376, Height: 953}},
		{rect{X: 480, Y: 151, Width: 480, Height: 997}, rect{X: 432, Y: 103, Width: 576, Height: 1093}},
		// As near the edges as the margin allows.
		{rect{X: 48, Y: 80, Width: 1344, Height: 1172}, rect{X: 0, Y: 32, Width: 1440, Height: 1268}},
	} {
		got, err := crop(c.window, work)
		if err != nil || got != c.want {
			t.Errorf("crop(%v) = %v, %v; want %v", c.window, got, err, c.want)
		}
		if err == nil && (c.window.X-got.X != margin || c.window.Y-got.Y != margin ||
			got.right()-c.window.right() != margin || got.bottom()-c.window.bottom() != margin) {
			t.Errorf("crop(%v) = %v has not the margin of %d px on every side", c.window, got, margin)
		}
	}
}

// A window that has not the margin around it, or that the panel is over, is no picture: the margin would be less on that
// side, or the panel in the picture.
func TestAWindowTooNearTheEdgeOfTheScreenIsNoPicture(t *testing.T) {
	work := rect{Y: 32, Width: 1440, Height: 1268}
	for name, window := range map[string]rect{
		"the left":   {X: 47, Y: 100, Width: 1000, Height: 800},
		"the right":  {X: 100, Y: 100, Width: 1293, Height: 800},
		"the panel":  {X: 100, Y: 79, Width: 1000, Height: 800},
		"the bottom": {X: 100, Y: 100, Width: 1000, Height: 1153},
		"too wide":   {X: 0, Y: 100, Width: 1500, Height: 800},
	} {
		if got, err := crop(window, work); err == nil || !strings.Contains(err.Error(), "has to be larger") {
			t.Errorf("%s: crop(%v) = %v, %v; want the screen to be too small", name, window, got, err)
		}
	}
}

// Every window of the pictures has the margin around it on the monitor of the pictures, where the shell puts it in the middle
// of the work area, with the title bar and the panel that the size of the window does not count.
func TestTheWindowsOfThePicturesFitTheScreen(t *testing.T) {
	work := workArea(t)
	for _, size := range []string{tallWindow, compactWindow, "VFOX_PLUS_E2E_WINDOW=1280x820"} {
		var width, height int
		if _, err := fmt.Sscanf(size, "VFOX_PLUS_E2E_WINDOW=%dx%d", &width, &height); err != nil {
			t.Fatalf("%s: %v", size, err)
		}
		window := centered(work, width, height+titleBarHeight)
		if _, err := crop(window, work); err != nil {
			t.Errorf("%s does not fit the screen %s: %v", size, Screen, err)
		}
	}
}

func TestTheSessionOfThePicturesIsMadeBySettingsOfGNOMEAndTheSizeOfTheMonitor(t *testing.T) {
	for _, dark := range []bool{false, true} {
		args := SessionArguments(dark)
		if len(args) < 4 || args[0] != "--extension" || args[1] != "none" || args[2] != "--monitor" || args[3] != Screen {
			t.Fatalf("the arguments are %q", args)
		}
		var settings []string
		for i := 4; i < len(args); i += 2 {
			if args[i] != "--set" {
				t.Fatalf("%q is not a setting, in %q", args[i], args)
			}
			settings = append(settings, args[i+1])
		}
		all := append(slices.Clone(sessionSettings), styleSettings(dark)...)
		if len(settings) != len(all) {
			t.Fatalf("the session is made with %q, not with the %d settings", settings, len(all))
		}
		seen := map[string]bool{}
		for i, setting := range all {
			key := setting[0] + " " + setting[1]
			if !strings.HasPrefix(setting[0], "org.gnome.") || setting[1] == "" || setting[2] == "" || seen[key] || settings[i] != setting[0]+":"+setting[1]+"="+setting[2] {
				t.Errorf("the setting %q is not a value of a key of GNOME, is set twice, or is passed as %q", setting, settings[i])
			}
			seen[key] = true
		}
		// What the pictures rely on: no banner over a window, no animation caught half way, a window that is not maximized,
		// and the style of the desktop, which the session starts in.
		for _, key := range []string{
			"org.gnome.desktop.notifications show-banners", "org.gnome.desktop.interface enable-animations", "org.gnome.mutter auto-maximize",
			"org.gnome.desktop.interface gtk-theme", "org.gnome.desktop.interface color-scheme",
		} {
			if !seen[key] {
				t.Errorf("the session (dark %v) is not set up with %s", dark, key)
			}
		}
	}
}

// The wallpaper of Ubuntu 26.04 (and its dark one) has an emblem in the middle, the rays of which are 454 px across in the 2000 by
// 1125 px of the picture. The wallpaper fills the monitor (the setting picture-options is zoom, which scales it until it covers
// the screen), and a window that is the width of its emblem hides it, as the window of any other picture does.
func TestTheCompactWindowHidesTheEmblemOfTheWallpaper(t *testing.T) {
	const emblem, wallpaperWidth, wallpaperHeight = 454, 2000, 1125
	var width, height int
	if _, err := fmt.Sscanf(Screen, "%dx%d", &width, &height); err != nil {
		t.Fatal(err)
	}
	scale := max(float64(width)/wallpaperWidth, float64(height)/wallpaperHeight)
	var window, tall int
	if _, err := fmt.Sscanf(compactWindow, "VFOX_PLUS_E2E_WINDOW=%dx", &window); err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Sscanf(tallWindow, "VFOX_PLUS_E2E_WINDOW=%dx", &tall); err != nil {
		t.Fatal(err)
	}
	if shown := float64(emblem) * scale; float64(window) < shown {
		t.Errorf("the compact window is %d px wide, and the emblem of the wallpaper %.0f px on %s: it shows around the window", window, shown, Screen)
	}
	if window >= 600 {
		t.Errorf("the compact window is %d dp wide, and the compact layout is that of a window narrower than 600 dp", window)
	}
	if tall < window {
		t.Errorf("the tall window (%d) is narrower than the compact one (%d)", tall, window)
	}
}

// The styles are those of Ubuntu, and a session of the pictures starts in one of them and in nothing of the other: GTK 4 draws
// a window with no theme once the style changes while it is open, so no session changes it.
func TestTheStylesOfTheDesktopAreThoseOfUbuntuAndEachSessionStartsInOne(t *testing.T) {
	for name, c := range map[string]struct {
		style       [][3]string
		theme, mode string
	}{
		"light": {lightStyle, "'Yaru'", "'default'"},
		"dark":  {darkStyle, "'Yaru-dark'", "'prefer-dark'"},
	} {
		want := [][3]string{{"org.gnome.desktop.interface", "gtk-theme", c.theme}, {"org.gnome.desktop.interface", "color-scheme", c.mode}}
		if !slices.Equal(c.style, want) {
			t.Errorf("the %s style is %q, want %q", name, c.style, want)
		}
	}
	for _, dark := range []bool{false, true} {
		args := strings.Join(SessionArguments(dark), " ")
		for _, setting := range styleSettings(dark) {
			if !strings.Contains(args, setting[0]+":"+setting[1]+"="+setting[2]) {
				t.Errorf("the session (dark %v) does not start in its style: %q is not among its settings %s", dark, setting, args)
			}
		}
		for _, setting := range styleSettings(!dark) {
			if strings.Contains(args, setting[0]+":"+setting[1]+"="+setting[2]) {
				t.Errorf("the session (dark %v) is set to the other style as well: %q is among its settings %s", dark, setting, args)
			}
		}
	}
	for _, setting := range append(slices.Clone(lightStyle), darkStyle...) {
		if slices.ContainsFunc(sessionSettings, func(s [3]string) bool { return s[0] == setting[0] && s[1] == setting[1] }) {
			t.Errorf("the settings of every session set %s %s, which the style sets", setting[0], setting[1])
		}
	}
}

// A session in the dark style of the desktop, whose title bar is dark, takes the pictures of the application in the dark
// theme, and a session in the light style those of the application in any other theme. The other pictures are left to the
// session of the other style, and the screen is not asked for them.
func TestAPictureIsTakenInTheSessionOfTheStyleThatGoesWithTheThemeOfTheApplication(t *testing.T) {
	quick(t)
	work := rect{Y: 32, Width: 1440, Height: 1268}
	window := shellWindow{Title: "vfox+", Focus: true, Frame: rect{X: 100, Y: 100, Width: 1000, Height: 800}}
	for _, dark := range []bool{false, true} {
		for theme, inDark := range map[string]bool{"dark": true, "light": false, "system": false, "": false} {
			home := t.TempDir()
			if err := os.MkdirAll(appsession.SettingsDir(home), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(appsession.SettingsDir(home), "settings.json"), []byte(`{"language":"english","theme":"`+theme+`"}`), 0o644); err != nil {
				t.Fatal(err)
			}
			sh := &fakeScreen{isDark: dark, layouts: []layout{{Work: work, Windows: []shellWindow{window}}}}
			taken, err := (shooter{dir: t.TempDir(), screen: sh}).take(home, "/out/x.png")
			if err != nil {
				t.Fatalf("theme %q, dark %v: %v", theme, dark, err)
			}
			var want []string
			if inDark == dark {
				want = []string{"capture"}
			}
			if taken != (inDark == dark) || !slices.Equal(sh.events, want) {
				t.Errorf("theme %q in a session of the dark style %v: taken %v and the screen was asked %q, want %q", theme, dark, taken, sh.events, want)
			}
		}
	}
}

func TestTheApplicationIsDarkWhenItsSettingsSayTheDarkTheme(t *testing.T) {
	home := t.TempDir()
	if applicationIsDark(home) {
		t.Error("an application without settings is dark")
	}
	if err := os.MkdirAll(appsession.SettingsDir(home), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(appsession.SettingsDir(home), "settings.json")
	for content, want := range map[string]bool{
		`{"theme":"dark"}`: true,
		`{"language":"english","theme":"dark","motion":"reduced"}`: true,
		`{"theme":"light"}`:      false,
		`{"theme":"system"}`:     false,
		`{"language":"english"}`: false,
		`{"theme":"Dark"}`:       false,
		`not json`:               false,
	} {
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := applicationIsDark(home); got != want {
			t.Errorf("applicationIsDark with %s = %v, want %v", content, got, want)
		}
	}
}

func TestThePictureIsOfTheWindowThatHasTheFocus(t *testing.T) {
	a := shellWindow{Title: "a", Frame: rect{Width: 10, Height: 10}}
	b := shellWindow{Title: "b", Focus: true, Frame: rect{X: 5, Width: 20, Height: 20}}
	d := shellWindow{Title: "d", Focus: true}
	for name, c := range map[string]struct {
		windows []shellWindow
		want    string
	}{
		"none":                 {nil, ""},
		"one, without focus":   {[]shellWindow{a}, "a"},
		"one with focus":       {[]shellWindow{b}, "b"},
		"two, one with focus":  {[]shellWindow{a, b}, "b"},
		"two, none with focus": {[]shellWindow{a, {Title: "c"}}, ""},
		"two with focus":       {[]shellWindow{b, d}, ""},
	} {
		got, err := layout{Windows: c.windows}.theWindow()
		if (err == nil) != (c.want != "") || got.Title != c.want {
			t.Errorf("%s: the window is %q, %v; want %q", name, got.Title, err, c.want)
		}
	}
}

func TestTheAnswerOfTheShellIsTheLayoutOfItsScreen(t *testing.T) {
	// What org.gnome.Shell.Eval answers to the script of the layout: the string of the JSON, as JSON.
	answer := `"{\"overview\":false,\"work\":{\"x\":0,\"y\":32,\"width\":1440,\"height\":1268},` +
		`\"windows\":[{\"title\":\"vfox+\",\"focus\":true,\"maximized\":false,\"frame\":{\"x\":80,\"y\":88,\"width\":1280,\"height\":1157}}]}"`
	got, err := parseLayout(answer)
	if err != nil {
		t.Fatal(err)
	}
	want := layout{
		Work:    rect{Y: 32, Width: 1440, Height: 1268},
		Windows: []shellWindow{{Title: "vfox+", Focus: true, Frame: rect{X: 80, Y: 88, Width: 1280, Height: 1157}}},
	}
	if got.Overview || got.Work != want.Work || len(got.Windows) != 1 || got.Windows[0] != want.Windows[0] {
		t.Errorf("layout = %+v, want %+v", got, want)
	}
	for name, bad := range map[string]string{
		"not a string":       `{"work":{}}`,
		"not JSON inside":    `"nothing of the kind"`,
		"no work area":       `"{\"overview\":false,\"work\":{},\"windows\":[]}"`,
		"an error as a text": `"TypeError: Meta is not defined"`,
	} {
		if _, err := parseLayout(bad); err == nil {
			t.Errorf("%s: parseLayout(%s) succeeded", name, bad)
		}
	}
}

// fakeScreen plays the shell: it answers with the layouts in turn, the last one for good, and records what it is asked to
// capture.
type fakeScreen struct {
	layouts  []layout
	asked    int
	captured []rect
	files    []string
	fail     error
	// isDark is the style of the desktop that the session is in.
	isDark bool
	// events are what the screen was asked to do, in order: "capture".
	events []string
	linked []string
}

func (f *fakeScreen) layout() (layout, error) {
	if f.fail != nil {
		return layout{}, f.fail
	}
	current := f.layouts[min(f.asked, len(f.layouts)-1)]
	f.asked++
	return current, nil
}

func (f *fakeScreen) capture(area rect, file string) error {
	f.captured, f.files = append(f.captured, area), append(f.files, file)
	f.events = append(f.events, "capture")
	return nil
}

func (f *fakeScreen) dark() bool { return f.isDark }

func (f *fakeScreen) link(home string) error {
	f.linked = append(f.linked, home)
	return nil
}

func (f *fakeScreen) close() error { return nil }

func quick(t *testing.T) {
	t.Helper()
	rest, limit := atRest, windowLimit
	atRest, windowLimit = time.Millisecond, 100*time.Millisecond
	t.Cleanup(func() { atRest, windowLimit = rest, limit })
}

func TestAPictureWaitsForTheWindowToComeToRest(t *testing.T) {
	quick(t)
	work := rect{Y: 32, Width: 1440, Height: 1268}
	at := func(x int, focus bool) layout {
		return layout{Work: work, Windows: []shellWindow{{Title: "vfox+", Focus: focus, Frame: rect{X: x, Y: 100, Width: 1000, Height: 800}}}}
	}
	sh := &fakeScreen{layouts: []layout{
		{Work: work},                 // the window is not there yet
		at(300, false),               // there, without the focus
		at(300, true),                // with it
		at(200, true),                // moved
		at(100, true), at(100, true), // and at rest
	}}
	if err := picture(sh, "/out/overview.png"); err != nil {
		t.Fatal(err)
	}
	if want := (rect{X: 52, Y: 52, Width: 1096, Height: 896}); len(sh.captured) != 1 || sh.captured[0] != want || sh.files[0] != "/out/overview.png" {
		t.Errorf("captured %v to %v, want %v to /out/overview.png", sh.captured, sh.files, want)
	}
	if sh.asked != 6 {
		t.Errorf("the shell was asked %d times, want the window to be seen at rest at the sixth", sh.asked)
	}
}

func TestAPictureIsNotTakenOfAWindowThatNeverSettles(t *testing.T) {
	quick(t)
	work := rect{Y: 32, Width: 1440, Height: 1268}
	window := shellWindow{Title: "vfox+", Focus: true, Frame: rect{X: 100, Y: 100, Width: 1000, Height: 800}}
	for name, c := range map[string]struct {
		layout layout
		want   string
	}{
		"no window":      {layout{Work: work}, "has no window"},
		"overview":       {layout{Work: work, Overview: true, Windows: []shellWindow{window}}, "overview of the shell is open"},
		"no focus":       {layout{Work: work, Windows: []shellWindow{{Title: "vfox+", Frame: window.Frame}}}, "does not have the focus"},
		"maximized":      {layout{Work: work, Windows: []shellWindow{{Title: "vfox+", Focus: true, Maximized: true, Frame: work}}}, "is maximized"},
		"two with focus": {layout{Work: work, Windows: []shellWindow{window, window}}, "2 of which have the focus"},
	} {
		sh := &fakeScreen{layouts: []layout{c.layout}}
		err := picture(sh, "/out/x.png")
		if err == nil || !strings.Contains(err.Error(), c.want) || len(sh.captured) != 0 {
			t.Errorf("%s: picture = %v (captured %v), want an error with %q", name, err, sh.captured, c.want)
		}
	}
}

func TestAPictureFailsWhenTheScreenIsTooSmallOrTheShellDoesNotAnswer(t *testing.T) {
	quick(t)
	work := rect{Y: 32, Width: 1440, Height: 1268}
	big := shellWindow{Title: "vfox+", Focus: true, Frame: rect{X: 10, Y: 40, Width: 1400, Height: 1200}}
	sh := &fakeScreen{layouts: []layout{{Work: work, Windows: []shellWindow{big}}}}
	if err := picture(sh, "/out/x.png"); err == nil || !strings.Contains(err.Error(), "has to be larger") || len(sh.captured) != 0 {
		t.Errorf("a window without its margin: %v (captured %v)", err, sh.captured)
	}
	broken := &fakeScreen{fail: errors.New("the shell is gone")}
	if err := picture(broken, "/out/x.png"); err == nil || !strings.Contains(err.Error(), "the shell is gone") {
		t.Errorf("a shell that does not answer: %v", err)
	}
}
