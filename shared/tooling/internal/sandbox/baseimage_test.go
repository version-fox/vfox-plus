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

package sandbox

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// repositoryRoot is the root of the repository, from the directory of this package.
var repositoryRoot = filepath.Join("..", "..", "..", "..")

// appendLine adds a line to a file of the repository of a test.
func appendLine(t *testing.T, path, line string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(content, []byte(line+"\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The base image is tagged by what it is made of, so that a maintainer who changes it and runs the sandbox gets an image
// that has the change: its Dockerfile, which names what it downloads with the checksum, and what the Dockerfile copies, which is
// nothing now. It copied a script of the repository before (download-release-asset.sh), and the tag followed that script too;
// before that, the tag was that of the Dockerfile and of the Go files of the tooling alone, and the sandbox went on with an image
// that had the old script.
func TestTheTagOfTheBaseImageFollowsWhatItIsMadeOf(t *testing.T) {
	s := fakeRepo(t)
	asCheckedIn, err := s.baseImage()
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := s.baseImage(); again != asCheckedIn {
		t.Fatalf("the tag of an image that did not change is %q, then %q", asCheckedIn, again)
	}
	implAsCheckedIn, _ := s.implImage()

	// What the image neither copies nor runs does not rebuild it.
	appendLine(t, filepath.Join(s.repo, "shared", "scripts", "test-mygo.sh"), "echo a line more")
	if other, _ := s.baseImage(); other != asCheckedIn {
		t.Errorf("a script that the image does not copy changes the tag: %s, then %s", asCheckedIn, other)
	}

	// The Dockerfile counts, and with it what it downloads.
	appendLine(t, filepath.Join(s.repo, "shared", "sandbox", "base.Dockerfile"), "# touched")
	touched, err := s.baseImage()
	if err != nil {
		t.Fatal(err)
	}
	if touched == asCheckedIn {
		t.Errorf("a changed Dockerfile leaves the tag as it was: %s", touched)
	}
	// The image of the implementation is built on the base image, and follows it.
	if impl, _ := s.implImage(); impl == implAsCheckedIn {
		t.Errorf("the image of the implementation is not rebuilt when the base image changes: %s", impl)
	}
}

// copyInstruction is a COPY or an ADD of a Dockerfile, with what follows it.
var copyInstruction = regexp.MustCompile(`(?mi)^[ \t]*(?:COPY|ADD)\b(.*)$`)

// The list of the files that the tag follows has to name every file that the Dockerfile copies, and no file
// that is not there: a COPY that is added to the Dockerfile and not to the list is the fault of the script,
// again, for the next file. The forms that this test reads are `COPY [--option] <source> <destination>`, and
// `ADD --checksum=sha256:<hash> https://<address> <destination>`, whose download the text of the Dockerfile
// names; another form fails it, so that whoever writes one reads the list.
func TestTheTagOfTheBaseImageFollowsEveryFileThatItsDockerfileCopies(t *testing.T) {
	dockerfile, err := os.ReadFile(filepath.Join(repositoryRoot, "shared", "sandbox", "base.Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	// The context of the build is shared/, which is where the sources are.
	copied := []string{"shared/sandbox/base.Dockerfile"}
	instructions := 0
	for _, match := range copyInstruction.FindAllStringSubmatch(string(dockerfile), -1) {
		instructions++
		var words []string
		for _, word := range strings.Fields(match[1]) {
			if !strings.HasPrefix(word, "--") {
				words = append(words, word)
			}
		}
		source := ""
		if len(words) == 2 {
			source = words[0]
		}
		// An ADD of an address with its checksum is in the text of the Dockerfile, which the tag follows.
		if strings.HasPrefix(source, "https://") && strings.Contains(match[1], "--checksum=sha256:") {
			continue
		}
		if source == "" || strings.ContainsAny(source, "*?[<$\"{") || strings.Contains(match[1], "--from") {
			t.Errorf("%q is a form of COPY that this test does not read: make it read it, and name what it copies in baseImageFiles", strings.TrimSpace(match[0]))
			continue
		}
		copied = append(copied, "shared/"+strings.TrimPrefix(source, "./"))
	}
	if instructions == 0 {
		t.Fatalf("the Dockerfile of the base image has no COPY and no ADD, and baseImageFiles names %v: has it changed so that this test reads nothing?", baseImageFiles)
	}
	for _, name := range copied {
		if !slices.Contains(baseImageFiles, name) {
			t.Errorf("the base image is made of %s, which its tag does not follow: add it to baseImageFiles", name)
		}
	}
	for _, name := range baseImageFiles {
		if !slices.Contains(copied, name) {
			t.Errorf("baseImageFiles names %s, which the Dockerfile of the base image does not copy", name)
		}
		if _, err := os.Stat(filepath.Join(repositoryRoot, filepath.FromSlash(name))); err != nil {
			t.Errorf("baseImageFiles names %s: %v", name, err)
		}
	}
}
