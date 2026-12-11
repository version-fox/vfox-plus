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

// Package gnomesession implements `vfxtool gnome-session`: it runs a command inside a GNOME
// Shell session that has no screen, which is how the end-to-end tests of the icon in the tray
// meet the shell that the icon is for, and how the pictures of the documentation are taken as
// Ubuntu draws the windows, on a machine that has none (a CI runner, a container).
//
// The shell runs headless, with a virtual monitor (--monitor), as a Wayland display server (mutter
// does that without a GPU), and with the AppIndicator extension enabled, which is what puts the
// icons of applications in its panel: it owns org.kde.StatusNotifierWatcher on the session bus. The
// command is started when the extension does, on the display of the shell, with the session bus of
// the shell. For a command that needs no icon in the panel, --extension none starts it once the
// shell is up, with no extension. --set puts a setting of the session (a key of a schema of GSettings) in place before the
// shell starts, as the shell reads some of its settings only then (mutter maximizes a window that fills most of the screen
// when the session starts so, whatever it is set to afterwards). The shell is run in unsafe mode, so that a test can ask it what
// its panel shows (org.gnome.Shell.Eval) and a tool can take a picture of its screen
// (org.gnome.Shell.Screenshot).
//
// Run it in a container. The shell wants a system bus and no logind (there is none in a
// container, and a shell that finds /run/systemd/seats looks for one), and a user to run as: as
// root the command makes the system bus, takes those directories away, and runs the rest as the
// user of the --user flag, under dbus-run-session, which gives the session its bus. It does
// that in a container only: on a machine that runs systemd-logind, taking those directories away
// ends the tracking of the login sessions until the machine is restarted, and the session
// changes the settings of GNOME of its user. A process is in a container when it has the file
// that Docker (/.dockerenv) or Podman (/run/.containerenv) makes, or $container, which systemd-nspawn,
// LXC and Podman set; --in-container says that it is in one that leaves none of these.
package gnomesession

import (
	"errors"
	"flag"
	"fmt"
	"regexp"
	"strings"
	"time"
)

const usage = "Usage: gnome-session [--user NAME] [--extension ID|none] [--monitor WIDTHxHEIGHT] [--set SCHEMA:KEY=VALUE]... [--in-container] <command...>"

// The extension that puts the icons of applications in the panel, as the session of Ubuntu has it
// enabled; other distributions call it appindicatorsupport@rgcjonas.gmail.com.
const defaultExtension = "ubuntu-appindicators@ubuntu.com"

// noExtension is the extension of a session that has none: the command starts when the shell is up.
const noExtension = "none"

// defaultMonitor is the size of the virtual monitor of the shell.
const defaultMonitor = "1280x800"

// How long the shell has to be up with the extension in it.
const startTimeout = 90 * time.Second

// options are the parsed arguments.
type options struct {
	user      string
	extension string
	monitor   string
	// settings are put in place before the shell starts, in the order they were given.
	settings []setting
	// inSession is set by the command itself, for the part of it that runs inside the session of the user.
	inSession bool
	// container says that the process runs in a container, which the marks that are looked for do not show.
	container bool
	command   []string
}

func parseArgs(args []string) (options, error) {
	var o options
	flags := flag.NewFlagSet("gnome-session", flag.ContinueOnError)
	flags.StringVar(&o.user, "user", "tester", "the user that the session runs as (the command is started as root, and drops to this user)")
	flags.StringVar(&o.extension, "extension", defaultExtension, "the extension that shows the icons of applications in the panel, or none")
	flags.StringVar(&o.monitor, "monitor", defaultMonitor, "the size of the virtual monitor, as WIDTHxHEIGHT")
	flags.Func("set", "a setting of the session, as SCHEMA:KEY=VALUE with the value as gsettings takes it (may be given more than once)", func(text string) error {
		found, err := parseSetting(text)
		if err != nil {
			return err
		}
		o.settings = append(o.settings, found)
		return nil
	})
	flags.BoolVar(&o.inSession, "in-session", false, "(used by the command itself) run inside the session of the user")
	flags.BoolVar(&o.container, "in-container", false, "say that this is a container, where the file of Docker or Podman and $container do not show it: the command runs in a container only")
	if err := flags.Parse(args); err != nil {
		return o, err
	}
	o.command = flags.Args()
	if len(o.command) == 0 {
		return o, errors.New(usage)
	}
	if !monitorSize.MatchString(o.monitor) {
		return o, fmt.Errorf("the monitor %q is not WIDTHxHEIGHT, such as %s", o.monitor, defaultMonitor)
	}
	return o, nil
}

// setting is a value of a key of a schema of GSettings.
type setting struct{ schema, key, value string }

// String is the setting as --set takes it.
func (s setting) String() string { return s.schema + ":" + s.key + "=" + s.value }

// parseSetting reads the argument of --set.
func parseSetting(text string) (setting, error) {
	schema, rest, hasKey := strings.Cut(text, ":")
	key, value, hasValue := strings.Cut(rest, "=")
	if !hasKey || !hasValue || schema == "" || key == "" || value == "" || strings.ContainsAny(schema+key, " \t") {
		return setting{}, fmt.Errorf("the setting %q is not SCHEMA:KEY=VALUE, such as org.gnome.mutter:auto-maximize=false", text)
	}
	return setting{schema, key, value}, nil
}

// inSessionArgs are the arguments of the part of the command that runs inside the session of the user: all that the
// caller asked for, and --in-session.
func inSessionArgs(o options) []string {
	args := []string{"gnome-session", "--in-session", "--extension", o.extension, "--monitor", o.monitor, "--user", o.user}
	if o.container {
		args = append(args, "--in-container")
	}
	for _, s := range o.settings {
		args = append(args, "--set", s.String())
	}
	return append(args, o.command...)
}

// monitorSize is the size of a monitor as the shell takes it.
var monitorSize = regexp.MustCompile(`^[1-9][0-9]{2,4}x[1-9][0-9]{2,4}$`)

// enabledExtensions is the value of the setting that names the extensions that are enabled: none for a
// session without one.
func enabledExtensions(id string) string {
	if id == noExtension {
		return "@as []"
	}
	return "['" + id + "']"
}

// startedUp reads the answer of org.gnome.Shell.Eval, as busctl prints it (`bs true "true"`), to the question
// whether the shell has started up.
func startedUp(answer string) bool {
	fields := strings.Fields(answer)
	return len(fields) == 3 && fields[0] == "bs" && fields[1] == "true" && fields[2] == `"true"`
}

var displayName = regexp.MustCompile(`Using Wayland display name '([^']+)'`)

// waylandDisplay is the name of the display that the shell says it serves, wayland-0 when it does not say.
func waylandDisplay(shellLog string) string {
	if match := displayName.FindStringSubmatch(shellLog); match != nil {
		return match[1]
	}
	return "wayland-0"
}

// tail is the last n lines of text.
func tail(text string, n int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
