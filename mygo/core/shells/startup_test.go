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

package shells

import "testing"

func TestWhatIsAppended(t *testing.T) {
	for _, c := range []struct{ text, newline, want string }{
		{"", "\n", "# m\nline\n"},
		{"a", "\n", "\n\n# m\nline\n"},
		{"a\n", "\n", "\n# m\nline\n"},
		{"a\n\n", "\n", "# m\nline\n"},
		{"\n", "\n", "# m\nline\n"},
		{"a\r\n", "\r\n", "\r\n# m\r\nline\r\n"},
		{"a\r\n\r\n", "\r\n", "# m\r\nline\r\n"},
	} {
		if got := addition(c.text, c.newline, "# m", "line"); got != c.want {
			t.Errorf("addition(%q) = %q, want %q", c.text, got, c.want)
		}
	}
	windows, unix := Machine{OS: "windows"}, Machine{OS: "linux"}
	for _, c := range []struct {
		machine     Machine
		shell, text string
		want        string
	}{
		{windows, "pwsh", "", "\r\n"},
		{windows, "pwsh", "no newline", "\r\n"},
		{windows, "pwsh", "a\n", "\n"},
		{windows, "bash", "", "\n"},
		{windows, "bash", "a\r\n", "\r\n"},
		{unix, "pwsh", "", "\n"},
		{unix, "zsh", "a\n", "\n"},
	} {
		if got := c.machine.newline(c.shell, c.text); got != c.want {
			t.Errorf("newline(%s %s %q) = %q, want %q", c.machine.OS, c.shell, c.text, got, c.want)
		}
	}
}
