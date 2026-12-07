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

// The line that activates vfox in PowerShell on Windows, in the characters that every
// way of reading the profile reads alike.

package shells

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Windows PowerShell 5.1 reads a profile that has no byte order mark in the code page of
// the system, not as UTF-8, and a line cannot make the file say which it is: it is added
// to the end of a file whose start is not the application's to change, and what the file
// is written in is the guess of whoever reads it. So the line that goes into the profile
// of a PowerShell on Windows has no character outside ASCII, which every encoding of a
// profile reads alike. Where the path of vfox has one, such as the folder of a user whose
// name is José or 李雷, the path is written as PowerShell is told to build it.

// userVariables are the variables that every session of a user of Windows has, whose
// values start the folders that the user keeps programs in. A path that starts with one
// of them says that start with the variable, which is how a person writes it.
var userVariables = []string{"LOCALAPPDATA", "APPDATA", "USERPROFILE"}

// isASCII reports whether text has no character outside ASCII.
func isASCII(text string) bool {
	for i := 0; i < len(text); i++ {
		if text[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// asciiPath is the PowerShell expression, in parentheses, whose value is the path of a
// program of Windows, written with characters of ASCII: the start that a variable of the
// user names is that variable, `($env:LOCALAPPDATA + '\Programs\vfox\vfox.exe')`, and each
// character that is left outside ASCII is its code, `('D:\' + [char]0x5DE5 + '\vfox.exe')`.
// The pieces are added to a string, since two characters would be added as numbers.
func (m Machine) asciiPath(executable string) string {
	var pieces []string
	rest := executable
	// The path as the machine writes it, to compare with the values of the variables, which
	// Windows writes with backslashes and in any case.
	normalized := strings.ReplaceAll(executable, "/", `\`)
	longest := 0
	for _, name := range userVariables {
		value := m.clean(m.variable(name))
		if len(value) <= longest || len(normalized) <= len(value) || normalized[len(value)] != '\\' || !m.sameName(normalized[:len(value)], value) {
			continue
		}
		longest = len(value)
		pieces, rest = []string{"$env:" + name}, executable[len(value):]
	}
	var literal strings.Builder
	flush := func() {
		if literal.Len() > 0 {
			pieces = append(pieces, "'"+literal.String()+"'")
			literal.Reset()
		}
	}
	for _, r := range rest {
		switch {
		case r == '\'':
			// A single quote, doubled, is one in a string between single quotes.
			literal.WriteString("''")
		case r < utf8.RuneSelf:
			literal.WriteRune(r)
		default:
			// A letter that takes two units of UTF-16 is two characters of .NET.
			flush()
			for _, unit := range utf16.Encode([]rune{r}) {
				pieces = append(pieces, fmt.Sprintf("[char]0x%04X", unit))
			}
		}
	}
	flush()
	if len(pieces) == 0 || strings.HasPrefix(pieces[0], "[char]") {
		pieces = slices.Insert(pieces, 0, "''")
	}
	return "(" + strings.Join(pieces, " + ") + ")"
}
