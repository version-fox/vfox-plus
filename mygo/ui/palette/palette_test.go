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

package palette

import (
	"slices"
	"testing"
)

// The words of a query name an action, a thing and a version, in English or in Chinese.
func TestParseReadsWhatTheWordsAskFor(t *testing.T) {
	for query, want := range map[string]Intent{
		"":                   {},
		"node 24":            {Subject: "node", Version: "24"},
		"node@24":            {Subject: "node", Version: "24"},
		"java v21":           {Subject: "java", Version: "v21"},
		"install java 21":    {Verb: VerbInstall, Subject: "java", Version: "21"},
		"Use go":             {Verb: VerbUse, Subject: "go"},
		"switch nodejs 22":   {Verb: VerbUse, Subject: "nodejs", Version: "22"},
		"打开 api":             {Verb: VerbOpen, Subject: "api"},
		"安装node 24":          {Verb: VerbInstall, Subject: "node", Version: "24"},
		"add plugin zig":     {Verb: VerbAdd, Subject: "zig"},
		"open my web app":    {Verb: VerbOpen, Subject: "my web app"},
		"install":            {Subject: "install"},
		"go 1.24":            {Subject: "go", Version: "1.24"},
		"java 21-tem":        {Subject: "java", Version: "21-tem"},
		"maven@":             {Subject: "maven"},
		"flutter 3.47.7-x64": {Subject: "flutter", Version: "3.47.7-x64"},
	} {
		if got := Parse(query); got != want {
			t.Errorf("Parse(%q) = %+v, want %+v", query, got, want)
		}
	}
}

// A name is found by itself, by the short name that people give it, or by how it starts.
func TestMatchNamesFindsAnSDKByItsShortName(t *testing.T) {
	names := []string{"gradle", "golang", "nodejs", "java", "groovy"}
	for subject, want := range map[string][]string{
		"node":   {"nodejs"},
		"go":     {"golang"},
		"JDK":    {"java"},
		"gr":     {"gradle", "groovy"},
		"nodejs": {"nodejs"},
		"ruby":   nil,
		"":       nil,
	} {
		if got := MatchNames(subject, names); !slices.Equal(got, want) {
			t.Errorf("MatchNames(%q) = %q, want %q", subject, got, want)
		}
	}
}

// A number of a version names the versions whose numbers start with it.
func TestMatchVersionsFollowsTheNumbers(t *testing.T) {
	versions := []string{"24.11.1", "22.21.0", "2.4.0", "21.0.8-tem", "21.0.8-zulu"}
	for part, want := range map[string]struct {
		versions []string
		held     bool
	}{
		"":     {versions, false},
		"2":    {[]string{"2.4.0"}, false},
		"22":   {[]string{"22.21.0"}, false},
		"v21":  {[]string{"21.0.8-tem", "21.0.8-zulu"}, false},
		"tem":  {[]string{"21.0.8-tem"}, true},
		"99":   {nil, false},
		"2.4":  {[]string{"2.4.0"}, false},
		"24.1": {[]string{"24.11.1"}, true},
		// A part that a version only holds, as 18 does 20.18.1, names it too, after what installs it.
		"18": {nil, false},
		"11": {[]string{"24.11.1"}, true},
	} {
		if got, held := MatchVersions(part, versions); !slices.Equal(got, want.versions) || held != want.held {
			t.Errorf("MatchVersions(%q) = %q (held %v), want %q (held %v)", part, got, held, want.versions, want.held)
		}
	}
}

// The entries that answer are listed by group, the best first, within the limit of their group; what the words ask for
// is listed whatever its title says.
func TestFilterOrdersTheEntriesThatAnswer(t *testing.T) {
	entries := []Entry{
		{ID: "refresh", Group: GroupCommands, Title: "Refresh"},
		{ID: "health", Group: GroupCommands, Title: "Check health", Words: []string{"检查健康"}},
		{ID: "settings", Group: GroupCommands, Title: "Go to Settings"},
		{ID: "node", Group: GroupSdks, Title: "Open nodejs", Words: []string{"node"}},
		{ID: "asked", Group: GroupAsked, Title: "Use nodejs 24.11.1"},
		{ID: "gradle", Group: GroupSdks, Title: "Open gradle"},
	}
	ids := func(entries []Entry) []string {
		var ids []string
		for _, entry := range entries {
			ids = append(ids, entry.ID)
		}
		return ids
	}
	for query, want := range map[string][]string{
		"":       {"asked", "refresh", "health", "settings", "node", "gradle"},
		"health": {"asked", "health"},
		"健康":     {"asked", "health"},
		"set":    {"asked", "settings"},
		"open g": {"asked", "gradle"},
		"go to":  {"asked", "settings"},
		"zzz":    {"asked"},
	} {
		if got := ids(Filter(query, entries, nil)); !slices.Equal(got, want) {
			t.Errorf("Filter(%q) = %q, want %q", query, got, want)
		}
	}
	if got := ids(Filter("", entries, map[Group]int{GroupCommands: 1, GroupSdks: 0})); !slices.Equal(got, []string{"asked", "refresh"}) {
		t.Errorf("the limits give %q", got)
	}
}
