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

// The groups of the projects: projects that are kept on the same versions, which the page of the projects lists below
// them, and whose dialog adds and takes out projects and sets the versions of the group (docs/en/dev/ui-spec.md#groups-of-projects).

package ui

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// groupsOf are the groups of model, which a binding follows.
func (a *App) groupsOf(model *state.EnvModel) []settings.ProjectGroup {
	return a.mirror.env(model).projects.Get().Groups
}

// groupOfProject is the name of the group that holds the project in folder, empty for none; a binding follows it.
func (a *App) groupOfProject(model *state.EnvModel, folder string) string {
	groups := a.groupsOf(model)
	if index := settings.GroupOf(groups, folder); index >= 0 {
		return groups[index].Name
	}
	return ""
}

// groupSummary says what a group holds: its projects and the versions it keeps.
func (a *App) groupSummary(group settings.ProjectGroup) string {
	text := a.T("projectGroupProjects", "count", len(group.Projects))
	var versions []string
	for sdk, version := range group.Versions {
		versions = append(versions, sdk+" "+version)
	}
	sort.Strings(versions)
	if len(versions) > 0 {
		text += " · " + strings.Join(versions, ", ")
	}
	return text
}

// groupSection lists the groups under the projects, and nothing where there are none: the section grows in as the first group is
// made and collapses out as the last one goes, and a group in it does the same (docs/en/dev/ui-spec.md#groups-of-projects).
func (a *App) groupSection(k kit.Ctx, model *state.EnvModel) {
	mui.Show(func() bool { return len(a.groupsOf(model)) > 0 }, func() {
		mui.Column().Style(kit.CollapseRoom(k)).Children(func() {
			kit.GroupHeader(k, func() string { return a.T("projectGroups") }, nil)
			a.projectRows(k).List(func() []kit.ListItemSpec {
				var items []kit.ListItemSpec
				for _, group := range a.groupsOf(model) {
					name := group.Name
					items = append(items, kit.ListItemSpec{
						ID: "group:" + name, Title: name, Subtitle: a.groupSummary(group), SubtitleLines: 2, Wrap: a.itemWraps(),
						Leading:  func(func() kit.Color) { kit.Icon(k, "group", 24, k.Colors().OnSurfaceVariant, 0) },
						OnClick:  func() { a.showGroup(model, name) },
						Trailing: func() { kit.Icon(k, "chevronRight", 24, k.Colors().OnSurfaceVariant, 0) },
					})
				}
				return items
			})
		})
	})
}

// groupNameProblem says why name cannot be the name of a group, empty where it can.
func (a *App) groupNameProblem(model *state.EnvModel, name, except string) string {
	switch err := model.ValidGroupName(name, except); {
	case err == nil:
		return ""
	case errors.Is(err, state.ErrGroupNameEmpty):
		return a.T("projectGroupNameEmpty")
	case errors.Is(err, state.ErrGroupNameLong):
		return a.T("projectGroupNameLong")
	case errors.Is(err, state.ErrGroupNameTaken):
		return a.T("projectGroupNameTaken")
	default:
		return a.describeError(err)
	}
}

