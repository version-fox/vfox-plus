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

package vfox_test

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// deepestProjectFiles are project files of MaxProjectFile bytes that are full of
// items that each nest as deep as MaxProjectDepth lets them, one file for each way
// that a file nests: what a project file that someone made to be slow costs to read.
// [tools] is one level, the name of a tool another, each bracket one more, and each
// segment of a key or of the header of a table one.
func deepestProjectFiles() map[string]string {
	limit, rep := vfox.MaxProjectDepth, strings.Repeat
	tools := "[tools]\n"
	shapes := map[string]struct {
		head string
		item func(i int) string
	}{
		// An inline table is a bracket and the key of its pair.
		"inline tables": {tools, func(i int) string {
			return fmt.Sprintf("t%d = %s1%s\n", i, rep("{a=", (limit-2)/2), rep("}", (limit-2)/2))
		}},
		"arrays": {tools, func(i int) string { return fmt.Sprintf("t%d = %s%s\n", i, rep("[", limit-2), rep("]", limit-2)) }},
		// An array of inline tables is two brackets and a key.
		"arrays of inline tables": {tools, func(i int) string {
			return fmt.Sprintf("t%d = %s1%s\n", i, rep("[{a=", (limit-2)/3), rep("}]", (limit-2)/3))
		}},
		"keys":               {tools, func(i int) string { return fmt.Sprintf("k%d.%sa = 1\n", i, rep("a.", limit-3)) }},
		"keys of one prefix": {tools, func(i int) string { return fmt.Sprintf("%sk%d = 1\n", rep("a.", limit-2), i) }},
		"headers":            {"", func(i int) string { return fmt.Sprintf("[h%d.%sa]\n", i, rep("a.", limit-2)) }},
		"arrays of tables":   {"", func(int) string { return "[[" + rep("a.", limit-1) + "a]]\n" }},
	}
	files := make(map[string]string, len(shapes))
	for name, shape := range shapes {
		var b strings.Builder
		b.WriteString(shape.head)
		for i := 0; ; i++ {
			item := shape.item(i)
			// What is left after the items is a comment of at least one byte.
			if b.Len()+len(item) >= vfox.MaxProjectFile {
				break
			}
			b.WriteString(item)
		}
		b.WriteString("#" + rep("x", vfox.MaxProjectFile-b.Len()-1))
		files[name] = b.String()
	}
	return files
}

// The files of the benchmark are of the largest size that is read, and their items,
// which are alike but for a number, nest as deep as the limit lets them, and no
// deeper: one level more in the first is refused. (The benchmark reads the whole of
// each, and fails where one is refused.)
func TestTheDeepestProjectFilesAreAtTheLimit(t *testing.T) {
	for name, content := range deepestProjectFiles() {
		if len(content) != vfox.MaxProjectFile {
			t.Errorf("%s: %d bytes", name, len(content))
		}
		head, lines := "", strings.Split(content, "\n")
		if lines[0] == "[tools]" {
			head, lines = "[tools]\n", lines[1:]
		}
		if len(lines) < 1000 || !strings.HasPrefix(lines[len(lines)-1], "#") {
			t.Errorf("%s: %d lines, the last %.20q", name, len(lines), lines[len(lines)-1])
		}
		first := lines[0]
		// An array is no tool, which the parser says once it read the file.
		if _, err := vfox.ParseProjectFile(vfox.ProjectFile, []byte(head+first+"\n")); errors.Is(err, vfox.ErrProjectTooDeep) {
			t.Errorf("%s: %v", name, err)
		}
		// The first item, nested one level deeper.
		var deeper string
		switch {
		case strings.HasPrefix(first, "[["):
			deeper = "[[a." + first[2:]
		case strings.HasPrefix(first, "["):
			deeper = "[a." + first[1:]
		default:
			deeper = head + "a." + first
		}
		if _, err := vfox.ParseProjectFile(vfox.ProjectFile, []byte(deeper+"\n")); !errors.Is(err, vfox.ErrProjectTooDeep) {
			t.Errorf("%s: one level more is not refused: %v", name, err)
		}
	}
}

// BenchmarkReadingTheDeepestProjectFile reads each of the deepestProjectFiles:
// what MaxProjectDepth and MaxProjectFile let a project file cost, which the
// application pays at each reload of the projects, and vfox at each command in the
// folder of the project. "flat" is a file of the same size that does not nest, one
// tool on each line, to compare. Run it with
//
//	go test ./core/vfox -run '^$' -bench ReadingTheDeepestProjectFile
func BenchmarkReadingTheDeepestProjectFile(b *testing.B) {
	files := deepestProjectFiles()
	var flat strings.Builder
	flat.WriteString("[tools]\n")
	for i := 0; flat.Len() < vfox.MaxProjectFile-32; i++ {
		fmt.Fprintf(&flat, "t%d = \"1.0.0\"\n", i)
	}
	flat.WriteString("#" + strings.Repeat("x", vfox.MaxProjectFile-flat.Len()-1))
	files["flat"] = flat.String()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		content := []byte(files[name])
		b.Run(name, func(b *testing.B) {
			b.SetBytes(int64(len(content)))
			for b.Loop() {
				if _, err := vfox.ParseProjectFile(vfox.ProjectFile, content); errors.Is(err, vfox.ErrProjectTooDeep) {
					b.Fatal(err)
				}
			}
		})
	}
}
