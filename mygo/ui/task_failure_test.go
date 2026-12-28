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
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// The failure of a task that an undo did not run is said in the language of the window, by its code. What vfox said stays for a
// failure without a code, and is the English of the code's words.
func TestTheFailureOfAnUndoThatIsNotRunIsSaidInTheLanguageOfTheWindow(t *testing.T) {
	ta := defaultApp(t)
	for _, c := range []struct {
		name     string
		language settings.LanguagePreference
		info     pages.TaskInfo
		said     string
	}{
		{"in use, English", settings.LanguageEnglish,
			pages.TaskInfo{Error: "not run: it is still in use", ErrorCode: "planUndoRunInUse"}, "not run: it is still in use"},
		{"in use, Chinese", settings.LanguageSimplifiedChinese,
			pages.TaskInfo{Error: "not run: it is still in use", ErrorCode: "planUndoRunInUse"}, "未运行：它还在被使用"},
		{"unread, Chinese", settings.LanguageSimplifiedChinese,
			pages.TaskInfo{Error: "not run: it could not be checked", ErrorCode: "planUndoRunUnread"}, "未运行：无法核对"},
		{"no code, Chinese", settings.LanguageSimplifiedChinese,
			pages.TaskInfo{Error: "vfox exited with code 4"}, "vfox exited with code 4"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ta.inLanguage(c.language)
			if got := c.info.Failure(ta.app.T); got != c.said {
				t.Errorf("%q, want %q", got, c.said)
			}
		})
	}
}
