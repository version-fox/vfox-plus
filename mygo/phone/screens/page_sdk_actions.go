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

// What the menu of an installed version does besides the tasks of the dialogs of the page: using the version in a project,
// giving the global version up, copying the folders that it is in, and installing a copy of it.

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// sdkUnuse has the global version of the plugin name given up, and offers to set version again.
func (r *Root) sdkUnuse(name, version string) {
	r.queueUndoable(
		remote.TaskRequest{Operation: remote.RequestUnuse, Sdk: name, Scope: remote.ScopeGlobal},
		remote.TaskRequest{Operation: remote.RequestUse, Sdk: name, Version: version, Scope: remote.ScopeGlobal},
		r.noGlobalVersion(name), once("versionUnused", "name", name), once("undoItemGlobal", "name", name), "global", name)
}

// sdkCopyPath puts the folder that version of the plugin name is installed in on the clipboard. A version that vfox knows
// no more, as one that was uninstalled elsewhere, is said, and the list is read again.
func (r *Root) sdkCopyPath(name, version string) {
	place := r.service.Place()
	r.Do(func(ctx context.Context) error {
		path, err := r.service.InstallPathAt(ctx, place, name, version)
		var refused *remote.APIError
		if errors.As(err, &refused) && refused.Code == "noSuchVersion" {
			r.sayAt(place, once("versionPathGone", "version", name+"@"+version))
			r.service.Refresh()
			return nil
		}
		if err != nil {
			return r.sayRefusal(err)
		}
		r.copiedFrom(place, path)
		return nil
	}, "")
}

// sdkCopyDirectory puts the include folder of version of the plugin name, or its lib folder where lib is set, on the
// clipboard, and says so when the plugin reports none for the version.
func (r *Root) sdkCopyDirectory(name, version string, lib bool) {
	place := r.service.Place()
	r.Do(func(ctx context.Context) error {
		directories, err := r.service.DirectoriesAt(ctx, place, name, version)
		if err != nil {
			return r.sayRefusal(err)
		}
		directory := directories.Include
		if lib {
			directory = directories.Lib
		}
		if directory == "" {
			r.sayAt(place, once("versionNoDirectory"))
			return nil
		}
		r.copiedFrom(place, directory)
		return nil
	}, "")
}

// copied puts text on the clipboard of the window, which the main thread does, and says so. It is safe from any goroutine.
func (r *Root) copied(text string) { r.copiedFrom(app.Place{}, text) }

// copiedFrom is copied of what a computer answered about at, which the snack bar names once the phone has left that computer
// (onceLeft); the zero Place is that of what the phone had already.
func (r *Root) copiedFrom(at app.Place, text string) {
	r.later(func() {
		if r.ctx == nil {
			return
		}
		r.ctx.WriteClipboard(text)
		snack := kit.Snack{Text: once("phoneCopied")}
		if at != (app.Place{}) {
			snack.Where = r.onceLeft(at)
		}
		r.env.ShowSnackbar(snack)
	})
}

