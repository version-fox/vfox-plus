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

// Where vfox installs the versions of an environment (docs/en/dev/ui-spec.md#settings): the folder as vfox says it, and
// moving what is installed to another one (`vfox migrate`), which changes storage.sdkPath with it. A move that was
// interrupted is finished before anything is installed.

package ui

import (
	"context"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// storageState is what the settings show of where the versions of an environment are installed.
type storageState struct {
	// key is what was asked about: the environment, what its configuration says and how many moves have ended.
	key string
	// path is the folder that vfox installs into, and pending the one that an interrupted move was moving to.
	path, pending string
	loading       bool
	err           error
}

// followStorage has the folder that vfox installs into read as the settings show it, and again as its configuration
// says another one or a move ends.
func (a *App) followStorage(model *state.EnvModel) {
	em := a.mirror.env(model)
	key := func() string {
		if !em.config.Get().Has {
			return ""
		}
		// A move that was cancelled ends once vfox has, which may still be taking back what it moved.
		return model.ID() + "\x00" + em.config.Get().valueFor(keyStorage) + "\x00" + strconv.Itoa(em.movesEnded.Get())
	}
	mui.Watch(key, func(now, _ string) {
		if now != "" && a.pages.storage.Peek().key != now {
			a.readStorage(model, now)
		}
	})
}

// readStorage asks vfox for the folder, in the background; what was read before stays until the answer is in.
func (a *App) readStorage(model *state.EnvModel, key string) {
	before := a.pages.storage.Peek()
	a.pages.storage.Set(storageState{key: key, path: before.path, loading: true})
	go func() {
		found, err := model.Storage(context.Background())
		a.post(func() {
			if a.pages.storage.Peek().key == key {
				a.pages.storage.Set(storageState{key: key, path: found.Path, pending: found.Pending, err: err})
			}
		})
	}()
}

// moving reports whether a task moves the versions of the environment of model, one that was cancelled until vfox has
// ended, which a binding follows.
func (a *App) moving(model *state.EnvModel) bool {
	return slices.ContainsFunc(a.mirror.tasks.Get(), func(task taskView) bool {
		return sameEnvironment(task.Environment, model.ID()) && task.Command.Operation == vfox.OperationMigrate && !task.Ended
	})
}

// storageItem is the row of the folder that vfox installs into: the folder, and the button that moves what it holds to
// another one; where a move was interrupted, what says so and finishes it.
func (a *App) storageItem(k kit.Ctx, model *state.EnvModel) kit.ListItemSpec {
	cs := k.Colors()
	current := a.pages.storage.Get()
	subtitle := current.path
	switch {
	case current.err != nil:
		subtitle = a.describeError(current.err)
	case current.path == "":
		subtitle = a.T("loading")
	}
	// The row pulses as the setting changes, which the move of the versions does at its end, and not as the folder that it shows is read
	// (current): that is read after the row is made, and where the setting is not set it is read as vfox says where it puts the versions,
	// which a row that is made with the setting would take for a change of its own. The setting is read again each time, since the spec is
	// made anew with each value and its pulse is made once with the row.
	setting := func() string { return a.mirror.env(model).config.Get().valueFor(keyStorage) }
	item := kit.ListItemSpec{
		ID: keyStorage, Title: a.T("configStorage"), Subtitle: subtitle,
		Leading: kit.PulsingIcon(k, "storage", setting), Parts: kit.PulsingParts(k, setting),
		Wrap: a.wideSettingsWrap(),
		Trailing: func() {
			mui.Show(func() bool { return a.pages.storage.Get().loading || a.moving(model) }, func() {
				kit.LoadingIndicator(k, func() kit.LoadingSpec {
					return kit.LoadingSpec{ID: "storage-loading", Size: 36, Label: a.T("loading")}
				})
			}, func() {
				mui.Show(func() bool { return !a.readOnly(model) && a.pages.storage.Get().path != "" }, func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "migrate", Kind: kit.TonalButton, Icon: "moveVersions", Label: a.T("storageMigrate"),
							OnClick: func() { a.askMigrate(model, a.pages.storage.Peek().path) },
						}
					})
				})
			})
		},
	}
	if current.pending != "" && !a.moving(model) {
		item.Below = func() {
			mui.Row().Style(s.Wrap(true), s.Gap(gapM), s.GapY(gapS), s.Align(s.Center), s.PaddingStart(40)).Children(func() {
				kit.Label(k, func() string { return a.T("storageInterrupted", "path", a.pages.storage.Get().pending) },
					kit.Type(kit.BodyMedium), cs.Error, kit.Breakable()).Style(s.Shrink(1))
				mui.Show(func() bool { return !a.readOnly(model) }, func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "resume-migrate", Kind: kit.FilledButton, Icon: "moveVersions", Label: a.T("storageResume"),
							OnClick: func() { a.migrate(model, a.pages.storage.Peek().pending, nil) },
						}
					})
				})
			})
		}
	}
	return item
}

// migrate queues the move of the installed versions of the environment of model to folder, and shows its task. It says
// why it cannot to problem, or in a snack bar where there is none, and reports whether it queued the move.
func (a *App) migrate(model *state.EnvModel, folder string, problem func(string)) bool {
	say := func(text string) {
		if problem != nil {
			problem(text)
			return
		}
		a.notifyOf(model, text)
	}
	if model.Vfox.Availability() == state.VfoxOutdated {
		say(a.T("environmentReadOnly"))
		return false
	}
	if _, err := model.Migrate(folder); err != nil {
		say(a.describeError(err))
		return false
	}
	a.navigate(destTasks)
	return true
}

