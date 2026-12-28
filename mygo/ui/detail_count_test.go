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

// The number of the versions to download that show, which the desktop says under the toolbar as the web interface does, rolls as the search
// and the filters narrow them (docs/en/dev/design-system.md#the-primitives-of-motion), and is told as a status.

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// versionsOffered is what vfox search says of nodejs where count versions of it are offered, the newest first.
func versionsOffered(count int) string {
	var list strings.Builder
	list.WriteString("Available versions:\n")
	for i := count; i >= 1; i-- {
		fmt.Fprintf(&list, " - 24.%d.0\n", i)
	}
	return list.String()
}

// downloadOpen is the application with the versions of nodejs to download open, at rest, where vfox search offers count of them. Where reduced
// is false its springs move.
func downloadOpen(t *testing.T, reduced bool, count int) *testApp {
	t.Helper()
	runner := testsupport.FixtureRunner().On("search nodejs", core.ProcessOutput{Stdout: versionsOffered(count)})
	ta := newTestApp(t, runner, 1280, 800, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	if !reduced {
		ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
	}
	ta.button("Toolchain")
	ta.tester.Advance(2 * time.Second)
	ta.item("nodejs")
	ta.tester.Advance(2 * time.Second)
	ta.app.browse(ta.app.pages.detail)
	ta.until("the versions to download", func() bool { return ta.text(fmt.Sprintf("24.%d.0", count)) })
	ta.tester.Advance(snackBarGoes)
	return ta
}

// statusSays reports whether assistive technology reads a status named line.
func (ta *testApp) statusSays(line string) bool {
	_, ok := ta.tester.AccessByRole(mui.RoleStatus, line)
	return ok
}

// The web interface says how many versions show under the chips; the desktop says it in the same place, under the toolbar and over the rows,
// with a thousand and more written in groups of three digits.
func TestTheNumberOfTheVersionsThatShowIsSaidUnderTheToolbar(t *testing.T) {
	ta := downloadOpen(t, true, 1234)
	line, ok := ta.tester.AccessByRole(mui.RoleStatus, "1,234 versions")
	if !ok {
		t.Fatalf("no status says how many versions show (on screen: %q)", ta.texts())
	}
	field := ta.field("Filter versions")
	row, ok := ta.find(kit.RoleListItem, "24.1234.0")
	if !ok {
		t.Fatalf("the first version does not show (%q)", ta.texts())
	}
	if line.Bounds.Y < field.Rect.Y+field.Rect.H || line.Bounds.Y+line.Bounds.H > row.Rect.Y {
		t.Errorf("the status is at %g to %g dp, not between the search field (%g) and the first version (%g)", line.Bounds.Y,
			line.Bounds.Y+line.Bounds.H, field.Rect.Y+field.Rect.H, row.Rect.Y)
	}
	restsAfter(t, ta, "under the toolbar")
	texts := strings.Join(ta.texts(), "|")
	if !strings.Contains(texts, "1,234| versions") {
		t.Errorf("the number is not a text of its own, which would not roll: %q", texts)
	}
}

// A plugin that lists no version to download says so in the words of the web interface, with no count of zero versions and nothing to search or to
// filter.
func TestAPluginThatListsNoVersionSaysSoAsTheWebInterfaceDoes(t *testing.T) {
	runner := testsupport.FixtureRunner().On("search nodejs", core.ProcessOutput{Stdout: versionsOffered(0)})
	ta := newTestApp(t, runner, 1280, 800, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.button("Toolchain")
	ta.tester.Advance(2 * time.Second)
	ta.item("nodejs")
	ta.tester.Advance(2 * time.Second)
	// As the palette and "Install with vfox" open it: the search is filled in with the name that was asked for.
	ta.app.installWithVfox("nodejs", "24.99.0")
	ta.until("the versions to download", func() bool { return ta.text("The plugin lists no versions.") })
	ta.tester.Advance(snackBarGoes)
	if _, ok := ta.tester.AccessByRole(mui.RoleStatus, "0 versions"); ok {
		t.Error("a status counts zero versions")
	}
	for _, text := range ta.texts() {
		if text == "0 versions" || text == "No version matches." {
			t.Errorf("%q shows where there is no version at all: %q", text, ta.texts())
		}
	}
	// The name that was asked for can still be installed as it is, though the plugin lists none.
	if _, ok := ta.find(kit.RoleButton, "Install “24.99.0”"); !ok {
		t.Errorf("the name that was asked for cannot be installed: %q", ta.texts())
	}
}

// A name that is typed once the versions to download already say that none shows, as where the plugin lists none or a filter leaves none, brings
// the button that installs it as it is, and clearing the field takes it away.
func TestANameTypedOnceNoVersionShowsBringsTheWayToInstallIt(t *testing.T) {
	for _, c := range []struct {
		what    string
		offered int
		filter  string
		empty   string
	}{
		{what: "the plugin lists none", offered: 0, empty: "The plugin lists no versions."},
		{what: "a filter leaves none", offered: 3, filter: "Installed", empty: "No version matches."},
	} {
		t.Run(c.what, func(t *testing.T) {
			runner := testsupport.FixtureRunner().On("search nodejs", core.ProcessOutput{Stdout: versionsOffered(c.offered)})
			ta := newTestApp(t, runner, 1280, 800, settings.NewMemorySettingsStore(settings.DefaultSettings()))
			ta.start()
			ta.button("Toolchain")
			ta.tester.Advance(2 * time.Second)
			ta.item("nodejs")
			ta.tester.Advance(2 * time.Second)
			ta.app.browse(ta.app.pages.detail)
			ta.until("the versions to download", func() bool { _, ok := ta.find(kit.RoleTextField, "Filter versions"); return ok })
			if c.filter != "" {
				ta.button(c.filter)
			}
			ta.until("the message", func() bool { return ta.text(c.empty) })
			installs := func() (names []string) {
				for _, n := range ta.nodes() {
					if n.Role == kit.RoleButton && strings.HasPrefix(n.Name, "Install “") {
						names = append(names, n.Name)
					}
				}
				return names
			}
			if got := installs(); len(got) != 0 {
				t.Errorf("there is a name to install before one is typed: %q", got)
			}
			ta.fill(ta.field("Filter versions"), "99.1.0", false)
			ta.settle()
			if got := installs(); !slices.Equal(got, []string{"Install “99.1.0”"}) {
				t.Errorf("the name that was typed cannot be installed: %q of %q", got, ta.texts())
			}
			ta.fill(ta.field("Filter versions"), "", false)
			ta.settle()
			if got := installs(); len(got) != 0 {
				t.Errorf("there is a name to install once the field is cleared: %q", got)
			}
		})
	}
}

// The number rolls place by place as a person types in the field, and as a filter is chosen, and is where it is at once where the desktop asks
// for less motion; the window rests after it, no layer is made for it, and each change is read out once, whole.
func TestTheNumberOfTheVersionsThatShowRollsAsTheyAreNarrowed(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		t.Run(whichMotion(reduced), func(t *testing.T) {
			ta := downloadOpen(t, reduced, 1234)
			field := ta.field("Filter versions")
			ta.focusField(field)
			ta.tester.Type("24.")
			ta.settle()
			if !ta.statusSays("1,234 versions") {
				t.Fatalf("the query of 24. leaves not every version (%q)", ta.texts())
			}
			ta.tester.UseScreenReader()
			ta.tester.Advance(snackBarGoes)
			ta.tester.Announcements()
			layers := ta.tester.Stats().Layers
			// Of 1 to 1234 the numbers that start with a 1 are 346, which the last character of the query leaves.
			ta.tester.Type("1")
			moving := 0
			for range 90 {
				ta.tester.Frame()
				if ta.tester.Animating() {
					moving++
				}
			}
			if !ta.statusSays("346 versions") || ta.statusSays("1,234 versions") {
				t.Fatalf("the status does not say 346 versions (on screen: %q)", ta.texts())
			}
			switch {
			case reduced && moving != 0:
				t.Errorf("%d frames moved where the desktop asks for less motion", moving)
			case !reduced && moving < 3:
				t.Errorf("the window moved in %d frames: the number should roll over several", moving)
			}
			said := ta.tester.Announcements()
			if len(said) != 1 || strings.Join(strings.Fields(said[0]), " ") != "346 versions" {
				t.Errorf("a screen reader was told %q, want 346 versions once", said)
			}
			// The caret of the field blinks while it has the keyboard, which Tab takes on to the filters.
			ta.tester.Key(0, mui.KeyTab)
			ta.tester.Advance(snackBarGoes)
			restsAfter(t, ta, "after the number rolled")
			if got := ta.tester.Stats().Layers - layers; got != 0 {
				t.Errorf("%d layers were made as the number rolled, and the roll moves poses only", got)
			}
			ta.button("Tagged")
			ta.tester.Advance(snackBarGoes)
			if !ta.statusSays("0 versions") {
				t.Errorf("no status says that no version shows (on screen: %q)", ta.texts())
			}
		})
	}
}
