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

package gnomesession

import (
	"slices"
	"strings"
	"testing"
)

func TestTheArgumentsAreAUserAnExtensionAndACommand(t *testing.T) {
	o, err := parseArgs([]string{"vfxtool", "e2e-run", "tray-gnome", "app"})
	if err != nil {
		t.Fatal(err)
	}
	if o.user != "tester" || o.extension != defaultExtension || o.inSession || !slices.Equal(o.command, []string{"vfxtool", "e2e-run", "tray-gnome", "app"}) {
		t.Errorf("defaults = %+v", o)
	}
	o, err = parseArgs([]string{"--user", "other", "--extension", "appindicatorsupport@rgcjonas.gmail.com", "--in-session", "--", "echo", "--user"})
	if err != nil {
		t.Fatal(err)
	}
	if o.user != "other" || o.extension != "appindicatorsupport@rgcjonas.gmail.com" || !o.inSession || !slices.Equal(o.command, []string{"echo", "--user"}) {
		t.Errorf("options = %+v: what follows the command is the command's", o)
	}
	for _, bad := range [][]string{nil, {"--user", "x"}, {"--nonsense", "echo"}} {
		if _, err := parseArgs(bad); err == nil {
			t.Errorf("parseArgs(%q) succeeded", bad)
		}
	}
	if _, err := parseArgs(nil); err == nil || !strings.Contains(err.Error(), "Usage: gnome-session") {
		t.Errorf("without a command: %v", err)
	}
}

func TestTheMonitorIsOfTheSizeThatTheCallerAsksFor(t *testing.T) {
	o, err := parseArgs([]string{"echo"})
	if err != nil || o.monitor != "1280x800" {
		t.Fatalf("the default monitor of %+v is not 1280x800: %v", o, err)
	}
	o, err = parseArgs([]string{"--monitor", "1440x1300", "--extension", "none", "echo"})
	if err != nil || o.monitor != "1440x1300" || o.extension != "none" {
		t.Errorf("options = %+v: %v", o, err)
	}
	for _, bad := range []string{"", "1440", "1440x", "x1300", "0x1300", "1440x0", "14x13", "1440X1300", "1440x1300x24", "1440x1300@60", "1e3x1300", " 1440x1300"} {
		if _, err := parseArgs([]string{"--monitor", bad, "echo"}); err == nil || !strings.Contains(err.Error(), "WIDTHxHEIGHT") {
			t.Errorf("the monitor %q is taken: %v", bad, err)
		}
	}
}

func TestSettingsAreGivenAsSchemaKeyAndValueAndReachTheSessionInTheirOrder(t *testing.T) {
	o, err := parseArgs([]string{
		"--set", "org.gnome.mutter:auto-maximize=false", "--set", "org.gnome.desktop.session:idle-delay=0",
		"--set", "org.gnome.shell:favorite-apps=['a.desktop', 'b=c.desktop']", "--monitor", "1440x1300", "echo", "--set", "x",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []setting{
		{"org.gnome.mutter", "auto-maximize", "false"},
		{"org.gnome.desktop.session", "idle-delay", "0"},
		{"org.gnome.shell", "favorite-apps", "['a.desktop', 'b=c.desktop']"},
	}
	if !slices.Equal(o.settings, want) || !slices.Equal(o.command, []string{"echo", "--set", "x"}) {
		t.Fatalf("settings = %v, command = %q", o.settings, o.command)
	}
	// What the caller asked for is what the part inside the session gets, which parses it again.
	inside, err := parseArgs(inSessionArgs(o)[1:])
	if err != nil {
		t.Fatal(err)
	}
	if !inside.inSession || !slices.Equal(inside.settings, want) || inside.monitor != "1440x1300" || inside.extension != defaultExtension ||
		inside.user != "tester" || !slices.Equal(inside.command, o.command) {
		t.Errorf("the session gets %+v, from %+v", inside, o)
	}
	for _, bad := range []string{"", "org.gnome.mutter", "org.gnome.mutter:auto-maximize", "org.gnome.mutter:auto-maximize=", ":key=value", "schema:=value", "schema key:k=v", "schema:k k=v"} {
		if _, err := parseArgs([]string{"--set", bad, "echo"}); err == nil || !strings.Contains(err.Error(), "SCHEMA:KEY=VALUE") {
			t.Errorf("--set %q is taken: %v", bad, err)
		}
	}
}

func TestTheExtensionIsEnabledByTheSettingOfTheShell(t *testing.T) {
	if got := enabledExtensions("ubuntu-appindicators@ubuntu.com"); got != "['ubuntu-appindicators@ubuntu.com']" {
		t.Errorf("setting = %q", got)
	}
	// A session without an extension enables none, which is not the extension named "none".
	if got := enabledExtensions("none"); got != "@as []" {
		t.Errorf("setting of a session without an extension = %q", got)
	}
}

func TestTheShellIsUpWhenItSaysItHasStartedUp(t *testing.T) {
	for answer, want := range map[string]bool{
		"bs true \"true\"\n":                            true,
		"bs true \"false\"\n":                           false,
		"bs false \"\"\n":                               false,
		"bs false \"TypeError: Main is not defined\"\n": false,
		"": false,
		"Failed to call method: no such object\n": false,
	} {
		if got := startedUp(answer); got != want {
			t.Errorf("startedUp(%q) = %v, want %v", answer, got, want)
		}
	}
}

func TestTheDisplayOfTheShellIsTheOneThatItSays(t *testing.T) {
	log := "libmutter-Message: 07:10:49.797: Using public X11 display :0\nlibmutter-Message: 07:10:49.797: Using Wayland display name 'wayland-3'\n"
	if got := waylandDisplay(log); got != "wayland-3" {
		t.Errorf("display = %q, want wayland-3", got)
	}
	if got := waylandDisplay("nothing of the kind"); got != "wayland-0" {
		t.Errorf("display = %q, want the default wayland-0", got)
	}
}

func TestTheEndOfALogIsItsLastLines(t *testing.T) {
	text := "a\nb\nc\nd\n"
	if got := tail(text, 2); got != "c\nd" {
		t.Errorf("tail = %q", got)
	}
	if got := tail(text, 10); got != "a\nb\nc\nd" {
		t.Errorf("tail of a short log = %q", got)
	}
	if got := tail("", 3); got != "" {
		t.Errorf("tail of nothing = %q", got)
	}
}