// askGroupName asks for the name of a new group, or, where from is not empty, the new name of that group.
func (a *App) askGroupName(model *state.EnvModel, from string, done func(name string)) {
	a.env.ShowDialog("group-name", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		name, problem := mui.NewSignal(from), mui.NewSignal("")
		submit := func() {
			chosen := strings.TrimSpace(name.Peek())
			if found := a.groupNameProblem(model, chosen, from); found != "" {
				problem.Set(found)
				return
			}
			var err error
			if from == "" {
				err = model.CreateGroup(chosen)
			} else if !strings.EqualFold(from, chosen) || from != chosen {
				err = model.RenameGroup(from, chosen)
			}
			if err != nil {
				problem.Set(a.describeError(err))
				return
			}
			a.settingsSaved()
			closeDialog()
			if done != nil {
				done(chosen)
			}
		}
		title, label := "projectGroupNew", "projectGroupCreate"
		if from != "" {
			title, label = "projectGroupRenameTitle", "projectGroupRename"
		}
		return kit.DialogSpec{
			Icon: "group", TitleFunc: func() string { return a.T(title) }, MaxWidth: 480,
			Content: func() {
				kit.TextField(k, func() kit.TextFieldSpec {
					return kit.TextFieldSpec{
						ID: "group-name", Label: a.T("projectGroupNameLabel"), Error: problem.Get(), AutoFocus: true, Text: name,
						OnSubmit: func(string) { submit() }, OnChange: func(text string) { problem.Set(a.groupNameProblem(model, strings.TrimSpace(text), from)) },
					}
				})
			},
			Actions: []func(){
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: a.T("actionCancel"), OnClick: closeDialog}
					})
				},
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "confirm", Kind: kit.FilledButton, Icon: "check", Label: a.T(label), OnClick: submit}
					})
				},
			},
		}
	})
}

// newGroup asks for the name of a group and opens it.
func (a *App) newGroup(model *state.EnvModel) {
	a.askGroupName(model, "", func(name string) { a.showGroup(model, name) })
}

// problemText says why a project of a group cannot take its versions.
func (a *App) problemText(problem state.GroupProblem) string {
	switch problem {
	case state.GroupMemberMissing:
		return a.T("projectGroupMissing")
	case state.GroupMemberReadOnly:
		return a.T("projectGroupReadOnly")
	}
	return ""
}

// leaveGroup takes the project out of its group, and says so with the button that puts it back.
func (a *App) leaveGroup(model *state.EnvModel, folder string) {
	from, err := model.RemoveFromGroup(folder)
	if err != nil || from == "" {
		return
	}
	a.settingsSaved()
	project := state.ProjectRef{Path: folder}.Name()
	a.env.ShowSnackbar(kit.Snack{
		Text: a.T("projectGroupLeft", "project", project, "group", from), Action: a.T("actionUndo"),
		OnAction: func() {
			if _, err := model.AddToGroup(from, folder); err == nil {
				a.settingsSaved()
			}
		},
	})
}

// joinGroup puts the project in the group, which takes it out of the one it was in, and says so with the button that puts
// it back there.
func (a *App) joinGroup(model *state.EnvModel, name, folder string) {
	from, err := model.AddToGroup(name, folder)
	if err != nil {
		a.notify(a.describeError(err))
		return
	}
	a.settingsSaved()
	project := state.ProjectRef{Path: folder}.Name()
	snack := kit.Snack{Text: a.T("projectGroupJoined", "project", project, "group", name)}
	if from != "" {
		snack.Text = a.T("projectGroupMoved", "project", project, "from", from, "group", name)
	}
	snack.Action = a.T("actionUndo")
	snack.OnAction = func() {
		var err error
		if from != "" {
			_, err = model.AddToGroup(from, folder)
		} else {
			_, err = model.RemoveFromGroup(folder)
		}
		if err == nil {
			a.settingsSaved()
		}
	}
	a.env.ShowSnackbar(snack)
}

// deleteGroup forgets the group, whose projects stay, and says so with the button that puts it back.
func (a *App) deleteGroup(model *state.EnvModel, name string) {
	restore, err := model.DeleteGroup(name)
	if err != nil {
		a.notify(a.describeError(err))
		return
	}
	a.settingsSaved()
	a.env.ShowSnackbar(kit.Snack{
		Text: a.T("projectGroupDeleted", "name", name), Action: a.T("actionUndo"),
		OnAction: func() {
			restore()
			a.settingsSaved()
		},
	})
}

