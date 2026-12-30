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

package pair

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/update"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// retryAfter is how long a list of the inventory that failed to load stays so.
// The pages read the inventory again as soon as they are told that it changed,
// which a load that fails does: without a pause, one that keeps failing would run
// without end. A person who asks to try again does so later than this.
const retryAfter = 3 * time.Second

// VfoxDTO is the availability of vfox for the web interface, and how the shells of
// the machine activate it.
type VfoxDTO struct {
	Availability string            `json:"availability"`
	Version      string            `json:"version,omitempty"`
	Error        string            `json:"error,omitempty"`
	Activations  []vfox.Activation `json:"activations"`
}

// The features of the server that a client cannot tell by trying them: an older
// one would ignore the `as` of an install, and install the version under its own
// name, would not take back a clearing of the tasks, and has no route to ignore a
// finding or to move the installed versions, which a client therefore does not
// offer. The inventory names them.
const (
	FeatureInstallCopy       = "installCopy"
	FeatureRestoreClearTasks = "restoreClearedTasks"
	FeatureIgnoreFindings    = "ignoreFindings"
	FeatureMoveStorage       = "moveStorage"
	FeatureTaskTaken         = "taskTaken"
)

var features = []string{FeatureInstallCopy, FeatureRestoreClearTasks, FeatureIgnoreFindings, FeatureMoveStorage, FeatureTaskTaken}

// TaskDTO is one state-changing task for the web interface.
type TaskDTO struct {
	ID int `json:"id"`
	// Environment is the ID of the environment of the task.
	Environment string `json:"environment"`
	Operation   string `json:"operation"`
	Sdk         string `json:"sdk,omitempty"`
	Version     string `json:"version,omitempty"`
	// Unlink says a project use asks vfox not to make a symlink.
	Unlink bool `json:"unlink,omitempty"`
	// CopyOf is the version that an install copies under the name in Version
	// (`vfox install --as`).
	CopyOf string `json:"copyOf,omitempty"`
	Alias  string `json:"alias,omitempty"`
	// Taken is the value that the command actually took away, as read under the
	// locks just before vfox started: the global version of an unuse, the target
	// of an alias that was unset, or the version that a project file asked for.
	// It is empty where the command took nothing or the value could not be read;
	// TakenKnown distinguishes those cases for clients that can safely undo.
	Taken       string `json:"taken,omitempty"`
	TakenUnlink bool   `json:"takenUnlink,omitempty"`
	// TakenReady says the task has read what it takes before running vfox;
	// TakenKnown says that read succeeded. They are absent on older servers.
	TakenReady *bool `json:"takenReady,omitempty"`
	TakenKnown *bool `json:"takenKnown,omitempty"`
	// Path is the folder of the project that the task works in, left out for the
	// others.
	Path string `json:"path,omitempty"`
	// Wrote is the version that the project file asked for once a use in a project
	// succeeded: what vfox wrote there, which is the installed version that the name
	// of the command stands for (`22` as `22.21.0`), left out for the other tasks
	// and where it was not read. An undo compares the file with it.
	Wrote       string   `json:"wrote,omitempty"`
	CommandLine string   `json:"commandLine"`
	Status      string   `json:"status"`
	Progress    *float64 `json:"progress,omitempty"`
	// Stage is the stage that vfox said an installation reached.
	Stage        string `json:"stage,omitempty"`
	CreatedAt    string `json:"createdAt"`
	StartedAt    string `json:"startedAt,omitempty"`
	FinishedAt   string `json:"finishedAt,omitempty"`
	ExitCode     *int   `json:"exitCode,omitempty"`
	ErrorMessage string `json:"errorMessage,omitempty"`
	// ErrorCode names the reason of a failure that has one, such as planUndoRunInUse: a client says its words in its own language,
	// and shows ErrorMessage for a code it does not know, or none.
	ErrorCode string   `json:"errorCode,omitempty"`
	LastLine  string   `json:"lastLine,omitempty"`
	Log       []string `json:"log"`
	Dropped   int      `json:"droppedLines"`
	// HasFullLog reports whether the failed task kept its complete output on
	// disk, beyond the tail above; fetch it from GET /api/tasks/<id>/log.
	HasFullLog bool `json:"hasFullLog,omitempty"`
}

// taskDTO converts task, keeping the newest tailLines log lines.
func taskDTO(task *state.VfoxTask, tailLines int) TaskDTO {
	dto := TaskDTO{
		ID:          task.ID,
		Environment: task.Environment,
		Operation:   string(task.Command.Operation),
		Sdk:         task.Command.Sdk,
		Version:     task.Command.Version,
		Unlink:      task.Command.Unlink,
		CopyOf:      task.Command.CopyOf(),
		Alias:       task.Command.Alias(),
		Path:        task.Command.WorkingDirectory,
		CommandLine: task.Command.CommandLine(),
		Status:      string(task.Status()),
		// Read after the status: a task that says it succeeded has what it wrote.
		Wrote:     task.Wrote(),
		Stage:     string(task.Stage()),
		CreatedAt: task.CreatedAt.Format(time.RFC3339),
		Dropped:   task.DroppedLines(),
	}
	if task.Command.TakesAway() {
		taken, ready, known := task.Taken()
		dto.Taken, dto.TakenUnlink = taken.Version, taken.Unlink
		dto.TakenReady, dto.TakenKnown = &ready, &known
	}
	if progress, ok := task.Progress(); ok {
		dto.Progress = &progress
	}
	if at, ok := task.StartedAt(); ok {
		dto.StartedAt = at.Format(time.RFC3339)
	}
	if at, ok := task.FinishedAt(); ok {
		dto.FinishedAt = at.Format(time.RFC3339)
	}
	if code, ok := task.ExitCode(); ok {
		dto.ExitCode = &code
	}
	if message, ok := task.ErrorMessage(); ok {
		dto.ErrorMessage = message
		dto.ErrorCode = task.ErrorCode()
	}
	if last, ok := task.LastLine(); ok {
		dto.LastLine = last
	}
	log := task.Log()
	if tailLines > 0 && len(log) > tailLines {
		log = log[len(log)-tailLines:]
	}
	dto.Log = log
	if dto.Log == nil {
		dto.Log = []string{}
	}
	if _, ok := task.LogFile(); ok {
		dto.HasFullLog = true
	}
	return dto
}

// vfoxDTO reports the availability of vfox.
func vfoxDTO(model *state.EnvModel) VfoxDTO {
	dto := VfoxDTO{Availability: string(model.Vfox.Availability()), Activations: model.Activations()}
	if version, ok := model.Vfox.Version(); ok {
		dto.Version = version
	}
	if err := model.Vfox.Error(); err != nil {
		dto.Error = err.Error()
	}
	return dto
}

