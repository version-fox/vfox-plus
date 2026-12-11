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

// What `vfox doctor` finds wrong, with what can be done about each finding and what it says, such as how a version
// changed since vfox installed it (mygo/ui/findings.go).

import { html, nothing } from "lit-html";
import { repeat } from "lit-html/directives/repeat.js";
import { confirmDlg, copyText, type Finding, type RunRequest } from "./api";
import { loadDoctor } from "./data";
import { findingSubject, findingTitle, severityText } from "./finding-text";
import { t, tf } from "./i18n";
import { openSheet } from "./overlay";
import { state } from "./state";
import { runTask } from "./tasks";
import { groupHeader, icon } from "./ui";

// What a finding is, in words, which the navigation and the notices say as well (finding-text.ts).
export { findingSubject, findingTitle, severityText };

/** The task that does what the application can do about a finding, if it can do anything. */
export function findingRequest(finding: Finding): RunRequest | null {
  const { sdk, version } = finding;
  switch (finding.action) {
    case "reinstall":
      return { operation: "install", sdk, version, reinstall: true };
    case "adopt":
      return { operation: "doctorAdopt", sdk, version };
    case "unlink":
      return { operation: "uninstall", sdk, version };
    case "install":
      return { operation: "install", sdk, version };
    case "addPlugin":
      return { operation: "add", source: sdk };
    case "unsetAlias":
      return { operation: "aliasUnset", sdk, alias: finding.alias ?? "" };
    default:
      return null;
  }
}

/** What a button says that does what can be done about a finding, and what it asks first where it removes something. */
export function findingAction(finding: Finding): { label: string; confirm?: { title: string; body: string } } | null {
  const name = findingSubject(finding);
  switch (finding.action) {
    case "reinstall":
      return { label: t("versionReinstall"), confirm: { title: tf("findingReinstallTitle", { name }), body: t("findingReinstallBody") } };
    case "unlink":
      return { label: t("findingUnlink"), confirm: { title: tf("findingUnlinkTitle", { name }), body: t("findingUnlinkBody") } };
    case "unsetAlias":
      return {
        label: t("findingUnsetAlias"),
        confirm: { title: tf("findingUnsetAliasTitle", { name: finding.alias ?? "" }), body: t("findingUnsetAliasBody") },
      };
    case "adopt":
      return { label: t("doctorAdopt") };
    case "install":
      return { label: t("fillMissing") };
    case "addPlugin":
      return { label: t("systemAddPlugin") };
    default:
      return null;
  }
}

/** Does what can be done about a finding, after asking where it removes something. */
export async function fixFinding(finding: Finding): Promise<void> {
  const action = findingAction(finding);
  const request = findingRequest(finding);
  if (!action || !request) return;
  if (action.confirm && !(await confirmDlg(action.confirm.title, action.confirm.body, action.label, true))) return;
  await runTask(request);
}

/** The facts of a sdk.drift finding that are no longer what vfox recorded, by name. */
export function changesOf(finding: Finding): { fact: string; was: string; now: string }[] {
  if (finding.id !== "sdk.drift") return [];
  const changes = [];
  for (const fact of Object.keys(finding.detail ?? {}).sort()) {
    const text = finding.detail![fact];
    const at = text.indexOf(" -> ");
    if (at >= 0) changes.push({ fact, was: text.slice(0, at), now: text.slice(at + 4) });
  }
  return changes;
}

/** The findings that the report of the doctor, once it is read, has about a version. */
export function versionFindings(sdk: string, version: string): Finding[] {
  return (state.doctor.report?.findings ?? []).filter((f) => f.sdk === sdk && f.version === version && !f.ignored);
}

/**
 * Whether the doctor can be asked: a vfox that is too old has no `doctor --json`. Nor is one that cannot run asked: the
 * computer looks for a vfox that it lacks again for each question, and tells of it, which would have the page ask again
 * without end.
 */
export function doctorAvailable(): boolean {
  return state.inventory?.vfox.availability === "ready";
}

/** Asks for the report of the doctor where a page shows something of it, and it is out of date and not asked for already. */
export function reconcileDoctor(): void {
  if (doctorAvailable() && state.doctor.stale && !state.doctor.loading) void loadDoctor();
}

/** The sheet of a finding: its message, what changed, and what vfox suggests, with what the application can do. */
export function openFinding(finding: Finding): void {
  openSheet({
    title: () => findingSubject(finding),
    icon: "health-and-safety",
    body: (close) => {
      const action = findingAction(finding);
      const changes = changesOf(finding);
      const hints = finding.hints ?? [];
      const fix = finding.fix ?? [];
      return html`<p class="t-body">${finding.message || finding.id}</p>
        ${changes.length
          ? html`${groupHeader(t("findingChanges"))}
              <ul class="changes">${repeat(changes, (c) => c.fact, (c) => html`<li><code>${tf("findingChange", c)}</code></li>`)}</ul>`
          : nothing}
        ${hints.length || fix.length
          ? html`${groupHeader(t("findingHints"))}
              ${repeat(hints, (hint) => hint, (hint) => html`<p class="t-body muted">${hint}</p>`)}
              ${repeat(fix, (command) => command, (command) => commandBox(command))}`
          : nothing}
        <div class="actions">
          <button type="button" class="btn text" data-autofocus @click=${close}>${t("close")}</button>
          ${action
            ? html`<button type="button" class="btn primary" id="findingFix" @click=${() => {
                close();
                void fixFinding(finding);
              }}>${action.label}</button>`
            : nothing}
        </div>`;
    },
  });
}

/** A command in the monospaced font, with the button that copies it. */
export function commandBox(command: string) {
  return html`<div class="cmdbox">
    <code>${command}</code>
    <button type="button" class="iconbtn sm" aria-label=${t("copy")} title=${t("copy")} @click=${() => copyText(command)}>${icon("content-copy", "sm")}</button>
  </div>`;
}
