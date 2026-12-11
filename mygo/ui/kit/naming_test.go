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

package kit

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The buttons of the rows of a list are alike, so the tooltip of each says what it does and its name which row: assistive
// technology reads the name, and a button with no name of its own is named by its tooltip.
func TestAnIconButtonCanBeNamedApartFromItsTooltip(t *testing.T) {
	h := newTested(t, 400, 200, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), k.Background(k.Colors().Surface)).Children(func() {
			IconButton(k, IconButtonSpec{ID: "named", Icon: "markRead", Tooltip: "Mark as read", Name: "Mark api as read"})
			IconButton(k, IconButtonSpec{ID: "plain", Icon: "markRead", Tooltip: "Mark all as read"})
		})
	})
	named, ok := h.node(RoleButton, "Mark api as read")
	if !ok || named.Tooltip != "Mark as read" {
		t.Fatalf("the button that has a name: found %t, %+v", ok, named)
	}
	if plain, ok := h.node(RoleButton, "Mark all as read"); !ok || plain.Tooltip != "Mark all as read" {
		t.Errorf("the button with only a tooltip is not named by it: found %t, %+v", ok, plain)
	}
	if _, ok := h.node(RoleButton, "Mark as read"); ok {
		t.Error("the tooltip is the name of a button that has one")
	}
}

// The badge of a destination of the navigation is drawn as the number that it counts, and said to assistive technology after the
// name of the destination, which the name stays: the label alone, as the tests and the scenarios find the destination by it.
func TestTheBadgeOfADestinationIsDescribedAfterItsName(t *testing.T) {
	destinations := []NavDestination{
		{Icon: "overview", Label: "Overview", Badge: 3, BadgeName: "3 new notices"},
		{Icon: "projects", Label: "Projects"},
	}
	for name, build := range map[string]func(k Ctx){
		"rail": func(k Ctx) {
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				NavRail(k, NavRailSpec{ID: "rail", Destinations: destinations, OnSelect: func(int) {}, OnExpandedChange: func(bool) {}})
			})
		},
		"bar": func(k Ctx) {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.End)).Children(func() {
				NavBar(k, NavBarSpec{ID: "bar", Destinations: destinations, OnSelect: func(int) {}})
			})
		},
	} {
		h := newTested(t, 400, 500, build)
		if _, ok := h.node(RoleButton, "Overview"); !ok {
			t.Errorf("%s: the destination is not named by its label: %q", name, h.tester.Texts())
		}
		info, ok := h.tester.AccessByRole(ui.RoleButton, "Overview")
		if !ok || info.Description != "3 new notices" {
			t.Errorf("%s: the destination is described as %q (found %t)", name, info.Description, ok)
		}
		if info, ok = h.tester.AccessByRole(ui.RoleButton, "Projects"); !ok || info.Description != "" {
			t.Errorf("%s: a destination with no badge is described as %q (found %t)", name, info.Description, ok)
		}
		h.mustText("3")
	}
}

// The header of a section whose controls are many keeps its title whole and has them go under it where the window is too narrow for
// both, and has them beside it where it is not; a header that did not ask for it gives way as it did.
func TestASectionHeaderCanHaveItsControlsGoUnderItsTitle(t *testing.T) {
	header := func(options ...HeaderOption) func(k Ctx) {
		return func(k Ctx) {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), k.Background(k.Colors().Surface)).Children(func() {
				SectionHeader(k, "Needs attention", func() {
					// The controls are one group, which wraps as one.
					ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Wrap(true), s.MaxWidth(s.Percent(100))).Children(func() {
						Button(k, ButtonSpec{ID: "all", Kind: TextButton, Label: "All notices"})
						IconButton(k, IconButtonSpec{ID: "read", Icon: "markAllRead", Tooltip: "Mark all as read"})
						IconButton(k, IconButtonSpec{ID: "check", Icon: "health", Tooltip: "Check health"})
					})
				}, options...)
			})
		}
	}
	natural, _ := Measure("Needs attention", Emph(TitleLarge), 1, 0)
	narrow := newTested(t, 300, 400, header(WrapTrailing()))
	title, all := narrow.rectOf(RoleText, "Needs attention"), narrow.rectOf(RoleButton, "All notices")
	if title.W < natural-0.5 {
		t.Errorf("the title is %.1f dp wide where its words need %.1f: it gave way", title.W, natural)
	}
	if all.Y < title.Y+title.H-1 {
		t.Errorf("the controls are at %.1f beside the title, which ends at %.1f, in a window too narrow for both", all.Y, title.Y+title.H)
	}
	wide := newTested(t, 700, 400, header(WrapTrailing()))
	title, all = wide.rectOf(RoleText, "Needs attention"), wide.rectOf(RoleButton, "All notices")
	if all.Y >= title.Y+title.H || all.X < title.X+natural {
		t.Errorf("the controls are not beside the title in a window that has the room: title %v, controls %v", title, all)
	}
	// Without it the title is what gives way.
	squeezed := newTested(t, 300, 400, header())
	if title = squeezed.rectOf(RoleText, "Needs attention"); title.W >= natural-0.5 && squeezed.rectOf(RoleButton, "All notices").Y >= title.Y+title.H {
		t.Errorf("a header that did not ask for it wraps its controls: %v", title)
	}
}

// The badge of what was put right is the check mark in the primary role, which is the one of the avatars and tiles of the notices that
// are resolved.
func TestTheBadgeOfWhatWasPutRightHasItsIcon(t *testing.T) {
	icon, colour := SeverityResolved.badge()
	if icon != "succeeded" || colour != scheme.Primary {
		t.Errorf("the badge of what is resolved is %q in %v", icon, colour)
	}
	if !HasIcon(icon) {
		loadTestIcons(t)
		if !HasIcon(icon) {
			t.Errorf("the table of the icons has no %q", icon)
		}
	}
	// The severities of what is wrong keep their values, which the pages that name them by number rely on.
	if SeverityNone != 0 || SeverityNotice != 1 || SeverityWarning != 2 || SeverityError != 3 || SeverityResolved != 4 {
		t.Errorf("the severities moved: %d %d %d %d %d", SeverityNone, SeverityNotice, SeverityWarning, SeverityError, SeverityResolved)
	}
}
