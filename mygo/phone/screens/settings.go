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

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// settingsTab is the settings tab: this phone, the connection of other devices to
// the computer, the settings of the application, and vfox's configuration. The
// order is the web's. Each section reads its data from the service, and changes it
// through Do.
func (r *Root) settingsTab(k kit.Ctx) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		kit.PageHeader(k, func() string { return tabTitle(app.TabSettings) }, "", nil, func() { r.paletteButton(k) })
		ui.ScrollView().Style(s.Grow(1), s.Shrink(1)).Children(func() {
			ui.Column().Style(s.Padding(0, 16, 24, 16), s.Gap(16)).Children(func() {
				r.phoneGroup(k)
				r.settingsConnectionSection(k)
				r.settingsDevicesSection(k)
				r.settingsAppSection(k)
				r.settingsConfigSection(k)
				r.settingsAboutSection(k)
			})
		})
	})
}

// settingsDraft is the text of a field of the settings. It follows the value that the
// computer has, and keeps what the user typed while that value does not change, so
// that a refresh does not overwrite an edit in progress. Its section makes it, on the
// main thread, where it is read and written.
type settingsDraft struct {
	text *ui.Signal[string]
	last string
	set  bool
	// problem is why what the field holds was not saved, which the field says
	// until it is changed.
	problem *ui.Signal[string]
}

// newSettingsDraft returns the draft of a field that has no value yet.
func newSettingsDraft() *settingsDraft {
	return &settingsDraft{text: ui.NewSignal(""), problem: ui.NewSignal("")}
}

// follow sets the text to value when value is new: the first one that the computer
// gave, or one that differs from the last.
func (d *settingsDraft) follow(value string) {
	if !d.set || value != d.last {
		d.last, d.set = value, true
		d.text.Set(value)
		d.problem.Set("")
	}
}

// revert puts the value of the computer back into the field, and says why under it,
// unless why is "".
func (d *settingsDraft) revert(why string) {
	d.text.Set(d.last)
	d.problem.Set(why)
}

// settingsCopy puts text on the clipboard, with the clipboard of mygo, as the desktop
// does. It is called from a click.
func settingsCopy(text string) {
	mygo.Clipboard.WriteText(text)
}
