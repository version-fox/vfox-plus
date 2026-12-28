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

// The name that a reader hears of a row of the page of the notices is the name of the overview's row, with the time at its end: how
// bad a finding is, and every version that a project misses, which the line under the title shortens.

import (
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/i18n"
	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// rowNamed is the name of the row of the page that is titled title, as a reader hears it, and whether the page has such a row.
func (ta *testApp) rowNamed(title string) (string, bool) {
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleListItem && (n.Name == title || strings.HasPrefix(n.Name, title+", ")) {
			return n.Name, true
		}
	}
	return "", false
}

// newNoticeOf is the first notice that is new, of kind, and which has the versions that pick says it has.
func (ta *testApp) newNoticeOf(kind notice.Kind, pick func(notice.Notice) bool) notice.Notice {
	ta.t.Helper()
	for _, n := range ta.app.model().Notices.Snapshot().Notices {
		if n.Kind == kind && n.State == notice.StateNew && pick(n) {
			return n
		}
	}
	ta.t.Fatalf("no new notice of kind %v that pick takes", kind)
	return notice.Notice{}
}

// sixMissing is a project that misses six versions: the line under its title names three of them and counts the rest.
func sixMissing() notice.Notice {
	return notice.Notice{Kind: notice.KindProject, Name: "manytools", Missing: []notice.Missing{
		{Sdk: "golang", Required: "1.1.0"}, {Sdk: "gradle", Required: "1.0.0"}, {Sdk: "java", Required: "17"},
		{Sdk: "nodejs", Required: "20"}, {Sdk: "maven", Required: "3.9.16"}, {Sdk: "python", Required: "3.12"},
	}}
}

func TestTheRowOfAFindingOnThePageOfTheNoticesSaysHowBadItIs(t *testing.T) {
	ta := officialNoticesApp(t, 1280)
	ta.threeGroups()
	ta.button("All notices")
	n := ta.newNoticeOf(notice.KindFinding, func(notice.Notice) bool { return true })
	title := pages.Title(ta.app.T, n)
	name, ok := ta.rowNamed(title)
	if !ok {
		t.Fatalf("no row titled %q on the page (%q)", title, ta.texts())
	}
	if want := pages.SeverityLabel(ta.app.T, n.Severity); !strings.Contains(name, ", "+want) {
		t.Errorf("the row of %q is named %q, which does not say that it is %q", title, name, want)
	}
}

func TestTheNameOfAProjectNamesEveryVersionItMisses(t *testing.T) {
	ta := officialNoticesApp(t, 1280)
	n := sixMissing()
	want := pages.Title(ta.app.T, n) + ", golang 1.1.0, gradle 1.0.0, java 17, nodejs 20, maven 3.9.16, python 3.12"
	if got := ta.app.noticeName(n); got != want {
		t.Errorf("the name of the project is %q, want every version it misses, joined by the list separator: %q", got, want)
	}
}

func TestTheNameOfAProjectSpeaksChineseVersionsAreSeparatedByAComma(t *testing.T) {
	ta := officialNoticesApp(t, 1280)
	ta.updateSettings(func(s *settings.AppSettings) { s.Language = settings.LanguageSimplifiedChinese })
	ta.settle()
	catalogue, err := readCatalogue(i18n.SimplifiedChinese)
	if err != nil {
		t.Fatal(err)
	}
	zh := i18n.NewLocalizations(i18n.SimplifiedChinese, catalogue, ta.app.english)
	text := func(key string, pairs ...any) string { return zh.T(key, i18n.Arguments(pairs...)) }
	n := sixMissing()
	want := pages.Title(text, n) + ", golang 1.1.0、gradle 1.0.0、java 17、nodejs 20、maven 3.9.16、python 3.12"
	if got := ta.app.noticeName(n); got != want {
		t.Errorf("the name of the project is %q, want the versions joined by 、: %q", got, want)
	}
}
