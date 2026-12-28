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

// The export and the import of the settings (see docs/en/dev/remote-protocol.md#backup).

package pair

import (
	"encoding/json"
	"errors"
	"net/http"
	"sync"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// CodeNotExport means that the file is no export of the settings of vfox-plus, or one that this version cannot read.
const CodeNotExport = "notExport"

// CodeNothingToUndo means that no import was applied, or the settings changed since it.
const CodeNothingToUndo = "nothingToUndo"

// backupUndo is what takes the last import back: the settings as they were, and as the import made them.
type backupUndo struct {
	mu            sync.Mutex
	before, after *settings.AppSettings
}

// BackupDTO is what an import says it changes, and whether it did.
type BackupDTO struct {
	Differences []settings.Difference `json:"differences"`
	// Applied says that the settings were changed: the request asked for it.
	Applied bool `json:"applied"`
}

// serveBackup writes the portable settings (GET) and reads them (POST {bundle, apply}): without apply it only says what would
// change, and with it, changes it. The bundle is the file of an export, as an object or as a string. A device changes what a
// device may change by it, as it does by the routes of the settings, of the web interface and of the groups, and nothing that only
// the computer changes: the editor, the variables of vfox and the projects stay as they are (settings.ImportFromDevice), as the
// routes of a device refuse to change them.
func (s *Server) serveBackup(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	controller := s.workspace.Settings
	switch request.Method {
	case http.MethodGet:
		data, err := settings.Export(controller.Settings())
		if err != nil {
			writeTaskError(writer, &userError{err.Error()})
			return
		}
		writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		writer.Header().Set("Content-Disposition", `attachment; filename="vfox-plus-settings.json"`)
		_, _ = writer.Write(data)
	case http.MethodPost:
		if !s.requireSameOrigin(writer, request) {
			return
		}
		var req struct {
			Bundle json.RawMessage `json:"bundle"`
			Apply  bool            `json:"apply"`
		}
		if err := json.NewDecoder(request.Body).Decode(&req); err != nil || len(req.Bundle) == 0 {
			refuseBody(writer, err, CodeMissingFields, "A file of an export is required.")
			return
		}
		data := []byte(req.Bundle)
		var text string
		if json.Unmarshal(req.Bundle, &text) == nil {
			data = []byte(text)
		}
		if req.Apply {
			s.applyBackup(writer, controller, data)
			return
		}
		// A preview changes nothing, so the settings as they are now are all that it needs.
		before := controller.Settings()
		after, err := settings.ImportFromDevice(data, before)
		if err != nil {
			refuseImport(writer, err)
			return
		}
		writeJSON(writer, backupDTO(settings.Differences(before, after), false))
	default:
		refuseMethod(writer)
	}
}

// applyBackup applies the import of data. The settings are read, imported into and written by one change (Update), which the
// controller makes alone, on the settings as the changes before it left them, so that what another device changes meanwhile is
// neither written over nor missing from what the undo takes back. What a device may change is what it brings in, and the
// differences that it is told of are those of that result, so that none is one that was not made.
func (s *Server) applyBackup(writer http.ResponseWriter, controller *state.SettingsController, data []byte) {
	var (
		differences []settings.Difference
		failure     error
		applied     bool
	)
	controller.Update(func(current settings.AppSettings) settings.AppSettings {
		after, err := settings.ImportFromDevice(data, current)
		if err != nil {
			failure = err
			return current
		}
		differences = settings.Differences(current, after)
		if len(differences) == 0 {
			return current
		}
		// What takes the import back is kept with it, before anything is said of whether the settings could be saved: they are
		// used all the same, and the person may want them as they were.
		s.backup.mu.Lock()
		s.backup.before, s.backup.after = &current, &after
		s.backup.mu.Unlock()
		applied = true
		return after
	})
	if failure != nil {
		refuseImport(writer, failure)
		return
	}
	if applied && refuseUnsaved(writer, controller) {
		return
	}
	writeJSON(writer, backupDTO(differences, applied))
}

// refuseImport answers why a file could not be read.
func refuseImport(writer http.ResponseWriter, err error) {
	if errors.Is(err, settings.ErrNotExport) {
		refuse(writer, http.StatusBadRequest, CodeNotExport, err.Error())
		return
	}
	writeTaskError(writer, &userError{err.Error()})
}

// backupDTO is the answer for differences: a list, empty where there are none.
func backupDTO(differences []settings.Difference, applied bool) BackupDTO {
	if differences == nil {
		differences = []settings.Difference{}
	}
	return BackupDTO{Differences: differences, Applied: applied}
}

// serveBackupUndo takes the last import back (POST), unless the settings changed since it. Whether they did is looked at in the
// change that takes it back, which is made alone (see applyBackup), and not before it: a change that comes between the two
// would be written over.
func (s *Server) serveBackupUndo(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	if request.Method != http.MethodPost {
		refuseMethod(writer)
		return
	}
	if !s.requireSameOrigin(writer, request) {
		return
	}
	controller := s.workspace.Settings
	// The settings that the import made, and those that it replaced; nil where nothing is taken back.
	var made, replaced *settings.AppSettings
	controller.Update(func(current settings.AppSettings) settings.AppSettings {
		s.backup.mu.Lock()
		defer s.backup.mu.Unlock()
		before, after := s.backup.before, s.backup.after
		if before == nil || after == nil || !current.Equal(*after) {
			return current
		}
		// An import is taken back once, and the record of it goes with it, whatever comes of the save.
		s.backup.before, s.backup.after = nil, nil
		made, replaced = after, before
		return *before
	})
	if made == nil {
		refuse(writer, http.StatusConflict, CodeNothingToUndo, "Nothing of an import can be undone: the settings changed since it.")
		return
	}
	if refuseUnsaved(writer, controller) {
		return
	}
	writeJSON(writer, BackupDTO{Differences: settings.Differences(*made, *replaced), Applied: true})
}
