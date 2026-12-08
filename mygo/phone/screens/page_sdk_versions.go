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

// The versions of an SDK's page: one row for each version that is installed, with
// where it comes from, and the tags of its use, of what it is and of its aliases.

import (
	"cmp"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// sdkVersionsTab lists the versions of the plugin that are installed, a page at a
// time, or what to do when there is none (see sdkNoVersions). The versions are the
// plugin's in the inventory; where each comes from, its aliases and the projects that
// use it are read as well, and are added to the rows when they arrive.
func (r *Root) sdkVersionsTab(k kit.Ctx, data sdkData) {
	limit := ui.NewSignal(sdkPageSize)
	ui.Column().Style(s.Grow(1), s.Shrink(1)).Children(func() {
		r.sdkInventory(k, data.inventory, func(func() remote.Inventory) {
			ui.Show(func() bool {
				sdk, _ := data.installed()
				return len(sdk.Versions) == 0
			}, func() {
				r.sdkNoVersions(k, data)
			}, func() {
				r.sdkVersions(k, data, limit)
			})
		})
	})
}

// versionRow is what the row of an installed version shows besides the version: whether
// it is the global one, whether it is a link, the line of where it comes from, its
// tags, and the task that runs or waits for it.
type versionRow struct {
	current, linked bool
	detail          string
	tags            []kit.TagSpec
	busy            bool
	task            remote.Task
}

// sdkVersions is the list of the installed versions of the plugin, the first page of
// them, with the button that shows more.
func (r *Root) sdkVersions(k kit.Ctx, data sdkData, limit *ui.Signal[int]) {
	name := data.name
	// A vfox that does not run is not asked (see environmentView.ready).
	aliases := r.src.aliases.followIf(k, func() (string, bool) { return name, data.view().runs() })
	projects := r.src.projects.use(k, one{})
	versions := func() []string {
		sdk, _ := data.installed()
		return sdk.Versions
	}
	rowOf := func(version string) versionRow {
		sdk, _ := data.installed()
		aliases, _ := aliases().Value()
		profile, _ := data.profile().Value()
		projects, _ := projects.Get().Value()
		var parts string
		if profile != nil {
			parts = sdkPartsLine(profile.Installed[version], sdkChinese())
		}
		marks := sdk.Marks[version]
		current := sdk.HasCurrent && sdk.Current == version
		row := versionRow{
			current: current, linked: marks.LinkedTo != "", detail: sdkJoin(" · ", parts, marks.LinkedTo),
			tags: sdkVersionTags(name, version, current, marks, aliases, projects.Projects),
		}
		row.task, row.busy = versionTask(r.tasks.Get().Tasks, r.place.Get().Environment, name, version)
		return row
	}
	kit.ScrollView().Style(s.Grow(1), s.Shrink(1)).Children(func() {
		ui.Column().Style(s.Padding(0, 16, 16, 16)).Children(func() {
			kit.ListGroup(k, func() []kit.ListItemSpec {
				all := versions()
				shown := min(limit.Get(), len(all))
				rows := make([]kit.ListItemSpec, 0, shown)
				for _, version := range all[:shown] {
					rows = append(rows, r.sdkVersionRow(k, name, version, func() versionRow { return rowOf(version) }))
				}
				return rows
			})
			remaining := func() int { return len(versions()) - min(limit.Get(), len(versions())) }
			ui.Show(func() bool { return remaining() > 0 }, func() {
				sdkShowMore(k, "sdkVersions", remaining, limit)
			})
		})
	})
}

// versionTask returns the task that runs or waits for a version of the plugin sdk in
// the environment, whatever it does with it, and false when none does.
func versionTask(tasks []remote.Task, environment, sdk, version string) (remote.Task, bool) {
	i := slices.IndexFunc(tasks, func(task remote.Task) bool {
		return taskActive(task.Status) && cmp.Or(task.Environment, remote.LocalEnvironment) == environment &&
			task.Sdk == sdk && task.Version == version
	})
	if i < 0 {
		return remote.Task{}, false
	}
	return tasks[i], true
}

// sdkVersionTags are the tags of an installed version of the plugin name: that it is
// the global one, each project that uses it, that it is a link or a copy of another
// version, and its aliases.
func sdkVersionTags(name, version string, current bool, marks remote.VersionMarks, aliases []remote.VersionAlias,
	projects []remote.Project,
) []kit.TagSpec {
	var tags []kit.TagSpec
	if current {
		tags = append(tags, kit.TagSpec{Label: tr("versionGlobal"), Emphasized: true})
	}
	for _, project := range projects {
		for _, tool := range project.Tools {
			if tool.Sdk == name && tool.Current == version {
				tags = append(tags, kit.TagSpec{Label: tr("versionInProject", "name", project.Name)})
				break
			}
		}
	}
	if marks.LinkedTo != "" {
		tags = append(tags, kit.TagSpec{Label: tr("versionLinked"), Icon: "link"})
	}
	if marks.CopyOf != "" {
		tags = append(tags, kit.TagSpec{Label: tr("versionCopyOf", "version", marks.CopyOf)})
	}
	for _, alias := range sdkAliasesOf(marks, aliases, name, version) {
		tags = append(tags, kit.TagSpec{Label: "@" + alias})
	}
	return tags
}

// sdkVersionRow is the row of one installed version: the version with its tags, and a
// second line with its source, its flavours and the directory that a linked version
// points to. Its actions are a button that sets the version as the global one (not
// offered for the global one already), and a menu with reinstalling, naming an alias
// and uninstalling; while a task runs or waits for the version, a spinner stands for
// them. row gives what the row shows, which a binding makes it with, and which its parts
// follow.
func (r *Root) sdkVersionRow(k kit.Ctx, name, version string, row func() versionRow) kit.ListItemSpec {
	return kit.ListItemSpec{
		ID:       version,
		Name:     version,
		Subtitle: row().detail,
		TitleWidget: func(foreground func() kit.Color) {
			ui.Row().Style(s.Gap(8), s.GapY(4), s.Align(s.Center), s.Wrap(true)).Children(func() {
				kit.Label(k, version, kit.Type(kit.BodyLarge), foreground, kit.Monospace(), kit.Breakable())
				ui.For(func() []indexedTag { return indexTags(row().tags) }, func(tag indexedTag) indexedTag { return tag }, func(tag indexedTag) {
					kit.Tag(k, tag.tag)
				})
			})
		},
		Trailing: func() {
			ui.DynamicOn(func() bool { return row().busy }, func(busy bool) {
				if busy {
					// While a task runs or waits for a version, a spinner stands for what can be done with it.
					kit.LoadingIndicator(k, func() kit.LoadingSpec {
						task := row().task
						return kit.LoadingSpec{ID: "sdkBusy", Size: 40, Label: taskTitle(task) + ", " + taskStateText(task)}
					})
					return
				}
				ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					ui.Show(func() bool { return !row().current }, func() {
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID:    "sdkUse",
								Kind:  kit.TonalButton,
								Icon:  "globalScope",
								Label: tr("phoneUse"),
								OnClick: func() {
									r.runTask(remote.TaskRequest{Operation: remote.RequestUse, Sdk: name, Version: version, Scope: remote.ScopeGlobal})
								},
							}
						})
					})
					kit.IconButton(k, func() kit.IconButtonSpec {
						return kit.IconButtonSpec{
							ID:      "sdkVersionMenu",
							Icon:    "more",
							Tooltip: tr("phoneActions"),
							Menu:    r.sdkVersionMenu(name, version, row().linked),
						}
					})
				})
			})
		},
	}
}

