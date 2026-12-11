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

// The SDKs of an environment that vfox did not install, and the health of vfox
// and of its SDKs (see docs/en/dev/remote-protocol.md#sdks-of-the-system and
// docs/en/dev/remote-protocol.md#health).

package pair

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/installs"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// SystemDTO are the SDKs that an environment has besides those that vfox
// installed: what the added plugins find, and the plugins that could be added.
type SystemDTO struct {
	// Vfox is the state of vfox there: nothing is looked for unless it is ready.
	Vfox VfoxDTO `json:"vfox"`
	// Scanning reports that looking runs or waits; the events tell what it finds.
	Scanning bool `json:"scanning"`
	// Error says why the added plugins are not known.
	Error       string          `json:"error,omitempty"`
	Plugins     []DetectionDTO  `json:"plugins"`
	Suggestions []SuggestionDTO `json:"suggestions"`
	// Outside are the SDKs with installs besides those of vfox that it does not
	// know, or with commands of a plugin that is not added: what the above and
	// the places of the profiles find, together, by SDK.
	Outside []OutsideDTO `json:"outside"`
}

// OutsideDTO is an SDK of which the environment has installs besides those of
// vfox, or commands on its PATH.
type OutsideDTO struct {
	// Plugin is the name that the plugin is added under, or the one that the task
	// addAndLink adds where it is not added.
	Plugin   string       `json:"plugin"`
	Added    bool         `json:"added"`
	Installs []InstallDTO `json:"installs"`
	// Commands are those of the SDK on the PATH, of a plugin that is not added.
	Commands []CommandDTO `json:"commands"`
}

// InstallDTO is an install of an SDK besides those of vfox.
type InstallDTO struct {
	Version string `json:"version,omitempty"`
	// Name is the version name that linking it proposes, empty for a shared one.
	Name    string      `json:"name,omitempty"`
	Path    string      `json:"path"`
	Sources []SourceDTO `json:"sources"`
	// Note is what the plugin says of it.
	Note string `json:"note,omitempty"`
	// Shared reports a folder that holds other programs besides the SDK, which is
	// not to be linked.
	Shared bool `json:"shared,omitempty"`
}

// SourceDTO is what installed an SDK. Name is its name in every language; one
// that every client names in its own words has none: system, manual, installer
// and vfox (found by the plugin alone).
type SourceDTO struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

// DetectionDTO is what is known of the SDKs of one added plugin.
type DetectionDTO struct {
	Plugin string `json:"plugin"`
	// State is pending, running, done, unsupported or failed.
	State string `json:"state"`
	// Found are the SDKs that vfox can link, Skipped those that it leaves out.
	Found   []DetectedDTO `json:"found"`
	Skipped []SkippedDTO  `json:"skipped"`
	// Error is why looking failed.
	Error string `json:"error,omitempty"`
	// CheckedAt is when the plugin looked last.
	CheckedAt string `json:"checkedAt,omitempty"`
}

// SkippedDTO is an SDK that a plugin found and vfox leaves out.
type SkippedDTO struct {
	Version string `json:"version"`
	// Reason is installed, linked, alias or other.
	Reason string `json:"reason"`
	// Path is its directory, which vfox says of one that is linked already.
	Path string `json:"path,omitempty"`
	// Existing is the version that stands in its way.
	Existing string `json:"existing,omitempty"`
	// Message is what vfox says of it, in English.
	Message string `json:"message"`
}

// SuggestionDTO is a plugin that is not added although commands of its SDK are on
// the PATH.
type SuggestionDTO struct {
	Plugin   string       `json:"plugin"`
	Commands []CommandDTO `json:"commands"`
}

// CommandDTO is a command of the PATH.
type CommandDTO struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func detectedDTOs(found []vfox.DetectedInstall) []DetectedDTO {
	installs := make([]DetectedDTO, 0, len(found))
	for _, one := range found {
		installs = append(installs, DetectedDTO{Version: one.Version, Path: one.Path, Note: one.Note})
	}
	return installs
}

