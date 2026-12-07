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

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/assets"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// licenseChunk is how many lines of the licenses are one item of the list that shows
// them: the list builds the items that are in view, and a line wraps to several on a
// phone.
const licenseChunk = 20

// settingsAboutSection is the group of the settings that opens the licenses of
// everything that the app is built from. The app carries them, as the desktop
// application does (assets/licenses.txt, which vfxtool prepare writes for every build
// that ships): the license of a module asks that its notice is reproduced where the
// program is given to people, and a notice that no screen shows is in no hands.
func (r *Root) settingsAboutSection(k kit.Ctx) {
	cs := k.Colors()
	ui.Column(k.Context).Gap(2).Children(func() {
		kit.GroupHeader(k, i18n.Text("settingsAbout"), nil)
		kit.ListGroup(k, kit.ListItemSpec{
			ID: "licenses", Leading: settingsLeading(k, "license"), Title: i18n.Text("aboutLicenses"),
			Trailing: func() { kit.Icon(k, "chevronRight", 24, cs.OnSurfaceVariant, 0) },
			OnClick:  r.showLicenses,
		})
	})
}

// showLicenses opens the licenses of everything that the app is built from, which
// the person reads by scrolling.
func (r *Root) showLicenses() {
	content, err := assets.Files.ReadFile("licenses.txt")
	if err != nil {
		r.say(err.Error())
		return
	}
	lines := strings.Split(strings.ReplaceAll(string(content), "\r", ""), "\n")
	var chunks []string
	for start := 0; start < len(lines); start += licenseChunk {
		chunks = append(chunks, strings.Join(lines[start:min(start+licenseChunk, len(lines))], "\n"))
	}
	var list ui.ListState
	r.env.ShowDialog("licenses", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		cs := k.Colors()
		style := kit.Type(kit.BodySmall)
		list.Key = func(i int) any { return i }
		return kit.DialogSpec{
			Title: i18n.Text("aboutLicenses"), Tall: true,
			Content: func() {
				ui.List(k.Context, &list, len(chunks), func(i int) {
					kit.Label(k, chunks[i], style, cs.OnSurfaceVariant, kit.Selectable(), kit.Monospace(), kit.Breakable())
				}).Grow(1)
			},
			Actions: []func(){func() {
				kit.Button(k, kit.ButtonSpec{ID: "close", Kind: kit.TextButton, Label: i18n.Text("actionClose"), OnClick: closeDialog})
			}},
		}
	})
}
