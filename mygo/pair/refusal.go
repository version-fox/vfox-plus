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

// The refusals of the server, and its failures (see docs/en/dev/remote-protocol.md#errors).

package pair

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"

	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// The codes of the refusals: why a request is not done. A client says a code that it knows in its own words, with the
// values of the parameters named below, and shows the message of any other: a code keeps its meaning, and a new one
// needs no new client. The web interface has the words of every one (mygo/web/src/refusals.ts).
const (
	// CodeNotPaired: the request carries no session that lasts.
	CodeNotPaired = "notPaired"
	// CodeCrossSite: a page of another site made the request.
	CodeCrossSite = "crossSite"
	// CodeMethodNotAllowed: the route does not take the method.
	CodeMethodNotAllowed = "methodNotAllowed"
	// CodeNoSuchEndpoint: there is no such route.
	CodeNoSuchEndpoint = "noSuchEndpoint"
	// CodeInvalidRequest: the request cannot be read.
	CodeInvalidRequest = "invalidRequest"
	// CodeRequestTooLarge: the body of the request is larger than the server takes.
	CodeRequestTooLarge = "requestTooLarge"
	// CodeRequestTooSlow: the body of the request did not arrive in time.
	CodeRequestTooSlow = "requestTooSlow"
	// CodeTimeout: the computer did not answer in time; what the request changes may still change.
	CodeTimeout = "timeout"
	// CodeServerFailed: the server could not do what it was asked.
	CodeServerFailed = "serverFailed"

	// CodeNoPairing: this server cannot pair other devices.
	CodeNoPairing = "noPairing"
	// CodeNoQuit: this server cannot end the application.
	CodeNoQuit = "noQuit"
	// CodeOtherDevicesOff: other devices are not allowed to connect.
	CodeOtherDevicesOff = "otherDevicesOff"
	// CodeNoSuchAddress: the computer has no such address on a network.
	CodeNoSuchAddress = "noSuchAddress"
	// CodeNoSuchDevice: no paired device has the ID.
	CodeNoSuchDevice = "noSuchDevice"

	// CodeInvalidPort: the port is none that other devices may connect to: {min}, {max}.
	CodeInvalidPort = "invalidPort"
	// CodePortUnavailable: the port cannot be listened on, such as one in use, and nothing was changed: {port}, {reason}.
	CodePortUnavailable = "portUnavailable"
	// CodeUnknownLanguage: the language is none that the application has.
	CodeUnknownLanguage = "unknownLanguage"
	// CodeSettingsNotSaved: the change of the settings is used until the application ends, but the settings could not
	// be saved: {reason}.
	CodeSettingsNotSaved = "settingsNotSaved"
	// CodeChangeOnComputer: the vfox executable, the environment variables and the storage.sdkPath of vfox alone are
	// changed on the computer only, and nothing of the request was changed.
	CodeChangeOnComputer = "changeOnComputer"

	// CodeVfoxOutdated: vfox is too old for the change: {version}, {minimum}.
	CodeVfoxOutdated = "vfoxOutdated"
	// CodeVfoxNotFound: vfox cannot be started: {reason}.
	CodeVfoxNotFound = "vfoxNotFound"
	// CodeEnvironmentNotRunning: the environment does not run.
	CodeEnvironmentNotRunning = "environmentNotRunning"
	// CodeEnvironmentUnreachable: the environment cannot be reached: {reason}.
	CodeEnvironmentUnreachable = "environmentUnreachable"
	// CodeNoSuchEnvironment: there is no such environment.
	CodeNoSuchEnvironment = "noSuchEnvironment"

	// CodeMissingFields: the request lacks what it needs.
	CodeMissingFields = "missingFields"
	// CodeUnknownOperation: the task has no known operation.
	CodeUnknownOperation = "unknownOperation"
	// CodeScopeNotOffered: another device changes the global scope and the listed projects only.
	CodeScopeNotOffered = "scopeNotOffered"
	// CodePluginSourceRefused: a plugin of the registry or a URL is added from another device, and no file of the computer.
	CodePluginSourceRefused = "pluginSourceRefused"
	// CodeNotInRegistry: only a plugin of the registry is added with the installs that are linked to it.
	CodeNotInRegistry = "notInRegistry"
	// CodeInvalidPluginName: the name is none of a plugin: {name}.
	CodeInvalidPluginName = "invalidPluginName"
	// CodeInvalidAlias: the name is none of an alias: {alias}.
	CodeInvalidAlias = "invalidAlias"
	// CodeInvalidVersion: the version is none that vfox takes: {version}.
	CodeInvalidVersion = "invalidVersion"
	// CodeLinkNameInvalid: the name cannot name a version: {name}.
	CodeLinkNameInvalid = "linkNameInvalid"
	// CodeLinkNameInstalled: a version of that name is installed: {sdk}, {name}.
	CodeLinkNameInstalled = "linkNameInstalled"
	// CodeLinkNameLinked: the name is linked already: {sdk}, {name}, {target}.
	CodeLinkNameLinked = "linkNameLinked"
	// CodeLinkNameAlias: an alias has the name: {sdk}, {name}, {target}.
	CodeLinkNameAlias = "linkNameAlias"
	// CodeLinkNameNumber: the name of a copy is only digits and dots: {name}.
	CodeLinkNameNumber = "linkNameNumber"
	// CodeVfoxTimedOut: vfox did not answer in time, and was stopped.
	CodeVfoxTimedOut = "vfoxTimedOut"
	// CodeNotAbsolute: the folder is not named by an absolute path: {path}.
	CodeNotAbsolute = "notAbsolute"
	// CodeNoSuchTask: no task has the ID.
	CodeNoSuchTask = "noSuchTask"
	// CodeNoTaskLog: no full log was kept for the task.
	CodeNoTaskLog = "noTaskLog"
	// CodeNoSuchPlugin: vfox knows no plugin of the name: {name}.
	CodeNoSuchPlugin = "noSuchPlugin"
	// CodeNoSuchVersion: no version of the plugin is installed under the name: {name}, {version}.
	CodeNoSuchVersion = "noSuchVersion"
	// CodeNoProfile: the application knows nothing more about the plugin: {name}.
	CodeNoProfile = "noProfile"
	// CodeNoSearchChoice: the plugin offers no choice of what it lists: {name}.
	CodeNoSearchChoice = "noSearchChoice"
	// CodeUnknownSearch: the plugin lists no such choice: {name}, {value}.
	CodeUnknownSearch = "unknownSearch"
	// CodeDetectUnsupported: the plugin cannot look for the installs of the computer: {name}.
	CodeDetectUnsupported = "detectUnsupported"
	// CodeUnknownVariable: the plugin does not read the variable: {name}, {key}.
	CodeUnknownVariable = "unknownVariable"
	// CodeVariableNotAddress: the variable takes an address that starts with http:// or https://: {key}.
	CodeVariableNotAddress = "variableNotAddress"
	// CodeVariableNotChoice: the variable takes one of its listed values: {key}.
	CodeVariableNotChoice = "variableNotChoice"
	// CodeVariableNotText: the variable takes one short line of text: {key}.
	CodeVariableNotText = "variableNotText"
	// CodeUploadUnreadable: the uploaded file cannot be read.
	CodeUploadUnreadable = "uploadUnreadable"

	// CodeProjectNotSuggested: another device adds the projects that the computer suggests only.
	CodeProjectNotSuggested = "projectNotSuggested"
	// CodeNoSuchProject: the project is not listed.
	CodeNoSuchProject = "noSuchProject"
	// CodeNoDirectory: the folder is not there: {path}.
	CodeNoDirectory = "noDirectory"
	// CodeGroupNameEmpty: a group needs a name.
	CodeGroupNameEmpty = "groupNameEmpty"
	// CodeGroupNameLong: the name of the group is too long.
	CodeGroupNameLong = "groupNameLong"
	// CodeGroupNameTaken: another group has the name.
	CodeGroupNameTaken = "groupNameTaken"
	// CodeNoSuchGroup: there is no such group.
	CodeNoSuchGroup = "noSuchGroup"
	// CodePlanEmpty: the plan has nothing to do.
	CodePlanEmpty = "planEmpty"
	// CodeNoSuchPlanRun: there is no such applied plan, which the computer forgets once it has others after it.
	CodeNoSuchPlanRun = "noSuchPlanRun"
	// CodePlanUndone: the plan was taken back already.
	CodePlanUndone = "planUndone"
	// CodeNoSuchGroupUse: there is no such change of a version of a group, which the computer forgets once it has others after it.
	CodeNoSuchGroupUse = "noSuchGroupUse"
	// CodeGroupUseUndone: the change of a version of a group was taken back already.
	CodeGroupUseUndone = "groupUseUndone"

	// CodeInstallRunning: vfox is being installed already.
	CodeInstallRunning = "installRunning"
	// CodeNotPlanned: the release to install is not the one that was planned.
	CodeNotPlanned = "notPlanned"

	// CodeGatewayNotPaired: the gateway is paired with no vfox+.
	CodeGatewayNotPaired = "gatewayNotPaired"
	// CodeInstanceUnreachable: the gateway cannot reach the vfox+: {address}, {reason}.
	CodeInstanceUnreachable = "instanceUnreachable"
	// CodeInstanceCertificate: the certificate of the vfox+ is not the one that the gateway trusts: {address},
	// {fingerprint}, {trusted}.
	CodeInstanceCertificate = "instanceCertificate"
	// CodeInstanceChanged: the gateway was paired with another vfox+ while the request was under way.
	CodeInstanceChanged = "instanceChanged"
	// CodeSessionRenewed: the gateway renewed its session while the request was under way, and it was not sent again.
	CodeSessionRenewed = "sessionRenewed"
	// CodeGatewayRenews: the session of the gateway at vfox+ is the gateway's to renew.
	CodeGatewayRenews = "gatewayRenews"
)

