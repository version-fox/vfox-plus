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

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/assets"
	"github.com/version-fox/vfox-plus/mygo/phone/internal/androidnotices"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// licenseChunk is how many lines of the licenses are one item of the list that shows
// them: the list builds the items that are in view, and a line wraps to several on a
// phone.
const licenseChunk = 20

// settingsAboutSection is the group of the settings that says the version of the app and
// opens the licenses of everything that the app is built from. The app carries them, as the desktop
// application does (assets/licenses.txt, which vfxtool prepare writes for every build
// that ships, and after it the notices of the Java and Kotlin libraries that Gradle
// builds into the app, androidnotices): the license of a library asks that its notice
// is reproduced where the program is given to people, and a notice that no screen shows
// is in no hands.
func (r *Root) settingsAboutSection(k kit.Ctx) {
	cs := k.Colors()
	ui.Column().Style(s.Gap(2)).Children(func() {
		kit.GroupHeader(k, msg("settingsAbout"), nil)
		kit.ListGroup(k, func() []kit.ListItemSpec {
			var items []kit.ListItemSpec
			// The version that mygo packaged, which a build that runs from the source has not.
			if version := mygo.App.Version(); version != "" {
				items = append(items, kit.ListItemSpec{
					ID: "version", Leading: settingsLeading(k, "info"), Title: tr("aboutVersion", "version", version),
				})
			}
			return append(items, kit.ListItemSpec{
				ID: "licenses", Leading: settingsLeading(k, "license"), Title: tr("aboutLicenses"),
				Trailing: func() { kit.Icon(k, "chevronRight", 24, cs.OnSurfaceVariant, 0) },
				OnClick:  r.showLicenses,
			})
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
	text := strings.TrimRight(string(content), "\n") + "\n\n" + androidnotices.Text
	lines := strings.Split(strings.ReplaceAll(text, "\r", ""), "\n")
	var chunks []string
	for start := 0; start < len(lines); start += licenseChunk {
		chunks = append(chunks, strings.Join(lines[start:min(start+licenseChunk, len(lines))], "\n"))
	}
	indexes := make([]int, len(chunks))
	for i := range chunks {
		indexes[i] = i
	}
	r.env.ShowDialog("licenses", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		cs := k.Colors()
		style := kit.Type(kit.BodySmall)
		return kit.DialogSpec{
			TitleFunc: msg("aboutLicenses"), Tall: true,
			Content: func() {
				ui.List(indexes, func(i int) int { return i }, func(i int, _ ui.ListRow) {
					kit.Label(k, chunks[i], style, cs.OnSurfaceVariant, kit.Selectable(), kit.Monospace(), kit.Breakable())
				}).Style(s.Grow(1))
			},
			Actions: []func(){func() {
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{ID: "close", Kind: kit.TextButton, Label: tr("actionClose"), OnClick: closeDialog}
				})
			}},
		}
	})
}
