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

// FolderName is the name of a folder of any system: the last element of its path, and the path itself where it has none.
func FolderName(path string) string {
	trimmed := strings.TrimRight(path, `/\`)
	if name := trimmed[strings.LastIndexAny(trimmed, `/\`)+1:]; name != "" {
		return name
	}
	return path
}

// NamesApart are the names that tell the projects in the folders apart, in the order of the folders: the name of each (see
// FolderName) and, for projects of one name (`~/a/app` and `~/b/app`), the folders that hold it after the name, as few of them
// as make the projects differ and all of them where no fewer do ("app · a", "app · x/a"). A list that shows the bare names of two such
// projects shows one twice, which a menu that asks the person to pick one of them must not do. It reads no folder: the paths are all
// that it knows. The web interface says the names the same way (namesApart of project-model.ts), and each keeps the cases of the other.
func NamesApart(paths []string) []string {
	names := make([]string, len(paths))
	named := map[string][]int{}
	for at, path := range paths {
		names[at] = FolderName(path)
		named[names[at]] = append(named[names[at]], at)
	}
	// The projects of one name are told apart among themselves, and those of another name are no concern of theirs.
	for _, same := range named {
		if len(same) < 2 {
			continue
		}
		holders := make([][]string, len(same))
		deepest := 0
		for one, at := range same {
			holders[one] = foldersHolding(paths[at])
			deepest = max(deepest, len(holders[one]))
		}
		for depth := 1; depth <= deepest; depth++ {
			tails := make([]string, len(same))
			distinct := map[string]struct{}{}
			for one, held := range holders {
				tails[one] = strings.Join(held[max(0, len(held)-depth):], "/")
				distinct[tails[one]] = struct{}{}
			}
			// The folders that are nearest are enough where they differ in each project; where no number of them does, all are said,
			// and the project that no folder holds says none.
			if depth < deepest && len(distinct) < len(tails) {
				continue
			}
			for one, at := range same {
				if tails[one] != "" {
					names[at] += " · " + tails[one]
				}
			}
			break
		}
	}
	return names
}

// foldersHolding are the folders that hold the folder at path, from the root: "/work/a/app" is held by "work" and "a". Either
// separator divides a path, as a computer with Windows takes both, and a run of them, or one at the end, divides nothing more.
func foldersHolding(path string) []string {
	parts := strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' })
	if len(parts) == 0 {
		return nil
	}
	return parts[:len(parts)-1]
}
