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
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
)

// The pictures are taken in the GNOME Shell of a session that has no screen (`vfxtool gnome-session`, see
// capture_linux.go), as Ubuntu 26.04 draws a window: with the title bar that GTK draws in the theme of Ubuntu, with the
// buttons that Ubuntu puts in it, with the shadow, and on the wallpaper of Ubuntu. A client on Wayland does not know
// where its window is, so the shell says where it is, and the part of the screen that the picture shows is worked out here.

// rect is a part of the screen, in pixels.
type rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

func (r rect) right() int  { return r.X + r.Width }
func (r rect) bottom() int { return r.Y + r.Height }

func (r rect) String() string { return fmt.Sprintf("%dx%d at %d,%d", r.Width, r.Height, r.X, r.Y) }

// sessionSettings are what the session of the pictures is set to before its shell starts, as the schema, the key and the value
// that gsettings takes (text is in quotes): no banner of a notification over a window; no animation of a window that opens,
// which would be caught half way; a session that does not blank or lock itself in the minutes that a run takes, with no one at
// the keyboard; and a window that opens as large as it asks, which mutter does not give a window that fills most of the
// screen, unless auto-maximize is off. They are in place when the shell starts, which is when it reads some of them. The
// style of the desktop is set with them (SessionArguments).
var sessionSettings = [][3]string{
	{"org.gnome.desktop.notifications", "show-banners", "false"},
	{"org.gnome.desktop.interface", "enable-animations", "false"},
	{"org.gnome.desktop.session", "idle-delay", "0"},
	{"org.gnome.desktop.screensaver", "lock-enabled", "false"},
	{"org.gnome.desktop.screensaver", "idle-activation-enabled", "false"},
	{"org.gnome.mutter", "auto-maximize", "false"},
}

// The styles of the desktop of Ubuntu: the light one, and the dark one that its settings call Dark. A GTK program takes the
// theme of its windows, the title bar among them, from the style of the desktop, whatever theme it sets for its own page;
// GTK 4 takes it through the settings portal (shared/sandbox/gnome.Dockerfile). GTK 4.22 draws a window with no theme at all
// once the style changes while the window is open (a title bar without its background, buttons without their frames), where
// GTK 3 drew it in the new style: it reads the CSS of Yaru again after unloading the theme's resource (GNOME/gtk#8499, fixed
// on GTK's main branch; tracked in version-fox/vfox-plus#224 until a release has the fix). So the pictures of each style are taken in a session of their own, which starts in that style and
// keeps it (SessionArguments), and each session takes the pictures of its style alone (take).
var (
	lightStyle = [][3]string{
		{"org.gnome.desktop.interface", "gtk-theme", "'Yaru'"},
		{"org.gnome.desktop.interface", "color-scheme", "'default'"},
	}
	darkStyle = [][3]string{
		{"org.gnome.desktop.interface", "gtk-theme", "'Yaru-dark'"},
		{"org.gnome.desktop.interface", "color-scheme", "'prefer-dark'"},
	}
)

// SessionArguments are the arguments of `vfxtool gnome-session` that make the session that the pictures of a style are taken
// in, the dark one or the light one: without an extension of the panel, on a monitor that shows the tallest window whole
// (Screen), and with the settings above and those of the style.
func SessionArguments(dark bool) []string {
	args := []string{"--extension", "none", "--monitor", Screen}
	for _, setting := range append(slices.Clone(sessionSettings), styleSettings(dark)...) {
		args = append(args, "--set", setting[0]+":"+setting[1]+"="+setting[2])
	}
	return args
}

// styleSettings are the settings of the dark style or of the light one.
func styleSettings(dark bool) [][3]string {
	if dark {
		return darkStyle
	}
	return lightStyle
}

// margin is how much of the screen a picture shows around the window: its shadow, which is about 30 px wide, and the
// wallpaper beyond it.
const margin = 48

// The sizes of what the shell draws around the content of a window that the pictures have to leave room for: the panel at
// the top of the screen, and the title bar of the window, which the size of a window (VFOX_PLUS_E2E_WINDOW) does not count.
const (
	panelHeight    = 32
	titleBarHeight = 37
)

// crop is the part of the screen that a picture of the window shows: the window with the margin around it, as much on
// one side as on another, so that a window of any size shows alike. The margin has to be there, within the part of the
// screen that the panel leaves (work): a window that was too near an edge would give a picture with less wallpaper on
// that side, or with the panel in it, and the screen has to be larger.
func crop(window, work rect) (rect, error) {
	area := rect{X: window.X - margin, Y: window.Y - margin, Width: window.Width + 2*margin, Height: window.Height + 2*margin}
	if area.X < work.X || area.Y < work.Y || area.right() > work.right() || area.bottom() > work.bottom() {
		return rect{}, fmt.Errorf("the window (%v) has not %d px of the screen around it, within %v: the screen has to be larger",
			window, margin, work)
	}
	return area, nil
}

