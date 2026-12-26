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
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// A version that a project file names and that is not in effect there, such as `22`, is used by the plan of it: the preview says that
// it is used, and not that it changes into itself. One that is in effect already is said to be so.
func TestThePlanPreviewSaysThatAVersionThatIsNotInEffectIsUsed(t *testing.T) {
	for _, c := range []struct {
		language settings.LanguagePreference
		used     string
		already  string
		unwanted string
	}{
		{settings.LanguageEnglish, "nodejs in my-app: use 22", "maven in my-app: already 3.9.16", "nodejs in my-app: 22 → 22"},
		{settings.LanguageSimplifiedChinese, "nodejs 在 my-app 中：使用 22", "maven 在 my-app 中：已是 3.9.16", "nodejs 在 my-app 中：22 → 22"},
	} {
		t.Run(string(c.language), func(t *testing.T) {
			ta := newTestApp(t, projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
			ta.start()
			ta.button("Projects")
			ta.addProject(projectFolder(t, "[tools]\nnodejs = \"22\"\nmaven = \"3.9.16\"\n"))
			ta.inLanguage(c.language)
			ta.app.askPlan(ta.app.model())
			ta.settle()
			field, _ := ta.find(kit.RoleTextField, ta.app.T("planEntries"))
			ta.fill(field, "nodejs@22 maven@3.9.16", false)
			ta.click(kit.RoleButton, ta.app.T("planUseNowhere"))
			ta.click(kit.RoleMenuItem, ta.app.T("planUseProject", "name", "my-app"))
			ta.button(ta.app.T("planPreview"))
			ta.until("the preview", func() bool { return ta.text(c.already) })
			ta.mustText(c.used)
			if ta.text(c.unwanted) {
				t.Errorf("the preview says %q", c.unwanted)
			}
		})
	}
}