// indexedTag is a tag at its place among the tags of a row, which keeps two tags that
// say the same apart.
type indexedTag struct {
	at  int
	tag kit.TagSpec
}

// indexTags puts the tags at their places.
func indexTags(tags []kit.TagSpec) []indexedTag {
	out := make([]indexedTag, len(tags))
	for i, tag := range tags {
		out[i] = indexedTag{at: i, tag: tag}
	}
	return out
}

// sdkVersionMenu is the menu of an installed version: reinstalling it, which vfox does
// not for a linked version, as what it points to is not vfox's, naming an alias, and
// uninstalling it.
func (r *Root) sdkVersionMenu(name, version string, linked bool) []kit.MenuItem {
	var menu []kit.MenuItem
	if !linked {
		menu = append(menu, kit.MenuItem{
			Label: tr("versionReinstall"),
			Icon:  "refresh",
			OnClick: func() {
				r.runTask(remote.TaskRequest{Operation: remote.RequestInstall, Sdk: name, Version: version, Reinstall: true})
			},
		})
	}
	return append(menu,
		kit.MenuItem{
			Label:   tr("aliasSet"),
			Icon:    "alias",
			OnClick: func() { r.sdkOpenAlias(name, version) },
		},
		kit.MenuItem{
			Label:   tr("versionUninstall"),
			Icon:    "uninstall",
			Danger:  true,
			OnClick: func() { r.sdkConfirmUninstall(name, version) },
		})
}
