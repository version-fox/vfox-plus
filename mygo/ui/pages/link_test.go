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

package pages_test

import (
	"slices"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/i18n"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// A batch of links adds each plugin that is not added once, in the order of the picks, and says in both languages what it
// does: the plugins that it adds first and a line for each link, under the name that the computer proposes, else the version
// that the install has, else `system`.
func TestABatchOfLinksSaysWhatItDoes(t *testing.T) {
	picks := []pages.LinkPick{
		{Plugin: "java", Added: true, Name: "17-system", Version: "17", Path: "/usr/lib/jvm/17"},
		{Plugin: "python", Added: false, Version: "3.13", Path: "/usr/bin"},
		{Plugin: "maven", Added: false, Path: "/opt/maven"},
		{Plugin: "python", Added: false, Name: "3.12-system", Path: "/opt/python"},
	}
	plan := pages.PlanLinks(picks)
	if want := []string{"python", "maven"}; !slices.Equal(plan.Adding, want) {
		t.Errorf("adds %q, want %q", plan.Adding, want)
	}
	wantLines := []string{
		"java@17-system ← /usr/lib/jvm/17", "python@3.13 ← /usr/bin", "maven@system ← /opt/maven", "python@3.12-system ← /opt/python",
	}
	if got := plan.Lines(); !slices.Equal(got, wantLines) {
		t.Errorf("lines %q, want %q", got, wantLines)
	}
	en, zh := textIn(t, i18n.English), textIn(t, i18n.SimplifiedChinese)
	if got := plan.Title(en); got != "Link 4 SDKs?" {
		t.Errorf("%q", got)
	}
	if got := plan.Title(zh); got != "链接 4 个 SDK？" {
		t.Errorf("%q", got)
	}
	wantBody := "vfox links each as a version of its plugin; their files stay where they are. vfox+ adds these plugins first: python, maven.\n\n" +
		"java@17-system ← /usr/lib/jvm/17\npython@3.13 ← /usr/bin\nmaven@system ← /opt/maven\npython@3.12-system ← /opt/python"
	if got := plan.Body(en); got != wantBody {
		t.Errorf("body %q, want %q", got, wantBody)
	}
	if got := plan.Adds(zh); got != "vfox+ 会先添加这些插件：python、maven。" {
		t.Errorf("%q", got)
	}
}

// A batch of plugins that are all added has nothing to add first, and says nothing of it; the plan keeps its own copy of the picks.
func TestABatchOfLinksOfPluginsThatAreAddedAddsNothing(t *testing.T) {
	picks := []pages.LinkPick{{Plugin: "go", Added: true, Name: "1.27-system", Path: "/usr/local/go"}}
	plan := pages.PlanLinks(picks)
	picks[0].Path = "changed"
	en := textIn(t, i18n.English)
	if len(plan.Adding) != 0 || plan.Adds(en) != "" {
		t.Errorf("%+v", plan)
	}
	if got, want := plan.Body(en), "vfox links each as a version of its plugin; their files stay where they are.\n\ngo@1.27-system ← /usr/local/go"; got != want {
		t.Errorf("body %q, want %q", got, want)
	}
	if got := pages.PlanLinks(nil); len(got.Lines()) != 0 || got.Title(en) != "Link 0 SDKs?" {
		t.Errorf("%+v", got)
	}
}
