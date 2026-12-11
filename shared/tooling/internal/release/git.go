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

package release

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Git is a checkout, read through the git command and the file system.
type Git struct {
	Dir string
}

// git runs git in the checkout, and returns its standard output.
func (g Git) git(args ...string) (string, error) {
	return g.run(nil, "", args...)
}

// run runs git in the checkout with more variables in its environment and with the standard input stdin, and returns its
// standard output.
func (g Git) run(env []string, stdin string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", g.Dir}, args...)...)
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, err := cmd.Output()
	return string(out), err
}

// TagExists reports whether the tag exists.
func (g Git) TagExists(tag string) (bool, error) {
	_, err := g.git("rev-parse", "-q", "--verify", "refs/tags/"+tag)
	if err == nil {
		return true, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil // rev-parse exits with 1 when the tag is not there
	}
	return false, err
}

// Tags lists the tags whose names start with v.
func (g Git) Tags() ([]string, error) {
	out, err := g.git("tag", "--list", "v*")
	if err != nil {
		return nil, err
	}
	return strings.Fields(out), nil
}

// ReadFile reads a file of the checkout, by its path from the root.
func (g Git) ReadFile(path string) (string, error) {
	data, err := os.ReadFile(filepath.Join(g.Dir, filepath.FromSlash(path)))
	return string(data), err
}

// Commit resolves a revision to the object name of its commit.
func (g Git) Commit(revision string) (string, error) {
	out, err := g.git("rev-parse", "--verify", "--end-of-options", revision+"^{commit}")
	if err != nil {
		return "", described(err)
	}
	return strings.TrimSpace(out), nil
}

// FirstParents lists a commit and its ancestors along the first parents, newest first, at most limit of them.
func (g Git) FirstParents(commit string, limit int) ([]string, error) {
	out, err := g.git("rev-list", "--first-parent", "--max-count="+strconv.Itoa(limit), commit)
	if err != nil {
		return nil, described(err)
	}
	return strings.Fields(out), nil
}

// Subject is the first line of the message of a commit.
func (g Git) Subject(commit string) (string, error) {
	out, err := g.git("log", "-1", "--format=%s", commit)
	if err != nil {
		return "", described(err)
	}
	return strings.TrimRight(out, "\n"), nil
}

// Changed lists the files that a commit changes against its first parent and that match one of the pathspecs, or all of
// them without a pathspec. A rename is the removal of the old file and the addition of the new one.
func (g Git) Changed(commit string, pathspecs []string) ([]string, error) {
	parents, err := g.git("rev-parse", commit+"^@")
	if err != nil {
		return nil, described(err)
	}
	args := []string{"diff", "--name-only", "-z", "--no-renames", commit + "^1", commit}
	if strings.TrimSpace(parents) == "" {
		// The first commit of the history adds all of its files.
		args = []string{"diff-tree", "--root", "-r", "--no-commit-id", "--name-only", "-z", "--no-renames", commit}
	}
	args = append(append(args, "--"), pathspecs...)
	out, err := g.git(args...)
	if err != nil {
		return nil, described(err)
	}
	return strings.FieldsFunc(out, func(r rune) bool { return r == 0 }), nil
}

// ReadFileAt reads a file as a commit has it, by its path from the root.
func (g Git) ReadFileAt(commit, path string) (string, error) {
	out, err := g.git("show", commit+":"+path)
	if err != nil {
		return "", described(err)
	}
	return out, nil
}

// Parents lists the parents of a commit, as object names.
func (g Git) Parents(commit string) ([]string, error) {
	out, err := g.git("rev-list", "--parents", "-n", "1", commit)
	if err != nil {
		return nil, described(err)
	}
	fields := strings.Fields(out) // The commit, and then its parents.
	if len(fields) == 0 {
		return nil, fmt.Errorf("git: no commit %s", commit)
	}
	return fields[1:], nil
}

// Message is the message of a commit, without the line breaks around it.
func (g Git) Message(commit string) (string, error) {
	out, err := g.git("show", "-s", "--format=%B", commit)
	if err != nil {
		return "", described(err)
	}
	return strings.TrimSpace(out), nil
}

// Tree resolves a revision to the object name of the tree that it has.
func (g Git) Tree(revision string) (string, error) {
	out, err := g.git("rev-parse", "--verify", "--end-of-options", revision+"^{tree}")
	if err != nil {
		return "", described(err)
	}
	return strings.TrimSpace(out), nil
}

// TreeWith returns the object name of the tree that a commit that is made on top of base has, when it changes the content of
// the files (by their paths from the root) and nothing else, as git add and git commit make it. The files keep the mode that
// they have in base, which has to have them. The blobs of the files are written to the object database, and no index or
// working tree of the checkout is touched.
func (g Git) TreeWith(base string, files map[string]string) (string, error) {
	scratch, err := os.MkdirTemp("", "git-index-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(scratch) }()
	env := []string{"GIT_INDEX_FILE=" + filepath.Join(scratch, "index")}
	if _, err := g.run(env, "", "read-tree", base); err != nil {
		return "", described(err)
	}
	for path, content := range files {
		listed, err := g.git("ls-tree", base, "--", path)
		if err != nil {
			return "", described(err)
		}
		mode, _, _ := strings.Cut(listed, " ")
		if mode == "" {
			return "", fmt.Errorf("%s has no file %s", short(base), path)
		}
		blob, err := g.run(env, content, "hash-object", "-w", "--no-filters", "--stdin")
		if err != nil {
			return "", described(err)
		}
		if _, err := g.run(env, "", "update-index", "--cacheinfo", mode+","+strings.TrimSpace(blob)+","+path); err != nil {
			return "", described(err)
		}
	}
	tree, err := g.run(env, "", "write-tree")
	if err != nil {
		return "", described(err)
	}
	return strings.TrimSpace(tree), nil
}

// DifferingFiles lists the files that two trees (or commits) do not have alike.
func (g Git) DifferingFiles(a, b string) ([]string, error) {
	out, err := g.git("diff", "--name-only", "-z", "--no-renames", a, b)
	if err != nil {
		return nil, described(err)
	}
	return strings.FieldsFunc(out, func(r rune) bool { return r == 0 }), nil
}

// described adds to an error of git what git said.
func described(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		return fmt.Errorf("git: %s", strings.TrimSpace(string(exit.Stderr)))
	}
	return fmt.Errorf("git: %w", err)
}