// sameFolder reports whether two paths of a machine of goos name the same folder, as far as their text tells.
func sameFolder(goos, x, y string) bool {
	clean := func(p string) string {
		if goos == "windows" {
			return strings.ToLower(path.Clean(strings.ReplaceAll(p, `\`, "/")))
		}
		return path.Clean(p)
	}
	return x != "" && y != "" && clean(x) == clean(y)
}

// notEmptyFolder reports whether folder, of the machine of the application, holds anything.
func notEmptyFolder(folder string) bool {
	entries, err := os.ReadDir(folder)
	return err == nil && len(entries) > 0
}

// askMigrate asks for the folder to move the installed versions to, which says what the move does, and moves them. from
// is the folder that vfox installs into now.
func (a *App) askMigrate(model *state.EnvModel, from string) {
	goos := model.Cli.LaunchConfig().OS
	var projects []string
	for _, project := range model.Projects.List() {
		projects = append(projects, project.Name())
	}
	a.env.ShowDialog("migrate", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		cs := k.Colors()
		folder := mui.NewSignal("")
		problem := mui.NewSignal("")
		notEmpty := mui.NewSignal(false)
		// What is typed names a folder that the machine of the application can look at only where the environment is that
		// machine; the look is made off the main thread, and answers for the text that is still there.
		look := func() {
			now := strings.TrimSpace(folder.Peek())
			notEmpty.Set(false)
			if !model.Local() || !vfox.IsAbsoluteDirectory(goos, now) {
				return
			}
			go func() {
				full := notEmptyFolder(now)
				a.post(func() {
					if strings.TrimSpace(folder.Peek()) == now {
						notEmpty.Set(full)
					}
				})
			}()
		}
		// check is why the folder cannot be moved to: what was said when it was asked, until something else is typed, or what
		// its path tells.
		check := func() string {
			now := strings.TrimSpace(folder.Get())
			switch said := problem.Get(); {
			case said != "":
				return said
			case now == "":
				return ""
			case !vfox.IsAbsoluteDirectory(goos, now):
				return a.T("projectsPathAbsolute")
			case sameFolder(goos, now, from):
				return a.T("storageSameFolder")
			}
			return ""
		}
		ready := func() bool {
			now := strings.TrimSpace(folder.Get())
			return vfox.IsAbsoluteDirectory(goos, now) && !sameFolder(goos, now, from)
		}
		submit := func() {
			if now := strings.TrimSpace(folder.Peek()); mui.Untrack(ready) && a.migrate(model, now, problem.Set) {
				closeDialog()
			}
		}
		change := func() {
			problem.Set("")
			look()
		}
		return kit.DialogSpec{
			Icon: "moveVersions", TitleFunc: func() string { return a.T("storageMigrateTitle") }, MaxWidth: 560,
			Content: func() {
				for i, key := range []string{"storageMigrateBody", "storageMigrateProjects", "storageMigrateRefused"} {
					mui.Row().Key(key).Style(s.Gap(gapM), s.Align(s.Start), s.Margin(0, 0, gapS, 0)).Children(func() {
						kit.Icon(k, []string{"moveVersions", "projects", "warning"}[i], 20, cs.OnSurfaceVariant, 1)
						kit.Label(k, func() string {
							text := a.T(key)
							if key == "storageMigrateProjects" && len(projects) > 0 {
								text += "\n" + strings.Join(projects, a.T("listSeparator"))
							}
							return text
						}, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable()).Style(s.Grow(1), s.Shrink(1))
					})
				}
				kit.Label(k, func() string { return from }, kit.Type(kit.BodyMedium), cs.OnSurface, kit.Monospace(), kit.Breakable()).
					Style(s.Margin(gapS, 0, gapM, 0))
				mui.Row().Style(s.Wrap(true), s.Gap(gapS), s.Align(s.Start)).Children(func() {
					kit.TextField(k, func() kit.TextFieldSpec {
						return kit.TextFieldSpec{
							ID: "folder", Label: a.T("storageFolderLabel"), Error: check(), AutoFocus: true, Text: folder, Monospace: true,
							OnSubmit: func(string) { submit() }, OnChange: func(string) { change() },
						}
					}).Style(s.Grow(1), s.Shrink(1), s.Basis(func() float32 { return scaled(k, 200) }))
					if !canBrowse(model) {
						return
					}
					a.browseButton(k, func() {
						a.choosePath(model, chooseOptions{Title: a.T("storageFolderLabel"), Initial: strings.TrimSpace(folder.Peek()), Directory: true},
							func(picked string) {
								folder.Set(picked)
								change()
							},
							func() { problem.Set(a.T("environmentPathHidden", "name", a.modelName(model))) })
					}).Style(s.Margin(gapS, 0, 0, 0))
				})
				mui.Show(func() bool { return notEmpty.Get() && ready() }, func() {
					mui.Row().Style(s.Gap(gapS), s.Align(s.Center), s.Margin(gapS, 0, 0, 0)).Children(func() {
						kit.Icon(k, "warning", 20, cs.Tertiary, 1)
						kit.Label(k, func() string { return a.T("storageNotEmpty") }, kit.Type(kit.BodyMedium), cs.OnSurface, kit.Breakable()).
							Style(s.Grow(1), s.Shrink(1))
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
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "confirm", Kind: kit.FilledButton, Icon: "moveVersions", Label: a.T("storageMigrateConfirm"),
							Disabled: !ready(), OnClick: submit,
						}
					})
				},
			},
		}
	})
}
