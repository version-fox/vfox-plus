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

// The census of the page of a project (kit.Census, docs/en/dev/design-system.md#budgets) with a row for every shape that the end of the row of a tool takes, in the windows
// of the narrowest phones at the largest text, in English and in Chinese, in the font of the interface and in the font that the system chooses for sans-serif, at every
// place that a person scrolls the page to. The rows are the desktop's (pages.ToolList), which the page of the phone tells not to wrap what they offer under their text (wrap
// is false: the row of a list moves its end under its text by itself where there is no room beside it) and to end at once (pages.EndsAtOnce); the mechanics of the end of a row
// are held by mygo/ui/pages (tools_test.go there). This holds what a person sees on the page of the phone: nothing of a row is drawn beyond its padding. The boxes that hold
// the end of a row are as narrow as the room asks (pages.endFit): without that (as the sources of the last commit have it) the menu beside a split button and the button whose label is one
// long run (`21.0.12.1.4.5.6.7.8.9`) were drawn 9 to 96 dp past the edge of their row at 360 dp, at 150 % and 200 % of text, in both fonts and in both languages.

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// projectCensusTools are the tools of the project of the census, one for each shape that the end of a row takes, and for each of the controls that asks the most of a narrow
// row: the button that uses the installed version whose label has a run that breaks nowhere (`21.0.12.1+1-tem`), the split button that has the others in its menu, a button
// whose label is one run that is wider than the room that the row has, and the bar of a task; and the titles that ask the most: a version as long as one may be and still roll,
// a plugin whose name is long, and a version that is a path.
var projectCensusTools = []remote.ProjectTool{
	// The button that installs, alone, and with the menu that takes the tool out of the project.
	{Sdk: "golang", Required: "1.27.0"},
	{Sdk: "nodejs", Required: "22", Plugin: true},
	// The button that uses an installed version, alone and with the menu.
	{Sdk: "java", Required: "21", Candidates: []string{"21.0.12.1+1-tem"}},
	{Sdk: "graalvm", Required: "21", Plugin: true, Candidates: []string{"21.0.12.1+1-tem"}},
	// The split button, and the button whose label is one long run.
	{Sdk: "kotlin", Required: "2", Plugin: true, Candidates: []string{"21.0.12.1+1-tem", "21.0.8-tem"}},
	{Sdk: "scala", Required: "3", Plugin: true, Candidates: []string{"21.0.12.1.4.5.6.7.8.9"}},
	// The mark of a version in effect, alone and with the menu.
	{Sdk: "python", Required: "3.13.0", Current: "3.13.0", Plugin: true, Legacy: true},
	{Sdk: "ruby", Required: "3.4.1", Current: "3.4.1", Plugin: true},
	// The titles: a version of the width at which a version stops rolling, a plugin with a long name and a version to match, and a version that is a path, which vfox is not asked
	// to install and which has no end to its row.
	{Sdk: "bun", Required: "1.2.0-canary.20", Plugin: true},
	{Sdk: "dotnet-core-sdk-preview", Required: "9.0.100-preview.7.24407.12"},
	{Sdk: "zig", Required: "/opt/sdk/zig/0.14.0", Plugin: true},
	// The bar of a task, which is the last row, and the one that the task of the census works on.
	{Sdk: "deno", Required: "2.1", Plugin: true},
}

// projectCensusWindows are the windows of the census of the page of a project: the narrowest phone at the text that the app starts with, at a larger text and at the largest,
// in English and in Chinese, a phone of 320 dp, and a wider one with the text larger.
var projectCensusWindows = []phoneWindow{
	{360, 780, 1, i18n.English, false},
	{360, 780, 1.5, i18n.English, false},
	narrowestWindow,
	{360, 780, 2, i18n.Chinese, false},
	{320, 640, 2, i18n.English, false},
	{412, 915, 1.5, i18n.English, false},
}

// useInterfaceFamilies has the interface drawn in the families of fonts that families says for the rest of the test, as the census of the fonts that the system chooses
// does ("sans-serif" is the font that the system falls back to, whose digits are not the width of those of the interface), and puts the families that were back at its end.
func useInterfaceFamilies(t *testing.T, families string) {
	t.Helper()
	if families == "" {
		return
	}
	was, wasMono := kit.UIFamilies, kit.MonoFamilies
	kit.UIFamilies, kit.MonoFamilies = families, "monospace"
	t.Cleanup(func() { kit.UIFamilies, kit.MonoFamilies = was, wasMono })
}

// projectCensusPage opens the page of the project that asks for the tools of the census, with the task that works on the last of them, in the window.
func projectCensusPage(t *testing.T, window phoneWindow) (*Root, *ui.Tester) {
	t.Helper()
	fake := projectFake(t)
	fake.Projects = &remote.Projects{Projects: []remote.Project{{Path: toolRowProject, Name: "app", Source: remote.ProjectAdded, File: true, Tools: projectCensusTools}}}
	fake.Tasks = []remote.Task{*toolRowTask(projectCensusTools[len(projectCensusTools)-1])}
	root := sdkRoot(t, fake)
	i18n.SetLanguage(window.language)
	root.env.Reg.CollectText = true
	root.App().SelectTab(app.TabProjects)
	tt := newTesterWith(t, root, float32(window.width), float32(window.height), ui.TesterOptions{
		Preferences: ui.Preferences{TextScale: window.scale, ReduceMotion: true}, Dark: window.dark,
	})
	projectOpen(t, root, tt, toolRowProject)
	return root, tt
}

// projectCensusScrolled takes the census of the page at each place of its list, from where it is to its end, and says which of the tools had its row drawn whole in the window
// at one of them: a census of rows that were never drawn holds nothing.
func projectCensusScrolled(t *testing.T, root *Root, tt *ui.Tester, window phoneWindow) map[string]bool {
	t.Helper()
	whole := map[string]bool{}
	var last []byte
	for step := range 80 {
		takePhoneCensus(t, root, tt, window, fmt.Sprintf("project-tools-%d", step))
		for _, n := range nodes(root, tt) {
			if n.Role != kit.RoleListItem || n.Rect.Y < 0 || n.Rect.Y+n.Rect.H > float32(window.height) {
				continue
			}
			for _, tool := range projectCensusTools {
				if strings.HasPrefix(n.Name, tool.Sdk+" "+tool.Required+", ") {
					whole[tool.Sdk] = true
				}
			}
		}
		shown := tt.Image().Pix
		if slices.Equal(shown, last) {
			return whole
		}
		last = slices.Clone(shown)
		tt.Scroll(ui.Point{X: float32(window.width) / 2, Y: float32(window.height) / 2}, 0, float32(window.height)/3)
	}
	t.Errorf("the page of the project does not end")
	return whole
}

func TestTheToolsOfTheProjectPageAreWithinTheBudgetsOfTheCensus(t *testing.T) {
	for _, families := range []string{"", "sans-serif"} {
		for _, window := range censusWindows(projectCensusWindows...) {
			t.Run(cmp.Or(families, "the interface font")+"/"+window.String(), func(t *testing.T) {
				useInterfaceFamilies(t, families)
				root, tt := projectCensusPage(t, window)
				whole := projectCensusScrolled(t, root, tt, window)
				for _, tool := range projectCensusTools {
					if !whole[tool.Sdk] {
						t.Errorf("the row of %s %s was not drawn whole at any place of the page: the census did not take it", tool.Sdk, tool.Required)
					}
				}
			})
		}
	}
}
