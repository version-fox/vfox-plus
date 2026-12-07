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

package pages

// The rows of the tools of a project (docs/en/dev/ui-spec.md#projects), as both
// applications draw them: the versions that its .vfox.toml asks for, how vfox answers
// each, and what puts it right.

import (
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// ProjectRows is what the rows of the tools of a project ask of the computer whose
// pages show: the task that works on a tool, and what the buttons of a row do, in the
// environment that the pages show. The desktop implements it over its state, the phone
// over the computer that it is paired with.
type ProjectRows interface {
	// Task returns what the row of a tool of the project in folder says of the task that
	// works on the tool (Tool.Follows), and whether one does.
	Task(folder string, tool Tool) (TaskInfo, bool)
	// Cancel cancels the task that a row shows.
	Cancel(task TaskInfo)
	// Install installs the version that the tool asks for (Action.InstallTool), and
	// says why where it cannot.
	Install(tool Tool)
	// Use has the project in folder use an installed version of the plugin of the tool.
	Use(folder string, tool Tool, version string)
	// Remove takes the tool out of the .vfox.toml of the project in folder.
	Remove(folder string, tool Tool)
	// Open shows the page of the plugin of the tool.
	Open(tool Tool)
}

// ToolList draws the rows of the tools of the project in folder, a segmented list. wrap
// moves what a row offers under its text where a row offers something (see ToolRow).
func ToolList(k kit.Ctx, text Text, rows ProjectRows, folder string, tools []Tool, wrap bool) ui.Element {
	items := make([]kit.ListItemSpec, len(tools))
	for i, tool := range tools {
		items[i] = ToolRow(k, text, rows, folder, tool, wrap)
	}
	return kit.ListGroup(k, items...)
}

// ToolRow is the row of a tool that the project in folder asks for: its plugin and the
// version that the file writes, how vfox answers it (Tool.State), and at its end how far
// the task that works on it has come, or else what it offers (Tool.Offer): the mark of a
// version in effect, the installed version that stands for the one that is written, with
// the others in the menu of a split button, its installation, or nothing where vfox may
// not be asked for it. A tool of a plugin that is added has the menu that takes it out of
// the project, and opens the plugin. wrap moves what the row offers under its text, for a
// pane that the application finds too narrow for both; a row that only has its mark keeps
// it beside its text.
func ToolRow(k kit.Ctx, text Text, rows ProjectRows, folder string, tool Tool, wrap bool) kit.ListItemSpec {
	cs := k.Colors()
	task, busy := rows.Task(folder, tool)
	title, state := tool.Sdk+" "+tool.Required, tool.State(text)
	item := kit.ListItemSpec{
		ID: "tool:" + tool.Sdk, Title: title, Subtitle: state, Name: title + ", " + state,
		Wrap:    wrap && (busy || tool.Missing() && tool.Refusal() == ""),
		Leading: func(ui.Color) { kit.Avatar(k, kit.AvatarSpec{Name: tool.Sdk, Size: 40}) },
		Trailing: func() {
			// The menu goes under the button that puts the tool right where they do not fit
			// side by side, as with large text in a narrow window.
			ui.Row(k.Context).Wrap().Gap(4).GapY(4).AlignItems(ui.Center).Children(func() {
				switch offer := tool.Offer(); {
				case busy:
					TaskProgress(k, text, task, func() { rows.Cancel(task) })
					return
				case offer == OfferInEffect:
					kit.Icon(k, "succeeded", 24, cs.Primary, 1)
				case offer == OfferCandidate:
					useCandidate(k, text, rows, folder, tool)
				case offer == OfferInstall:
					kit.Button(k, kit.ButtonSpec{
						ID: "install", Kind: kit.TonalButton, Icon: "install", Label: text("projectsInstall"),
						OnClick: func() { rows.Install(tool) },
					})
				case offer == OfferRefused:
					// There is nothing to run: the line under the name says why.
				}
				// vfox takes a tool of an added plugin out of the .vfox.toml.
				if tool.Plugin {
					kit.IconButton(k, kit.IconButtonSpec{
						ID: "toolMenu", Icon: "more", Tooltip: text("projectsToolActions", "name", tool.Sdk), MenuAlignEnd: true,
						Menu: []kit.MenuItem{{
							Label: text("projectsRemoveTool"), Icon: "close", OnClick: func() { rows.Remove(folder, tool) },
						}},
					})
				}
			})
		},
	}
	if tool.Plugin {
		item.OnClick = func() { rows.Open(tool) }
	} else if !busy && tool.Bare() {
		item.Trailing = nil
	}
	return item
}

// useCandidate offers to use the installed versions that the version of a tool stands
// for in the project in folder: the newest of them, and the others in the menu of a split
// button.
func useCandidate(k kit.Ctx, text Text, rows ProjectRows, folder string, tool Tool) {
	label := func(version string) string { return text("projectsUse", "version", version) }
	use := func(version string) func() { return func() { rows.Use(folder, tool, version) } }
	newest := tool.Candidates[0]
	if len(tool.Candidates) == 1 {
		kit.Button(k, kit.ButtonSpec{ID: "use", Kind: kit.TonalButton, Icon: "check", Label: label(newest), OnClick: use(newest)})
		return
	}
	items := make([]kit.MenuItem, len(tool.Candidates))
	for i, version := range tool.Candidates {
		items[i] = kit.MenuItem{Label: label(version), Icon: "check", OnClick: use(version)}
	}
	kit.SplitButton(k, kit.SplitButtonSpec{
		ID: "use", Label: label(newest), Icon: "check", MenuTooltip: text("projectsMoreVersions", "name", tool.Sdk),
		OnClick: use(newest), Items: items, Wrap: true,
	})
}
