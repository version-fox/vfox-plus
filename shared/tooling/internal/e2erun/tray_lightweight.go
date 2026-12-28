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

package e2erun

import (
	"fmt"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/automation"
)

// The lightweight scenario is the lightweight mode on its own: the option that keeps the application running in the tray when its
// window is closed does not depend on other devices being allowed to connect (the tray scenario above runs with both on). The
// application starts as on a computer where nothing is on: the mode is off, so closing the window ends it; the person turns it on in
// the settings, which keeps it, and no more than it, in the settings file; closing the window then leaves the application running
// with an icon in the tray, which brings the window back; and turned off again, closing the window ends the application.

// lightweightConfig is how the application starts for the scenario: with nothing on, which the settings of a new computer have.
func lightweightConfig(command []string) (appsession.Config, error) {
	root, err := appsession.FindRepoRoot()
	if err != nil {
		return appsession.Config{}, err
	}
	return appsession.Config{Name: "lightweight", Command: command, Fixtures: appsession.FixturesDir(root)}, nil
}

// lightweightDesktop is what the desktop of the system says of the icon, which the scenario of each system gives: what it can check of
// an icon differs (see the tray scenario).
type lightweightDesktop struct {
	// start runs once the window is open, before anything is closed.
	start func(s *appsession.Session)
	// iconCame waits for the icon that stands for the application, which the closing of the window makes, and returns what brings the
	// window back as the menu of the icon does.
	iconCame func(s *appsession.Session) (open func())
	// iconGone checks that no icon is left once the application has ended.
	iconGone func(s *appsession.Session)
}

// switchState tells whether the switch with the key is on, and fails the scenario where no switch has the key.
func switchState(s *appsession.Session, tree automation.Tree, key string) bool {
	node, found := tree.Find(func(n automation.Node) bool { return n.KeyText() == key && n.Role == "switch" })
	if !found {
		s.Fail("no switch has the key %q", key)
	}
	return node.Has("checked")
}

// lightweightScenario is the lightweight mode, from the settings of a computer where it is off to the end of the application with
// its window.
func lightweightScenario(s *appsession.Session, desktop lightweightDesktop) {
	s.WaitForText("In use")
	if desktop.start != nil {
		desktop.start(s)
	}

	s.Step("the settings of a computer where nothing is on")
	s.Navigate(appsession.Settings)
	s.WaitForKey("lightweight-switch")
	tree := s.Tree()
	s.Check(!switchState(s, tree, "lightweight-switch"), "the lightweight mode is off at first")
	s.Check(!switchState(s, tree, "web-remote-switch"), "other devices are not allowed at first")
	s.Check(!appsession.HasKey(tree, "web-quit"), "the settings offer no way to quit while the application ends with its window")

	s.Step("the lightweight mode is turned on, and other devices stay off")
	s.PressKey("lightweight-switch")
	tree = s.WaitForKey("web-quit")
	s.Check(switchState(s, tree, "lightweight-switch"), "the switch of the lightweight mode is on")
	s.Check(!switchState(s, tree, "web-remote-switch"), "the switch of other devices is still off")
	settings := waitForSettings(s, "the lightweight mode in the settings", func(settings map[string]any) bool { return settings["lightweight"] == true })
	s.Check(settings["webRemote"] != true, fmt.Sprintf("other devices are not allowed in the settings either: %v", settings["webRemote"]))

	s.Step("the window closes, and the application runs on with an icon")
	closeTheWindow(s)
	open := desktop.iconCame(s)

	s.Step("the icon brings the window back, with the mode still on")
	open()
	waitForTheWindow(s)
	s.Navigate(appsession.Settings)
	s.WaitForKey("lightweight-switch")
	s.Check(switchState(s, s.Tree(), "lightweight-switch"), "the lightweight mode is on in the window that came back")

	s.Step("turned off, closing the window ends the application")
	s.PressKey("lightweight-switch")
	waitForSettings(s, "the lightweight mode off in the settings", func(settings map[string]any) bool { return settings["lightweight"] != true })
	s.Check(!switchState(s, s.Tree(), "lightweight-switch"), "the switch of the lightweight mode is off")
	s.Check(!appsession.HasKey(s.Tree(), "web-quit"), "the settings offer no way to quit again")
	s.Check(s.Tell("close") == nil, "the application is asked to close its window")
	s.Check(s.WaitExit(trayWait), "the application ends with its window")
	s.Check(s.ExitError() == nil, fmt.Sprintf("it ends with the code 0 (%v)", s.ExitError()))
	desktop.iconGone(s)
}
