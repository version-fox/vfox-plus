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

// What a finding of `vfox doctor` is, in words: the twin of FindingTitle, FindingSubject and SeverityLabel of mygo/ui/pages
// (notices.go), which the desktop and the phone say it by. Light on purpose, as the navigation and the notices need it without
// the sheets and the tasks that findings.ts draws.

import type { Finding } from "./api";
import { t, tf, type Key } from "./i18n";

// The findings of vfox that the page names in a few words of its own; the message of vfox is in their details.
const TITLES: Record<string, Key> = {
  "sdk.drift": "findingTitleDrift",
  "sdk.no-receipt": "findingTitleNoReceipt",
  "sdk.fingerprint-failed": "findingTitleFingerprint",
  "sdk.link-dangling": "findingTitleDangling",
  "sdk.payload-empty": "findingTitleEmpty",
  "sdk.envkeys-failed": "findingTitleEnvKeys",
  "sdk.install-interrupted": "findingTitleInterrupted",
  "sdk.plugin-missing": "findingTitlePluginMissing",
  "plugin.incompatible": "findingTitleIncompatible",
  "alias.dangling": "findingTitleAlias",
  "path.shadowed": "findingTitleShadowed",
  "path.unusable": "findingTitleUnusable",
};

/** What a finding is about: `<plugin>@<version>`, the plugin, or the name of the check where it is about none. */
export function findingSubject(finding: Finding): string {
  if (!finding.sdk) return finding.id;
  return finding.version ? finding.sdk + "@" + finding.version : finding.sdk;
}

/** What a finding is, in a few words in the language of the page. */
export function findingTitle(finding: Finding): string {
  const key = TITLES[finding.id];
  if (key && (finding.sdk || finding.id === "path.unusable")) return tf(key, { name: findingSubject(finding) });
  return finding.message || finding.id;
}

/** How bad a finding is, as vfox ranks it. */
export function severityText(severity: string): string {
  switch (severity) {
    case "error":
      return t("findingSeverityError");
    case "warn":
      return t("findingSeverityWarning");
    case "info":
      return t("findingSeverityNotice");
    default:
      return severity;
  }
}
