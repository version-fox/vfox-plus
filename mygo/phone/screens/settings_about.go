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
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/assets"
	"github.com/version-fox/vfox-plus/mygo/phone/internal/androidnotices"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The addresses that the About group opens, which are the desktop's (mygo/ui/overview.go).
const (
	linkVfoxDocs   = "https://vfox.dev/"
	linkRepository = "https://github.com/version-fox/vfox-plus"
)

// settingsAboutSection is the group of the settings that says the version of the app, opens its source and the
// documentation of vfox, as the desktop's does, and opens the licenses of everything that the app is built from. The app
// carries them, as the desktop application does (assets/licenses.txt, which vfxtool prepare writes for every build
// that ships, and after it the notices of the Java and Kotlin libraries that Gradle
// builds into the app, androidnotices): the license of a library asks that its notice
// is reproduced where the program is given to people, and a notice that no screen shows
// is in no hands.
func (r *Root) settingsAboutSection(k kit.Ctx) {
	cs := k.Colors()
	window := ui.Current()
	external := func() { kit.Icon(k, "openInNew", 24, cs.OnSurfaceVariant, 0) }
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
			return append(items,
				kit.ListItemSpec{
					ID: "source", Leading: settingsLeading(k, "sourceCode"), Title: tr("aboutSource"), Subtitle: linkRepository,
					Trailing: external, OnClick: func() { window.OpenURL(linkRepository) },
				},
				kit.ListItemSpec{
					ID: "docs", Leading: settingsLeading(k, "docs"), Title: tr("aboutDocs"), Subtitle: linkVfoxDocs,
					Trailing: external, OnClick: func() { window.OpenURL(linkVfoxDocs) },
				},
				kit.ListItemSpec{
					ID: "licenses", Leading: settingsLeading(k, "license"), Title: tr("aboutLicenses"),
					Trailing: func() { kit.Icon(k, "chevronRight", 24, cs.OnSurfaceVariant, 0) },
					OnClick:  r.showLicenses,
				})
		})
	})
}

// licenseEntry is the notice of one work: what it is called, which is the first line of its section, and the section.
type licenseEntry struct {
	title, text, lower string
}

// licenseRule is a line of dashes, which sets the notices of the works apart in licenses.txt and in the notices of the
// Android libraries.
var licenseRule = regexp.MustCompile(`^-{20,}\s*$`)

// licenseEntries splits the licenses into the notice of each work, in the order of the text: the sections that dashed lines
// set apart, each named by its first line. A section that has no text is left out.
func licenseEntries(text string) []licenseEntry {
	var entries []licenseEntry
	var lines []string
	flush := func() {
		body := strings.Trim(strings.Join(lines, "\n"), "\n")
		lines = nil
		if strings.TrimSpace(body) == "" {
			return
		}
		title := strings.TrimSpace(body[:strings.IndexByte(body+"\n", '\n')])
		entries = append(entries, licenseEntry{title: title, text: body, lower: strings.ToLower(body)})
	}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		if licenseRule.MatchString(line) {
			flush()
			continue
		}
		lines = append(lines, line)
	}
	flush()
	return entries
}

// licensesMatching are the entries that have query in their title or their text, ignoring case; all of them for an empty
// query.
func licensesMatching(entries []licenseEntry, query string) []int {
	query = strings.ToLower(strings.TrimSpace(query))
	var found []int
	for i, entry := range entries {
		if query == "" || strings.Contains(entry.lower, query) {
			found = append(found, i)
		}
	}
	return found
}