// serveInventory answers the installed SDKs, the registry and the vfox
// configuration in one fetch. Each section loads on demand and carries its
// own loading and error state, like the desktop interface.
func (s *Server) serveInventory(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	model := s.modelOf(request)
	if request.Method != http.MethodGet {
		refuseMethod(writer)
		return
	}
	ctx, cancel := patience(request)
	defer cancel()
	// Another environment is connected to first: one that cannot run vfox has
	// nothing to list.
	if !model.Local() {
		checked := within(ctx, model.Vfox.EnsureChecked)
		if !checked || !model.Vfox.Availability().Usable() {
			writeJSON(writer, map[string]interface{}{
				"vfox":      vfoxDTO(model),
				"installed": map[string]interface{}{"loading": !checked, "value": []core.InstalledSdk{}},
				"registry":  map[string]interface{}{"loading": !checked, "value": []core.AvailablePlugin{}},
				"config":    map[string]interface{}{"loading": !checked, "value": []core.ConfigEntry{}},
				"complete":  checked,
				"features":  features,
			})
			return
		}
	}
	// A refresh asks vfox again, which does not tell of what changed outside of
	// the application.
	anew := request.URL.Query()["refresh"]
	load := func(refresh bool, again func() <-chan struct{}, cached func(time.Duration) <-chan struct{}) <-chan struct{} {
		if refresh {
			return again()
		}
		return cached(retryAfter)
	}
	installedDone := load(slices.Contains(anew, "installed"), model.Installed.Load, model.Installed.EnsureLoadedUnlessFailed)
	registryDone := load(slices.Contains(anew, "registry"), model.Registry.Load, model.Registry.EnsureLoadedUnlessFailed)
	configDone := load(slices.Contains(anew, "config"), model.VfoxConfig.Load, model.VfoxConfig.EnsureLoadedUnlessFailed)
	// The model starts without probing vfox; the first inventory fetch
	// triggers the probe. It takes about as long as a read-only query.
	within(ctx, model.Vfox.EnsureChecked)
	ok := await(ctx, installedDone) && await(ctx, registryDone) && await(ctx, configDone)
	installed, _ := model.Installed.Value()
	installedErr := model.Installed.Error()
	registry, _ := model.Registry.Value()
	registryErr := model.Registry.Error()
	config, _ := model.VfoxConfig.Value()
	configErr := model.VfoxConfig.Error()
	type section[T any] struct {
		Loading bool   `json:"loading"`
		Error   string `json:"error,omitempty"`
		Value   T      `json:"value"`
	}
	writeJSON(writer, map[string]interface{}{
		"vfox":      vfoxDTO(model),
		"installed": section[[]core.InstalledSdk]{Loading: model.Installed.IsLoading(), Error: errText(installedErr), Value: orEmpty(installed)},
		"registry":  section[[]core.AvailablePlugin]{Loading: model.Registry.IsLoading(), Error: errText(registryErr), Value: orEmpty(registry)},
		"config":    section[[]core.ConfigEntry]{Loading: model.VfoxConfig.IsLoading(), Error: errText(configErr), Value: orEmpty(config)},
		"complete":  ok,
		"features":  features,
	})
}

// errText is the message of err, empty for none.
func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func orEmpty[T any](value []T) []T {
	if value == nil {
		return []T{}
	}
	return value
}

// DetectedDTO is an SDK on the computer that a plugin found and vfox can link.
type DetectedDTO struct {
	Version string `json:"version"`
	Path    string `json:"path"`
	Note    string `json:"note,omitempty"`
}

// serveSdks answers plugin metadata and installable versions:
// /api/sdks/<name>/info and /api/sdks/<name>/versions, with what the plugin offers
// besides them: /api/sdks/<name>/profile, /search, /variables and /detect.
func (s *Server) serveSdks(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	model := s.modelOf(request)
	rest := strings.TrimPrefix(request.URL.Path, "/api/sdks/")
	name, kind, _ := strings.Cut(rest, "/")
	name = strings.TrimSpace(name)
	if !vfox.IsValidPluginName(name) {
		refuseNoSuchPlugin(writer, name, "No such SDK.")
		return
	}
	detail := model.SdkDetail(name)
	defer detail.Dispose()
	switch kind {
	case "variables":
		s.serveVariables(writer, request, model, detail)
		return
	case "search":
		s.serveSearch(writer, request, detail)
		return
	}
	if request.Method != http.MethodGet {
		refuseMethod(writer)
		return
	}
	ctx, cancel := patience(request)
	defer cancel()
	switch kind {
	case "info":
		if !await(ctx, detail.Info.EnsureLoaded()) {
			refuseTimeout(writer, "Loading the plugin metadata timed out.")
			return
		}
		info, ok := detail.Info.Value()
		if !ok {
			if err := detail.Info.Error(); err != nil {
				writeSdkError(writer, name, err)
				return
			}
			refuseNoSuchPlugin(writer, name, "No such plugin.")
			return
		}
		writeJSON(writer, info)
	case "versions":
		// The plugin of an alias says what it is once its metadata is in, and a
		// plugin may bring a profile of its own with its files; the profile below
		// is effective after the versions are listed.
		await(ctx, detail.Info.EnsureLoaded())
		await(ctx, detail.Files.EnsureLoaded())
		// Without a `search` the plugin lists the choice that the user made, the default
		// of the plugin if they made none. `search` names another one, by the value of a
		// choice of the profile (the short name of a distribution for java), for this
		// request only: it is not remembered, which a PUT to /search does.
		if search := request.URL.Query().Get("search"); search != "" {
			if err := detail.SetSearch(search); err != nil {
				refuseSearch(writer, detail, search, err)
				return
			}
		}
		if !await(ctx, detail.Versions.EnsureLoaded()) {
			refuseTimeout(writer, "Searching versions timed out.")
			return
		}
		versions, _ := detail.Versions.Value()
		if err := detail.Versions.Error(); err != nil {
			writeSdkError(writer, name, err)
			return
		}
		// Effective after the load: inferred facets come from the versions.
		known, hasKnown := detail.EffectiveProfile()
		writeJSON(writer, annotate(known, hasKnown, versions))
	case "profile":
		s.serveProfile(ctx, writer, model, detail)
	case "detect":
		// What the plugin finds is kept for the SDKs of the system as well.
		var detection vfox.Detection
		var err error
		if !within(ctx, func() {
			model.Vfox.EnsureChecked()
			detection, err = model.System.Detect(name)
		}) {
			refuseTimeout(writer, "Looking for installs timed out.")
			return
		}
		switch {
		case errors.Is(err, vfox.ErrDetectUnsupported):
			refuse(writer, http.StatusNotFound, CodeDetectUnsupported, err.Error(), "name", name)
		case err != nil:
			writeSdkError(writer, name, err)
		default:
			writeJSON(writer, detectedDTOs(detection.Found))
		}
	case "path":
		// The directory that an installed version is in, which a person copies to use it by hand.
		version := request.URL.Query().Get("version")
		var directory string
		var found bool
		var err error
		if !within(ctx, func() {
			model.Vfox.EnsureChecked()
			directory, found, err = model.Cli.InstallPath(name, version)
		}) {
			refuseTimeout(writer, "Asking vfox for the directory timed out.")
			return
		}
		switch {
		case err != nil:
			refuseVersionError(writer, version, err)
		case !found:
			refuse(writer, http.StatusNotFound, CodeNoSuchVersion, "No version "+version+" of "+name+" is installed.", "name", name, "version", version)
		default:
			writeJSON(writer, map[string]string{"path": directory})
		}
	case "directories":
		// The include and lib directories of a version, of a plugin with the
		// Paths hook (see capabilities.paths of the profile).
		version := request.URL.Query().Get("version")
		var directories state.VersionDirectories
		var err error
		if !within(ctx, func() {
			model.Vfox.EnsureChecked()
			directories, err = model.SdkDirectories(ctx, name, version)
		}) {
			refuseTimeout(writer, "Asking vfox for the directories timed out.")
			return
		}
		if err != nil {
			refuseVersionError(writer, version, err)
			return
		}
		writeJSON(writer, directories)
	case "aliases":
		if !await(ctx, detail.Aliases.EnsureLoaded()) {
			refuseTimeout(writer, "Loading aliases timed out.")
			return
		}
		aliases, _ := detail.Aliases.Value()
		if err := detail.Aliases.Error(); err != nil {
			writeSdkError(writer, name, err)
			return
		}
		if aliases == nil {
			aliases = []vfox.VersionAlias{}
		}
		writeJSON(writer, aliases)
	default:
		refuse(writer, http.StatusNotFound, CodeNoSuchEndpoint, "No such endpoint.")
	}
}

