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

//go:build linux

package screenshots

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// shell is the GNOME Shell of the session that the pictures are taken in. It runs in unsafe mode (vfxtool gnome-session
// starts it so), which is what lets a client ask it where its windows are (org.gnome.Shell.Eval) and have it take a
// picture of its screen (org.gnome.Shell.Screenshot).
type shell struct {
	conn *dbus.Conn
	// dark is whether the style of the desktop is the dark one: the session starts in the light one.
	dark bool
}

// openShell connects to the shell of the session, and checks that the session is the one that the pictures are made for
// (see SessionArguments): the settings that it is started with are in effect, and the shell answers as one in unsafe mode does.
func openShell() (screen, error) {
	for _, setting := range sessionSettings {
		out, err := exec.Command("gsettings", "get", setting[0], setting[1]).CombinedOutput() //nolint:gosec // The settings of the pictures.
		if err != nil {
			return nil, fmt.Errorf("read %s %s: %w\n%s%s", setting[0], setting[1], err, strings.TrimSpace(string(out)), notMade)
		}
		// gsettings says the type of a number: `uint32 0`.
		if got := strings.TrimPrefix(strings.TrimSpace(string(out)), "uint32 "); got != setting[2] {
			return nil, fmt.Errorf("%s %s is %s, not %s%s", setting[0], setting[1], got, setting[2], notMade)
		}
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("connect to the session bus: %w", err)
	}
	sh := &shell{conn: conn}
	if _, err := sh.eval("Main.overview.hide()"); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("%w%s", err, notMade)
	}
	return sh, nil
}

// notMade says what to do when the session is not the one that the pictures are taken in.
const notMade = "\nThe pictures are taken in a GNOME Shell that runs in unsafe mode, with a monitor and settings that vfxtool gnome-session gives it (see " +
	"SessionArguments in shared/tooling/internal/screenshots/capture.go): run `vfxtool sandbox screenshots`, which does that in a container."

// eval runs a script in the shell, with its modules (Main among them) in scope, and returns the value of its last
// expression written as JSON.
func (sh *shell) eval(script string) (string, error) {
	var ok bool
	var result string
	call := sh.conn.Object("org.gnome.Shell", "/org/gnome/Shell").Call("org.gnome.Shell.Eval", 0, script)
	if err := call.Store(&ok, &result); err != nil {
		return "", fmt.Errorf("ask the shell: %w", err)
	}
	if !ok {
		return "", fmt.Errorf("the shell could not run the script: %s", result)
	}
	return result, nil
}

// layoutScript asks the shell for its work area (the screen without its panel) and its windows, as JSON that is read as
// layout: the windows of applications that are not minimized, with their frames, which are the windows with their title
// bars but not their shadows. The properties of the rectangles are read one by one: the shell answers `{}` for one.
const layoutScript = `JSON.stringify((() => {
  const work = Main.layoutManager.getWorkAreaForMonitor(Main.layoutManager.primaryIndex);
  const windows = global.get_window_actors().map(actor => actor.meta_window)
    .filter(window => window.window_type === Meta.WindowType.NORMAL && !window.minimized)
    .map(window => {
      const frame = window.get_frame_rect();
      return {title: window.title, focus: window.has_focus(),
              maximized: window.maximized_horizontally || window.maximized_vertically || window.is_fullscreen(),
              frame: {x: frame.x, y: frame.y, width: frame.width, height: frame.height}};
    });
  return {overview: Main.overview.visible, work: {x: work.x, y: work.y, width: work.width, height: work.height}, windows};
})())`

func (sh *shell) layout() (layout, error) {
	result, err := sh.eval(layoutScript)
	if err != nil {
		return layout{}, err
	}
	return parseLayout(result)
}

func (sh *shell) capture(area rect, file string) error {
	var ok bool
	var written string
	call := sh.conn.Object("org.gnome.Shell.Screenshot", "/org/gnome/Shell/Screenshot").Call("org.gnome.Shell.Screenshot.ScreenshotArea", 0,
		int32(area.X), int32(area.Y), int32(area.Width), int32(area.Height), false, file) //nolint:gosec // Pixels of a screen.
	if err := call.Store(&ok, &written); err != nil {
		return fmt.Errorf("ask the shell for a picture of %v: %w", area, err)
	}
	if !ok || written != file {
		return fmt.Errorf("the shell did not write the picture of %v to %s (it says %q)", area, file, written)
	}
	return nil
}

// styleDelay is how long the windows and the wallpaper take to be drawn in a style that the desktop has changed to.
const styleDelay = time.Second

func (sh *shell) style(dark bool) error {
	if dark == sh.dark {
		return nil
	}
	settings := lightStyle
	if dark {
		settings = darkStyle
	}
	for _, setting := range settings {
		if out, err := exec.Command("gsettings", "set", setting[0], setting[1], setting[2]).CombinedOutput(); err != nil { //nolint:gosec // The settings of the styles.
			return fmt.Errorf("set %s %s: %w\n%s", setting[0], setting[1], err, strings.TrimSpace(string(out)))
		}
	}
	sh.dark = dark
	time.Sleep(styleDelay)
	return nil
}

// link makes the database of the settings of the user of the session (dconf's) that of the home directory too, with a link
// where dconf looks for it. The application runs with a home directory of its own, so it would else read none of them, and be
// told of none of the changes that a picture asks for, such as that of the style, as a program of the session is.
func (sh *shell) link(home string) error {
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	target := filepath.Join(config, "dconf")
	if err := os.MkdirAll(filepath.Join(home, ".config"), 0o755); err != nil { //nolint:gosec // The home directory of the application.
		return err
	}
	if err := os.Symlink(target, filepath.Join(home, ".config", "dconf")); err != nil {
		return fmt.Errorf("link the settings of the session into the home directory of the application: %w", err)
	}
	return nil
}

func (sh *shell) close() error { return sh.conn.Close() }
