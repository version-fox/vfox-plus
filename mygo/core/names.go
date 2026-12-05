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