// refuseNoSuchPlugin answers that there is no plugin of the name.
func refuseNoSuchPlugin(writer http.ResponseWriter, name, message string) {
	refuse(writer, http.StatusNotFound, CodeNoSuchPlugin, message, "name", name)
}

// writeSdkError answers a failure of vfox about the plugin of the name: a 404 where vfox knows no plugin of it, which
// vfox says as "<name> not supported, error: …", and else a 502.
func writeSdkError(writer http.ResponseWriter, name string, err error) {
	var failure *vfox.VfoxError
	if errors.As(err, &failure) {
		if prefix := name + " not supported"; len(failure.Message) >= len(prefix) && strings.EqualFold(failure.Message[:len(prefix)], prefix) {
			refuseNoSuchPlugin(writer, name, failure.Message)
			return
		}
	}
	writeVfoxError(writer, err)
}

// refuseVersionError answers why vfox could not say where a version is installed: a version that vfox+ does not pass on to
// vfox is the request's, and what else went wrong is vfox's or the environment's.
func refuseVersionError(writer http.ResponseWriter, version string, err error) {
	var failure *vfox.VfoxError
	var unreachable *env.UnreachableError
	var notFound *vfox.VfoxNotFoundError
	var outdated *vfox.OutdatedError
	if errors.As(err, &failure) || errors.As(err, &unreachable) || errors.As(err, &notFound) || errors.As(err, &outdated) || errors.Is(err, env.ErrNotRunning) {
		writeVfoxError(writer, err)
		return
	}
	refuse(writer, http.StatusBadRequest, CodeInvalidVersion, err.Error(), "version", version)
}

// refuseSearch answers why the plugin of the details does not list search.
func refuseSearch(writer http.ResponseWriter, detail *state.SdkDetailController, search string, err error) {
	if known, ok := detail.Profile(); !ok || known.Search == nil {
		refuse(writer, http.StatusBadRequest, CodeNoSearchChoice, err.Error(), "name", detail.Name)
		return
	}
	refuse(writer, http.StatusBadRequest, CodeUnknownSearch, err.Error(), "name", detail.Name, "value", search)
}

