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

	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
)

func TestTheLinesThatCannotBeReadAreNamed(t *testing.T) {
	tasksInEnglish(t)
	if got, want := settingsInvalidLines([]int{2}), "Line 2 is not KEY=VALUE."; got != want {
		t.Errorf("one line: %q, want %q", got, want)
	}
	if got, want := settingsInvalidLines([]int{1, 3}), "Lines 1, 3 are not KEY=VALUE."; got != want {
		t.Errorf("two lines: %q, want %q", got, want)
	}
	i18n.SetLanguage(i18n.Chinese)
	if got, want := settingsInvalidLines([]int{1, 3}), "第 1、3 行不是 KEY=VALUE 格式。"; got != want {
		t.Errorf("in Chinese: %q, want %q", got, want)
	}
}

func TestThePortIsAWholeNumberInTheRange(t *testing.T) {
	cases := []struct {
		text string
		want int
		ok   bool
	}{
		{"1024", 1024, true},
		{"65535", 65535, true},
		{" 8080 ", 8080, true},
		{"1023", 0, false},
		{"65536", 0, false},
		{"0", 0, false},
		{"-1", 0, false},
		{"80a", 0, false},
		{"", 0, false},
		{"1.5", 0, false},
	}
	for _, tc := range cases {
		got, ok := settingsParsePort(tc.text)
		if got != tc.want || ok != tc.ok {
			t.Errorf("settingsParsePort(%q) = (%d, %t), want (%d, %t)", tc.text, got, ok, tc.want, tc.ok)
		}
	}
}