func detectionDTO(detection state.PluginDetection) DetectionDTO {
	dto := DetectionDTO{
		Plugin: detection.Plugin, State: string(detection.State), Found: detectedDTOs(detection.Found), Skipped: []SkippedDTO{},
		Error: errText(detection.Err),
	}
	for _, one := range detection.Skipped {
		dto.Skipped = append(dto.Skipped, SkippedDTO{
			Version: one.Version, Reason: string(one.Reason), Path: one.Path, Existing: one.Existing, Message: one.Message,
		})
	}
	if !detection.Checked.IsZero() {
		dto.CheckedAt = detection.Checked.Format(time.RFC3339)
	}
	return dto
}

// systemDTO is what is known of model.
func systemDTO(model *state.EnvModel) SystemDTO {
	snapshot := model.System.Snapshot()
	dto := SystemDTO{
		Vfox: vfoxDTO(model), Scanning: snapshot.Scanning, Error: errText(snapshot.Err),
		Plugins: []DetectionDTO{}, Suggestions: []SuggestionDTO{}, Outside: []OutsideDTO{},
	}
	for _, detection := range snapshot.Plugins {
		dto.Plugins = append(dto.Plugins, detectionDTO(detection))
	}
	for _, suggestion := range snapshot.Suggestions {
		dto.Suggestions = append(dto.Suggestions, SuggestionDTO{Plugin: suggestion.Plugin, Commands: commandDTOs(suggestion.Commands)})
	}
	for _, sdk := range snapshot.Outside {
		one := OutsideDTO{Plugin: sdk.Plugin, Added: sdk.Added, Installs: []InstallDTO{}, Commands: commandDTOs(sdk.Commands)}
		for _, install := range sdk.Installs {
			sources := make([]SourceDTO, 0, len(install.Sources))
			for _, id := range install.Sources {
				name, _ := installs.SourceName(id)
				sources = append(sources, SourceDTO{ID: id, Name: name})
			}
			one.Installs = append(one.Installs, InstallDTO{
				Version: install.Version, Name: install.Name, Path: install.Path, Sources: sources, Note: install.Note, Shared: install.Shared,
			})
		}
		dto.Outside = append(dto.Outside, one)
	}
	return dto
}

func commandDTOs(commands []vfox.CommandPath) []CommandDTO {
	dtos := make([]CommandDTO, 0, len(commands))
	for _, command := range commands {
		dtos = append(dtos, CommandDTO{Name: command.Name, Path: command.Path})
	}
	return dtos
}

// serveSystem answers the SDKs of the system (GET): what is known now, after
// having started to look, in the background, for what is not, and with
// ?refresh=true for everything again. It does not wait for the looks, which may
// take long: the "system" events tell when they find more.
func (s *Server) serveSystem(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	if request.Method != http.MethodGet {
		refuseMethod(writer)
		return
	}
	model := s.modelOf(request)
	// The first look checks vfox, which never starts an environment.
	ctx, cancel := patience(request)
	defer cancel()
	within(ctx, model.Vfox.EnsureChecked)
	if request.URL.Query().Get("refresh") == "true" {
		model.System.Rescan()
	} else {
		model.System.Ensure()
	}
	writeJSON(writer, systemDTO(model))
}

// DoctorDTO is the health of vfox and of the installed SDKs.
type DoctorDTO struct {
	OK       bool         `json:"ok"`
	Findings []FindingDTO `json:"findings"`
}

// FindingDTO is a finding of the doctor, with what the application can do about
// it (see vfox.DoctorFinding.Action).
type FindingDTO struct {
	vfox.DoctorFinding
	// Action is none, reinstall, adopt, unlink, install, addPlugin or unsetAlias.
	Action vfox.FindingAction `json:"action"`
	// Alias is the alias that unsetAlias removes.
	Alias string `json:"alias,omitempty"`
	// Rule is what ignores the finding where a person ignored it in vfox+, which
	// DELETE /api/doctor/ignore takes it back with.
	Rule string `json:"rule,omitempty"`
}

