/*
 * Copyright 2026 Han Li and contributors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *   http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

// The refusals of the application, said in the language of the page. The application answers a request that it refuses
// with a message in English, a code that says why, and the values that the message names (mygo/pair/refusal.go and
// docs/en/dev/remote-protocol.md, "Errors"); the page says the code in its own words. A code that the page does not
// know, from an application that is newer, shows the message in English, as does an answer with no code: what another
// program said, such as vfox, is passed on as it is.

import type { Refusal } from "./api";
import { t, tf, type Key } from "./i18n";

/**
 * The words of each code of the application: the key of its message in the catalogs, which names the values of the
 * refusal as {name}. A code without words, null, is one whose message says all there is to say.
 */
const words: Record<string, Key | null> = {
  notPaired: "refusalNotPaired",
  crossSite: "refusalCrossSite",
  methodNotAllowed: "refusalMethodNotAllowed",
  noSuchEndpoint: "refusalNoSuchEndpoint",
  invalidRequest: "refusalInvalidRequest",
  requestTooLarge: "refusalRequestTooLarge",
  requestTooSlow: "refusalRequestTooSlow",
  timeout: "refusalTimeout",
  serverFailed: null,
  noPairing: "refusalNoPairing",
  noQuit: "refusalNoQuit",
  otherDevicesOff: "refusalOtherDevicesOff",
  noSuchAddress: "refusalNoSuchAddress",
  noSuchDevice: "refusalNoSuchDevice",
  invalidPort: "refusalInvalidPort",
  portUnavailable: "refusalPortUnavailable",
  unknownLanguage: "refusalUnknownLanguage",
  settingsNotSaved: "refusalSettingsNotSaved",
  changeOnComputer: "refusalChangeOnComputer",
  vfoxOutdated: "refusalVfoxOutdated",
  vfoxNotFound: "refusalVfoxNotFound",
  environmentNotRunning: "refusalEnvironmentNotRunning",
  environmentUnreachable: "refusalEnvironmentUnreachable",
  noSuchEnvironment: "refusalNoSuchEnvironment",
  missingFields: "refusalMissingFields",
  unknownOperation: "refusalUnknownOperation",
  scopeNotOffered: "refusalScopeNotOffered",
  pluginSourceRefused: "refusalPluginSourceRefused",
  notInRegistry: "refusalNotInRegistry",
  invalidPluginName: "refusalInvalidPluginName",
  invalidAlias: "refusalInvalidAlias",
  invalidVersion: "refusalInvalidVersion",
  linkNameInvalid: "refusalLinkNameInvalid",
  linkNameInstalled: "refusalLinkNameInstalled",
  linkNameLinked: "refusalLinkNameLinked",
  linkNameAlias: "refusalLinkNameAlias",
  linkNameNumber: "refusalLinkNameNumber",
  vfoxTimedOut: "refusalVfoxTimedOut",
  notAbsolute: "refusalNotAbsolute",
  noSuchTask: "refusalNoSuchTask",
  noTaskLog: "refusalNoTaskLog",
  noSuchPlugin: "refusalNoSuchPlugin",
  noSuchVersion: "refusalNoSuchVersion",
  noProfile: "refusalNoProfile",
  noSearchChoice: "refusalNoSearchChoice",
  unknownSearch: "refusalUnknownSearch",
  detectUnsupported: "refusalDetectUnsupported",
  unknownVariable: "refusalUnknownVariable",
  variableNotAddress: "refusalVariableNotAddress",
  variableNotChoice: "refusalVariableNotChoice",
  variableNotText: "refusalVariableNotText",
  uploadUnreadable: "refusalUploadUnreadable",
  projectNotSuggested: "refusalProjectNotSuggested",
  noSuchProject: "refusalNoSuchProject",
  noDirectory: "refusalNoDirectory",
  installRunning: "refusalInstallRunning",
  notPlanned: "refusalNotPlanned",
  groupNameEmpty: "refusalGroupNameEmpty",
  groupNameLong: "refusalGroupNameLong",
  groupNameTaken: "refusalGroupNameTaken",
  noSuchGroup: "refusalNoSuchGroup",
  planEmpty: "refusalPlanEmpty",
  noSuchPlanRun: "refusalNoSuchPlanRun",
  planUndone: "refusalPlanUndone",
  noSuchGroupUse: "refusalNoSuchGroupUse",
  groupUseUndone: "refusalGroupUseUndone",
  notExport: "refusalNotExport",
  nothingToUndo: "refusalNothingToUndo",
  gatewayNotPaired: "refusalGatewayNotPaired",
  instanceUnreachable: "refusalInstanceUnreachable",
  instanceCertificate: "refusalInstanceCertificate",
  instanceChanged: "refusalInstanceChanged",
  sessionRenewed: "refusalSessionRenewed",
  gatewayRenews: "refusalGatewayRenews",
};

/** The refusal in the language of the page: its code in the words that the page has, else its message as the application wrote it. */
export function refusalText(refusal: Refusal): string {
  const code = refusal.code;
  if (code === undefined || !Object.prototype.hasOwnProperty.call(words, code)) return refusal.message;
  const key = words[code];
  if (key === null) return refusal.message;
  // An application that names fewer values than the message needs: its own message is better than a gap.
  const params = refusal.params ?? {};
  const missing = [...t(key).matchAll(/\{(\w+)\}/g)].some((name) => !Object.prototype.hasOwnProperty.call(params, name[1]));
  return missing ? refusal.message : tf(key, params);
}
