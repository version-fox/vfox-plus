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
	"strings"

	s "github.com/egoist/mygo/style"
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

// ReadOnlyRows are rows that can say that nothing may be changed where their project is, as where vfox is too old: the
// rows then offer nothing that changes it. A binding follows what ReadOnly says.
type ReadOnlyRows interface{ ReadOnly() bool }

// readOnly reports whether the rows say that nothing may be changed, which a binding follows.
func readOnly(rows ProjectRows) bool {
	only, ok := rows.(ReadOnlyRows)
	return ok && only.ReadOnly()
}

// ToolsValue is what ToolList takes as the tools of a project: a slice, which it reads once, or a function giving one,
// which it follows.
type ToolsValue interface {
	[]Tool | func() []Tool
}

// WrapValue is what ToolList takes as whether its rows wrap: a bool, which it reads once, or a function giving one, which
// it follows.
type WrapValue interface {
	bool | func() bool
}

// ToolList draws the rows of the tools of the project in folder, a segmented list. wrap
// moves what a row offers under its text where a row offers something (see toolRow). It follows tools and wrap, given as
// functions, and rows: what its Task reads of the state of the application. A row stays while its tool is in the list, and
// what it says and offers changes in it.
func ToolList[L ToolsValue, W WrapValue](k kit.Ctx, text Text, rows ProjectRows, folder string, tools L, wrap W, options ...ToolOption) ui.Element {
	list, wraps := valueOf[[]Tool](tools), valueOf[bool](wrap)
	var o toolOptions
	for _, option := range options {
		option(&o)
	}
	// The tools by their rows, for what a row builds, which follows its tool.
	byRow := ui.NewMemoFunc(func() map[toolKey]Tool {
		tools := list()
		keyed := make(map[toolKey]Tool, len(tools))
		for i, key := range toolKeys(tools) {
			keyed[key] = tools[i]
		}
		return keyed
	}, nil)
	return kit.ListGroup(k, func() []kit.ListItemSpec {
		tools := list()
		keys := toolKeys(tools)
		items := make([]kit.ListItemSpec, len(tools))
		for i, tool := range tools {
			// The tool of the row as it is now; one that goes keeps what it was, as its row goes too.
			key, last := keys[i], tool
			live := func() Tool {
				if now, ok := byRow.Get()[key]; ok {
					last = now
				}
				return last
			}
			items[i] = toolRow(k, text, rows, folder, tool, live, wraps(), o.quiet)
		}
		return items
	})
}

// ToolOption changes how ToolList draws its rows.
type ToolOption func(*toolOptions)

type toolOptions struct{ quiet bool }

// Quiet leaves the line under the name of a tool that is in effect out: the mark at the end of its row says it, and the line is
// for the tools that are not as they were asked.
func Quiet() ToolOption { return func(o *toolOptions) { o.quiet = true } }

// toolKey tells the rows of the tools of a project apart: the name of the plugin, which names the row, and its turn among
// the tools of that name, as a file may write one plugin under two spellings, such as NodeJS and nodejs.
type toolKey struct {
	sdk  string
	turn int
}

// toolKeys are the keys of the rows of tools.
func toolKeys(tools []Tool) []toolKey {
	keys := make([]toolKey, len(tools))
	turns := map[string]int{}
	for i, tool := range tools {
		keys[i] = toolKey{tool.Sdk, turns[tool.Sdk]}
		turns[tool.Sdk]++
	}
	return keys
}

// toolRow is the row of a tool that the project in folder asks for: its plugin and the
// version that the file writes, how vfox answers it (Tool.State), and at its end how far
// the task that works on it has come, or else what it offers (Tool.Offer): the mark of a
// version in effect, the installed version that stands for the one that is written, with
// the others in the menu of a split button, its installation, or nothing where vfox may
// not be asked for it. A tool of a plugin that is added opens the plugin, and has the menu
// that takes it out of the project where vfox can (Tool.Removable). wrap moves what the row offers under its text, for a
// pane that the application finds too narrow for both; a row that only has its mark keeps
// it beside its text. What the end of the row shows, it reads of live, the tool as it is now.
func toolRow(k kit.Ctx, text Text, rows ProjectRows, folder string, tool Tool, live func() Tool, wrap, quiet bool) kit.ListItemSpec {
	_, busy := rows.Task(folder, tool)
	title, state := tool.Sdk+" "+tool.Required, tool.State(text)
	item := kit.ListItemSpec{
		ID: "tool:" + tool.Sdk, Title: title, Subtitle: state, Name: title + ", " + state,
		Wrap:     wrap && (busy || tool.Missing() && tool.Refusal() == ""),
		Leading:  func(func() kit.Color) { kit.Avatar(k, kit.AvatarSpec{Name: tool.Sdk, Size: 40}) },
		Trailing: func() { toolEnd(k, text, rows, folder, live) },
	}
	// A tool that is in effect has its mark at the end of its row: the line under its name is for what is not as it was asked.
	if quiet && !busy && tool.Offer() == OfferInEffect {
		item.Subtitle = ""
	}
	if tool.Plugin {
		item.OnClick = func() { rows.Open(tool) }
	}
	if !busy && (tool.Bare() || readOnly(rows) && tool.Missing()) {
		item.Trailing = nil
	}
	return item
}