// sdkUseInProject asks which project of the environment is to use version of the plugin name, and has vfox record it
// there.
func (r *Root) sdkUseInProject(name, version string) {
	r.showDialog(r.env, "sdkUseInProject/"+name+"@"+version, func(c kit.Ctx, close func()) kit.DialogSpec {
		cs := c.Colors()
		projects := r.src.projects.use(c, one{})
		listed := func() []remote.Project {
			value, _ := projects.Get().Value()
			return value.Projects
		}
		picked := ui.NewSignal("")
		// The only project that there is is chosen without being picked.
		chosen := func() string {
			path, all := picked.Get(), listed()
			if slices.ContainsFunc(all, func(p remote.Project) bool { return p.Path == path }) {
				return path
			}
			if len(all) == 1 {
				return all[0].Path
			}
			return ""
		}
		call := newDialogCall()
		call.close = close
		submit := func() {
			if path := ui.Untrack(chosen); path != "" {
				r.submitTask(call, remote.TaskRequest{
					Operation: remote.RequestUse, Sdk: name, Version: version, Scope: remote.ScopeProject, Path: path,
				})
			}
		}
		const (
			projectsLoading = iota
			projectsFailed
			projectsNone
			projectsListed
		)
		state := func() int {
			res := projects.Get()
			switch value, loaded := res.Value(); {
			case loaded && len(value.Projects) == 0:
				return projectsNone
			case loaded:
				return projectsListed
			case res.Err() != nil:
				return projectsFailed
			}
			return projectsLoading
		}
		return kit.DialogSpec{
			Icon:      "projectScope",
			TitleFunc: msg("useProjectTitle", "name", name, "version", version),
			OnClose:   call.leave,
			Content: func() {
				ui.Column().Style(s.Gap(12)).Children(func() {
					kit.Label(c, msg("useProjectBody"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable())
					ui.DynamicOn(state, func(state int) {
						switch state {
						case projectsLoading:
							kit.LoadingIndicator(c, func() kit.LoadingSpec { return kit.LoadingSpec{ID: "projects", Size: 40, Label: tr("loading")} })
						case projectsFailed:
							kit.Label(c, func() string { return noticeText(app.KindOf(projects.Get().Err())) }, kit.Type(kit.BodyMedium), cs.Error, kit.Breakable())
						case projectsNone:
							kit.Label(c, msg("useProjectNone"), kit.Type(kit.BodyMedium), cs.OnSurface, kit.Breakable())
						default:
							kit.ListGroup(c, func() []kit.ListItemSpec {
								current := chosen()
								rows := make([]kit.ListItemSpec, 0, len(listed()))
								for _, project := range listed() {
									path := project.Path
									// What the project uses of the plugin now, as its page says it.
									said := path
									if i := slices.IndexFunc(project.Tools, func(t remote.ProjectTool) bool { return strings.EqualFold(t.Sdk, name) }); i >= 0 {
										said += "\n" + toolLine(tr, pageTool(project.Tools[i]))
									}
									rows = append(rows, kit.ListItemSpec{
										ID: path, Title: project.Name, Subtitle: said, SubtitleLines: 4,
										Name:     strings.Join(append([]string{project.Name}, strings.Split(said, "\n")...), ", "),
										Selected: path == current,
										Trailing: func() {
											ui.Show(func() bool { return chosen() == path }, func() { kit.Icon(c, "check", 24, cs.Primary, 0) })
										},
										OnClick: func() {
											picked.Set(path)
											call.edited()
										},
									})
								}
								return rows
							})
						}
					})
					ui.Show(func() bool { return call.problem.Get() != "" }, func() {
						kit.Label(c, call.problem.Get, kit.Type(kit.BodyMedium), cs.Error, kit.Breakable())
					})
				})
			},
			Actions: []func(){
				sdkCancelAction(c, close),
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "confirm", Kind: kit.FilledButton, Label: tr("useProjectConfirm"), Icon: "projectScope",
							Disabled: chosen() == "" || call.busy.Get(), OnClick: submit,
						}
					})
				},
			},
		}
	})
}

// copyName is the name that a copy of version is proposed under: version-copy, and then version-copy-2 and so on, whichever
// no version and no alias of the plugin has.
func copyName(version string, installed []string, aliases []remote.VersionAlias) string {
	taken := func(name string) bool {
		return slices.Contains(installed, name) || slices.ContainsFunc(aliases, func(a remote.VersionAlias) bool { return a.Alias == name })
	}
	name := version + "-copy"
	for i := 2; taken(name); i++ {
		name = version + "-copy-" + strconv.Itoa(i)
	}
	return name
}

