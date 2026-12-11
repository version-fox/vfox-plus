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

// The versions that the global settings ask for and that are not installed, which new terminals have no version of: the card of
// the page of the plugin, the button of their notice, and what a press on the notice opens. The tag of the list of the plugins is
// in toolchain.go.

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// notInstalling are those of the missing versions that no task installs in the environment shown, which a binding follows.
func (r *Root) notInstalling(missing []notice.Missing) []notice.Missing {
	tasks, environment := r.tasks.Get().Tasks, r.place.Get().Environment
	return slices.DeleteFunc(slices.Clone(missing), func(m notice.Missing) bool {
		_, busy := versionTask(tasks, environment, m.Sdk, m.Required)
		return busy
	})
}

// installVersions queues the installation of each of the missing versions that no task installs already.
func (r *Root) installVersions(missing []notice.Missing) {
	for _, m := range ui.Untrack(func() []notice.Missing { return r.notInstalling(missing) }) {
		r.queueTask(remote.TaskRequest{Operation: remote.RequestInstall, Sdk: m.Sdk, Version: m.Required})
	}
}

// installMissingButton is the button of the notice of the global versions that are not installed, which installs them; it
// waits while tasks install them all.
func (r *Root) installMissingButton(k kit.Ctx, at func() notice.Notice) {
	kit.Button(k, func() kit.ButtonSpec {
		return kit.ButtonSpec{
			ID: "installMissing", Kind: kit.TonalButton, Icon: "install", Label: tr("overviewInstall"),
			Disabled: len(r.notInstalling(at().Missing)) == 0,
			OnClick:  func() { r.installVersions(at().Missing) },
		}
	})
}

// openMissing shows the page of the plugin that misses a version, and the toolchain where several do.
func (r *Root) openMissing(missing []notice.Missing) {
	if len(missing) == 1 {
		r.app.Push(app.Page{Kind: app.PageSDK, Name: missing[0].Sdk})
		return
	}
	r.app.SelectTab(app.TabToolchain)
}

// sdkMissing says on the page of a plugin that the version which the global settings ask for is not installed, and installs
// it; nothing while it is.
func (r *Root) sdkMissing(k kit.Ctx, data sdkData) {
	cs := k.Colors()
	name := data.name
	missing := func() string {
		sdk, _ := data.installed()
		return sdk.Missing
	}
	installing := func() bool {
		_, busy := versionTask(r.tasks.Get().Tasks, r.place.Get().Environment, name, missing())
		return busy
	}
	ui.Show(func() bool { return missing() != "" }, func() {
		ui.Column().Style(s.Padding(8, 16, 0, 16)).Children(func() {
			kit.Card(k, func() kit.CardSpec {
				return kit.CardSpec{
					ID: "missingVersion", Color: cs.TertiaryContainer, Radius: kit.CornerLarge, Content: cs.OnTertiaryContainer,
					Children: func() {
						ui.Row().Style(s.Wrap(true), s.Gap(12), s.GapY(8), s.Padding(12, 16), s.Align(s.Center)).Children(func() {
							kit.Icon(k, "missingVersion", 24, cs.OnTertiaryContainer, 1)
							kit.Label(k, func() string { return tr("versionMissingGlobal", "version", missing()) },
								kit.Type(kit.BodyMedium), cs.OnTertiaryContainer, kit.Breakable()).Style(s.Grow(1), s.Shrink(1))
							ui.Show(installing, func() {
								kit.LoadingIndicator(k, func() kit.LoadingSpec {
									return kit.LoadingSpec{ID: "installingMissing", Size: 40, Label: tr("loading")}
								})
							}, func() {
								ui.Show(func() bool { return !data.view().outdated() }, func() {
									kit.Button(k, func() kit.ButtonSpec {
										return kit.ButtonSpec{
											ID: "installMissing", Kind: kit.FilledButton, Icon: "install", Label: tr("versionInstall"),
											OnClick: func() {
												r.runTask(remote.TaskRequest{Operation: remote.RequestInstall, Sdk: name, Version: ui.Untrack(missing)})
											},
										}
									})
								})
							})
						})
					},
				}
			})
		})
	})
}