// Refusal is the body of an answer that refuses a request or says that it failed.
type Refusal struct {
	// Error says why, in English.
	Error string `json:"error"`
	// Code names the reason, for a client that says it in its own words with Params, the values that the message
	// names. Both are left out of an answer that only passes on what another program said, such as vfox.
	Code   string            `json:"code,omitempty"`
	Params map[string]string `json:"params,omitempty"`
}

// WriteRefusal answers status with refusal.
func WriteRefusal(writer http.ResponseWriter, status int, refusal Refusal) {
	header := writer.Header()
	header.Set("Content-Type", "application/json; charset=utf-8")
	header.Set("X-Content-Type-Options", "nosniff")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(refusal)
}

// NewRefusal is the refusal with message in English and code, whose values params names, each name before its value.
func NewRefusal(code, message string, params ...string) Refusal {
	refusal := Refusal{Error: message, Code: code}
	if len(params) > 1 {
		refusal.Params = make(map[string]string, len(params)/2)
		for i := 0; i+1 < len(params); i += 2 {
			refusal.Params[params[i]] = params[i+1]
		}
	}
	return refusal
}

// refuse answers status with a refusal (see NewRefusal).
func refuse(writer http.ResponseWriter, status int, code, message string, params ...string) {
	WriteRefusal(writer, status, NewRefusal(code, message, params...))
}

