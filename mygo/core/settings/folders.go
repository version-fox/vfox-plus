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

// The folders of the projects, as the settings name them: absolute, and without what does not matter in them.

package settings

import (
	"errors"
	"path"
	"path/filepath"
	"strings"
)

// ErrNotAbsolute reports that a folder is not named by an absolute path.
var ErrNotAbsolute = errors.New("a project folder needs an absolute path")

// CleanFolder is folder, an absolute path of a machine of goos, without what does not matter in it: the spaces around it, a
// separator at its end, a dot, a doubled separator and a ".." that a name before it cancels. A path that is not absolute is
// ErrNotAbsolute: a project is a folder that is the same one wherever the application is asked about it. It is the check that
// adding a project makes, and the one that an import of the settings makes of the folders of a file, so that a folder that an
// import brings in is the folder that adding the project would have made.
func CleanFolder(goos, folder string) (string, error) {
	folder = strings.TrimSpace(folder)
	if goos == "windows" {
		// The drive of a path of Windows is no volume to the filepath of another system, where the application runs for a
		// distribution.
		drive := len(folder) > 2 && folder[1] == ':'
		if filepath.VolumeName(folder) == "" && !strings.HasPrefix(folder, `\\`) && !drive {
			return "", ErrNotAbsolute
		}
		return filepath.Clean(folder), nil
	}
	if !strings.HasPrefix(folder, "/") {
		return "", ErrNotAbsolute
	}
	return path.Clean(folder), nil
}

// windowsStyle reports whether folder is written as a path of Windows: with a drive and a separator after it (C:\work, C:/work),
// or as a path of the network (\\server\share).
func windowsStyle(folder string) bool {
	folder = strings.TrimSpace(folder)
	if strings.HasPrefix(folder, `\\`) {
		return true
	}
	if len(folder) < 3 || folder[1] != ':' || folder[2] != '\\' && folder[2] != '/' {
		return false
	}
	letter := folder[0] | 0x20
	return letter >= 'a' && letter <= 'z'
}

// cleanFolderOfItsStyle is CleanFolder for a folder of a file, which was written on the machine of someone else, whose system
// is not known: it is cleaned as a path of the system that it is written for, and is none where it is no absolute path of any.
func cleanFolderOfItsStyle(folder string) (string, bool) {
	goos := "linux"
	if windowsStyle(folder) {
		goos = "windows"
	}
	cleaned, err := CleanFolder(goos, folder)
	return cleaned, err == nil
}
