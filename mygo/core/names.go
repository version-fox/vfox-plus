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

package core

import "strings"

// IsPath reports whether name is more than one name in a folder: it holds a `/`
// or a `\`, or is `.` or `..`. vfox joins versions into the paths of its folders
// as they are and removes the folder of a version before it installs it
// (version-fox/vfox#899), so that a version such as `x/../../../../Documents`
// takes a folder of the user with it. The application hands no such name to vfox.
func IsPath(name string) bool {
	return name == "." || name == ".." || strings.ContainsAny(name, `/\`)
}

// MaxPluginName is the longest name of a plugin, in bytes.
const MaxPluginName = 64

// IsValidPluginName reports whether name may name a plugin, or the alias that a
// plugin is added as: a lower-case letter, then lower-case letters, digits, `_`
// and `-`, MaxPluginName bytes at most. It is the one rule of the application:
// the client of vfox, the profiles and their schema, and the folders of the
// plugins that are read all take it.
//
// vfox 1.1.0 takes more than it can store: it writes the name as a bare key into
// `.vfox.toml`, where a `+` makes the file unreadable and a `.` a table of its
// own, and looks a plugin up by its name in lower case, so that one with capitals
// is never found again (version-fox/vfox#883). A vfox after it refuses a name that
// is not a letter followed by letters, digits, `_` and `-`.
func IsValidPluginName(name string) bool {
	if name == "" || len(name) > MaxPluginName || name[0] < 'a' || name[0] > 'z' {
		return false
	}
	for i := 1; i < len(name); i++ {
		c := name[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '_' && c != '-' {
			return false
		}
	}
	return true
}