// shellWindow is a window of an application, as the shell has it.
type shellWindow struct {
	Title string `json:"title"`
	// Focus is whether the window has the focus: the title bar of a window that has not is drawn paler.
	Focus bool `json:"focus"`
	// Maximized is whether the window fills the screen, or is on all of it, which the pictures do not show.
	Maximized bool `json:"maximized"`
	// Frame is the window with its title bar, without the shadow that is drawn around it.
	Frame rect `json:"frame"`
}

// layout is what the shell says of its screen.
type layout struct {
	// Overview is whether the overview of the shell is open, which covers the windows.
	Overview bool `json:"overview"`
	// Work is the screen without the panel at its top.
	Work    rect          `json:"work"`
	Windows []shellWindow `json:"windows"`
}

// parseLayout reads the answer of the shell to the question of its layout. The question is a script that gives a string,
// which the shell writes as JSON: the answer is a string with the JSON of the layout in it.
func parseLayout(answer string) (layout, error) {
	var text string
	if err := json.Unmarshal([]byte(answer), &text); err != nil {
		return layout{}, fmt.Errorf("the shell answered %q to the question of its layout: %w", answer, err)
	}
	var found layout
	if err := json.Unmarshal([]byte(text), &found); err != nil {
		return layout{}, fmt.Errorf("the layout that the shell gave, %q: %w", text, err)
	}
	if found.Work.Width <= 0 || found.Work.Height <= 0 {
		return layout{}, fmt.Errorf("the shell says that its work area is %v", found.Work)
	}
	return found, nil
}

// theWindow is the window that a picture is of: the only one, or else the one that has the focus.
func (l layout) theWindow() (shellWindow, error) {
	switch len(l.Windows) {
	case 0:
		return shellWindow{}, errors.New("the shell has no window")
	case 1:
		return l.Windows[0], nil
	}
	var focused []shellWindow
	for _, window := range l.Windows {
		if window.Focus {
			focused = append(focused, window)
		}
	}
	if len(focused) != 1 {
		return shellWindow{}, fmt.Errorf("the shell has %d windows, %d of which have the focus", len(l.Windows), len(focused))
	}
	return focused[0], nil
}

// screen is the screen that the pictures are taken on: the shell of a GNOME session.
type screen interface {
	// layout asks the shell where its windows are.
	layout() (layout, error)
	// capture writes a picture of the area of the screen to the file, as a PNG.
	capture(area rect, file string) error
	// dark reports whether the desktop is in the dark style, which the session started in and keeps.
	dark() bool
	// link gives the programs that run with the home directory the settings of the session: where the settings of a user are
	// is under its home directory, and the application runs with a home directory of its own.
	link(home string) error
	close() error
}

// applicationIsDark reports whether the application that runs with the home directory is set to the dark theme: its
// settings say so, as the page of the settings leaves them.
func applicationIsDark(home string) bool {
	data, err := os.ReadFile(filepath.Join(appsession.SettingsDir(home), "settings.json"))
	if err != nil {
		return false
	}
	var settings struct {
		Theme string `json:"theme"`
	}
	return json.Unmarshal(data, &settings) == nil && settings.Theme == "dark"
}

// take captures the window with the margin around it in the file when the theme of the application goes with the style of
// the desktop, and reports whether it did: a window of the dark theme has the dark title bar that Ubuntu draws when its
// style is the dark one, and a window of any other theme the light one. A picture of the other style is left to the
// session in that style, which runs the same scenarios.
func (c shooter) take(home, file string) (bool, error) {
	if applicationIsDark(home) != c.screen.dark() {
		return false, nil
	}
	return true, picture(c.screen, file)
}

// openScreen connects to the screen of the session. The tests replace it.
var openScreen = openShell

// atRest is how long a window has to be where it is, and have the focus, for a picture to show it: the shell maps and
// places the window that the application opened a moment after the application has it, and a picture taken in that moment
// shows it where it is not. windowLimit is how long the shell may take.
var (
	atRest      = 200 * time.Millisecond
	windowLimit = 30 * time.Second
)

// picture captures the window with the margin around it in the file, when the shell has the window at rest.
func picture(sh screen, file string) error {
	deadline := time.Now().Add(windowLimit)
	var before *shellWindow
	for {
		current, err := sh.layout()
		if err != nil {
			return err
		}
		window, missing := current.theWindow()
		var why string
		switch {
		case missing != nil:
			why, before = missing.Error(), nil
		case current.Overview:
			why, before = "the overview of the shell is open over the window", nil
		case window.Maximized:
			return fmt.Errorf("the window (%v) is maximized, which mutter does to a window that fills most of the screen, unless the setting auto-maximize is false", window.Frame)
		case !window.Focus:
			why, before = "the window does not have the focus", nil
		case before == nil || *before != window:
			why, before = "the window is still moving", &window
		default:
			area, err := crop(window.Frame, current.Work)
			if err != nil {
				return err
			}
			return sh.capture(area, file)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the shell did not have a window at rest in %s: %s", windowLimit, why)
		}
		time.Sleep(atRest)
	}
}
