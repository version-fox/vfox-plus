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

package testsupport

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// PlayProjectUse has the runner do in the folder of a project what vfox does there, which is to write the project file before
// it ends: `use --project sdk@<name>` writes the version that versions says the name stands for, with `unlink = true` where it has
// `--unlink`, and `unuse --project sdk` takes sdk out of the file, which stays even where nothing is left in it. A folder without
// a project file has its .tool-versions made into a .vfox.toml first, as vfox does, and keeps the .tool-versions, which vfox
// reads no more. A project file that cannot be parsed stays as it is.
func (r *FakeProcessRunner) PlayProjectUse(sdk string, versions map[string]string) *FakeProcessRunner {
	for name, written := range versions {
		r.OnDirectory("use --project "+sdk+"@"+name, func(folder string) core.ProcessOutput {
			return writeProjectTool(folder, sdk, written, false)
		})
		r.OnDirectory("use --project --unlink "+sdk+"@"+name, func(folder string) core.ProcessOutput {
			return writeProjectTool(folder, sdk, written, true)
		})
	}
	return r.OnDirectory("unuse --project "+sdk, func(folder string) core.ProcessOutput {
		return writeProjectTool(folder, sdk, "", false)
	})
}

// PlayProjectCurrent has `vfox current` answer current, what vfox says outside of any project, and in a folder that has a
// .vfox.toml, what that asks for where it is installed (see ProjectCurrent), as vfox does.
func (r *FakeProcessRunner) PlayProjectCurrent(current string, installed []vfox.SdkVersions) *FakeProcessRunner {
	return r.OnDirectory("current", func(folder string) core.ProcessOutput {
		out := core.ProcessOutput{Stdout: current}
		if folder == "" {
			return out
		}
		content, err := os.ReadFile(filepath.Join(folder, vfox.ProjectFile)) //nolint:gosec // A folder of a test.
		if err != nil {
			return out
		}
		if requirements, err := vfox.ParseProjectFile(vfox.ProjectFile, content); err == nil {
			out.Stdout = ProjectCurrent(current, installed, requirements)
		}
		return out
	})
}

// writeProjectTool writes the project file of folder as vfox does once it has set version for sdk, without a symlink where
// unlink is set, or, where version is empty, taken sdk out of it.
func writeProjectTool(folder, sdk, version string, unlink bool) core.ProcessOutput {
	failed := func(err error) core.ProcessOutput { return core.ProcessOutput{ExitCode: 1, Stderr: err.Error()} }
	var file string
	var tools []vfox.Requirement
	for _, name := range vfox.ProjectFiles {
		content, err := os.ReadFile(filepath.Join(folder, name)) //nolint:gosec // A folder of a test.
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return failed(err)
		}
		if tools, err = vfox.ParseProjectFile(name, content); err != nil {
			return core.ProcessOutput{}
		}
		file = name
		break
	}
	if file == "" {
		file = vfox.ProjectFile
		content, err := os.ReadFile(filepath.Join(folder, ".tool-versions")) //nolint:gosec // A folder of a test.
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return failed(err)
		}
		tools = vfox.ParseToolVersions(content)
	}
	index := slices.IndexFunc(tools, func(tool vfox.Requirement) bool { return strings.EqualFold(tool.Sdk, sdk) })
	switch {
	case version == "" && index >= 0:
		tools = slices.Delete(tools, index, index+1)
	case version != "" && index >= 0:
		// As vfox sets a version: the entry is the version and the option of the use, without the attributes that it had.
		tools[index] = vfox.Requirement{Sdk: tools[index].Sdk, Version: version, Unlink: unlink}
	case version != "":
		tools = append(tools, vfox.Requirement{Sdk: sdk, Version: version, Unlink: unlink})
	}
	var out strings.Builder
	out.WriteString("[tools]\n")
	for _, tool := range tools {
		value := strconv.Quote(tool.Version)
		if tool.Unlink {
			value = "{ version = " + value + ", unlink = true }"
		}
		out.WriteString(tool.Sdk + " = " + value + "\n")
	}
	if err := os.WriteFile(filepath.Join(folder, file), []byte(out.String()), 0o600); err != nil {
		return failed(err)
	}
	return core.ProcessOutput{}
}
