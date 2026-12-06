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

import (
	"maps"
	"slices"
	"strings"
)

// HomeDirectory is the home folder of the user in the environment of a machine
// of goos, where vfox keeps its folders, as vfox finds it (os.UserHomeDir):
// %USERPROFILE% on Windows, whose HOME, which some programs set, is not the home
// of vfox, and $HOME elsewhere. It is empty where there is none. Windows takes
// the names of variables whatever their case (see Variable).
func HomeDirectory(goos string, environment map[string]string) string {
	if goos == "windows" {
		if home := strings.TrimSpace(Variable(goos, environment, "USERPROFILE")); home != "" {
			return home
		}
	}
	return strings.TrimSpace(Variable(goos, environment, "HOME"))
}

// Variable is the value of the variable called name in the environment of a
// machine whose operating system is goos, empty without one. Windows takes names
// whatever their case: it writes PATH as `Path`, and a program that a shell of
// MSYS starts, such as Git Bash, gets SystemRoot as `SYSTEMROOT`. Of several
// that differ in the case alone, the one that is called name counts, and else the
// first by name, not whichever the map gives first.
func Variable(goos string, environment map[string]string, name string) string {
	if value, ok := environment[name]; ok || goos != "windows" {
		return value
	}
	for _, key := range slices.Sorted(maps.Keys(environment)) {
		if strings.EqualFold(key, name) {
			return environment[key]
		}
	}
	return ""
}

// EnvironmentList is the environment of a process as os/exec takes it, `NAME=value`
// in the order of the names, the same one every time where a map has none. On
// Windows, which takes the names of variables whatever their case, it holds one
// variable of those that differ in the case alone, the first by name: os/exec
// keeps the last of those it is given, so that handing it both would leave which
// one counts to the order of the map. It is never nil, which would give the
// process the environment of the application.
func EnvironmentList(goos string, environment map[string]string) []string {
	list := make([]string, 0, len(environment))
	var seen map[string]bool
	if goos == "windows" {
		seen = make(map[string]bool, len(environment))
	}
	for _, key := range slices.Sorted(maps.Keys(environment)) {
		if seen != nil {
			upper := strings.ToUpper(key)
			if seen[upper] {
				continue
			}
			seen[upper] = true
		}
		list = append(list, key+"="+environment[key])
	}
	return list
}
