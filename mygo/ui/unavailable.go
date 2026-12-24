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

package ui

import (
	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// unavailablePage tells the user that vfox cannot be used and what to do about
// it.
func (a *App) unavailablePage(k kit.Ctx) {
	model := a.model()
	if !model.Local() {
		a.remoteUnavailablePage(k, model)
		return
	}
	vfox := a.mirror.env(model).vfox
	kit.Pane(k, func() {
		mui.Show(func() bool {
			availability := vfox.Get().Availability
			return availability == state.VfoxNotFound || availability == state.VfoxBroken
		}, func() {
			// The four ways out come in one after another (kit.Stagger), each in a holder of its own: the buttons keep the pose that
			// their press gives them.
			actions := []func(){
				func() { comesInBox(k, 0, func() { a.installButton(k, model, kit.FilledButton) }) },
				func() {
					comesInBox(k, 1, func() {
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{ID: "locate", Kind: kit.TonalButton, Icon: "folder", Label: a.T("vfoxLocate"), OnClick: a.locateVfox}
						})
					})
				},
				func() {
					comesInBox(k, 2, func() {
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID: "retry", Kind: kit.OutlinedButton, Icon: "retry", Label: a.T("actionRetry"),
								OnClick: func() { go model.Vfox.Apply(model.Preference()) },
							}
						})
					})
				},
				func() {
					comesInBox(k, 3, func() {
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID: "guide", Kind: kit.TextButton, Icon: "openInNew", Label: a.T("vfoxInstallGuide"),
								OnClick: func() { a.openURL(linkVfoxInstall) },
							}
						})
					})
				},
			}
			kit.StatusMessage(k, func() kit.StatusSpec {
				v := vfox.Get()
				if v.Availability == state.VfoxNotFound {
					return kit.StatusSpec{
						Icon: "notFound", Shape: shapes.ShapeClover4, Title: a.T("vfoxMissingTitle"),
						Actions: actions,
					}
				}
				executable := v.Executable
				if !v.HasExecutable {
					executable = "vfox"
				}
				return kit.StatusSpec{
					Icon: "warning", Shape: shapes.ShapeSoftBurst, IsError: true, Title: a.T("vfoxBrokenTitle"),
					Body: a.T("vfoxBrokenBody", "path", executable), Actions: actions,
				}
			})
		}, func() {
			a.loadingView(k, func() string { return a.T("vfoxCheckingTitle") })
		})
	}).Style(s.Grow(1))
}

// locateVfox lets the user show where vfox is on the machine of the application.
func (a *App) locateVfox() {
	model := a.workspace.Local
	a.choose(chooseOptions{Title: a.T("vfoxLocate"), Initial: "/usr/local/bin"}, func(path string) {
		a.updatePreference(model, func(current settings.EnvironmentSettings) settings.EnvironmentSettings {
			current.VfoxExecutable = path
			return current
		})
	})
}