// taskRequest starts a state-changing task from the web interface. Of the project
// scopes, only that of a listed project is accepted: the browser cannot name
// another directory on the machine that runs vfox.
type taskRequest struct {
	Operation string `json:"operation"`
	Sdk       string `json:"sdk"`
	Version   string `json:"version"`
	Scope     string `json:"scope"`
	Source    string `json:"source"`
	Alias     string `json:"alias"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	Force     bool   `json:"force"`
	Yes       bool   `json:"yes"`
	Use       bool   `json:"use"`
	Reinstall bool   `json:"reinstall"`
	// As installs a second copy of the version under this name.
	As string `json:"as"`
	// Unlink keeps a project use from making a symlink in the project folder.
	Unlink bool `json:"unlink"`
	// Links are the installs that addAndLink links once the plugin is added.
	Links []linkRequest `json:"links"`
}

// linkRequest is an install to link as a version, which takes another name where
// vfox cannot take Version.
type linkRequest struct {
	Version string `json:"version"`
	Path    string `json:"path"`
}

// maxLinks is the most installs that one addAndLink links.
const maxLinks = 100

// serveTasks lists tasks and starts new ones: those of the environment of the
// route, the machine of the application for /api/tasks, which lists those of
// every environment with ?environment=all.
func (s *Server) serveTasks(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	model := s.modelOf(request)
	switch request.Method {
	case http.MethodGet:
		listed := model.Tasks.Tasks()
		if !scoped(request) && request.URL.Query().Get("environment") == "all" {
			listed = s.workspace.Tasks.Tasks()
		}
		tasks := make([]TaskDTO, 0, len(listed))
		for _, task := range listed {
			tasks = append(tasks, taskDTO(task, 50))
		}
		writeJSON(writer, tasks)
	case http.MethodPost:
		if !s.requireSameOrigin(writer, request) {
			return
		}
		var req taskRequest
		if err := json.NewDecoder(request.Body).Decode(&req); err != nil {
			refuseBody(writer, err, CodeInvalidRequest, "Invalid request.")
			return
		}
		ctx, cancel := patience(request)
		defer cancel()
		var task *state.VfoxTask
		var err error
		if !within(ctx, func() { task, err = startTask(ctx, model, req) }) {
			refuseTimeout(writer, "The computer did not answer in time. The task may still start.")
			return
		}
		if err != nil {
			writeTaskError(writer, err)
			return
		}
		writeJSONStatus(writer, http.StatusCreated, taskDTO(task, 50))
	default:
		refuseMethod(writer)
	}
}

// writeTaskError answers with why a task could not be started.
func writeTaskError(writer http.ResponseWriter, err error) {
	var refused *refusalError
	if errors.As(err, &refused) {
		WriteRefusal(writer, http.StatusBadRequest, refused.refusal)
		return
	}
	var user *userError
	if errors.As(err, &user) {
		WriteRefusal(writer, http.StatusBadRequest, Refusal{Error: user.Message})
		return
	}
	var vfoxErr *vfox.VfoxError
	if errors.As(err, &vfoxErr) {
		WriteRefusal(writer, http.StatusBadRequest, Refusal{Error: vfoxErr.Message})
		return
	}
	var unreachable *env.UnreachableError
	if errors.As(err, &unreachable) || errors.Is(err, env.ErrNotRunning) {
		writeVfoxError(writer, err)
		return
	}
	refuse(writer, http.StatusInternalServerError, CodeServerFailed, err.Error())
}

// projectError is why nothing of a project could be installed: a failure of vfox or of its environment, or else
// versions of the project that vfox does not take.
func projectError(err error) error {
	var failure *vfox.VfoxError
	var unreachable *env.UnreachableError
	if errors.As(err, &failure) || errors.As(err, &unreachable) || errors.Is(err, env.ErrNotRunning) {
		return err
	}
	return &userError{err.Error()}
}

// userError is a rejected task request: invalid input, not a vfox failure, in words that are passed on.
type userError struct {
	Message string
}

func (e *userError) Error() string { return e.Message }

// refusalError is a rejected request that a client may say in its own words, by the code of the refusal.
type refusalError struct {
	refusal Refusal
}

func (e *refusalError) Error() string { return e.refusal.Error }

// rejected is a request that is rejected as invalid input, with the code of why and its parameters (see NewRefusal).
func rejected(code, message string, params ...string) error {
	return &refusalError{refusal: NewRefusal(code, message, params...)}
}

// missingFields rejects a request that lacks what message says it needs.
func missingFields(message string) error { return rejected(CodeMissingFields, message) }

// invalidInput is why a command could not be made of the fields of a request: vfox does not take one of them, the
// plugin sdk, the alias or the version, those that are given. The message of err is kept.
func invalidInput(err error, sdk, alias, version string) error {
	var outdated *vfox.OutdatedError
	switch {
	case errors.As(err, &outdated):
		return &refusalError{refusal: outdatedRefusal(outdated)}
	case sdk != "" && !vfox.IsValidPluginName(strings.TrimSpace(sdk)):
		return rejected(CodeInvalidPluginName, err.Error(), "name", sdk)
	case alias != "" && !vfox.IsValidPluginName(strings.TrimSpace(alias)):
		return rejected(CodeInvalidAlias, err.Error(), "alias", alias)
	case version != "":
		return rejected(CodeInvalidVersion, err.Error(), "version", version)
	}
	return &userError{err.Error()}
}

// linkNameRefusal is why a name cannot be linked.
func linkNameRefusal(problem *state.LinkNameError) error {
	message := problem.Error()
	switch problem.Problem {
	case state.LinkNameInstalled:
		return rejected(CodeLinkNameInstalled, message, "sdk", problem.Sdk, "name", problem.Name)
	case state.LinkNameLinked:
		return rejected(CodeLinkNameLinked, message, "sdk", problem.Sdk, "name", problem.Name, "target", problem.Target)
	case state.LinkNameAlias:
		return rejected(CodeLinkNameAlias, message, "sdk", problem.Sdk, "name", problem.Name, "target", problem.Target)
	case state.LinkNameNumber:
		return rejected(CodeLinkNameNumber, message, "name", problem.Name)
	}
	return rejected(CodeLinkNameInvalid, message, "name", problem.Name)
}

// startTask builds the command of req and queues it. It waits for what vfox has to say of it, and for the registry of
// the plugins until ctx is done.
func startTask(ctx context.Context, model *state.EnvModel, req taskRequest) (*state.VfoxTask, error) {
	if err := outdated(model); err != nil {
		return nil, err
	}
	cli := model.Cli
	must := func(command vfox.VfoxCommand, err error) (*state.VfoxTask, error) {
		if err != nil {
			return nil, invalidInput(err, req.Sdk, req.Alias, req.Version)
		}
		return model.Run(command), nil
	}
	const scopes = "The browser offers the global scope and the listed projects only."
	switch req.Operation {
	case "install":
		if req.Sdk == "" || req.Version == "" {
			return nil, missingFields("An SDK and a version are required.")
		}
		if req.As != "" {
			if req.Reinstall {
				return nil, &userError{"A copy cannot be made while a version is reinstalled."}
			}
			// A command that vfox does not take is refused before the name of the copy is checked, which asks vfox.
			if _, err := cli.InstallWithOptions(req.Sdk, req.Version, vfox.InstallOptions{As: req.As, Use: req.Use}); err != nil && vfox.IsValidCopyName(req.As) {
				return nil, invalidInput(err, req.Sdk, "", req.Version)
			}
			task, err := model.InstallCopy(req.Sdk, req.Version, req.As, req.Use)
			var name *state.LinkNameError
			if errors.As(err, &name) {
				return nil, linkNameRefusal(name)
			}
			return task, err
		}
		if req.Use || req.Reinstall {
			return must(cli.InstallWithOptions(req.Sdk, req.Version, vfox.InstallOptions{Use: req.Use, Reinstall: req.Reinstall}))
		}
		return must(cli.Install(req.Sdk, req.Version))
	case "uninstall":
		if req.Sdk == "" || req.Version == "" {
			return nil, missingFields("An SDK and a version are required.")
		}
		return must(cli.Uninstall(req.Sdk, req.Version))
	case "use":
		if req.Sdk == "" || req.Version == "" {
			return nil, missingFields("An SDK and a version are required.")
		}
		switch req.Scope {
		case "", "global":
			if req.Unlink {
				return nil, missingFields("unlink is valid only for a project use.")
			}
			return must(cli.Use(req.Sdk, req.Version, core.UseScopeGlobal, ""))
		case "project":
			if folder, ok := listed(model, req.Path); ok {
				return must(cli.UseWithOptions(req.Sdk, req.Version, core.UseScopeProject, folder, req.Unlink))
			}
		}
		return nil, rejected(CodeScopeNotOffered, scopes)
	case "unuse":
		if req.Sdk == "" {
			return nil, missingFields("An SDK is required.")
		}
		switch req.Scope {
		case "", "global":
			return must(cli.Unuse(req.Sdk, core.UseScopeGlobal, ""))
		case "project":
			if folder, ok := listed(model, req.Path); ok {
				return must(cli.Unuse(req.Sdk, core.UseScopeProject, folder))
			}
		}
		return nil, rejected(CodeScopeNotOffered, scopes)
	case "add":
		if req.Source == "" {
			return nil, missingFields("A plugin source is required.")
		}
		if vfox.IsRemotePluginSource(req.Source) {
			task, err := model.AddPluginFromURL(req.Source, req.Alias)
			if err != nil {
				return nil, invalidInput(err, "", req.Alias, "")
			}
			return task, nil
		}
		// The registry of the interfaces adds one of its plugins by its name. Any
		// other source would be a file of the machine, which a browser may not name.
		name, ok := registered(ctx, model, req.Source)
		if !ok {
			return nil, rejected(CodePluginSourceRefused, "Only plugins of the registry and plugin URLs can be added from the browser; upload local files instead.")
		}
		command, err := cli.AddPlugin(name, "", req.Alias)
		if err != nil {
			return nil, invalidInput(err, "", req.Alias, "")
		}
		return model.Run(command), nil
	case "addAndLink":
		if req.Source == "" || len(req.Links) == 0 || len(req.Links) > maxLinks {
			return nil, missingFields("A plugin and the directories to link are required.")
		}
		// Only a plugin of the registry, as for add.
		name, ok := registered(ctx, model, req.Source)
		if !ok {
			return nil, rejected(CodeNotInRegistry, "Only plugins of the registry can be added from the browser with their SDKs.")
		}
		links := make([]state.LinkRequest, 0, len(req.Links))
		for _, link := range req.Links {
			if link.Version == "" || strings.TrimSpace(link.Path) == "" {
				return nil, missingFields("A version and a directory are required for each link.")
			}
			links = append(links, state.LinkRequest{Names: state.LinkNames(link.Version, nil), Path: link.Path})
		}
		task, err := model.AddAndLink(name, links, func(_ int, _ []*state.VfoxTask, problems []error) {
			for _, problem := range problems {
				log.Printf("linking what addAndLink asked for: %v", problem)
			}
		})
		var problem *state.LinkNameError
		switch {
		case errors.As(err, &problem):
			return nil, linkNameRefusal(problem)
		case err != nil:
			return nil, invalidInput(err, name, "", links[0].Names[0])
		}
		return task, nil
	case "remove":
		if req.Sdk == "" {
			return nil, missingFields("A plugin is required.")
		}
		return must(cli.RemovePlugin(req.Sdk))
	case "update":
		if req.Sdk == "" {
			return model.Run(cli.UpdateAllPlugins()), nil
		}
		return must(cli.UpdatePlugin(req.Sdk))
	case "link":
		if req.Sdk == "" || req.Version == "" || strings.TrimSpace(req.Path) == "" {
			return nil, missingFields("An SDK, a version and a directory are required.")
		}
		// A command that vfox does not take is refused before the name is checked, which asks vfox.
		if _, err := cli.Link(req.Sdk, req.Version, req.Path, req.Force); err != nil && vfox.IsValidLinkName(req.Version) {
			return nil, invalidInput(err, req.Sdk, "", req.Version)
		}
		// The name is checked first, to say why in the language of the person: vfox refuses a name that an alias has.
		task, err := model.Link(req.Sdk, req.Version, req.Path, req.Force)
		var name *state.LinkNameError
		if errors.As(err, &name) {
			return nil, linkNameRefusal(name)
		}
		return task, err
	case "migrate":
		if strings.TrimSpace(req.Path) == "" {
			return nil, missingFields("A folder is required.")
		}
		task, err := model.Migrate(req.Path)
		if err != nil {
			return nil, rejected(CodeNotAbsolute, err.Error(), "path", req.Path)
		}
		return task, nil
	case "linkDetect":
		if req.Sdk == "" {
			return nil, missingFields("An SDK is required.")
		}
		return must(cli.LinkDetect(req.Sdk, req.Yes))
	case "aliasSet":
		if req.Sdk == "" || req.Alias == "" || req.Version == "" {
			return nil, missingFields("An SDK, an alias and a version are required.")
		}
		return must(cli.AliasSet(req.Sdk, req.Alias, req.Version))
	case "aliasUnset":
		if req.Sdk == "" || req.Alias == "" {
			return nil, missingFields("An SDK and an alias are required.")
		}
		return must(cli.AliasUnset(req.Sdk, req.Alias))
	case "doctorAdopt":
		if req.Sdk == "" && req.Version != "" {
			return nil, missingFields("A plugin name is required with a version.")
		}
		return must(cli.DoctorAdopt(req.Sdk, req.Version))
	default:
		return nil, rejected(CodeUnknownOperation, "Unknown operation.")
	}
}

// registered is the name of the plugin of the registry of the environment that
// name names, as the registry writes it, which it loads if it was not.
func registered(ctx context.Context, model *state.EnvModel, name string) (string, bool) {
	model.Vfox.EnsureChecked()
	await(ctx, model.Registry.EnsureLoaded())
	plugins, _ := model.Registry.Value()
	index := slices.IndexFunc(plugins, func(plugin core.AvailablePlugin) bool { return plugin.Name == name })
	if index < 0 {
		return "", false
	}
	return plugins[index].Name, true
}

// outdated refuses the changes of an environment whose vfox is too old.
func outdated(model *state.EnvModel) error {
	if model.Vfox.Availability() != state.VfoxOutdated {
		return nil
	}
	err := model.Vfox.Error()
	var old *vfox.OutdatedError
	if errors.As(err, &old) {
		return &refusalError{refusal: outdatedRefusal(old)}
	}
	return &userError{fmt.Sprint(err)}
}

// serveTask answers one task and its actions: GET, POST cancel, POST retry
// DELETE finished and POST finished/restore, which takes that back. Under the
// route of an environment, only its tasks.
func (s *Server) serveTask(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	model := s.modelOf(request)
	rest := strings.TrimPrefix(request.URL.Path, "/api/tasks/")
	idText, action, _ := strings.Cut(rest, "/")
	id, err := strconv.Atoi(idText)
	if err != nil || strings.Contains(idText, "/") {
		every := !scoped(request) && request.URL.Query().Get("environment") == "all"
		switch rest {
		case "finished":
			if request.Method != http.MethodDelete {
				refuseMethod(writer)
				return
			}
			if !s.requireSameOrigin(writer, request) {
				return
			}
			clearing := 0
			if every {
				clearing = s.workspace.Tasks.ClearFinished()
			} else {
				clearing = model.Tasks.ClearFinished()
			}
			writeJSON(writer, map[string]any{"cleared": true, "clearing": clearing})
			return
		case "finished/restore":
			// The undo of the clearing before.
			if request.Method != http.MethodPost {
				refuseMethod(writer)
				return
			}
			if !s.requireSameOrigin(writer, request) {
				return
			}
			// An undo takes back its own clearing alone, which it names.
			clearing, _ := strconv.Atoi(request.URL.Query().Get("clearing"))
			restored := 0
			if every {
				restored = s.workspace.Tasks.RestoreClearing(clearing)
			} else {
				restored = model.Tasks.RestoreClearing(clearing)
			}
			writeJSON(writer, map[string]int{"restored": restored})
			return
		}
		refuseNoSuchTask(writer)
		return
	}
	waitTaken := request.Method == http.MethodGet && action == "" && request.URL.Query().Get("wait") == "taken"
	task := s.workspace.Tasks.FindTask(id, waitTaken)
	if scoped(request) {
		task = model.Tasks.FindTask(id, waitTaken)
	}
	if task == nil {
		refuseNoSuchTask(writer)
		return
	}
	switch {
	case request.Method == http.MethodGet && action == "":
		// A task is answered as soon as it is queued, while it may wait for earlier
		// tasks before it can read what it takes away. Undo asks to wait for that
		// read, so it never writes back a value that the page only thought was there.
		if waitTaken && task.Command.TakesAway() {
			ctx, cancel := patience(request)
			defer cancel()
			if !task.WaitTaken(ctx) {
				refuseTimeout(writer, "Waiting for the task to read what it takes timed out.")
				return
			}
		}
		writeJSON(writer, taskDTO(task, 500))
	case request.Method == http.MethodGet && action == "log":
		s.serveTaskLog(writer, task)
	case request.Method == http.MethodPost && action == "cancel":
		if !s.requireSameOrigin(writer, request) {
			return
		}
		model.Tasks.Cancel(task)
		writeJSON(writer, taskDTO(task, 50))
	case request.Method == http.MethodPost && action == "retry":
		if !s.requireSameOrigin(writer, request) {
			return
		}
		// A vfox that is only read takes no task again, as it takes no new one: that of the environment of the task, which
		// that of the route need not be.
		if of, ok := s.workspace.Model(task.Environment); ok {
			if err := outdated(of); err != nil {
				writeTaskError(writer, err)
				return
			}
		}
		writeJSON(writer, taskDTO(model.Tasks.Retry(task), 50))
	default:
		refuseMethod(writer)
	}
}

// refuseNoSuchTask answers that there is no task of the ID.
func refuseNoSuchTask(writer http.ResponseWriter) {
	refuse(writer, http.StatusNotFound, CodeNoSuchTask, "No such task.")
}

// serveTaskLog answers the retained full log of a failed task as plain text,
// for diagnosing beyond the newest lines the task list keeps.
func (s *Server) serveTaskLog(writer http.ResponseWriter, task *state.VfoxTask) {
	const noLog = "No full log was kept for this task."
	path, ok := task.LogFile()
	if !ok {
		refuse(writer, http.StatusNotFound, CodeNoTaskLog, noLog)
		return
	}
	content, err := os.ReadFile(path) //nolint:gosec // The path comes from the queue's own log directory.
	if err != nil {
		refuse(writer, http.StatusNotFound, CodeNoTaskLog, noLog)
		return
	}
	writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = writer.Write(content) //nolint:gosec // The response is explicitly plain text, never HTML.
}

// servePlugins adds a plugin from a URL or an uploaded file.
func (s *Server) servePlugins(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	model := s.modelOf(request)
	if request.Method != http.MethodPost {
		refuseMethod(writer)
		return
	}
	if !s.requireSameOrigin(writer, request) {
		return
	}
	source, err := pluginSource(writer, request)
	if err != nil {
		var refused *refusalError
		if errors.As(err, &refused) {
			writeTaskError(writer, err)
			return
		}
		refuseBody(writer, err, CodeUploadUnreadable, "Cannot read the upload.")
		return
	}
	if alias := strings.TrimSpace(source.alias); alias != "" && !vfox.IsValidPluginName(alias) {
		writeTaskError(writer, rejected(CodeInvalidAlias, "Not a valid plugin name: "+alias, "alias", alias))
		return
	}
	if err := outdated(model); err != nil {
		writeTaskError(writer, err)
		return
	}
	// The deadline counts from the upload: it is what vfox and the environment take.
	ctx, cancel := patience(request)
	defer cancel()
	var task *state.VfoxTask
	if !within(ctx, func() {
		if source.url != "" {
			task, err = model.AddPluginFromURL(source.url, source.alias)
		} else {
			// vfox gets a copy of the upload, which the task deletes.
			task, err = model.AddPluginUpload(source.name, source.content, source.alias)
		}
	}) {
		refuseTimeout(writer, "The computer did not answer in time. The plugin may still be added.")
		return
	}
	if err != nil {
		writeTaskError(writer, err)
		return
	}
	writeJSONStatus(writer, http.StatusCreated, taskDTO(task, 50))
}

// uploadedPlugin is the plugin that a request adds: a URL, or an uploaded file.
type uploadedPlugin struct {
	url     string
	name    string
	content []byte
	alias   string
}

// pluginSource reads a plugin source from JSON or from an uploaded file.
func pluginSource(writer http.ResponseWriter, request *http.Request) (uploadedPlugin, error) {
	var source uploadedPlugin
	contentType := request.Header.Get("Content-Type")
	if strings.HasPrefix(contentType, "multipart/form-data") {
		// Bound the upload before parsing: ParseMultipartForm alone keeps
		// up to 32 MiB in memory and spills the rest to disk without a
		// total limit.
		request.Body = http.MaxBytesReader(writer, request.Body, 33<<20)
		if err := request.ParseMultipartForm(32 << 20); err != nil { //nolint:gosec // Bounded above; G120 does not track MaxBytesReader on the body field.
			return source, err
		}
		source.alias = request.FormValue("alias")
		file, header, err := request.FormFile("file")
		if err != nil {
			return source, missingFields("An uploaded file or a source URL is required.")
		}
		defer func() { _ = file.Close() }()
		source.name = header.Filename
		source.content, err = io.ReadAll(file)
		return source, err
	}
	const noSource = "A source URL is required."
	var req taskRequest
	if err := json.NewDecoder(request.Body).Decode(&req); err != nil {
		if isBodyLimit(err) {
			return source, err
		}
		return source, missingFields(noSource)
	}
	if req.Source == "" {
		return source, missingFields(noSource)
	}
	// Browsers add plugins by URL or by upload. A local path would read a file
	// of this computer that an HTTP request names, so it is rejected here; the
	// desktop application keeps accepting it.
	if !vfox.IsRemotePluginSource(req.Source) {
		return source, rejected(CodePluginSourceRefused, "Only plugin URLs can be added from the browser; upload local files instead.")
	}
	source.url, source.alias = req.Source, req.Alias
	return source, nil
}

// serveConfig edits one vfox configuration key: PUT sets it, DELETE resets
// it to its default. Either way the configuration is reloaded afterwards.
func (s *Server) serveConfig(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	model := s.modelOf(request)
	if !s.requireSameOrigin(writer, request) {
		return
	}
	const noKey = "A key is required."
	switch request.Method {
	case http.MethodPut:
		var req struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		}
		if err := json.NewDecoder(request.Body).Decode(&req); err != nil {
			refuseBody(writer, err, CodeMissingFields, noKey)
			return
		}
		if strings.TrimSpace(req.Key) == "" {
			refuse(writer, http.StatusBadRequest, CodeMissingFields, noKey)
			return
		}
		if refuseStoragePath(writer, req.Key) {
			return
		}
		changeConfig(writer, request, func() error { return model.VfoxConfig.Set(req.Key, req.Value) }, "saved")
	case http.MethodDelete:
		key := strings.TrimSpace(request.URL.Query().Get("key"))
		if key == "" {
			refuse(writer, http.StatusBadRequest, CodeMissingFields, noKey)
			return
		}
		if refuseStoragePath(writer, key) {
			return
		}
		changeConfig(writer, request, func() error { return model.VfoxConfig.Reset(key) }, "reset")
	default:
		refuseMethod(writer)
	}
}

// refuseStoragePath refuses a change of storage.sdkPath alone, and of the section
// storage that holds it, which would leave the installed versions behind where
// vfox looks no more: another device moves them with the migrate operation
// instead, and the computer may set the path without moving anything.
func refuseStoragePath(writer http.ResponseWriter, key string) bool {
	key = strings.ToLower(strings.TrimSpace(key))
	if key != "storage" && !strings.HasPrefix(key, "storage.") {
		return false
	}
	refuse(writer, http.StatusForbidden, CodeChangeOnComputer,
		"The folder of the installed versions is changed by moving them, which the migrate operation does; the path alone is set on the computer.")
	return true
}

// serveStorage answers where the versions of the environment are installed, and
// where an interrupted migration was moving them: GET /api/storage.
func (s *Server) serveStorage(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	if request.Method != http.MethodGet {
		refuseMethod(writer)
		return
	}
	model := s.modelOf(request)
	ctx, cancel := patience(request)
	defer cancel()
	var storage state.Storage
	var err error
	if !within(ctx, func() {
		model.Vfox.EnsureChecked()
		storage, err = model.Storage(ctx)
	}) {
		refuseTimeout(writer, "Asking vfox for the folder of the versions timed out.")
		return
	}
	if err != nil {
		writeVfoxError(writer, err)
		return
	}
	writeJSON(writer, storage)
}

// changeConfig changes the configuration of vfox, which runs vfox and reads the configuration again, and answers done
// once it did.
func changeConfig(writer http.ResponseWriter, request *http.Request, change func() error, done string) {
	ctx, cancel := patience(request)
	defer cancel()
	var err error
	if !within(ctx, func() { err = change() }) {
		refuseTimeout(writer, "vfox did not answer in time. The configuration may still change.")
		return
	}
	if err != nil {
		writeVfoxError(writer, err)
		return
	}
	writeJSON(writer, map[string]bool{done: true})
}

// serveSettings reads the GUI settings, and writes those that another device may change: the language and the mirror.
// The vfox executable and the extra environment of an environment choose the program that its tasks start and what that
// program runs with, so the computer changes them, in its own settings, and another device does not: a request that
// would change either is refused, and changes nothing, the language and the mirror that it names neither. One that names
// them with the values that they have, as a client that sends back what it read does, changes the rest.
func (s *Server) serveSettings(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	model := s.modelOf(request)
	switch request.Method {
	case http.MethodGet:
		writeJSON(writer, settingsDTO(model))
	case http.MethodPut:
		if !s.requireSameOrigin(writer, request) {
			return
		}
		var req struct {
			VfoxExecutable   *string           `json:"vfoxExecutable"`
			ExtraEnvironment map[string]string `json:"extraEnvironment"`
			Language         *string           `json:"language"`
			UpdateMirror     *string           `json:"updateMirror"`
		}
		if err := json.NewDecoder(request.Body).Decode(&req); err != nil {
			refuseBody(writer, err, CodeInvalidRequest, "Invalid request.")
			return
		}
		if changesWhatRuns(model.Preference(), req.VfoxExecutable, req.ExtraEnvironment) {
			refuse(writer, http.StatusForbidden, CodeChangeOnComputer,
				"The vfox executable and the environment variables are changed on the computer only.")
			return
		}
		if req.Language != nil {
			switch settings.LanguagePreference(*req.Language) {
			case settings.LanguageSystem, settings.LanguageEnglish, settings.LanguageSimplifiedChinese:
			default:
				refuse(writer, http.StatusBadRequest, CodeUnknownLanguage, "Unknown language.")
				return
			}
		}
		// A mirror that is stored already is not checked: a client that sends the settings back as it read them changes
		// nothing.
		if req.UpdateMirror != nil {
			mirror := strings.TrimSpace(*req.UpdateMirror)
			if mirror != model.Settings.Settings().UpdateMirror && !update.ValidMirror(mirror) {
				refuse(writer, http.StatusBadRequest, CodeInvalidRequest, "The update mirror is not an http or https address.")
				return
			}
		}
		// The executable and the variables are never written here: what the computer changes meanwhile stays.
		model.Settings.Update(func(current settings.AppSettings) settings.AppSettings {
			if req.Language != nil {
				current.Language = settings.LanguagePreference(*req.Language)
			}
			if req.UpdateMirror != nil {
				current.UpdateMirror = strings.TrimSpace(*req.UpdateMirror)
			}
			return current
		})
		if refuseUnsaved(writer, model.Settings) {
			return
		}
		writeJSON(writer, settingsDTO(model))
	default:
		refuseMethod(writer)
	}
}

// changesWhatRuns reports whether the executable and the variables that a request names would change those of
// preference, which choose the program that the tasks of the environment start and what it runs with. A nil one is not
// named. The executable is taken without the spaces around it, as it was written when another device could set it, and
// no variables are the same as an empty list of them.
func changesWhatRuns(preference settings.EnvironmentSettings, executable *string, variables map[string]string) bool {
	return executable != nil && strings.TrimSpace(*executable) != preference.VfoxExecutable ||
		variables != nil && !maps.Equal(variables, preference.ExtraEnvironment)
}

// refuseUnsaved answers that the change of the settings that a request made is used, and could not be saved, where the
// store does not hold the settings as they are (state.SettingsController.SaveError), and reports whether it did.
func refuseUnsaved(writer http.ResponseWriter, controller *state.SettingsController) bool {
	refusal, unsaved := unsavedRefusal(controller)
	if unsaved {
		WriteRefusal(writer, http.StatusInternalServerError, refusal)
	}
	return unsaved
}

// unsavedRefusal is the refusal of a change of the settings that is used until the application ends and could not be
// saved, and whether the store does not hold the settings as they are.
func unsavedRefusal(controller *state.SettingsController) (Refusal, bool) {
	err := controller.SaveError()
	if err == nil {
		return Refusal{}, false
	}
	reason := err.Error()
	return NewRefusal(CodeSettingsNotSaved, "Could not save the settings: "+reason+". The change is used until vfox+ ends.", "reason", reason), true
}

// settingsDTO is the subset of the GUI settings that other devices read: the
// executable and the variables of the environment of the route, which only the
// computer changes, and the language and the mirror, which they change too.
func settingsDTO(model *state.EnvModel) map[string]interface{} {
	current, preference := model.Settings.Settings(), model.Preference()
	variables := preference.ExtraEnvironment
	if variables == nil {
		variables = map[string]string{}
	}
	return map[string]interface{}{
		"vfoxExecutable":   preference.VfoxExecutable,
		"extraEnvironment": variables,
		"language":         string(current.Language),
		"updateMirror":     current.UpdateMirror,
	}
}

// WebDTO is how other devices connect and whether the application stays after
// its window closes, for the web interface: the settings that say so, and what
// the servers made of them.
type WebDTO struct {
	// Remote is the setting that allows other devices to connect.
	Remote bool `json:"remote"`
	// Port is the port that other devices connect to.
	Port int `json:"port"`
	// Lightweight is the setting that keeps the application running without its window.
	Lightweight bool `json:"lightweight"`
	// Listening reports whether other devices can connect now.
	Listening bool `json:"listening"`
	// Addresses are the addresses of this computer that they can connect to.
	Addresses []string `json:"addresses"`
	// PublicAddress is where something else publishes the interface, such as
	// https://vfox.example.com, or empty when it is only reachable here.
	PublicAddress string `json:"publicAddress"`
	// Tunnel reports whether the application itself publishes the interface
	// through Cloudflare, in which case PublicAddress is its address.
	Tunnel bool `json:"tunnel"`
	// Fingerprint is the SHA-256 fingerprint of the certificate they get.
	Fingerprint string `json:"fingerprint"`
	// SelfSigned reports whether the application made that certificate itself.
	SelfSigned bool `json:"selfSigned"`
	// Error says why other devices cannot connect, when they are allowed to.
	Error string `json:"error"`
}

// webDTO describes the connections of other devices.
func (s *Server) webDTO() WebDTO {
	var status Status
	if s.control != nil {
		status = s.control.Status()
	}
	return webDTOOf(s.workspace.Settings.Settings(), status)
}

// webDTOOf describes the connections of other devices as current and status say.
func webDTOOf(current settings.AppSettings, status Status) WebDTO {
	dto := WebDTO{
		Remote: current.WebRemote, Port: current.EffectiveWebPort(), Lightweight: current.Lightweight,
		Listening: status.Remote, Addresses: orEmpty(status.Addresses), PublicAddress: current.EffectiveWebAddress(),
		Fingerprint: status.Fingerprint, SelfSigned: status.SelfSigned, Error: status.RemoteError,
	}
	if status.TunnelURL != "" {
		dto.PublicAddress, dto.Tunnel = status.TunnelURL, true
	}
	return dto
}

// serveWeb reads and writes how other devices connect and the lightweight mode.
// A change that ends the connections of other devices, the one that asks among
// them, such as turning their access off or another port, is answered before it
// is applied: the answer says how the connections are then.
func (s *Server) serveWeb(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	switch request.Method {
	case http.MethodGet:
		writeJSON(writer, s.webDTO())
	case http.MethodPut:
		if !s.requireSameOrigin(writer, request) {
			return
		}
		var req struct {
			Remote      *bool `json:"remote"`
			Port        *int  `json:"port"`
			Lightweight *bool `json:"lightweight"`
		}
		if err := json.NewDecoder(request.Body).Decode(&req); err != nil {
			refuseBody(writer, err, CodeInvalidRequest, "Invalid request.")
			return
		}
		if req.Port != nil && !settings.ValidWebPort(*req.Port) {
			least, most := strconv.Itoa(settings.MinWebPort), strconv.Itoa(settings.MaxWebPort)
			refuse(writer, http.StatusBadRequest, CodeInvalidPort, "Choose a port between "+least+" and "+most+".", "min", least, "max", most)
			return
		}
		s.changeWeb(writer, func(current *settings.AppSettings) {
			if req.Remote != nil {
				current.WebRemote = *req.Remote
			}
			if req.Port != nil {
				current.WebPort = *req.Port
			}
			if req.Lightweight != nil {
				current.Lightweight = *req.Lightweight
			}
		})
	default:
		refuseMethod(writer)
	}
}

// changeWeb makes a change of the connections of other devices, and answers how they are with it.
func (s *Server) changeWeb(writer http.ResponseWriter, change func(*settings.AppSettings)) {
	changing, ok := s.control.(Changing)
	if !ok {
		s.workspace.Settings.Update(func(current settings.AppSettings) settings.AppSettings {
			change(&current)
			return current
		})
		if refuseUnsaved(writer, s.workspace.Settings) {
			return
		}
		writeJSON(writer, s.webDTO())
		return
	}
	status, apply, err := changing.Change(change)
	unsaved, notSaved := unsavedRefusal(s.workspace.Settings)
	var port *PortError
	switch {
	case errors.As(err, &port):
		number := strconv.Itoa(port.Port)
		refuse(writer, http.StatusConflict, CodePortUnavailable,
			"Cannot listen on port "+number+": "+port.Err.Error()+". Nothing was changed.", "port", number, "reason", port.Err.Error())
	case err != nil:
		refuse(writer, http.StatusInternalServerError, CodeServerFailed, err.Error())
	case apply != nil && notSaved:
		// The change, which is used, ends the connection that asked for it: it is answered first all the same.
		answerThen(writer, http.StatusInternalServerError, unsaved, apply)
	case apply != nil:
		answerThen(writer, http.StatusOK, webDTOOf(s.workspace.Settings.Settings(), status), apply)
	case notSaved:
		WriteRefusal(writer, http.StatusInternalServerError, unsaved)
	default:
		writeJSON(writer, s.webDTO())
	}
}

// serveWebPairing makes a pairing link for a device on the network, and the code
// of it that a phone scans: {url, svg}. The body may name the address of this
// computer to use, one of those that GET /api/web lists.
func (s *Server) serveWebPairing(writer http.ResponseWriter, request *http.Request) {
	paired, ok := s.pairedSession(writer, request)
	if !ok {
		return
	}
	if request.Method != http.MethodPost {
		refuseMethod(writer)
		return
	}
	if !s.requireSameOrigin(writer, request) {
		return
	}
	if s.control == nil {
		refuse(writer, http.StatusNotFound, CodeNoPairing, "This server cannot pair other devices.")
		return
	}
	var req struct {
		Host string `json:"host"`
	}
	// No body is no address; a body that is not JSON is a mistake.
	if err := json.NewDecoder(io.LimitReader(request.Body, 1<<10)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		refuseBody(writer, err, CodeInvalidRequest, "Invalid request.")
		return
	}
	link, err := s.inviteLink(strings.TrimSpace(req.Host), paired.device)
	switch {
	case errors.Is(err, ErrNoRemote):
		refuse(writer, http.StatusConflict, CodeOtherDevicesOff, "Other devices are not allowed to connect. Turn that on first.")
		return
	case errors.Is(err, ErrNoAddress):
		refuse(writer, http.StatusConflict, CodeNoSuchAddress, "This computer has no such address on a network.")
		return
	case err != nil:
		refuseInvitation(writer, err)
		return
	}
	code, err := QRSVG(link)
	if err != nil {
		refuse(writer, http.StatusInternalServerError, CodeServerFailed, "Cannot make a code right now.")
		return
	}
	writeJSON(writer, map[string]string{"url": link, "svg": code})
}

// inviteLink makes a pairing link for the device that asks, which the application makes where it knows who asks.
func (s *Server) inviteLink(host, device string) (string, error) {
	if inviting, ok := s.control.(Inviting); ok {
		return inviting.InviteLink(host, Inviter{server: s, device: device})
	}
	return s.control.RemoteLink(host)
}

// serveQuit ends the application, for the paired device of whoever runs it
// without a window. The answer goes first: quitting ends the connection.
func (s *Server) serveQuit(writer http.ResponseWriter, request *http.Request) {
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
	if s.control == nil {
		refuse(writer, http.StatusNotFound, CodeNoQuit, "This server cannot end the application.")
		return
	}
	answerThen(writer, http.StatusAccepted, map[string]bool{"quitting": true}, s.control.Quit)
}
