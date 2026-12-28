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

package i18n

// The refusals of the computer, in the words of the app. The computer answers a request that it refuses, or
// that fails, with a message in English, a code that says why, and the values that the message names
// (mygo/pair/refusal.go, and "Errors" in docs/en/dev/remote-protocol.md); the app says a code that it knows in
// its own language, with those values, and shows the message of the computer for any other, such as the code
// of a computer that is newer, and for an answer that has none: what another program said, such as vfox, is
// passed on as it is. The words are those of the web interface (mygo/web/src/refusals.ts and its catalogs), so
// that the two interfaces say the same of the same refusal, and they are messages of the shared catalogues,
// under keys that start with "refusal", but for the two that the desktop says itself; a test keeps the codes
// the same as the computer's.

// refusalWords is the key of the message of each code, which names the values of the refusal as its
// arguments. A code with no key is one whose message says all there is to say.
var refusalWords = map[string]string{
	"notPaired":              "refusalNotPaired",
	"crossSite":              "refusalCrossSite",
	"methodNotAllowed":       "refusalMethodNotAllowed",
	"noSuchEndpoint":         "refusalNoSuchEndpoint",
	"invalidRequest":         "refusalInvalidRequest",
	"requestTooLarge":        "refusalRequestTooLarge",
	"requestTooSlow":         "refusalRequestTooSlow",
	"timeout":                "refusalTimeout",
	"serverFailed":           "",
	"noPairing":              "refusalNoPairing",
	"noQuit":                 "refusalNoQuit",
	"otherDevicesOff":        "refusalOtherDevicesOff",
	"noSuchAddress":          "refusalNoSuchAddress",
	"noSuchDevice":           "refusalNoSuchDevice",
	"invalidPort":            "webPortInvalid",
	"portUnavailable":        "webPortRefused",
	"unknownLanguage":        "refusalUnknownLanguage",
	"settingsNotSaved":       "refusalSettingsNotSaved",
	"changeOnComputer":       "refusalChangeOnComputer",
	"vfoxOutdated":           "refusalVfoxOutdated",
	"vfoxNotFound":           "refusalVfoxNotFound",
	"environmentNotRunning":  "refusalEnvironmentNotRunning",
	"environmentUnreachable": "refusalEnvironmentUnreachable",
	"noSuchEnvironment":      "refusalNoSuchEnvironment",
	"missingFields":          "refusalMissingFields",
	"unknownOperation":       "refusalUnknownOperation",
	"scopeNotOffered":        "refusalScopeNotOffered",
	"pluginSourceRefused":    "refusalPluginSourceRefused",
	"notInRegistry":          "refusalNotInRegistry",
	"invalidPluginName":      "refusalInvalidPluginName",
	"invalidAlias":           "refusalInvalidAlias",
	"invalidVersion":         "refusalInvalidVersion",
	"linkNameInvalid":        "refusalLinkNameInvalid",
	"linkNameInstalled":      "refusalLinkNameInstalled",
	"linkNameLinked":         "refusalLinkNameLinked",
	"linkNameAlias":          "refusalLinkNameAlias",
	"linkNameNumber":         "refusalLinkNameNumber",
	"notAbsolute":            "refusalNotAbsolute",
	"vfoxTimedOut":           "refusalVfoxTimedOut",
	"noSuchTask":             "refusalNoSuchTask",
	"noTaskLog":              "refusalNoTaskLog",
	"noSuchPlugin":           "refusalNoSuchPlugin",
	"noSuchVersion":          "refusalNoSuchVersion",
	"noProfile":              "refusalNoProfile",
	"noSearchChoice":         "refusalNoSearchChoice",
	"unknownSearch":          "refusalUnknownSearch",
	"detectUnsupported":      "refusalDetectUnsupported",
	"unknownVariable":        "refusalUnknownVariable",
	"variableNotAddress":     "refusalVariableNotAddress",
	"variableNotChoice":      "refusalVariableNotChoice",
	"variableNotText":        "refusalVariableNotText",
	"uploadUnreadable":       "refusalUploadUnreadable",
	"projectNotSuggested":    "refusalProjectNotSuggested",
	"noSuchProject":          "refusalNoSuchProject",
	"noDirectory":            "refusalNoDirectory",
	"groupNameEmpty":         "refusalGroupNameEmpty",
	"groupNameLong":          "refusalGroupNameLong",
	"groupNameTaken":         "refusalGroupNameTaken",
	"noSuchGroup":            "refusalNoSuchGroup",
	"planEmpty":              "refusalPlanEmpty",
	"noSuchPlanRun":          "refusalNoSuchPlanRun",
	"planUndone":             "refusalPlanUndone",
	"noSuchGroupUse":         "refusalNoSuchGroupUse",
	"groupUseUndone":         "refusalGroupUseUndone",
	"installRunning":         "refusalInstallRunning",
	"notPlanned":             "refusalNotPlanned",
	"gatewayNotPaired":       "refusalGatewayNotPaired",
	"instanceUnreachable":    "refusalInstanceUnreachable",
	"instanceCertificate":    "refusalInstanceCertificate",
	"instanceChanged":        "refusalInstanceChanged",
	"sessionRenewed":         "refusalSessionRenewed",
	"gatewayRenews":          "refusalGatewayRenews",
}

// Refusal says why the computer refused a request, in the current language: the words of code, with the
// values of params as the arguments of the message. The values are put as they are, whatever they look like.
// It is false for a code that the app has no words for, and for one whose message names a value that params
// lacks, as a computer that names fewer values than the words need: the caller then shows the message of the
// computer, which is better than a gap.
func Refusal(code string, params map[string]string) (string, bool) {
	key, args, ok := RefusalMessage(code, params)
	if !ok {
		return "", false
	}
	return Text(key, args...), true
}

// RefusalMessage is Refusal as the key of its message and the arguments of the message, for
// what says the message itself, as a view that says it again in another language. It is
// false where Refusal is.
func RefusalMessage(code string, params map[string]string) (key string, args []any, ok bool) {
	key = refusalWords[code]
	if key == "" {
		return "", nil, false
	}
	names, ok := arguments(Current(), key)
	if !ok {
		return "", nil, false
	}
	args = make([]any, 0, 2*len(names))
	for _, name := range names {
		value, named := params[name]
		if !named {
			return "", nil, false
		}
		args = append(args, name, value)
	}
	return key, args, true
}
