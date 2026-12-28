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

package state_test

import (
	"reflect"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/state"
)

// The cases are those of the tests of namesApart in mygo/web/src/project-model.test.ts ("the names that tell the projects of a
// list apart"): the two interfaces tell the projects apart the same way, and a change of the one that the other does not follow
// fails here or there.
func TestTheNamesThatTellTheProjectsOfAListApart(t *testing.T) {
	for _, c := range []struct {
		name  string
		paths []string
		want  []string
	}{
		{"are the names of the projects, in their order, where no two have the same", []string{"/work/app", "/work/web", "/home/me/docs"}, []string{"app", "web", "docs"}},
		{"are none where there is no project", nil, []string{}},
		{"have the folder that holds each of two projects of one name after it", []string{"/home/a/app", "/home/b/app", "/home/a/web"}, []string{"app · a", "app · b", "web"}},
		{"have as many folders as it takes to make the names differ", []string{"/x/a/app", "/y/a/app", "/z/b/app"}, []string{"app · x/a", "app · y/a", "app · z/b"}},
		// The first folder tells these apart already, so that the second is not said.
		{"have no more folders than it takes", []string{"/home/a/app", "/home/b/app", "/srv/c/app"}, []string{"app · a", "app · b", "app · c"}},
		{"have a project that no folder holds as it is, where the folder of the other is enough to tell them apart", []string{"/app", "/a/app"}, []string{"app", "app · a"}},
		{"have the whole of the folders where none fewer tell the projects apart, as the drives of a computer with Windows do", []string{`C:\work\app`, `D:\work\app`}, []string{"app · C:/work", "app · D:/work"}},
		// One path that ends the other's: the longer is the one with more folders.
		{"have the folders of the longer of two paths that end alike", []string{"/a/app", "/x/a/app"}, []string{"app · a", "app · x/a"}},
		// The same folder written twice is told apart by nothing, and says all of its folders as the names of two that are not told
		// apart by fewer do, so that it is not left bare as a project that has its name to itself.
		{"have all the folders where nothing tells the projects apart", []string{"/home/a/app", "/home/a/app/"}, []string{"app · home/a", "app · home/a"}},
		{"tell each set of projects of one name apart on its own", []string{"/p/a/app", "/p/b/app", "/q/a/web", "/q/b/web", "/q/docs"}, []string{"app · a", "app · b", "web · a", "web · b", "docs"}},
		{"ignore a separator at the end of a folder", []string{"/home/a/app/", "/home/b/app/"}, []string{"app · a", "app · b"}},
		// What a computer with Windows writes: either separator, a run of them, and the folder of a share.
		{"take either separator of a path of Windows, and a run of them for one", []string{`C:\work\app`, `D:/work\\app`, `\\server\work\app`}, []string{"app · C:/work", "app · D:/work", "app · server/work"}},
		// A project that is alone with its name says no folder, whatever the others are called.
		{"are the bare name of a project that has it to itself", []string{"/home/a/app", "/home/b/web"}, []string{"app", "web"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := state.NamesApart(c.paths)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("%q: got %q, want %q", c.paths, got, c.want)
			}
		})
	}
}

// The name of a project that has it to itself is the one that ProjectRef says, which the pages show everywhere else: a menu that
// says another name for it would not be recognized.
func TestTheNameThatTellsAProjectApartIsItsNameWhereNoOtherHasIt(t *testing.T) {
	paths := []string{"/work/app", "/work/web/", `C:\work\docs`, "/", "relative"}
	got := state.NamesApart(paths)
	for i, path := range paths {
		if want := (state.ProjectRef{Path: path}).Name(); got[i] != want {
			t.Errorf("%q is called %q, and the project is called %q", path, got[i], want)
		}
	}
}

// The names follow the projects, not the order in which they are listed: two lists of the same folders give each the same name.
func TestTheNamesThatTellTheProjectsApartDoNotDependOnTheirOrder(t *testing.T) {
	forward := []string{"/home/a/app", "/home/b/app", "/x/a/web", "/y/a/web"}
	backward := []string{"/y/a/web", "/x/a/web", "/home/b/app", "/home/a/app"}
	named := map[string]string{}
	for i, name := range state.NamesApart(forward) {
		named[forward[i]] = name
	}
	for i, name := range state.NamesApart(backward) {
		if named[backward[i]] != name {
			t.Errorf("%q is called %q in one list and %q in the other", backward[i], named[backward[i]], name)
		}
	}
}
