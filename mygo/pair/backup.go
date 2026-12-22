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
// change, and with it, changes it. The bundle is the file of an export, as an object or as a string.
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
		before := controller.Settings()
		after, err := settings.Import(data, before)
		if err != nil {
			if errors.Is(err, settings.ErrNotExport) {
				refuse(writer, http.StatusBadRequest, CodeNotExport, err.Error())
				return
			}
			writeTaskError(writer, &userError{err.Error()})
			return
		}
		dto := BackupDTO{Differences: settings.Differences(before, after)}
		if dto.Differences == nil {
			dto.Differences = []settings.Difference{}
		}
		if req.Apply && len(dto.Differences) > 0 {
			controller.Update(func(settings.AppSettings) settings.AppSettings { return after })
			if refuseUnsaved(writer, controller) {
				return
			}
			s.backup.mu.Lock()
			s.backup.before, s.backup.after = &before, &after
			s.backup.mu.Unlock()
			dto.Applied = true
		}
		writeJSON(writer, dto)
	default:
		refuseMethod(writer)
	}
}

// serveBackupUndo takes the last import back (POST), unless the settings changed since it.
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
	s.backup.mu.Lock()
	before, after := s.backup.before, s.backup.after
	s.backup.mu.Unlock()
	if before == nil || after == nil || !controller.Settings().Equal(*after) {
		refuse(writer, http.StatusConflict, CodeNothingToUndo, "Nothing of an import can be undone: the settings changed since it.")
		return
	}
	controller.Update(func(settings.AppSettings) settings.AppSettings { return *before })
	if refuseUnsaved(writer, controller) {
		return
	}
	s.backup.mu.Lock()
	s.backup.before, s.backup.after = nil, nil
	s.backup.mu.Unlock()
	writeJSON(writer, BackupDTO{Differences: settings.Differences(*after, *before), Applied: true})
}