// useInGroup uses the version in every project of the group, as a task for each, and says what it queued with the button
// that cancels what has not run, and what it did with the button that undoes it.
func (a *App) useInGroup(model *state.EnvModel, group, sdk, version string) {
	if model.Vfox.Availability() == state.VfoxOutdated {
		a.notify(a.T("environmentReadOnly"))
		return
	}
	go func() {
		use, err := model.UseInGroup(context.Background(), group, sdk, version)
		a.post(func() {
			if err != nil {
				a.notify(a.describeError(err))
				return
			}
			a.settingsSaved()
			if len(use.Skipped) > 0 {
				var left []string
				for _, skipped := range use.Skipped {
					left = append(left, a.T("projectGroupSkip", "name", state.ProjectRef{Path: skipped.Path}.Name(), "reason", a.problemText(skipped.Problem)))
				}
				a.mustSee(a.T("projectGroupSkipped", "list", strings.Join(left, "; ")))
			}
			if len(use.Tasks) == 0 {
				return
			}
			a.env.ShowSnackbar(kit.Snack{
				Text: a.T("projectGroupUsing", "sdk", sdk, "version", version, "count", len(use.Tasks)), Action: a.T("actionCancel"),
				OnAction: func() { use.Cancel(model) },
			})
			go func() {
				for _, task := range use.Tasks {
					<-task.Done()
				}
				a.post(func() { a.groupUsed(model, use) })
			}()
		})
	}()
}

// groupUsed says what a change of the group did, with the button that undoes it where something was done.
func (a *App) groupUsed(model *state.EnvModel, use *state.GroupUse) {
	done := len(use.Succeeded())
	if done == 0 {
		return
	}
	a.env.ShowSnackbar(kit.Snack{
		Text: a.T("projectGroupUsed", "sdk", use.Sdk, "version", use.Version, "count", done), Action: a.T("actionUndo"),
		OnAction: func() {
			tasks, err := model.UndoGroupUse(use)
			a.settingsSaved()
			switch {
			case err != nil:
				a.mustSee(a.describeError(err))
			case len(tasks) > 0:
				a.navigate(destTasks)
			}
		},
	})
}

// askGroupVersion picks a plugin and one of its installed versions for the projects of the group to use.
func (a *App) askGroupVersion(model *state.EnvModel, group string) {
	installed := a.mirror.env(model).installed
	a.env.ShowDialog("group-version", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		sdkName, version := mui.NewSignal(""), mui.NewSignal("")
		sdks := func() []core.InstalledSdk {
			var list []core.InstalledSdk
			for _, sdk := range installed.Get().Value {
				if len(sdk.Versions) > 0 {
					list = append(list, sdk)
				}
			}
			return list
		}
		chosen := func() (core.InstalledSdk, string) {
			list := sdks()
			if len(list) == 0 {
				return core.InstalledSdk{}, ""
			}
			sdk := list[max(slices.IndexFunc(list, func(one core.InstalledSdk) bool { return one.Name == sdkName.Get() }), 0)]
			v := version.Get()
			if !slices.Contains(sdk.Versions, v) {
				v = sdk.Versions[0]
				if held, ok := a.groupVersion(model, group, sdk.Name); ok && slices.Contains(sdk.Versions, held) {
					v = held
				} else if sdk.HasCurrent {
					v = sdk.Current
				}
			}
			return sdk, v
		}
		empty := mui.NewMemo(func() bool { return len(sdks()) == 0 })
		return kit.DialogSpec{
			Icon: "group", TitleFunc: func() string { return a.T("projectGroupVersionTitle", "name", group) }, MaxWidth: 560,
			Content: func() {
				mui.Show(empty.Get, func() {
					kit.Label(k, func() string { return a.T("projectsAddToolEmpty") }, kit.Type(kit.BodyMedium), k.Colors().OnSurfaceVariant, kit.Breakable())
				})
				mui.Show(func() bool { return !empty.Get() }, func() {
					mui.Column().Style(s.Gap(gapM), s.Align(s.Start)).Children(func() {
						kit.Dropdown(k, func() kit.DropdownSpec {
							sdk, _ := chosen()
							list := sdks()
							plugins := make([]kit.Choice, len(list))
							for i, one := range list {
								plugins[i] = kit.Choice{Value: one.Name, Label: one.Name}
							}
							return kit.DropdownSpec{ID: "group-plugin", Value: sdk.Name, Choices: plugins, OnSelect: func(value string) {
								sdkName.Set(value)
								version.Set("")
							}}
						})
						kit.Dropdown(k, func() kit.DropdownSpec {
							sdk, v := chosen()
							versions := make([]kit.Choice, len(sdk.Versions))
							for i, one := range sdk.Versions {
								versions[i] = kit.Choice{Value: one, Label: one}
							}
							return kit.DropdownSpec{ID: "group-version", Value: v, Choices: versions, OnSelect: version.Set}
						})
					})
				})
			},
			Actions: []func(){
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: a.T("actionCancel"), OnClick: closeDialog}
					})
				},
				func() {
					mui.Show(func() bool { return !empty.Get() }, func() {
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{ID: "confirm", Kind: kit.FilledButton, Icon: "check", Label: a.T("projectGroupApply"), OnClick: func() {
								sdk, v := chosen()
								if sdk.Name == "" {
									return
								}
								closeDialog()
								a.useInGroup(model, group, sdk.Name, v)
							}}
						})
					})
				},
			},
		}
	})
}

