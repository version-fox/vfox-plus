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

// What a plugin finds on the computer, which vfox can link, and the installs of its
// SDK that other tools made and that it does not report (remote.System.Outside): the
// part of an SDK's page that has no version installed, and the dialog that links one.

import (
	"reflect"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// canDetectIn reports whether the computer can be asked what the plugin of the
// profile finds: a plugin that can look, in an environment whose vfox runs and is new
// enough (see environmentView.ready).
func canDetectIn(view environmentView, profile *remote.Profile) bool {
	return profile.CanDetect() && view.ready()
}

// detection is what the plugin of a page finds on the computer, and the installs of
// its SDK that the SDKs of the system list besides, each a function that a binding
// follows.
type detection struct {
	// found is what the plugin finds, which is asked for only where it can look.
	found func() app.Resource[remote.Detection]
	// looks reports whether it can look: the computer may answer that it cannot, too.
	looks func() bool
	// system are the SDKs of the system, and besides the installs of the plugin among
	// them that it does not report.
	system  func() app.Resource[remote.System]
	besides func() []remote.OutsideInstall
}

// detectionOf reads what the plugin name finds where its profile, which profile
// gives, says it can look, and the installs of its SDK that the SDKs of the system list
// besides, for the views of k.
func (r *Root) detectionOf(k kit.Ctx, name string, view func() environmentView, profile func() app.Resource[*remote.Profile]) detection {
	canDetect := func() bool {
		value, _ := profile().Value()
		return canDetectIn(view(), value)
	}
	found := r.src.detection.followIf(k, func() (string, bool) { return name, canDetect() })
	system := r.src.system.use(k, one{})
	besides := ui.NewMemoFunc(func() []remote.OutsideInstall {
		system, _ := system.Get().Value()
		detected, _ := found().Value()
		return outsideBesides(system, name, detected.Found)
	}, func(a, b []remote.OutsideInstall) bool { return reflect.DeepEqual(a, b) })
	return detection{
		found: found,
		looks: func() bool {
			if !canDetect() {
				return false
			}
			detected, loaded := found().Value()
			return !loaded || !detected.Unsupported
		},
		system:  system.Get,
		besides: besides.Get,
	}
}

// outsideBesides are the installs of the plugin name among the SDKs of system whose
// folder none of found names.
func outsideBesides(system remote.System, name string, found []remote.Detected) []remote.OutsideInstall {
	var besides []remote.OutsideInstall
	for _, sdk := range system.Outside {
		if sdk.Plugin != name {
			continue
		}
		for _, install := range sdk.Installs {
			if !slices.ContainsFunc(found, func(d remote.Detected) bool { return samePath(d.Path, install.Path) }) {
				besides = append(besides, install)
			}
		}
	}
	return besides
}

// samePath reports whether two paths of the computer name one folder: they are
// written alike but for a separator at the end, and on Windows, whose paths begin
// with a drive or a share, whatever their case and separators.
func samePath(a, b string) bool {
	return comparedPath(a) == comparedPath(b)
}

// comparedPath is a path as samePath compares it.
func comparedPath(path string) string {
	if len(path) > 1 && path[1] == ':' || strings.HasPrefix(path, `\\`) {
		path = strings.ToLower(strings.ReplaceAll(path, "/", `\`))
		return strings.TrimRight(path, `\`)
	}
	if trimmed := strings.TrimRight(path, "/"); trimmed != "" {
		return trimmed
	}
	return path
}

// sdkNoVersions is what the page shows of a plugin with no version installed, which
// its tab counts: what the plugin finds on the computer, when it can look, and the
// installs of its SDK that it does not report; without either, the way to download
// one. It waits for the profile, which says whether the plugin can look.
func (r *Root) sdkNoVersions(k kit.Ctx, data sdkData) {
	waiting := func() bool {
		profile := data.profile()
		_, loaded := profile.Value()
		return !loaded && profile.Err() == nil
	}
	ui.Show(waiting, func() { sdkLoading(k) }, func() {
		found := r.detectionOf(k, data.name, data.view, data.profile)
		nothing := func() bool { return !found.looks() && len(found.besides()) == 0 }
		ui.Show(nothing, func() { r.sdkDownloadFirst(k, data.name) }, func() {
			// A plugin that cannot look has nothing to look with again: the computer looks
			// for the installs of every SDK.
			loading := func() bool {
				if !found.looks() {
					system := found.system()
					value, _ := system.Value()
					return system.Loading() || value.Scanning
				}
				return found.found().Loading()
			}
			again := func() {
				if found.looks() {
					r.service.RefreshDetection(data.name)
					return
				}
				r.service.RescanSystem()
			}
			ui.ScrollView().Style(s.Grow(1), s.Shrink(1)).Children(func() {
				ui.Column().Style(s.Padding(0, 16, 16, 16), s.Gap(8)).Children(func() {
					kit.GroupHeader(k, msg("detectTitle"), func() {
						kit.IconButton(k, func() kit.IconButtonSpec {
							return kit.IconButtonSpec{
								ID: "detectAgain", Icon: "refresh", Tooltip: tr("actionRefresh"), Disabled: loading(), OnClick: again,
							}
						})
					})
					r.detected(k, data.name, found, true, func() {})
				})
			})
		})
	})
}

// sdkDownloadFirst says that no version of the plugin is installed, and offers the
// versions that can be downloaded.
func (r *Root) sdkDownloadFirst(k kit.Ctx, name string) {
	statusView(k, func() kit.StatusSpec {
		return kit.StatusSpec{
			Icon:  "install",
			Title: tr("phoneNoVersions"),
			Actions: []func(){func() {
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID:      "sdkDownload",
						Kind:    kit.TonalButton,
						Icon:    "install",
						Label:   tr("toolchainDownloadTitle"),
						OnClick: func() { r.openDownload(name) },
					}
				})
			}},
		}
	})
}

// The states of what a plugin finds, as detected says it.
const (
	detectShown = iota
	detectFailed
	detectLooking
	detectNone
)

// detected lists what the plugin name finds on the computer, where it looks, and the
// installs that it does not report, each with the button that links it, or says that
// the computer looks, that it found nothing, or why it cannot look. offerFolder adds
// the button that chooses a folder where nothing was found. done runs when a link was
// queued, and before the folder is chosen or the versions to download are shown.
func (r *Root) detected(k kit.Ctx, name string, found detection, offerFolder bool, done func()) {
	cs := k.Colors()
	env := k.Env
	busy := r.systemBusyNow
	detectedNow := func() remote.Detection {
		value, _ := found.found().Value()
		return value
	}
	installs := func() []remote.Detected { return detectedNow().Found }
	rows := func() []kit.ListItemSpec {
		var rows []kit.ListItemSpec
		for _, install := range installs() {
			rows = append(rows, r.detectedRow(k, name, install, done))
		}
		for _, install := range found.besides() {
			pick := func() systemPick {
				install := itemOf(found.besides, outsidePath, install.Path)()
				return systemPick{plugin: name, added: true, install: install}
			}
			rows = append(rows, r.outsideRow(k, pick, busy, done))
		}
		return rows
	}
	state := func() int {
		res := found.found()
		_, loaded := res.Value()
		switch {
		case found.looks() && !loaded && res.Err() != nil:
			return detectFailed
		case found.looks() && !loaded:
			return detectLooking
		case len(installs())+len(found.besides()) == 0:
			return detectNone
		}
		return detectShown
	}
	ui.DynamicOn(state, func(state int) {
		switch state {
		case detectFailed:
			ui.Column().Style(s.Gap(8), s.Padding(0, 16), s.Align(s.Start)).Children(func() {
				kit.Label(k, func() string { return sdkErrorText(found.found().Err()) }, kit.Type(kit.BodyMedium), cs.Error, kit.Breakable())
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{ID: "detectRetry", Kind: kit.TonalButton, Label: tr("actionRetry"), OnClick: r.service.Refresh}
				})
			})
		case detectLooking:
			ui.Row().Style(s.Gap(12), s.Padding(0, 16), s.Align(s.Center)).Children(func() {
				kit.LoadingIndicator(k, func() kit.LoadingSpec { return kit.LoadingSpec{ID: "detecting", Size: 32, Label: tr("phoneDetecting")} })
				kit.Label(k, msg("phoneDetecting"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable()).Style(s.Shrink(1))
			})
		case detectNone:
			ui.Column().Style(s.Gap(8), s.Padding(0, 16), s.Align(s.Start)).Children(func() {
				none := func() string {
					if !found.looks() {
						return tr("phoneSystemCannotLook")
					}
					return tr("detectNone")
				}
				kit.Label(k, none, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable())
				if offerFolder {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "chooseFolder", Kind: kit.TonalButton, Icon: "folder", Label: tr("detectChooseFolder"),
							OnClick: func() {
								done()
								r.availOpenLink(env, name)
							},
						}
					})
				}
			})
		}
	})
	ui.Show(func() bool { return hasShared(found.besides()) }, func() { systemSharedNote(k) })
	ui.Show(func() bool { return len(installs())+len(found.besides()) > 0 }, func() {
		kit.ListGroup(k, rows)
	})
}

// outsidePath is the key of an install besides those of vfox.
func outsidePath(install remote.OutsideInstall) string { return install.Path }

// detectedRow is the item of an SDK that the plugin name found: its version, its
// folder and what the plugin says about it, with the button that links it.
func (r *Root) detectedRow(k kit.Ctx, name string, install remote.Detected, done func()) kit.ListItemSpec {
	return kit.ListItemSpec{
		ID: install.Version + " " + install.Path,
		// A screen reader names the row by the version and the folder, as two installs may have one version.
		Name: install.Version + ", " + install.Path,
		TitleWidget: func(foreground func() kit.Color) {
			kit.Label(k, install.Version, kit.Type(kit.BodyLarge), foreground, kit.Monospace(), kit.Breakable())
		},
		Subtitle: sdkJoin(" · ", install.Path, install.Note),
		Trailing: func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: "linkFound", Kind: kit.TonalButton, Label: tr("detectLink"),
					OnClick: func() {
						r.linkPicks([]systemPick{{plugin: name, added: true, install: remote.OutsideInstall{
							Version: install.Version, Name: install.Version, Path: install.Path,
							Sources: []remote.InstallSource{{ID: sourcePlugin}},
						}}}, "")
						done()
					},
				}
			})
		},
	}
}

// outsideRow is the item of an install of a plugin that it does not report, on its
// page: as the SDKs of the system list it, with the button that links it, or that
// installs its version with vfox instead. pick gives the install, which the parts of
// the row follow.
func (r *Root) outsideRow(k kit.Ctx, pick func() systemPick, busy func() systemBusy, done func()) kit.ListItemSpec {
	shown := pick()
	item := outsideItem(k, shown.install)
	item.ID = "outside/" + shown.install.Path
	// A long button goes under the text, which it would squeeze beside it.
	item.Wrap = shown.install.Shared
	item.Trailing = func() {
		r.outsideAction(k, pick, busy, func() {
			r.linkPicks([]systemPick{ui.Untrack(pick)}, "")
			done()
		}, done)
	}
	return item
}

// openLinkDialog opens the dialog that links an SDK which is on the computer already:
// what the plugin finds there and the installs of its SDK that it does not report,
// and the way to choose a folder. A plugin that cannot look, without any of those,
// goes to the folder at once. It is called from a click.
func (r *Root) openLinkDialog(name string) {
	profile, _ := r.service.Profile(name).Value()
	view := environmentsOf(r.service.Environments(), r.service.Selected(), r.service.Inventory())
	system, _ := r.service.System().Value()
	if !canDetectIn(view, profile) && len(outsideBesides(system, name, nil)) == 0 {
		r.availOpenLink(r.env, name)
		return
	}
	r.showDialog(r.env, "linkOne/"+name, func(c kit.Ctx, close func()) kit.DialogSpec {
		found := r.detectionOf(c, name, r.environments(c), r.src.profile.use(c, name).Get)
		return kit.DialogSpec{
			Icon:      "link",
			TitleFunc: msg("phoneLinkOneTitle"),
			Content: func() {
				// The list takes the width of the dialog, which otherwise fits its
				// widest row.
				ui.ScrollView().Style(s.Width(func() float32 { return kit.DialogContentWidth(c, 0) }), s.MaxHeight(360)).Children(func() {
					ui.Column().Children(func() {
						r.detected(c, name, found, false, close)
					})
				})
			},
			Actions: []func(){
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "dialogChooseFolder", Kind: kit.TextButton, Label: tr("detectChooseFolder"),
							OnClick: func() {
								close()
								r.availOpenLink(c.Env, name)
							},
						}
					})
				},
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "close", Kind: kit.TextButton, Label: tr("actionClose"), OnClick: close}
					})
				},
			},
		}
	})
}