// refuseMethod refuses a request whose route does not take its method.
func refuseMethod(writer http.ResponseWriter) {
	refuse(writer, http.StatusMethodNotAllowed, CodeMethodNotAllowed, "Method not allowed.")
}

// refuseTimeout answers that the computer did not answer a request in time.
func refuseTimeout(writer http.ResponseWriter, message string) {
	refuse(writer, http.StatusGatewayTimeout, CodeTimeout, message)
}

// isBodyLimit reports whether reading a body failed for what the server allows it: it is too large, or it did not
// arrive in time.
func isBodyLimit(err error) bool {
	var large *http.MaxBytesError
	return errors.As(err, &large) || errors.Is(err, os.ErrDeadlineExceeded)
}

// refuseBody answers a body that could not be read into a request: one that is too large, one that did not arrive in
// time, and else what the route says of it.
func refuseBody(writer http.ResponseWriter, err error, code, message string) {
	var large *http.MaxBytesError
	switch {
	case errors.As(err, &large):
		refuse(writer, http.StatusRequestEntityTooLarge, CodeRequestTooLarge,
			"The request is larger than the "+strconv.FormatInt(large.Limit, 10)+" bytes that the server takes.")
	case errors.Is(err, os.ErrDeadlineExceeded):
		refuse(writer, http.StatusRequestTimeout, CodeRequestTooSlow, "The request did not arrive in time.")
	default:
		refuse(writer, http.StatusBadRequest, code, message)
	}
}

// writeVfoxError answers with the message of a vfox failure, and with the code of one that is not vfox's own: an
// environment that does not run or cannot be reached, a vfox that cannot be started or that is too old.
func writeVfoxError(writer http.ResponseWriter, err error) {
	var unreachable *env.UnreachableError
	var notFound *vfox.VfoxNotFoundError
	var outdated *vfox.OutdatedError
	var timedOut *vfox.TimeoutError
	refusal := Refusal{Error: err.Error()}
	switch {
	case errors.As(err, &timedOut):
		refusal = NewRefusal(CodeVfoxTimedOut, err.Error())
	case errors.Is(err, env.ErrNotRunning):
		refusal = NewRefusal(CodeEnvironmentNotRunning, err.Error())
	case errors.As(err, &unreachable):
		refusal = NewRefusal(CodeEnvironmentUnreachable, err.Error(), "reason", err.Error())
	case errors.As(err, &notFound):
		refusal = NewRefusal(CodeVfoxNotFound, err.Error(), "reason", err.Error())
	case errors.As(err, &outdated):
		refusal = outdatedRefusal(outdated)
	}
	WriteRefusal(writer, http.StatusBadGateway, refusal)
}

// outdatedRefusal is why a vfox that is too old does not make a change.
func outdatedRefusal(err *vfox.OutdatedError) Refusal {
	return NewRefusal(CodeVfoxOutdated, err.Error(), "version", err.Version, "minimum", vfox.MinimumVfoxVersion)
}
