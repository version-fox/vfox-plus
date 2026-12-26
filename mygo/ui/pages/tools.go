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
			items[i] = toolRow(k, text, rows, folder, tool, live, wraps, o)
		}
		return items
	})
}

// ToolOption changes how ToolList draws its rows.
type ToolOption func(*toolOptions)

type toolOptions struct{ quiet, atOnce bool }

// Quiet leaves the line under the name of a tool that is in effect out: the mark at the end of its row says it, and the line is
// for the tools that are not as they were asked.
func Quiet() ToolOption { return func(o *toolOptions) { o.quiet = true } }

// EndsAtOnce has the end of a row change at once where the task of its tool ends: the bar is gone in the frame in which the task is, and what takes its place
// pops in where it is to stay. It is for a pane in which the end of a row is under its text while the task works, and beside it after, as on the phone, where
// the box that holds the end of the row moves as it changes and what is drawn where it was would move with it. A pane that moves the ends of its rows under their
// text by wrap has no need of it.
func EndsAtOnce() ToolOption { return func(o *toolOptions) { o.atOnce = true } }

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
func toolRow(k kit.Ctx, text Text, rows ProjectRows, folder string, tool Tool, live func() Tool, wraps func() bool, o toolOptions) kit.ListItemSpec {
	wrap, quiet := wraps(), o.quiet
	_, busy := rows.Task(folder, tool)
	title, state := tool.Sdk+" "+tool.Required, tool.State(text)
	item := kit.ListItemSpec{
		ID: "tool:" + tool.Sdk, Title: title, Subtitle: state, Name: title + ", " + state,
		Wrap:     wrap && (busy || tool.Missing() && tool.Refusal() == ""),
		Leading:  func(func() kit.Color) { kit.Avatar(k, kit.AvatarSpec{Name: tool.Sdk, Size: 40}) },
		Trailing: func() { toolEnd(k, text, rows, folder, live, func() bool { return !wraps() && !o.atOnce }) },
	}
	// What the row shows as its title is, where its version is a short token (rolls), the plugin and the version, whose characters roll as the version changes
	// (TitleWidget); the title stays the whole text for the name of the row, for the census and for what a screen reader reads. Otherwise it is the plain title of
	// the list, as it was, which the list has break inside a word only where the control at the end of the row has gone under the text: a title that a widget
	// builds does not have that. The list measures the title that a widget stands for as it measures the plain one (kit's textBasis), so that a row is as high with
	// the one as with the other at every size of text.
	if rolls(k, kit.Type(kit.BodyLarge), tool.Sdk, tool.Required) {
		item.TitleWidget = toolTitle(k, tool.Sdk, live)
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

// rollEms is the widest, in ems of its text, that the version of a tool may be and still roll: the room that a list keeps for the text of its item at the
// least (kit's textRoom). The narrowest window that the application opens in (360 dp) leaves the text of a row, beside its avatar and between its paddings,
// 240 dp, and a window of 320 dp 200, which are 7.5 and 6.25 ems of the body large style at the largest text that the application is held to (200 %), so that a
// version of 6 ems or less is whole on a line of its own wherever a row is. A version that is wider is a path or a name and not a short token, and is shown as the
// plain text, which breaks inside a word (kit.Breakable) where a text that rolls cannot: its characters are drawn each in a place of its own.
const rollEms = 6

// toolTitle is what the row of a tool shows as its title where its version rolls (ListItemSpec.TitleWidget), the plugin and the version as one text
// (`nodejs 22.11.0`) whose version follows the tool as it is now (live) and rolls the characters that change as a new version is written (kit.RollText): a
// `.tool-versions` that is changed, or a version that is set, does not replace the title but rolls its last digits. The plugin is not rolled, since a row is the
// row of its plugin. The colour is that of the content of the row, as the row has it now: a row of the tools has no tone and is never selected, so it does not
// change while the row is there, and a version that rolls has the one colour.
//
// The title is one text, `nodejs 22.11.0`, to whatever reads the window by its texts, whether the version rolls or is the plain text of a title that does not
// (see toolRow): assistive technology, the census, the tests that wait for the text of a row or click on it, and the scenarios that find a row by its title. A
// version that rolls is drawn apart from the plugin, by a text of its own that is left out of what assistive technology reads (AccessHidden), so that the whole
// title is the one text that is, and is read once (rollingTitle). The row is given the widget while the version is one that rolls (rolls), and made again
// without it where the version is not: the widget does not follow that.
func toolTitle(k kit.Ctx, sdk string, live func() Tool) func(foreground func() kit.Color) {
	style := kit.Type(kit.BodyLarge)
	required := func() string { return live().Required }
	whole := func() string { return sdk + " " + required() }
	return func(foreground func() kit.Color) { rollingTitle(k, sdk, whole, required, style, foreground) }
}

// rollingTitle draws the title of a row whose version rolls: the label of the whole title, as wide as the plugin and a space, and beside it, where the label ends,
// the version, which rolls. They are a row that goes on a second line where it has not the room, as the words of a text do. The label is the title as one text, for
// the registry of the kit and the tree of assistive technology: it is cut where its room ends, in place of the ellipsis that it would end with, so that what shows
// of it is the plugin, and its box is the room of the plugin and its space alone, which keeps it from being drawn over the version, and from being counted by the
// census as a text over another. The room is the plugin and a space, no more: the label ends where the space of the plain title ends, and the version starts where
// the label ends, which is where the plain title draws it, so that the row is as wide as the plain title and goes on a second line at the widths at which the plain
// title does. A dp to spare moves the version a dp to the right and puts the row a line higher at one dp of each of the widths at which the title wraps; it would
// be there for a label that might be cut at the width of a rounding, and no such label was found in the fonts of this desktop (the sweeps of
// TestTheRollingTitleOfAToolIsAsWideAsThePlainTitle and of the kit's TestTheRollingTitleOfARowIsLaidOutAsThePlainTitleAtEveryWidth hold the widths). It is a text
// that the pointer goes through, as the plain title is, so that a press on it is a press on the row.
func rollingTitle(k kit.Ctx, sdk string, whole, required func() string, style kit.TextStyle, foreground func() kit.Color) {
	room := func() float32 {
		width, _ := k.Measure(sdk, style, k.TextScale(), 0)
		return width + spaceWidth(k, style)
	}
	ui.Row().Style(s.Wrap(true), s.Gap(0), s.GapY(0), s.Align(s.Center), s.MinWidth(0), s.MaxWidth(s.Percent(100))).Children(func() {
		kit.Label(k, whole, style, foreground).Style(s.SingleLine(true), s.Ellipsis(" "), s.Width(room), s.NoShrink(true))
		kit.RollText(k, required, style, ui.Untrack(foreground)).AccessHidden(true)
	})
}

// rolls says whether a version is a short token, which rolls as it changes, and not an empty text or a long one (rollEms), and the plugin is a short one too,
// since each of the two is to be whole on a line of its own wherever a row is. It follows the text scale. The width of the version is that of the places of
// the text that rolls: each character in a place of its own, and every digit as wide as the widest, which is a little wider than the text as a font sets it
// where its digits are not all alike.
func rolls(k kit.Ctx, style kit.TextStyle, sdk, version string) bool {
	if version == "" {
		return false
	}
	scale := k.TextScale()
	if width, _ := k.Measure(sdk, style, scale, 0); width > rollEms*style.Size*scale {
		return false
	}
	var digit float32
	for d := '0'; d <= '9'; d++ {
		width, _ := k.Measure(string(d), style, scale, 0)
		digit = max(digit, width)
	}
	var places float32
	for _, r := range version {
		if r >= '0' && r <= '9' {
			places += digit
			continue
		}
		width, _ := k.Measure(string(r), style, scale, 0)
		places += width
	}
	return places <= rollEms*style.Size*scale
}

// spaceWidth is how wide a space is in the style, at the text scale as it is now: what separates the plugin and the version of a title that is two parts.
func spaceWidth(k kit.Ctx, style kit.TextStyle) float32 {
	scale := k.TextScale()
	apart, _ := k.Measure("a a", style, scale, 0)
	joined, _ := k.Measure("aa", style, scale, 0)
	return apart - joined
}

// endMotion is the style of what takes part as the end of the row of a tool changes, for the end of its row is one thing that turns into another and not
// one that goes and another that comes (docs/en/dev/design-system.md#the-tasks-and-the-dock): what comes pops in from nothing on the fast spatial spring,
// which goes past its size a little and settles, as the marks of the application pop; what goes, the bar of a task, where it is to (goes says so, as the
// pane has it now: see moves in toolEnd), shrinks to nothing toward its start, on a curve about as long as that spring and with none of its overshoot, since
// a spring that goes past nothing would turn the bar inside out for a few frames. Both are poses, which draw no layer: a fade of what is as wide as a bar would
// be drawn into a layer as large as it, for as long as it fades (docs/en/dev/memory.md#motion-and-memory). Where the theme moves nothing the end changes at
// once, and where the desktop asks for less motion the toolkit takes poses to their ends at once. A bar that begins as the task does is there at once, as it
// was, and an offer that is replaced by the next one goes at once: what goes is drawn where its box was, and the box of the end of a row moves as it changes.
//
// What goes takes no room from the frame in which it is removed (it stays, drawn where it was in the box that held it, until its pose has brought it to
// nothing), and what comes has its own at once: the room that the end of the row takes changes as endRoom has it, and not by the room that each of them takes,
// which a box that collapses takes away in steps that the text beside it and the line that wraps what is at the end meet as a row that is higher for a few
// frames and lower again. (The room that a collapse opens is clipped from the start of the box, a frame behind the room, and cut a button that had grown past
// it with a straight edge.) The bar shrinks toward its start, since the box that holds it narrows from its start, toward what takes its place: shrunk toward
// its middle it would go on with the box, past the end of the row, for the frames that it takes to go.
func endMotion(k kit.Ctx, comes bool, goes func() bool) s.Attr {
	return s.Dynamic(func() s.Attr {
		theme := k.Env.Theme()
		if theme.ReducedMotion {
			return ui.Animate(nil)
		}
		attrs := []s.Attr{ui.Animate(&ui.Transition{Pose: true, Animation: theme.Motion.FastSpatial.Anim(), ExitEase: ui.EaseOut})}
		if comes {
			attrs = append(attrs, s.Enter(s.Scale(0)))
		}
		if goes != nil && goes() {
			attrs = append(attrs, s.Exit(s.Of(s.Scale(0), s.Origin(0, 0.5))))
		}
		return s.Of(attrs...)
	})
}

// endFit is what the boxes of the end of the row of a tool are told of their width: as narrow as the room asks (MinWidth) and no wider than the room (MaxWidth), the
// pair that the buttons of the kit carry, as what they hold is told to be: the bar of a task is 220 dp wide, or as wide as its box where that is less, and the buttons of
// the kit are as narrow as 48 dp and as wide as their box, and break their labels inside a word. A box of a row is as narrow as its content can be and no narrower unless
// it is told otherwise, which for the bar is its 220 dp, and for a button its icon, its paddings and the longest run of its label that has no place to break
// (`21.0.12.1+1-`): in the narrowest windows at a large text (one of 360 dp at 200 % in a font whose digits are wide, and one of 320 dp in every font) that is more than the
// room that the row has for it, and what the box holds is drawn across the edge of its row. The same is so of the box that holds all of them: where the text is set with
// letter spacing (the census of a text that is wider), the width that the engine gives a button's box is a fraction of a dp more than the width that it draws the button at,
// and a box that is no narrower than that is wider than the column of the list that holds the end of the row by that much, and has what it justifies to its end (endRoom)
// drawn across the edge of the row.
func endFit() s.Attr { return s.Of(s.MinWidth(0), s.MaxWidth(s.Percent(100))) }

// endBox is the box that holds what takes part as the end of the row of a tool changes, the bar of a task or what takes its place (endMotion), told its width as the
// end of the row is (endFit).
func endBox(k kit.Ctx, comes bool, goes func() bool, build func()) {
	ui.Row().Style(endMotion(k, comes, goes), endFit()).Children(build)
}

// endRoom is the style of the box that holds the end of the row of a tool: where the task ends (busy is false now) and the bar goes with a pose (moves), its
// width goes from the width that it had to the one that it has as what it holds changes, on a spring that goes past nothing, which a width that is below what
// its content needs would wrap (the menu under the button) for a few frames. What goes stays in the box where it was, drawn at the start of the box, which
// moves as the box narrows, so that it goes toward what takes its place and not away from it; what is in the box is put at its end, where the row has its end.
// Where a task begins the room changes at once, as the bar of the task is there at once: a box that grew in steps would hold a bar that is wider than it, which
// would reach past the end of the row for the frames that it takes to grow. Where the theme moves nothing the room changes at once.
func endRoom(k kit.Ctx, busy, moves func() bool) s.Attr {
	return s.Dynamic(func() s.Attr {
		theme := k.Env.Theme()
		if theme.ReducedMotion || busy() || !moves() {
			return s.Of(s.Justify(s.End), ui.Animate(nil))
		}
		return s.Of(s.Justify(s.End), ui.Animate(&ui.Transition{Width: true, Animation: theme.Motion.DefaultEffects.RiseAnim()}))
	})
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
//
// The bar of a task goes with a pose where moves says that the end of the row is beside its text, before and after the task, in the pane as it is now: what
// goes stays where it was drawn, in the box that held it, and a box that is beside the text in the one state and under it in the other (the pane is too
// narrow for the bar beside the text, and has room for the mark and the menu) is not where it was when the bar is going, so that the bar would go from
// another place, or leave the row: there the bar is gone in the frame in which the task is, as it was, and what takes its place pops in where it is to stay.
func toolEnd(k kit.Ctx, text Text, rows ProjectRows, folder string, live func() Tool, moves func() bool) {
	cs := k.Colors()
	// The menu goes under the button that puts the tool right where they do not fit
	// side by side, as with large text in a narrow window.
	working := func() bool {
		_, busy := rows.Task(folder, live())
		return busy
	}
	ui.Row().Style(s.Wrap(true), s.Gap(4), s.GapY(4), s.Align(s.Center), endFit(), endRoom(k, working, moves)).Children(func() {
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
			// What takes the place of the bar of a task pops in, as the bar shrinks away (endMotion). Each is held by a box of its own, since a button
			// has the transition of its press already and is not given a second, and the bar is as wide as the room that its box gives it (a percent
			// of it), which a box that collapses takes away: it would be laid out again at each width on the way, with the line under it wrapped into
			// more lines as it narrows. The menu is not held: it is made again with what is made again, and is the same, so that it takes its place in
			// the frame in which the old one goes and neither of them blinks.
			pops := func(build func()) { endBox(k, true, nil, build) }
			switch {
			case o.busy:
				task := func() TaskInfo {
					task, _ := rows.Task(folder, live())
					return task
				}
				endBox(k, false, moves, func() { TaskProgress(k, text, task, func() { rows.Cancel(task()) }) })
				return
			case o.offer == OfferInEffect:
				pops(func() { kit.Icon(k, "succeeded", 24, cs.Primary, 1) })
			case o.offer == OfferCandidate:
				pops(func() { useCandidate(k, text, rows, folder, tool) })
			case o.offer == OfferInstall:
				pops(func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "install", Kind: kit.TonalButton, Icon: "install", Label: text("projectsInstall"),
							OnClick: func() { rows.Install(live()) },
						}
					})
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