// offered is what the end of the row of a tool shows, which is made again as it changes: the task that works on the tool,
// or what the row offers, and the menu of a tool of a plugin that is added.
type offered struct {
	busy      bool
	offer     Offer
	removable bool
	// candidates are the installed versions that stand for the one that is written, one after the other.
	candidates string
}

// toolEnd is the end of the row of the tool that live gives: how far the task that works on it has come, or what the row
// offers, and the menu that takes a removable tool out of the project in folder.
func toolEnd(k kit.Ctx, text Text, rows ProjectRows, folder string, live func() Tool) {
	cs := k.Colors()
	// The menu goes under the button that puts the tool right where they do not fit
	// side by side, as with large text in a narrow window.
	ui.Row().Style(s.Wrap(true), s.Gap(4), s.GapY(4), s.Align(s.Center)).Children(func() {
		ui.DynamicOn(func() offered {
			tool := live()
			_, busy := rows.Task(folder, tool)
			o := offered{busy: busy, offer: tool.Offer(), removable: tool.Removable(), candidates: strings.Join(tool.Candidates, "\n")}
			if readOnly(rows) {
				// Only the mark of a version in effect is left.
				o.removable = false
				if o.offer != OfferInEffect {
					o.offer, o.candidates = OfferRefused, ""
				}
			}
			return o
		}, func(o offered) {
			tool := ui.Untrack(live)
			switch {
			case o.busy:
				task := func() TaskInfo {
					task, _ := rows.Task(folder, live())
					return task
				}
				TaskProgress(k, text, task, func() { rows.Cancel(task()) })
				return
			case o.offer == OfferInEffect:
				kit.Icon(k, "succeeded", 24, cs.Primary, 1)
			case o.offer == OfferCandidate:
				useCandidate(k, text, rows, folder, tool)
			case o.offer == OfferInstall:
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID: "install", Kind: kit.TonalButton, Icon: "install", Label: text("projectsInstall"),
						OnClick: func() { rows.Install(live()) },
					}
				})
			case o.offer == OfferRefused:
				// There is nothing to run: the line under the name says why.
			}
			// vfox takes a tool of an added plugin out of the .vfox.toml.
			if o.removable {
				kit.IconButton(k, func() kit.IconButtonSpec {
					return kit.IconButtonSpec{
						ID: "toolMenu", Icon: "more", Tooltip: text("projectsToolActions", "name", tool.Sdk), MenuAlignEnd: true,
						Menu: []kit.MenuItem{{
							Label: text("projectsRemoveTool"), Icon: "removeProject", OnClick: func() { rows.Remove(folder, live()) },
						}},
					}
				})
			}
		})
	})
}

// useCandidate offers to use the installed versions that the version of a tool stands
// for in the project in folder: the newest of them, and the others in the menu of a split
// button.
func useCandidate(k kit.Ctx, text Text, rows ProjectRows, folder string, tool Tool) {
	label := func(version string) string { return text("projectsUse", "version", version) }
	use := func(version string) func() { return func() { rows.Use(folder, tool, version) } }
	newest := tool.Candidates[0]
	if len(tool.Candidates) == 1 {
		kit.Button(k, func() kit.ButtonSpec {
			return kit.ButtonSpec{ID: "use", Kind: kit.TonalButton, Icon: "check", Label: label(newest), OnClick: use(newest)}
		})
		return
	}
	kit.SplitButton(k, func() kit.SplitButtonSpec {
		items := make([]kit.MenuItem, len(tool.Candidates))
		for i, version := range tool.Candidates {
			items[i] = kit.MenuItem{Label: label(version), Icon: "check", OnClick: use(version)}
		}
		return kit.SplitButtonSpec{
			ID: "use", Label: label(newest), Icon: "check", MenuTooltip: text("projectsMoreVersions", "name", tool.Sdk),
			OnClick: use(newest), Items: items, Wrap: true,
		}
	})
}
