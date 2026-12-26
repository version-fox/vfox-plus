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
import { api, apiIn, confirmDlg, copyText, inEnvironment, messageOf, showError, snack, unsaved, type Finding, type RunRequest } from "./api";
import { countedText } from "./count-text";
import { loadDoctor, loadNotices } from "./data";
import { findingSubject, findingTitle, severityText } from "./finding-text";
import { t, tf, tn } from "./i18n";
import { findingNoticeId } from "./notices-model";
import { openSheet } from "./overlay";
import { update } from "./render";
import { LOCAL } from "./scope";
import { readOnly, serverHas, state } from "./state";
import { runTask } from "./tasks";
import { groupHeader, icon, named } from "./ui";
import { INSTALLS } from "./version-model";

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

/** Whether the task that puts a finding right waits or runs in the environment that is shown. */
export function fixing(finding: Finding): boolean {
  const request = findingRequest(finding);
  if (!request) return false;
  // The request that adds a plugin queues the task that the tasks name addPlugin.
  const operation = request.operation === "add" ? "addPlugin" : String(request.operation);
  // An install that makes its version global installs a missing one as well.
  const operations: ReadonlySet<string> = finding.action === "install" ? INSTALLS : new Set([operation]);
  return state.tasks.some(
    (task) =>
      (task.status === "queued" || task.status === "running") &&
      (task.environment || LOCAL) === state.environment &&
      operations.has(task.operation) &&
      task.sdk === finding.sdk &&
      (operation === "addPlugin" || (operation === "aliasUnset" ? task.alias === finding.alias : task.version === finding.version)),
  );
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

// ---- ignoring ----

// Whether the person opened the findings that they ignore.
let ignoredOpen = false;

/** Folds the ignored findings again, as the page comes to show another environment, whose findings are others. */
export function foldIgnored(): void {
  ignoredOpen = false;
}

/** The findings of the report that vfox+ or the configuration of vfox ignores. */
export function ignoredFindings(): Finding[] {
  return (state.doctor.report?.findings ?? []).filter((finding) => finding.ignored);
}

// Marks the findings that `matches` takes as ignored, or as not, in the report, so that the page shows at once what the
// computer will say.
function markIgnored(matches: (finding: Finding) => boolean, ignored: boolean, rule?: string): void {
  const report = state.doctor.report;
  if (!report) return;
  const findings = report.findings.map((one) => (matches(one) ? { ...one, ignored, rule: ignored ? rule : undefined } : one));
  state.doctor.report = { ...report, findings };
  update();
}

// Has the report and the notices read again, which the computer makes of it.
function rereadHealth(): void {
  state.doctor.stale = true;
  void loadDoctor();
  void loadNotices();
}

const sameFinding = (a: Finding, b: Finding) => findingNoticeId(a) === findingNoticeId(b);

// The rule that hides a finding, as the computer makes it (vfox.RuleOf, mygo/core/vfox/findings.go): the check, then the plugin and the version
// where the finding is about them, as `vfox doctor --ignore` writes it.
const ruleOf = (finding: Finding): string => finding.id + (finding.sdk ? ":" + finding.sdk + (finding.version ? "@" + finding.version : "") : "");

// The snack bars whose Undo takes back a rule, by the environment of the rule and the rule: they go once that rule of that environment is
// taken back by another way, and leave those of the same rule in another.
const ignoreSnacks = new Map<string, () => void>();
const ignoreSnack = (environment: string, rule: string): string => environment + "\n" + rule;

// Takes back the rule that hides the findings that `matches` takes, in `environment`, where it is, whatever the page shows.
async function restore(environment: string, rule: string, matches: (finding: Finding) => boolean): Promise<void> {
  const path = "/api/doctor/ignore?rule=" + encodeURIComponent(rule);
  const send = { method: "DELETE" };
  try {
    await (environment === state.environment ? api(path, send) : apiIn(environment, path, send));
  } catch (error) {
    showError(inEnvironment(environment, messageOf(error)));
    // Where the computer took it back and could not write the settings that say so, it is taken back all the same: the page goes on.
    if (!unsaved(error)) return;
  }
  ignoreSnacks.get(ignoreSnack(environment, rule))?.();
  ignoreSnacks.delete(ignoreSnack(environment, rule));
  // The page that shows another environment has none of the report of this one.
  if (environment !== state.environment) return;
  markIgnored(matches, false);
  rereadHealth();
}

/**
 * Hides a finding until the person takes that back: the application keeps it, and vfox is not asked to ignore anything. It is
 * done at once, with a snack bar that undoes it.
 */
export async function ignoreFinding(finding: Finding): Promise<void> {
  const environment = state.environment;
  markIgnored((one) => sameFinding(one, finding), true);
  let rule: string;
  try {
    const answer = (await api("/api/doctor/ignore", { method: "POST", body: JSON.stringify({ id: finding.id, sdk: finding.sdk, version: finding.version }) })) as { rule: string };
    rule = answer.rule;
  } catch (error) {
    if (!unsaved(error)) {
      // The page that shows another environment has nothing of this one to put back: the refusal is said all the same, with its name.
      if (environment === state.environment) markIgnored((one) => sameFinding(one, finding), false);
      showError(inEnvironment(environment, messageOf(error)));
      return;
    }
    // The computer hides it and could not write the settings that say so: it stays hidden until vfox+ ends, and the Undo is offered, as on the
    // desktop (mygo/ui/ignore.go). The answer holds no rule, which is the one that the computer makes of a finding.
    showError(inEnvironment(environment, messageOf(error)));
    rule = ruleOf(finding);
  }
  // The page that shows another environment has none of the report of this one: the Undo is offered all the same.
  if (environment === state.environment) {
    markIgnored((one) => sameFinding(one, finding), true, rule);
    rereadHealth();
  }
  const undo = () => void restore(environment, rule, (one) => one.rule === rule || sameFinding(one, finding));
  ignoreSnacks.get(ignoreSnack(environment, rule))?.();
  ignoreSnacks.set(ignoreSnack(environment, rule), snack(tf("findingIgnored", { title: findingTitle(finding) }), t("actionUndo"), undo, false, environment));
}

/** Takes back what the person ignores, which has the finding shown again. */
export async function stopIgnoring(finding: Finding): Promise<void> {
  const rule = finding.rule;
  if (rule) await restore(state.environment, rule, (one) => one.rule === rule);
}

function ignoredRow(finding: Finding) {
  const title = findingTitle(finding);
  return html`<div class="item linkrow">
    <button type="button" class="rowopen" aria-label=${title} @click=${() => openFinding(finding)}></button>
    <span class="lead">${icon("visibility-off")}</span>
    <span class="grow"><b>${title}</b><span class="muted t-body">${findingSubject(finding)}</span></span>
    ${finding.rule
      ? html`<span class="trail"><button type="button" class="btn text" data-restore=${findingNoticeId(finding)} aria-label=${named(t("findingStopIgnoring"), title)}
          @click=${() => void stopIgnoring(finding)}>${icon("visibility", "sm")}<span>${t("findingStopIgnoring")}</span></button></span>`
      : html`<span class="muted t-label trail">${t("configListReadOnly")}</span>`}
  </div>`;
}

/** What the person ignores, counted and folded away, each with the way back; nothing where nothing is ignored. */
export function ignoredSection() {
  const ignored = ignoredFindings();
  if (!ignored.length) return nothing;
  const toggle = () => {
    ignoredOpen = !ignoredOpen;
    update();
  };
  return html`<div class="ignored">
    <button type="button" class="btn text foldbtn" id="ignoredToggle" aria-expanded=${ignoredOpen} aria-controls="ignoredList" @click=${toggle}>
      <span>${countedText(tn("findingsIgnoredOne", "findingsIgnored", ignored.length), ignored.length)}</span>${icon(ignoredOpen ? "keyboard-arrow-up" : "keyboard-arrow-down", "sm")}
    </button>
    <div class=${ignoredOpen ? "fold open" : "fold"} id="ignoredList"><div><div class="list">${repeat(ignored, findingNoticeId, ignoredRow)}</div></div></div>
  </div>`;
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
      // An older vfox+ has no route to ignore a finding.
      const ignorable = serverHas("ignoreFindings");
      return html`<p class="t-body" data-vfox>${finding.message || finding.id}</p>
        ${changes.length
          ? html`${groupHeader(t("findingChanges"))}
              <ul class="changes">${repeat(changes, (c) => c.fact, (c) => html`<li><code>${tf("findingChange", c)}</code></li>`)}</ul>`
          : nothing}
        ${hints.length || fix.length
          ? html`${groupHeader(t("findingHints"))}
              ${repeat(hints, (hint) => hint, (hint) => html`<p class="t-body muted" data-vfox>${hint}</p>`)}
              ${repeat(fix, (command) => command, (command) => commandBox(command))}`
          : nothing}
        ${finding.ignored
          ? finding.rule
            ? nothing
            : html`<p class="t-body muted">${t("configListReadOnly")}</p>`
          : ignorable
            ? html`<p class="t-label muted">${t("findingIgnoreHelp")}</p>`
            : nothing}
        <div class="actions">
          ${finding.ignored
            ? finding.rule
              ? html`<button type="button" class="btn text" id="findingRestore" @click=${() => {
                  close();
                  void stopIgnoring(finding);
                }}>${t("findingStopIgnoring")}</button>`
              : nothing
            : ignorable
              ? html`<button type="button" class="btn text" id="findingIgnore" @click=${() => {
                  close();
                  void ignoreFinding(finding);
                }}>${t("findingIgnore")}</button>`
              : nothing}
          <button type="button" class="btn text" data-autofocus @click=${close}>${t("close")}</button>
          ${action && !readOnly()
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

/** The program that a shell runs instead of the commands of the plugin, where `vfox doctor` says that one does (path.shadowed): the first such finding that is not ignored. */
export function shadowing(sdk: string): { version: string; commands: string; winner: string } | null {
  for (const finding of state.doctor.report?.findings ?? []) {
    if (finding.id === "path.shadowed" && !finding.ignored && finding.sdk.toLowerCase() === sdk.toLowerCase() && finding.detail?.winner) {
      return { version: finding.version, commands: finding.detail.commands ?? "", winner: finding.detail.winner };
    }
  }
  return null;
}
