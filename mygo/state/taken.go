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

package state

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// TakenValue is the value and project link option that an undoable command
// takes away.
type TakenValue struct {
	Version string
	Unlink  bool
}

// TakenBy reads the value that command takes away from where it writes: the
// current global version of a plugin before a global unuse, the version that an
// alias stands for before it is unset, and the version that the project file
// asks for before a tool is taken out of a project. The queue calls it with its
// locks held, just before vfox starts, so that an Undo writes back what the
// command actually took even where a terminal changed it before a client last
// read it. Other commands take nothing and make no read at all.
//
// It answers an empty value where nothing is there; an error is returned only
// where what is there cannot be read. New clients then decline to undo rather
// than risk restoring a stale value; older clients ignore this information.
func (m *EnvModel) TakenBy(ctx context.Context, command vfox.VfoxCommand) (TakenValue, error) {
	cli := m.Cli.WithContext(ctx)
	switch command.Operation {
	case vfox.OperationUnuse:
		if command.WorkingDirectory == "" {
			installed, err := cli.InstalledSdks()
			if err != nil {
				return TakenValue{}, err
			}
			for _, one := range installed {
				if strings.EqualFold(one.Name, command.Sdk) {
					return TakenValue{Version: one.Current}, nil
				}
			}
			return TakenValue{}, nil
		}
		files, _, err := m.Vfox.Machine()
		if err != nil {
			return TakenValue{}, err
		}
		return takenInProject(files, command.WorkingDirectory, command.Sdk)
	case vfox.OperationUse:
		// A use in a project replaces what its project file asks for (see readsBeforeStart). A global one is read around it.
		if command.WorkingDirectory == "" {
			return TakenValue{}, nil
		}
		files, _, err := m.Vfox.Machine()
		if err != nil {
			return TakenValue{}, err
		}
		return takenInProjectOf(files, command.WorkingDirectory, command.Sdk, true)
	case vfox.OperationAliasUnset:
		aliases, err := cli.Aliases(command.Sdk)
		if err != nil {
			return TakenValue{}, err
		}
		for _, one := range aliases {
			if one.Sdk == command.Sdk && one.Alias == command.Alias() {
				_, version, _ := strings.Cut(one.Target, "@")
				return TakenValue{Version: version}, nil
			}
		}
	}
	return TakenValue{}, nil
}

// WrittenBy reads what command, a use in a project, left there: the version that the project file asks for of the plugin,
// which vfox wrote (see VfoxTask.Wrote). The queue calls it with its locks held, once vfox succeeded.
func (m *EnvModel) WrittenBy(_ context.Context, command vfox.VfoxCommand) (TakenValue, error) {
	files, _, err := m.Vfox.Machine()
	if err != nil {
		return TakenValue{}, err
	}
	return takenInProjectOf(files, command.WorkingDirectory, command.Sdk, false)
}

// takenInProjectOf is takenInProject where withToolVersions says so: a use in a project replaces what the folder asks for as
// the application reads it, which is its .tool-versions where it has no project file (see state/projects.go).
func takenInProjectOf(files core.Files, folder, sdk string, withToolVersions bool) (TakenValue, error) {
	taken, err := takenInProject(files, folder, sdk)
	if err != nil || taken.Version != "" || !withToolVersions || hasProjectFile(files, folder) {
		return taken, err
	}
	content, err := files.ReadFile(files.Join(folder, vfox.ToolVersionsFile), vfox.MaxProjectFile)
	if errors.Is(err, fs.ErrNotExist) {
		return TakenValue{}, nil
	}
	if err != nil {
		return TakenValue{}, err
	}
	for _, one := range vfox.ParseToolVersions(content) {
		if strings.EqualFold(one.Sdk, sdk) {
			return TakenValue{Version: one.Version}, nil
		}
	}
	return TakenValue{}, nil
}

// hasProjectFile reports whether folder has one of the project files that vfox reads before a .tool-versions.
func hasProjectFile(files core.Files, folder string) bool {
	for _, name := range vfox.ProjectFiles {
		if _, err := files.ReadFile(files.Join(folder, name), vfox.MaxProjectFile); !errors.Is(err, fs.ErrNotExist) {
			return true
		}
	}
	return false
}

// takenInProject reads the version of sdk that the project file of folder asks
// for, as vfox reads it, without a query: a version file that only vfox reads is
// not what a removal of a tool from the project file takes away.
func takenInProject(files core.Files, folder, sdk string) (TakenValue, error) {
	if !files.IsDir(folder) {
		return TakenValue{}, fmt.Errorf("%s: %w", folder, ErrNoDirectory)
	}
	for _, name := range vfox.ProjectFiles {
		content, err := files.ReadFile(files.Join(folder, name), vfox.MaxProjectFile)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return TakenValue{}, err
		}
		requirements, err := vfox.ParseProjectFile(name, content)
		if err != nil {
			return TakenValue{}, err
		}
		for _, one := range requirements {
			if strings.EqualFold(one.Sdk, sdk) {
				return TakenValue{Version: one.Version, Unlink: one.Unlink}, nil
			}
		}
		return TakenValue{}, nil
	}
	return TakenValue{}, nil
}