func doctorDTO(report vfox.DoctorReport, rules []vfox.IgnoreRule) DoctorDTO {
	report = report.Ignoring(rules)
	dto := DoctorDTO{OK: report.OK, Findings: make([]FindingDTO, 0, len(report.Findings))}
	for _, finding := range report.Findings {
		one := FindingDTO{DoctorFinding: finding, Action: finding.Action(), Alias: finding.AliasName()}
		if i := slices.IndexFunc(rules, func(rule vfox.IgnoreRule) bool { return rule.Matches(finding) }); i >= 0 {
			one.Rule = rules[i].String()
		}
		// vfox leaves out what is empty; a client gets lists.
		one.Hints, one.Fix = orEmpty(one.Hints), orEmpty(one.Fix)
		dto.Findings = append(dto.Findings, one)
	}
	return dto
}

// serveDoctor answers the health of vfox and the installed SDKs:
// GET /api/doctor[?sdk=<name>[&version=<version>]].
func (s *Server) serveDoctor(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	if request.Method != http.MethodGet {
		refuseMethod(writer)
		return
	}
	model := s.modelOf(request)
	sdk := strings.TrimSpace(request.URL.Query().Get("sdk"))
	version := strings.TrimSpace(request.URL.Query().Get("version"))
	if sdk == "" && version != "" {
		refuse(writer, http.StatusBadRequest, CodeMissingFields, "A plugin name is required with a version.")
		return
	}
	// The command that adopts them takes the same names, and says which it does not.
	if _, err := model.Cli.DoctorAdopt(sdk, version); err != nil {
		writeTaskError(writer, invalidInput(err, sdk, "", version))
		return
	}
	ctx, cancel := patience(request)
	defer cancel()
	var report vfox.DoctorReport
	var err error
	if !within(ctx, func() {
		model.Vfox.EnsureChecked()
		if sdk == "" {
			// The report of the whole environment is the one that its pages and its notices read.
			report, err = model.CheckHealth(ctx)
			return
		}
		report, err = model.Cli.DoctorReport(sdk, version)
	}) {
		refuseTimeout(writer, "Checking vfox timed out.")
		return
	}
	if endedWithTheDeadline(ctx, err) {
		// The wait for the report of the environment ends with the deadline, as the wait for it here does.
		refuseTimeout(writer, "Checking vfox timed out.")
		return
	}
	if err != nil {
		if sdk != "" {
			writeSdkError(writer, sdk, err)
			return
		}
		writeVfoxError(writer, err)
		return
	}
	writeJSON(writer, doctorDTO(report, model.IgnoreRules()))
}

// serveIgnore ignores a finding of the doctor, and takes that back:
// POST /api/doctor/ignore {"id", "sdk", "version"} answers the rule, and
// DELETE /api/doctor/ignore?rule=<rule> removes it. The application keeps the
// rules of each environment, as `vfox doctor --ignore` names them.
func (s *Server) serveIgnore(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	model := s.modelOf(request)
	if request.Method != http.MethodPost && request.Method != http.MethodDelete {
		refuseMethod(writer)
		return
	}
	if !s.requireSameOrigin(writer, request) {
		return
	}
	const noFinding = "A finding is required."
	if request.Method == http.MethodDelete {
		rule, ok := vfox.ParseIgnoreRule(request.URL.Query().Get("rule"))
		if !ok {
			refuse(writer, http.StatusBadRequest, CodeMissingFields, noFinding)
			return
		}
		model.RestoreFinding(rule)
	} else {
		var finding vfox.DoctorFinding
		if err := json.NewDecoder(request.Body).Decode(&finding); err != nil {
			refuseBody(writer, err, CodeMissingFields, noFinding)
			return
		}
		rule := vfox.RuleOf(finding)
		if !rule.Valid() {
			refuse(writer, http.StatusBadRequest, CodeMissingFields, noFinding)
			return
		}
		model.IgnoreFinding(finding)
		if refuseUnsaved(writer, model.Settings) {
			return
		}
		writeJSON(writer, map[string]string{"rule": rule.String()})
		return
	}
	if refuseUnsaved(writer, model.Settings) {
		return
	}
	writeJSON(writer, map[string]bool{"restored": true})
}