// showLicenses opens the licenses of everything that the app is built from: a search, and the works in a list, each of which
// opens its notice under its name, on a spring, and shuts it again. A search for a word opens the notices that have it, so
// that what was found is shown.
func (r *Root) showLicenses() {
	content, err := assets.Files.ReadFile("licenses.txt")
	if err != nil {
		r.say(err.Error())
		return
	}
	text := strings.TrimRight(string(content), "\n") + "\n\n" + androidnotices.Text
	entries := licenseEntries(text)
	r.env.ShowDialog("licenses", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		cs := k.Colors()
		style := kit.Type(kit.BodySmall)
		query := ui.NewSignal("")
		open := ui.NewSignalFunc([]int(nil), slices.Equal[[]int])
		found := ui.NewMemoFunc(func() []int { return licensesMatching(entries, query.Get()) },
			func(a, b []int) bool { return slices.Equal(a, b) })
		// The list keeps its first visible row when its items change, so a search that matched something else first would
		// leave the top entries above the edge after the field is cleared: the list goes back to its top on every change.
		var licenses *ui.ListElement[int, int]
		isOpen := func(i int) bool {
			if strings.TrimSpace(query.Get()) != "" {
				return !slices.Contains(open.Get(), -1-i)
			}
			return slices.Contains(open.Get(), i)
		}
		toggle := func(i int) {
			// While a search shows, a notice is open unless it was shut (-1-i); else it is shut unless it was opened (i).
			mark := i
			if strings.TrimSpace(query.Peek()) != "" {
				mark = -1 - i
			}
			now := open.Peek()
			if slices.Contains(now, mark) {
				open.Set(slices.DeleteFunc(slices.Clone(now), func(m int) bool { return m == mark }))
			} else {
				open.Set(append(slices.Clone(now), mark))
			}
		}
		return kit.DialogSpec{
			TitleFunc: msg("aboutLicenses"), Tall: true,
			Content: func() {
				// The column has no gap: the bar and the line that says nothing matches have the 8 dp below them in themselves, so
				// that the line collapses out with the room that it took, and the list does not jump as it goes.
				ui.Column().Style(s.Grow(1), s.Shrink(1)).Children(func() {
					kit.SearchBar(k, func() kit.SearchBarSpec {
						return kit.SearchBarSpec{
							ID: "licenseSearch", Hint: tr("phoneLicensesSearch"), Text: query, ClearTooltip: tr("phoneClearSearch"),
							OnChange: func(string) {
								open.Set(nil)
								if licenses != nil {
									licenses.ScrollTo(0, s.Start)
								}
							},
						}
					}).Style(s.Margin(0, 0, 8, 0))
					ui.Show(func() bool { return len(found.Get()) == 0 }, func() {
						kit.Label(k, func() string { return tr("phoneLicensesNone", "query", strings.TrimSpace(query.Get())) },
							kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable()).Style(s.Padding(0, 0, 8, 0), kit.CollapseRoom(k))
					})
					licenses = ui.List(func() []int { return found.Get() }, func(i int) int { return i }, func(i int, _ ui.ListRow) {
						ui.Column().Children(func() {
							kit.Discloses(kit.ListGroup(k, func() []kit.ListItemSpec {
								icon := "expandMore"
								if isOpen(i) {
									icon = "expandLess"
								}
								return []kit.ListItemSpec{{
									ID: "license/" + strconv.Itoa(i), Title: entries[i].title, Wrap: true,
									Trailing: func() { kit.Icon(k, icon, 24, cs.OnSurfaceVariant, 0) },
									OnClick:  func() { toggle(i) },
								}}
							}), func() bool { return isOpen(i) }, expandedWords)
							// The notice grows under its name as it opens and collapses into it as it shuts, as what kit.Collapsible has
							// grow does (it makes no layer: the phone draws no transition, whose layers cost memory), and the works after
							// it follow.
							ui.Show(func() bool { return isOpen(i) }, func() {
								kit.Label(k, entries[i].text, style, cs.OnSurfaceVariant, kit.Selectable(), kit.Monospace(), kit.Breakable()).
									Style(s.Padding(8, 16, 8, 16), kit.CollapseRoom(k))
							})
						})
					}).Style(s.Grow(1))
				})
			},
			Actions: []func(){func() {
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{ID: "close", Kind: kit.TextButton, Label: tr("actionClose"), OnClick: closeDialog}
				})
			}},
		}
	})
}
