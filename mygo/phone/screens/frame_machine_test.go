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

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport/frametime"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// frameMachine measures the machine that the budgets of the frames are held on (frametime.Measure, docs/en/dev/design-system.md#awake-on-touch),
// with a window of 1280 by 800 dp that holds nothing, which is painted as the tests of the pictures paint theirs (ui/picture/budget_test.go)
// and not at the size of a phone, so that the machine is the same one wherever it is measured. The tester is closed as the measure ends: a
// test measures the machine in each of its attempts, and the windows of all of them would not be freed before it ends.
func frameMachine(t testing.TB) frametime.Machine {
	t.Helper()
	env := kit.NewEnv(kit.NewTheme(settings.DefaultSeedColor, false, false, 1))
	env.Reg.CollectText = true
	tester := ui.NewTesterWith(func() {
		env.Window(func() {
			k := kit.Ctx{Env: env}
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), k.Background(k.Colors().Surface)).Children(func() {})
		})
	}, 1280, 800, ui.TesterOptions{Preferences: ui.Preferences{TextScale: 1}})
	defer tester.Close()
	tester.Frame()
	return frametime.Measure(t, tester.Frame, func() { tester.Image() })
}
