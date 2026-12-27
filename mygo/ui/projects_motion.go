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

// The projects are awake when they are touched (docs/en/dev/design-system.md#awake-on-touch): the rows of the list come in one after
// the other as the page is shown, the tile of a project breathes while the pointer or the keyboard is on its row and turns while it
// is pressed, the tile of a project that misses tools shakes once, a project that is added drops into its place from the button that
// adds it, and what goes collapses out. The rows and the tiles are those of mygo/ui/pages (pages.Rows), which the phone app draws too;
// what is the desktop's is here: the button that the added projects drop from, and the chip that counts what a project misses, whose
// number rolls (kit.Counter) as the project comes to miss less.

import (
	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// projectRows makes the rows of a list of the page of the projects: those of the list move as it asks, and the tiles that it makes
// are alive.
func (a *App) projectRows(k kit.Ctx) *pages.Rows {
	return pages.NewRows(k, pages.RowsSpec{Tail: kit.DesktopTail, Drop: dropPlaces.Take})
}

// dropPlaces remembers where the buttons were that added the projects that are being added (pages.DropPlaces): the dialog of the page
// that adds one, and the button of a suggested folder. The IDs are those of the rows of folders, which no two windows share.
var dropPlaces pages.DropPlaces

// dropFrom says that the row of the project in folder drops from where button is.
func dropFrom(folder string, button mui.Element) { dropPlaces.From(projectRowID(folder), button) }

// projectRowID is the ID of the row of the project in folder, in the list of the projects.
func projectRowID(folder string) string { return "project:" + folder }

// projectTitle is the title of a project in a list: its name, the tag of the group that holds it, and after them, what is wrong with it.
func (a *App) projectTitle(k kit.Ctx, model *state.EnvModel, folder, name string, now func() projectView) func(func() kit.Color) {
	return func(foreground func() kit.Color) {
		mui.Row().Style(s.Wrap(true), s.Gap(gapS), s.GapY(gapXS), s.Align(s.Center)).Children(func() {
			kit.Label(k, func() string { return name }, kit.Type(kit.BodyLarge), foreground, kit.Breakable())
			a.groupChip(k, model, folder)
			a.problemChip(k, now)
		})
	}
}

// groupChip is the tag of the group that holds the project in folder, after its name, as the web interface has it: it grows into the
// row as the project joins the group and collapses out of it as the project leaves, and it is the tag of the group's name (kit.Tag).
// A project in no group has none.
func (a *App) groupChip(k kit.Ctx, model *state.EnvModel, folder string) {
	mui.DynamicOn(func() string { return a.groupOfProject(model, folder) }, func(group string) {
		if group == "" {
			return
		}
		mui.Row().Style(s.Shrink(1), s.MinWidth(0), s.Align(s.Center), kit.CollapseRoom(k)).Children(func() {
			kit.Tag(k, kit.TagSpec{Label: group, Icon: "group"})
		})
	})
}

// problemChip is the chip after the name of a project that says what is wrong with it, in the tertiary container: the icon of an
// error for one that could not be read, and the icon of a missing version and how many it misses for one that misses some. It grows
// into the row as the project comes to have something wrong, collapses out of it as that is put right, and the number rolls, digit
// by digit, as the project misses more or less.
func (a *App) problemChip(k kit.Ctx, now func() projectView) {
	cs := k.Colors()
	type problem int
	const (
		none problem = iota
		unread
		missing
	)
	mui.DynamicOn(func() problem {
		switch view := now(); {
		case view.err != nil:
			return unread
		case view.project.Missing() > 0:
			return missing
		}
		return none
	}, func(kind problem) {
		if kind == none {
			return
		}
		icon := "error"
		if kind == missing {
			icon = "missingVersion"
		}
		mui.Row().Style(s.Padding(3, 10), s.Gap(4), s.Radius(kit.CornerFull), s.Shrink(1), s.MinWidth(0), s.Align(s.Center),
			k.Background(cs.TertiaryContainer), kit.CollapseRoom(k)).Children(func() {
			kit.Icon(k, icon, 16, cs.OnTertiaryContainer, 1)
			if kind == missing {
				kit.Counter(k, func() int { return now().project.Missing() }, kit.Type(kit.LabelMedium), cs.OnTertiaryContainer)
			}
		})
	})
}
