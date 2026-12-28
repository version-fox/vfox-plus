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

	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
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

// versionRow is what the row of an installed version shows besides the version and the
// task that works on it: whether it is the global one, whether it is a link, the line of
// where it comes from, its tags, and what the health check finds of it. paths says that
// the plugin reports the include and lib folders of a version, and readOnly that vfox is
// too old to change anything.
type versionRow struct {
	current, linked bool
	paths, readOnly bool
	// copies says that the computer makes copies (remote.FeatureInstallCopy), and source is
	// the version that a copy of this one is of: its own, or the one that it is a copy of,
	// as vfox installs no version by the name of a copy.
	copies bool
	source string
	detail string
	tags   []kit.TagSpec
	// finding is the first finding of the version, which its menu shows, where hurt.
	finding remote.DoctorFinding
	hurt    bool
}

// sdkVersions is the list of the installed versions of the plugin, the first page of
// them, with the button that shows more.
func (r *Root) sdkVersions(k kit.Ctx, data sdkData, limit *ui.Signal[int]) {
	name := data.name
	// A vfox that does not run is not asked (see environmentView.ready), nor one that is
	// too old to say its aliases; the inventory marks those that it knows all the same.
	aliases := r.src.aliases.followIf(k, func() (string, bool) { return name, data.view().ready() })
	projects := r.src.projects.use(k, one{})
	// The health of an outdated vfox is not checked, nor that of one that does not run (see environmentView.ready).
	doctor := r.src.doctor.followIf(k, func() (doctorKey, bool) { return doctorKey{}, data.view().ready() })
	versions := func() []string {
		sdk, _ := data.installed()
		return sdk.Versions
	}
	// inUse says whether the version is the one that is in use, which a binding follows.
	inUse := func(version string) bool {
		sdk, _ := data.installed()
		return sdk.HasCurrent && sdk.Current == version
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
		current := inUse(version)
		row := versionRow{
			current: current, linked: marks.LinkedTo != "", detail: sdkJoin(" · ", parts, marks.LinkedTo),
			paths: profile.ReportsDirectories(), readOnly: data.view().outdated(), copies: data.supports(remote.FeatureInstallCopy),
			source: cmp.Or(marks.CopyOf, version),
			tags:   sdkVersionTags(name, version, current, marks, aliases, projects.Projects),
		}
		report, _ := doctor().Value()
		if row.finding, row.hurt = versionFinding(report, name, version); row.hurt {
			row.tags = append(row.tags, findingTag(row.finding))
		}
		return row
	}
	// The task that works on a version, which is read by the parts of its row that show it
	// only: the progress of a task does not make the rows again.
	working := func(version string) (remote.Task, bool) {
		return versionTask(r.tasks.Get().Tasks, r.place.Get().Environment, name, version)
	}
	ui.ScrollView().Style(s.Grow(1), s.Shrink(1)).Children(func() {
		ui.Column().Style(s.Padding(0, 16, 16, 16)).Children(func() {
			// The versions come in one after another from the side that the tab is on (pages.Arrival).
			data.arrival.Group(k, data.visit, data.side, func() []kit.ListItemSpec {
				all := versions()
				shown := min(limit.Get(), len(all))
				rows := make([]kit.ListItemSpec, 0, shown)
				for _, version := range all[:shown] {
					row := func() versionRow { return rowOf(version) }
					task := func() (remote.Task, bool) { return working(version) }
					rows = append(rows, r.sdkVersionRow(k, name, version, row, task, func() bool { return inUse(version) }))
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

// versionFinding is the first finding of the health check of the version of the plugin sdk that is not ignored.
func versionFinding(report remote.DoctorReport, sdk, version string) (remote.DoctorFinding, bool) {
	i := slices.IndexFunc(report.Findings, func(finding remote.DoctorFinding) bool {
		return !finding.Ignored && finding.Sdk == sdk && finding.Version == version
	})
	if i < 0 {
		return remote.DoctorFinding{}, false
	}
	return report.Findings[i], true
}

// findingTag is the tag of a version that the health check finds something of: that it changed since it was installed, or
// how bad what is wrong with it is.
func findingTag(finding remote.DoctorFinding) kit.TagSpec {
	label := tr("driftTag")
	if finding.ID != vfox.FindingDrift {
		label = pages.SeverityLabel(tr, finding.Severity)
	}
	return kit.TagSpec{Label: label, Icon: "warning"}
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
// offered for the global one already, nor where vfox is only read), and a menu of the
// rest (sdkVersionMenu); while a task runs or waits for the version, a spinner stands for
// them. row gives what the row shows, which a binding makes it with, and which its parts
// follow; working gives the task, which only the parts that show it follow; inUse says whether
// the version is the one in use, which the mark of it follows.
func (r *Root) sdkVersionRow(
	k kit.Ctx, name, version string, row func() versionRow, working func() (remote.Task, bool), inUse func() bool,
) kit.ListItemSpec {
	cs := k.Colors()
	return kit.ListItemSpec{
		ID:       version,
		Name:     version,
		Subtitle: row().detail,
		TitleWidget: func(foreground func() kit.Color) {
			// without is whether the title has been without the mark of the global version: the mark is stamped on where the version becomes
			// the one in use while the row is there, as one that was not it is, or one that lost the mark and has it back, and not where the
			// row is made with it, as those that "show more" lists, those of a tab that comes back and those that a second line makes again
			// are. It is the desktop's rule (installedVersionRow in ui/detail.go).
			without := false
			ui.Watch(inUse, func(on, _ bool) {
				if !on {
					without = true
				}
			})
			ui.Row().Style(s.Gap(8), s.GapY(4), s.Align(s.Center), s.Wrap(true)).Children(func() {
				kit.Label(k, version, kit.Type(kit.BodyLarge), foreground, kit.Monospace(), kit.Breakable())
				ui.For(func() []indexedTag { return indexTags(row().tags) }, func(tag indexedTag) indexedTag { return tag }, func(tag indexedTag) {
					// The mark of the global version is the first of the tags.
					if tag.at == 0 && ui.Untrack(inUse) && without {
						pages.Stamp(k, func() { kit.Tag(k, tag.tag) })
						return
					}
					kit.Tag(k, tag.tag)
				})
			})
		},
		Trailing: func() {
			// The button that uses the version fills across as it is pressed, and the row shows the work after that.
			wipe := pages.NewWipe(k)
			ui.DynamicOn(func() bool { _, busy := working(); holding := wipe.Holding(); return busy && !holding }, func(busy bool) {
				if busy {
					// While a task runs or waits for a version, a spinner stands for what can be done with it.
					kit.LoadingIndicator(k, func() kit.LoadingSpec {
						task, _ := working()
						return kit.LoadingSpec{ID: "sdkBusy", Size: 40, Label: taskTitle(task) + ", " + taskStateText(task)}
					})
					return
				}
				ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					ui.Show(func() bool { return !row().current && !row().readOnly }, func() {
						wipe.Over(func() {
							kit.Button(k, func() kit.ButtonSpec {
								return kit.ButtonSpec{
									ID:    "sdkUse",
									Kind:  kit.TonalButton,
									Icon:  "globalScope",
									Label: tr("phoneUse"),
									OnClick: func() {
										wipe.Play()
										r.runTask(remote.TaskRequest{Operation: remote.RequestUse, Sdk: name, Version: version, Scope: remote.ScopeGlobal})
									},
								}
							})
						}, cs.Primary, cs.OnPrimary, "check")
					})
					kit.IconButton(k, func() kit.IconButtonSpec {
						return kit.IconButtonSpec{
							ID:      "sdkVersionMenu",
							Icon:    "more",
							Tooltip: tr("phoneActions"),
							Menu:    r.sdkVersionMenu(name, version, row()),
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

// sdkVersionMenu is the menu of an installed version: what the health check found of it, using it in a project, giving the
// global version up, copying the folders that it is in, reinstalling it, which vfox does not for a linked version, as what
// it points to is not vfox's, naming an alias, installing a copy of it and uninstalling it. A vfox that is too old to
// change anything keeps what only reads.
func (r *Root) sdkVersionMenu(name, version string, row versionRow) []kit.MenuItem {
	var menu []kit.MenuItem
	if finding := row.finding; row.hurt {
		menu = append(menu, kit.MenuItem{Label: tr("findingDetails"), Icon: "health", OnClick: func() { r.showFinding(r.env, finding) }})
	}
	if !row.readOnly {
		menu = append(menu, kit.MenuItem{Label: tr("versionUseInProject"), Icon: "projectScope", OnClick: func() { r.sdkUseInProject(name, version) }})
		if row.current {
			menu = append(menu, kit.MenuItem{Label: tr("versionUnuse"), Icon: "unsetGlobal", OnClick: func() { r.sdkUnuse(name, version) }})
		}
	}
	menu = append(menu, kit.MenuItem{Label: tr("versionCopyPath"), Icon: "copy", OnClick: func() { r.sdkCopyPath(name, version) }})
	if row.paths {
		menu = append(menu,
			kit.MenuItem{Label: tr("versionCopyInclude"), Icon: "includeFolder", OnClick: func() { r.sdkCopyDirectory(name, version, false) }},
			kit.MenuItem{Label: tr("versionCopyLib"), Icon: "libFolder", OnClick: func() { r.sdkCopyDirectory(name, version, true) }},
		)
	}
	if row.readOnly {
		return menu
	}
	if !row.linked {
		menu = append(menu, kit.MenuItem{Label: tr("versionReinstall"), Icon: "reinstall", OnClick: func() { r.sdkConfirmReinstall(name, version) }})
	}
	menu = append(menu, kit.MenuItem{Label: tr("aliasSet"), Icon: "alias", OnClick: func() { r.sdkOpenAlias(name, version) }})
	if !row.linked && row.copies {
		menu = append(menu, kit.MenuItem{Label: tr("versionInstallCopy"), Icon: "copyVersion", OnClick: func() { r.sdkInstallCopy(name, row.source) }})
	}
	return append(menu, kit.MenuItem{
		Label:   tr("versionUninstall"),
		Icon:    "uninstall",
		Danger:  true,
		OnClick: func() { r.sdkConfirmUninstall(name, version) },
	})
}
