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
	"testing"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// The page of a computer without vfox, and that of another environment without one, said to give the path of vfox in
// the settings, where the phone had a field of it. The computer alone sets it now: the pages offer to install vfox, which
// works from the phone, and say that its path is set in the settings of vfox+ on the computer, in the language of the
// phone.
func TestThePagesWithoutVfoxSayThatItsPathIsSetOnTheComputer(t *testing.T) {
	t.Run("the computer", func(t *testing.T) {
		fd := newPairDesktop(t)
		fd.greets = true
		fd.inventory = envInventory("", remote.AvailabilityNotFound, "")
		fd.setInstaller(remote.LocalEnvironment, installPlanned("linux", remote.AvailabilityNotFound))
		_, tt := installPaired(t, fd, 480, 900)
		pairWaitFor(t, tt, i18n.TextIn(i18n.English, "phoneVfoxMissingTitle"))
		pairWaitFor(t, tt, "vfox+ manages your SDKs through the vfox command line tool. "+
			"Install vfox, or set its path in the settings of vfox+ on the computer.")
		if !hasText(tt, "Install vfox") {
			t.Errorf("the page does not offer to install vfox: %q", tt.Texts())
		}
		i18n.SetLanguage(i18n.Chinese)
		t.Cleanup(func() { i18n.SetLanguage(i18n.English) })
		pairWaitFor(t, tt, "vfox+ 通过 vfox 命令行工具管理 SDK。请安装 vfox，或在电脑上的 vfox+ 设置中填写它的路径。")
	})

	// A vfox of the computer that does not work: the page says what vfox said, and, as the web interface does, that
	// another vfox is chosen in the settings of vfox+ on the computer. It said what vfox said alone.
	t.Run("a computer whose vfox does not work", func(t *testing.T) {
		fd := newPairDesktop(t)
		fd.greets = true
		fd.inventory = `{"vfox":{"availability":"` + remote.AvailabilityBroken + `","error":"vfox: exit status 2"},` +
			`"installed":{"loading":false,"value":[]},"registry":{"loading":false,"value":[]},` +
			`"config":{"loading":false,"value":[]},"complete":true}`
		fd.setInstaller(remote.LocalEnvironment, installPlanned("linux", remote.AvailabilityBroken))
		_, tt := installPaired(t, fd, 480, 900)
		pairWaitFor(t, tt, i18n.TextIn(i18n.English, "phoneVfoxBrokenTitle"))
		pairWaitFor(t, tt, "vfox: exit status 2\n\nTo use another vfox, set its path in the settings of vfox+ on the computer.")
		i18n.SetLanguage(i18n.Chinese)
		t.Cleanup(func() { i18n.SetLanguage(i18n.English) })
		pairWaitFor(t, tt, "vfox: exit status 2\n\n要使用另一个 vfox，请在电脑上的 vfox+ 设置中填写它的路径。")
	})

	t.Run("another environment", func(t *testing.T) {
		fd := installEnvironments(newPairDesktop(t))
		root, tt := installPaired(t, fd, 480, 900)
		root.Service().SelectEnvironment(envUbuntu)
		root.App().SelectTab(app.TabToolchain)
		pairWaitFor(t, tt, "vfox is not installed in Ubuntu")
		pairWaitFor(t, tt, "Install vfox 1.1.0 or newer there, or set its path in the settings of vfox+ on the computer, then try again.")
		if !hasText(tt, "Install vfox") {
			t.Errorf("the page does not offer to install vfox: %q", tt.Texts())
		}
	})
}
