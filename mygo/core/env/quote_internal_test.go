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

package env

import "testing"

// A quote inside a Windows argument is escaped, so that the command that is shown to copy reads the same word.
func TestAQuoteInAWindowsWordIsEscaped(t *testing.T) {
	for word, want := range map[string]string{
		`a "b" c`: `"a \"b\" c"`,
		`x\"y`:    `"x\\\"y"`,
		`dir a\`:  `"dir a\\"`,
	} {
		if got := terminalWord("windows", word); got != want {
			t.Errorf("terminalWord(%q) = %s, want %s", word, got, want)
		}
	}
}