// copyNameProblem says why name cannot name a copy of a version of the plugin sdk, as far as the phone knows without asking
// the computer, which the field says as it is typed; empty where nothing says so, as for an empty field.
func copyNameProblem(sdk, name string, installed []string, aliases []remote.VersionAlias) string {
	switch {
	case name == "":
		return ""
	case !vfox.IsValidCopyName(name) && vfox.IsValidLinkName(name):
		return tr("copyNameNumber", "name", name)
	case !vfox.IsValidCopyName(name):
		return tr("refusalLinkNameInvalid", "name", name)
	}
	for _, alias := range aliases {
		if strings.EqualFold(alias.Sdk, sdk) && alias.Alias == name {
			_, target, _ := strings.Cut(alias.Target, "@")
			return tr("refusalLinkNameAlias", "sdk", sdk, "name", name, "target", target)
		}
	}
	if slices.Contains(installed, name) {
		return tr("refusalLinkNameInstalled", "sdk", sdk, "name", name)
	}
	return ""
}

// sdkInstallCopy asks for the name of a copy of the installed version of the plugin name, with a name that nothing has, and
// whether to use it once installed, and installs it (`vfox install --as`).
func (r *Root) sdkInstallCopy(name, version string) {
	r.showDialog(r.env, "sdkInstallCopy/"+name+"@"+version, func(c kit.Ctx, close func()) kit.DialogSpec {
		cs := c.Colors()
		inventory := r.src.inventory.use(c, one{})
		aliases := r.src.aliases.use(c, name)
		installed := func() []string {
			value, _ := inventory.Get().Value()
			sdk, _ := sdkFindInstalled(value.Installed.Value, name)
			return sdk.Versions
		}
		known := func() []remote.VersionAlias {
			value, _ := aliases.Get().Value()
			return value
		}
		// The field proposes a name that nothing has, and follows the lists as they are read until the person types.
		text, typed := ui.NewSignal(""), false
		ui.Watch(func() string { return copyName(version, installed(), known()) }, func(proposed, _ string) {
			if !typed {
				text.Set(proposed)
			}
		})
		use := ui.NewSignal(false)
		call := newDialogCall()
		call.close = close
		submit := func() {
			chosen := strings.TrimSpace(text.Peek())
			if chosen == "" {
				call.problem.Set(once("copyNameRequired"))
				return
			}
			if found := ui.Untrack(func() string { return copyNameProblem(name, chosen, installed(), known()) }); found != "" {
				call.problem.Set(found)
				return
			}
			r.submitTask(call, remote.TaskRequest{
				Operation: remote.RequestInstall, Sdk: name, Version: version, As: chosen, Use: use.Peek(),
			})
		}
		return kit.DialogSpec{
			Icon:      "copyVersion",
			TitleFunc: msg("copyTitle", "name", name, "version", version),
			OnClose:   call.leave,
			Content: func() {
				ui.Column().Style(s.Gap(12)).Children(func() {
					kit.Label(c, msg("copyBody"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable())
					kit.TextField(c, func() kit.TextFieldSpec {
						problem := call.problem.Get()
						if problem == "" {
							problem = copyNameProblem(name, strings.TrimSpace(text.Get()), installed(), known())
						}
						return kit.TextFieldSpec{
							ID: "sdkCopyName", Label: tr("copyNameLabel"), Helper: tr("copyNameHelp"), Error: problem,
							Text: text, Monospace: true, AutoFocus: true,
							OnChange: func(string) {
								typed = true
								call.edited()
							},
							OnSubmit: func(string) { submit() },
						}
					})
					availSwitch(c, "sdkCopyUse", msg("copyUseGlobally"), use, func(on bool) {
						use.Set(on)
						call.edited()
					})
				})
			},
			Actions: []func(){
				sdkCancelAction(c, close),
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "confirm", Kind: kit.FilledButton, Label: tr("copyInstall"), Icon: "copyVersion",
							Disabled: call.busy.Get(), OnClick: submit,
						}
					})
				},
			},
		}
	})
}
