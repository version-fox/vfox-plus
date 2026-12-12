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

// The versions that the global settings ask for and that are not installed (docs/en/dev/ui-spec.md#toolchain and
// #notices): what the list of the plugins, the header of one and the notice say of them, and how they are installed.

package ui

import (
	"slices"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// installingVersion reports whether a task of the environment of model installs the version of the plugin, also one that
// switches to it once it is installed, which a binding follows.
func (a *App) installingVersion(model *state.EnvModel, sdk, version string) bool {
	return a.activeTask(model.ID(), vfox.OperationInstall, sdk, version) != nil ||
		a.activeTask(model.ID(), vfox.OperationInstallUse, sdk, version) != nil
}

// installingAll reports whether a task installs each of the versions, which a binding follows.
func (a *App) installingAll(model *state.EnvModel, missing []notice.Missing) bool {
	return !slices.ContainsFunc(missing, func(one notice.Missing) bool {
		return !a.installingVersion(model, one.Sdk, one.Required)
	})
}

// installVersions queues the installation of each of the versions that no task installs already.
func (a *App) installVersions(model *state.EnvModel, missing []notice.Missing) {
	for _, one := range missing {
		if !a.installingVersion(model, one.Sdk, one.Required) {
			a.queueIn(model)(model.Cli.Install(one.Sdk, one.Required))
		}
	}
}

// showMissing opens the page of the plugin that misses a version, and the toolchain where several do.
func (a *App) showMissing(missing []notice.Missing) {
	name := ""
	if len(missing) == 1 {
		name = missing[0].Sdk
	}
	a.showSdk(name)
}

// missingBanner says in the header of a plugin that the version that the global settings ask for is not installed, and
// installs it; nothing while it is. missing gives that version, which it follows.
func (a *App) missingBanner(k kit.Ctx, d *detailState, missing func() string) {
	cs := k.Colors()
	installing := func() bool { return a.installingVersion(d.model, d.name, missing()) }
	mui.Show(func() bool { return missing() != "" }, func() {
		kit.Card(k, kit.CardSpec{
			ID: "missing-version", Color: cs.TertiaryContainer, Radius: kit.CornerLarge, Content: cs.OnTertiaryContainer,
			Children: func() {
				mui.Row().Style(s.Wrap(true), s.Gap(gapM), s.GapY(gapS), s.Padding(gapS, gapM), s.Align(s.Center)).Children(func() {
					kit.Icon(k, "missingVersion", 20, cs.OnTertiaryContainer, 1)
					kit.Label(k, func() string { return a.T("versionMissingGlobal", "version", missing()) },
						kit.Type(kit.BodyMedium), cs.OnTertiaryContainer, kit.Breakable()).Style(s.Shrink(1))
					mui.Show(installing, func() {
						kit.LoadingIndicator(k, func() kit.LoadingSpec {
							return kit.LoadingSpec{ID: "installing-missing", Size: 24, Label: a.T("loading")}
						})
					}, func() {
						mui.Show(func() bool { return !a.readOnly(d.model) }, func() {
							kit.Button(k, func() kit.ButtonSpec {
								return kit.ButtonSpec{
									ID: "install-missing", Kind: kit.FilledButton, Icon: "install", Label: a.T("versionInstall"),
									OnClick: func() { a.queueIn(d.model)(d.model.Cli.Install(d.name, missing())) },
								}
							})
						})
					})
				})
			},
		}).Style(s.Margin(gapS, 0, 0, 0), s.AlignSelf(s.Start))
	})
}

// readOnly reports whether the vfox of the environment of model is only read, which a binding follows: no control
// changes anything then, and the banner above the pages says why.
func (a *App) readOnly(model *state.EnvModel) bool {
	return a.mirror.env(model).vfox.Get().Availability == state.VfoxOutdated
}
