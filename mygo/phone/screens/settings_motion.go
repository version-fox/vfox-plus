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

// The settings are awake on touch (docs/en/dev/design-system.md#awake-on-touch and #settings-in-motion), on the numbers of the desktop
// and of the web interface (mygo/ui/settings_motion.go, mygo/web/src/settings-motion.ts): the sections of the tab come in one after
// another as it is shown, and the icon of a row whose setting changed pulses once. Each is a spring of the kit that a touch sets off,
// which asks for frames only while it moves, and each is in its place at once where the system asks for less motion (Theme.Still).
// Neither makes a layer, which the phone could not afford (it draws no transition, Theme.Transitions): the sections rise without a fade,
// as the parts of the overview as large as a picture do (kit.Arrivals), and a pulse is the scale of one icon (kit.PulsingIcon,
// kit.PulsingParts). Both are the primitives of the kit, which the desktop uses as well; what is the phone's own is the setting that the
// computer says (settingsSaid), and the knob that a test turns to measure the tab without its rise.

import (
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// settingsRises says that the sections of the tab rise as it is shown. It is a variable so that a test can have the tab come in without
// them, to measure what they add to a tab that comes in (TestTheFramesOfTheSettingsAreWithinTheBudgets).
var settingsRises = true

// settingsSection holds what build makes of a section of the settings tab in a column of its own that is as wide as the tab, and has the
// section come in on its turn among those of the tab (kit.Arrivals.Section): it rises kit.StaggerRise dp into its place on the default
// spatial spring, kit.StaggerDelay after the one before it, and is in its place at once where the system asks for less motion. It is the
// column, which is as wide as the tab where the rise is turned off (settingsRises) as well.
//
// A rise is a pose, which has the processor paint the sections again where they are. With the processor drawing the window, a frame in
// which the sections rise alone costs 9.5 ms at 360 dp, over the 8 ms of the budget (docs/en/dev/design-system.md#motion), and 1.6 ms at
// rest; but a tab does not come in alone: it slides in as a whole from the side, as every tab does (tabShell), which costs 7 to 8 ms of
// each frame of its own with the sections rising and without them, so that the rise adds nothing to a frame of it.
func settingsSection(k kit.Ctx, in *kit.Arrivals, build func()) ui.Element { //nolint:unparam // It gives the column back, as kit.Arrivals.Section does.
	if !settingsRises {
		return kit.SectionColumn(build)
	}
	return in.Section(k, build)
}

// settingsSaid is what the computer says of a setting that a card shows, with whether it has said anything yet: the first thing that it
// says is the setting that the card is made to show, and no change of it.
type settingsSaid struct {
	text string
	said bool
}

// settingsChanged is when of a setting that the computer says: a change from a thing that it said to another.
func settingsChanged(now, before settingsSaid) bool { return before.said && now.said }