// groupVersion is the version that the group holds of the plugin.
func (a *App) groupVersion(model *state.EnvModel, group, sdk string) (string, bool) {
	groups := a.groupsOf(model)
	index := settings.GroupNamed(groups, group)
	if index < 0 {
		return "", false
	}
	version, ok := groups[index].Versions[sdk]
	return version, ok
}

// showGroup opens the group: its projects, which it adds to and takes from, and the versions that it keeps.
func (a *App) showGroup(model *state.EnvModel, name string) {
	a.env.ShowDialog("group", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		cs := k.Colors()
		current := mui.NewSignal(name)
		// What is wrong with the projects is asked off the main thread, as the folders may be in another machine.
		problems := mui.NewStore(map[string]state.GroupProblem{})
		closed := false
		check := func() {
			go func() {
				found := map[string]state.GroupProblem{}
				for _, member := range model.Members(current.Peek()) {
					found[member.Path] = member.Problem
				}
				a.post(func() {
					if !closed {
						problems.Set(found)
					}
				})
			}()
		}
		check()
		mui.Watch(func() int { return len(a.groupsOf(model)) }, func(int, int) { check() })
		group := func() settings.ProjectGroup {
			groups := a.groupsOf(model)
			index := settings.GroupNamed(groups, current.Get())
			if index < 0 {
				return settings.ProjectGroup{}
			}
			return groups[index]
		}
		members := func() []string { return group().Projects }
		free := func() []kit.MenuItem {
			var items []kit.MenuItem
			for _, view := range a.projectViews(model) {
				path := view.ref.Path
				if slices.Contains(members(), path) {
					continue
				}
				label := view.ref.Name()
				if other := a.groupOfProject(model, path); other != "" {
					label = a.T("projectGroupAddFrom", "name", label, "group", other)
				}
				items = append(items, kit.MenuItem{Label: label, Icon: "projects", OnClick: func() { a.joinGroup(model, current.Peek(), path) }})
			}
			return items
		}
		return kit.DialogSpec{
			Icon: "group", TitleFunc: func() string { return current.Get() }, MaxWidth: 640, Tall: true,
			OnClose: func() { closed = true },
			Content: func() {
				mui.ScrollView().Style(s.Grow(1)).Children(func() {
					mui.Column().Style(s.Gap(gapM)).Children(func() {
						mui.Row().Style(s.Wrap(true), s.Gap(gapS), s.GapY(gapS)).Children(func() {
							kit.IconButton(k, func() kit.IconButtonSpec {
								return kit.IconButtonSpec{
									ID: "group-add-project", Icon: "addProject", Tooltip: a.T("projectGroupAddProject"), Disabled: len(free()) == 0,
									Menu: free(), MenuAlignEnd: false,
								}
							})
							kit.Button(k, func() kit.ButtonSpec {
								return kit.ButtonSpec{
									ID: "group-set-version", Kind: kit.TonalButton, Icon: "versions", Label: a.T("projectGroupSetVersion"),
									OnClick: func() { a.askGroupVersion(model, current.Peek()) },
								}
							})
						})
						// The line that says there is no project and the projects are one part of the column, which has no gap of its own:
						// the line has the room of the gap below it in itself, so that as it collapses out the first project grows in
						// where it was, and the column does not jump as the line goes.
						mui.Column().Children(func() {
							mui.Show(func() bool { return len(members()) == 0 }, func() {
								kit.Label(k, func() string { return a.T("projectGroupEmpty") }, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable()).
									Style(s.Padding(0, 0, gapM, 0), kit.CollapseRoom(k))
							})
							// The projects of the group come in one after the other as the dialog opens, drop in as one joins, collapse out
							// as one leaves, and the others follow the room that opens or closes.
							people := a.projectRows(k)
							people.List(func() []kit.ListItemSpec {
								var items []kit.ListItemSpec
								for _, path := range members() {
									ref := state.ProjectRef{Path: path}
									problem := a.problemText(problems.Get()[path])
									subtitle := path
									if problem != "" {
										subtitle = problem + " " + path
									}
									id := "member:" + path
									items = append(items, kit.ListItemSpec{
										ID: id, Title: ref.Name(), Subtitle: subtitle, SubtitleLines: 2, Wrap: a.itemWraps(),
										Leading: func(func() kit.Color) { people.Tile(id, pages.TileSpec{Name: ref.Name(), Size: 40}) },
										Trailing: func() {
											kit.IconButton(k, func() kit.IconButtonSpec {
												return kit.IconButtonSpec{ID: "leave:" + path, Icon: "removeProject", Tooltip: a.T("projectGroupRemoveMember"), OnClick: func() { a.leaveGroup(model, path) }}
											})
										},
									})
								}
								return items
							})
						})
						a.projectRows(k).List(func() []kit.ListItemSpec {
							held := group()
							var items []kit.ListItemSpec
							for _, sdk := range sortedKeys(held.Versions) {
								version := held.Versions[sdk]
								items = append(items, kit.ListItemSpec{
									ID: "version:" + sdk, Title: sdk, Subtitle: version, Wrap: a.itemWraps(),
									Leading: func(func() kit.Color) { kit.Icon(k, "versions", 24, cs.OnSurfaceVariant, 0) },
									Trailing: func() {
										kit.IconButton(k, func() kit.IconButtonSpec {
											return kit.IconButtonSpec{
												ID: "again:" + sdk, Icon: "refresh", Tooltip: a.T("projectGroupUseAgain"),
												Disabled: len(held.Projects) == 0, OnClick: func() { a.useInGroup(model, current.Peek(), sdk, version) },
											}
										})
									},
								})
							}
							return items
						})
					})
				})
			},
			Actions: []func(){
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "group-delete", Kind: kit.TextButton, Icon: "uninstall", Label: a.T("projectGroupDelete"), OnClick: func() {
							closeDialog()
							a.deleteGroup(model, current.Peek())
						}}
					})
				},
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "group-rename", Kind: kit.TextButton, Icon: "edit", Label: a.T("projectGroupRename"), OnClick: func() {
							a.askGroupName(model, current.Peek(), func(renamed string) { current.Set(renamed) })
						}}
					})
				},
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "close", Kind: kit.FilledButton, Label: a.T("actionClose"), OnClick: closeDialog}
					})
				},
			},
		}
	})
}

// sortedKeys are the keys of values, in order.
func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// newGroupHere is the key of a new group: it makes one on the page of the projects.
func (a *App) newGroupHere() {
	if a.shell.destination.Peek() == destProjects {
		a.newGroup(a.model())
	}
}
