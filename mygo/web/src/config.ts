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

// The configuration of vfox in the settings: each key that the page knows with the control that fits it, as the settings of
// the desktop have them (mygo/ui/settings.go): a switch, a menu of choices, a text that a dialog edits, or a list that can only
// be reset; the folder of the installed versions, which is moved and not set, and the GitHub mirror of vfox, which asks first.
// The keys that the page does not know are listed as vfox prints them.

import { html, nothing } from "lit-html";
import { live } from "lit-html/directives/live.js";
import { repeat } from "lit-html/directives/repeat.js";
import { api, apiIn, confirmDlg, inEnvironment, messageOf, showError, snack, type ConfigEntry, type Inventory } from "./api";
import { validAddress } from "./checks";
import { knownNow, loadInventory, loadProjects, loadStorage, reloadConfigOf } from "./data";
import { notSending, sendRequest } from "./dialog-send";
import { t, tf, type Key } from "./i18n";
import { openMenu, openSheet } from "./overlay";
import { update } from "./render";
import { navigate } from "./router";
import { LOCAL } from "./scope";
import { pulseRow } from "./settings-motion";
import { readOnly, serverHas, state } from "./state";
import { isActive, notUndone, queueTask, runTask } from "./tasks";
import { chip, groupHeader, icon, named, spinner, tag } from "./ui";
import { isEnding } from "./version-model";

/** The mirror of GitHub that is offered for github.baseUrl: a prefix that serves what is under https://github.com. */
export const GITHUB_MIRROR = "https://gh-proxy.org/https://github.com";

const GITHUB_KEY = "github.baseUrl";

type Choice = [value: string, label: Key];

interface Known {
  key: string;
  title: Key;
  icon: string;
  kind: "switch" | "choice" | "text" | "list" | "storage" | "github";
  /** Whether the row is shown, by the value that the page shows of a key (a row without it is shown whenever vfox has its key). */
  shownWhen?: (valueOf: (key: string) => string) => boolean;
  /** What the row says of the setting. */
  help?: Key;
  /** What a text or a folder that is empty stands for. */
  empty?: Key;
  choices?: Choice[];
}

/** The values of legacyVersionFile.strategy as vfox names them (internal/config/legacy_version_file.go). */
export const STRATEGIES: Choice[] = [
  ["specified", "strategySpecified"],
  ["latest_installed", "strategyInstalled"],
  ["latest_available", "strategyAvailable"],
];

const PATH_MODES: Choice[] = [
  ["legacy", "pathModeLegacy"],
  ["baseline", "pathModeBaseline"],
  ["aggressive", "pathModeAggressive"],
];

// The groups of the keys, as the desktop has them, with what changes rarely folded away after them.
const GROUPS: Known[][] = [
  [
    { key: "proxy.enable", title: "configProxyEnable", icon: "vpn-lock", kind: "switch" },
    { key: "proxy.url", title: "configProxyUrl", icon: "vpn-lock", kind: "text" },
    { key: "registry.address", title: "configRegistry", icon: "hub", kind: "text", empty: "configRegistryHint" },
    { key: GITHUB_KEY, title: "configGithubBaseUrl", icon: "download", kind: "github", empty: "configGithubBaseUrlHint" },
    { key: "storage.sdkPath", title: "configStorage", icon: "hard-drive", kind: "storage", empty: "configStorageHint" },
  ],
  [
    { key: "legacyVersionFile.enable", title: "legacyEnable", icon: "history", kind: "switch" },
    { key: "legacyVersionFile.strategy", title: "legacyStrategy", icon: "history", kind: "choice", choices: STRATEGIES },
    { key: "gitignore.enable", title: "configGitignore", icon: "visibility-off", kind: "switch", help: "configGitignoreHelp" },
  ],
  [
    { key: "path.mode", title: "configPathMode", icon: "table-rows", kind: "choice", choices: PATH_MODES },
    { key: "diagnostics.onUse", title: "configDiagnosticsOnUse", icon: "health-and-safety", kind: "switch", help: "configDiagnosticsOnUseHelp" },
  ],
];

const ADVANCED: Known[] = [
  { key: "cache.availableHookDuration", title: "configCache", icon: "cached", kind: "text", help: "configCacheHelp" },
  { key: "plugin.http.timeout", title: "configHttpTimeout", icon: "timer", kind: "text", help: "configTimeoutHelp" },
  { key: "plugin.http.downloadTimeout", title: "configDownloadTimeout", icon: "timer", kind: "text", help: "configTimeoutHelp" },
  // What is kept in the PATH has a meaning only with the modes that rebuild it: with legacy, or none chosen, it is not shown (as the desktop does).
  {
    key: "path.preserve",
    title: "configPathPreserve",
    icon: "table-rows",
    kind: "list",
    help: "configPathPreserveHelp",
    shownWhen: (valueOf) => valueOf("path.mode") !== "legacy" && valueOf("path.mode") !== "",
  },
  { key: "diagnostics.ignore", title: "configDiagnosticsIgnore", icon: "visibility-off", kind: "list" },
];

// The keys that the settings have no row for: the aliases of the plugins, which their options edit.
const ELSEWHERE = new Set(["aliases"]);

const KNOWN = new Set([...GROUPS.flat(), ...ADVANCED].map((known) => known.key));

// The values that were asked for and that the inventory does not show yet, so that a switch or a choice moves at once; by the
// environment that they are of.
const pending = new Map<string, string>();

const pendingKey = (key: string, environment = state.environment) => environment + "\u0000" + key;

// How often each key was asked to be written, by the environment that it is of: what undoes a reset writes only over what
// nothing wrote since, which the computer may not have taken yet.
const writes = new Map<string, number>();
const wrote = (at: string) => writes.set(at, (writes.get(at) ?? 0) + 1);

/** The value of a key of the configuration as an inventory says it. */
const valueIn = (inventory: Inventory | null, key: string): string => inventory?.config?.value?.find((x) => x.Key === key)?.Value ?? "";

/** The value of a key of the configuration as the page shows it: what was asked for last, until the inventory has it. */
export function configValue(key: string): string {
  return pending.get(pendingKey(key)) ?? valueIn(state.inventory, key);
}

/** The row of a key of the configuration, where the page draws it. */
function rowOfKey(key: string): Element | null {
  if (typeof document === "undefined") return null;
  return Array.from(document.querySelectorAll<HTMLElement>("[data-config]")).find((row) => row.dataset.config === key) ?? null;
}

// What the rows showed of each key the last time that the page looked, by the environment that the keys are of. A key that shows another
// value the next time pulses its row, whoever changed it (the person here, a terminal, another device, a move of the versions that ended)
// and whenever the page learns of it; a value that is read again as it was is no change, and neither is one that is seen for the first time,
// which the row is made with.
const looked = new Map<string, Map<string, string>>();

/** Forgets what the rows showed: another environment is shown, whose keys are others, and what the page reads of them is no change of these. */
export function forgetKeys(): void {
  looked.clear();
}

/**
 * Pulses the row of each key of the configuration whose value the page shows is not the one that it showed when it last looked, and
 * remembers what it shows now (settings-motion.ts). It is called where the value that a row shows can change: as the inventory is read,
 * and as the page changes a key, which shows the new value at once. Nothing is shown, and so nothing changes, while the configuration is
 * not read.
 */
export function pulseChangedKeys(): void {
  const entries = state.inventory?.config?.value;
  if (!entries) return;
  const was = looked.get(state.environment);
  const now = new Map<string, string>(entries.map((entry): [string, string] => [entry.Key, configValue(entry.Key)]));
  looked.set(state.environment, now);
  if (!was) return;
  for (const [key, value] of now) if (was.has(key) && was.get(key) !== value) pulseRow(rowOfKey(key));
}

/** Sets a key of the configuration of vfox, or takes it back to its default where the value is empty, as the desktop does. */
async function storeConfig(key: string, value: string): Promise<void> {
  // The page looks at what it shows before the change, so that what the change brings is seen against it.
  pulseChangedKeys();
  wrote(pendingKey(key));
  if (value) await api("/api/config", { method: "PUT", body: JSON.stringify({ key, value }) });
  else await api("/api/config?key=" + encodeURIComponent(key), { method: "DELETE" });
  await loadInventory();
  // The row of the key pulses once, as the inventory that says the new value is read (main.ts); this one is for an inventory that was read without it.
  pulseChangedKeys();
}

/**
 * Sets a key of the configuration of vfox, or takes it back to its default with null: the page shows the new value at once,
 * and the old one again where vfox refuses it, which a message says, with the name of its environment where another one is
 * shown by then (`refused`, where the caller says it itself). Whether vfox took it.
 */
export async function setConfig(key: string, value: string | null, refused?: (message: string) => void): Promise<boolean> {
  const environment = state.environment;
  const at = pendingKey(key);
  pulseChangedKeys();
  wrote(at);
  if (value !== null) {
    pending.set(at, value);
    update();
    // The row shows the new value at once, and its icon pulses with it, unless the value is the one that it had.
    pulseChangedKeys();
  }
  let taken = true;
  try {
    if (value === null) await api("/api/config?key=" + encodeURIComponent(key), { method: "DELETE" });
    else await api("/api/config", { method: "PUT", body: JSON.stringify({ key, value }) });
  } catch (error) {
    taken = false;
    if (refused) refused(messageOf(error));
    else showError(inEnvironment(environment, messageOf(error)));
  }
  // A page that shows another environment by now has nothing of this one to read, and what waits for the change goes on at once: the
  // inventory that would be read is that of the other, which may take long.
  if (environment === state.environment) await loadInventory();
  // A newer change of the key waits for its own answer.
  if (pending.get(at) === value) pending.delete(at);
  update();
  // A key that was taken back to its default shows what its default is once vfox says it, and pulses then, if that is not what it showed; so
  // does a key that vfox refused, which goes back to the value that it had.
  pulseChangedKeys();
  return taken;
}

// Gives a key the value again that the Undo of its reset takes back, in the environment of the reset; what the computer refuses it with is said
// with the key. Where the page shows another environment, it has nothing of this one to show.
async function giveBack(environment: string, key: string, value: string): Promise<void> {
  const refused = (message: string) => notUndone(environment, key, message);
  if (environment === state.environment) {
    await setConfig(key, value, refused);
    return;
  }
  wrote(pendingKey(key, environment));
  try {
    await apiIn(environment, "/api/config", { method: "PUT", body: JSON.stringify({ key, value }) });
  } catch (error) {
    refused(messageOf(error));
  }
}

// Takes a key back to its default, which a snack bar offers to take back. The Undo goes on in the environment of the reset, whatever the page
// shows by then, as that of a version or a tool does (tasks.ts: runUndoable).
async function resetConfig(key: string): Promise<void> {
  const environment = state.environment;
  const before = configValue(key);
  const at = pendingKey(key);
  const resetting = setConfig(key, null);
  // The write that Undo takes back: any later one of the key stays.
  const reset = writes.get(at);
  if (!(await resetting) || !before) return;
  // What the reset left, which Undo writes over only while it is there: null where the page has no inventory that says it. A page that shows
  // another environment by now has none of this one, whose configuration is read for it.
  const left = environment === state.environment ? (state.inventory ? configValue(key) : null) : await readValue(environment, key);
  const undo = async () => {
    const read = await reloadConfigOf(environment);
    const known = knownNow(read, "config", environment);
    if (!known || left === null) notUndone(environment, key, t("undoUnchecked"));
    else if (writes.get(at) !== reset || known.some((inventory) => valueIn(inventory, key) !== left)) notUndone(environment, key, t("undoChangedSince"));
    else await giveBack(environment, key, before);
  };
  snack(tf("configWasReset", { key }), t("actionUndo"), () => void undo(), false, environment);
}

/** The value of a key as a read of the configuration of `environment` says it, null where it does not say. */
async function readValue(environment: string, key: string): Promise<string | null> {
  const known = knownNow(await reloadConfigOf(environment), "config", environment);
  return known ? valueIn(known[0], key) : null;
}

// A list of the configuration cannot be written again with `vfox config`: taking it away is asked first.
async function resetList(key: string, value: string): Promise<void> {
  if (await confirmDlg(tf("configResetListTitle", { key }), tf("configResetListBody", { value }), t("reset"), true)) await setConfig(key, null);
}

/** The dialog that edits a key of the configuration of vfox, which stays open with what the computer says where it refuses the value. */
export function openConfigEditor(entry: ConfigEntry, title = entry.Key): void {
  let value = entry.Value;
  const sending = notSending();
  openSheet({
    title: () => title,
    icon: "tune",
    onClose: () => (sending.closed = true),
    body: (close) => {
      const submit = (event: Event) => {
        event.preventDefault();
        return sendRequest(
          sending,
          async () => {
            await storeConfig(entry.Key, value.trim());
            return null;
          },
          close,
        );
      };
      return html`<form @submit=${submit} novalidate>
        <div class="field">
          <label for="configValue">${t("variableValue")} · <code>${entry.Key}</code></label>
          <input id="configValue" class="mono" data-autofocus autocomplete="off" autocapitalize="off" spellcheck="false"
            placeholder=${t("unset")} aria-describedby="configProblem" .value=${live(value)}
            @input=${(event: Event) => {
              value = (event.target as HTMLInputElement).value;
              sending.refusal = "";
              update();
            }}>
          <div class="t-label bad" id="configProblem" role="status">${sending.refusal}</div>
        </div>
        <div class="actions">
          <button type="button" class="btn text" id="configCancel" @click=${close}>${t("cancel")}</button>
          <button type="submit" class="btn primary" id="configSave">${t("save")}</button>
        </div>
      </form>`;
    },
  });
}

/**
 * The dialog of the GitHub mirror of vfox, which says what comes through it and asks before a mirror is saved: vfox upgrade and
 * the downloads of plugins are not checked.
 */
export function openGithubMirror(current: string): void {
  let value = current;
  let problem = "";
  const sending = notSending();
  openSheet({
    title: () => t("configGithubBaseUrl"),
    icon: "download",
    onClose: () => (sending.closed = true),
    body: (close) => {
      const type = (text: string) => {
        value = text;
        problem = "";
        sending.refusal = "";
        update();
      };
      const submit = async (event: Event) => {
        event.preventDefault();
        if (sending.busy) return;
        const chosen = value.trim();
        if (chosen && !validAddress(chosen)) {
          problem = t("configGithubBaseUrlInvalid");
          update();
          return;
        }
        if (chosen && !(await confirmDlg(t("configGithubBaseUrlConfirmTitle"), t("configGithubBaseUrlWarning") + "\n\n" + chosen, t("save"), false))) return;
        return sendRequest(
          sending,
          async () => {
            try {
              await storeConfig(GITHUB_KEY, chosen);
            } catch (error) {
              return messageOf(error);
            }
            return null;
          },
          close,
        );
      };
      const said = problem || sending.refusal;
      return html`<form @submit=${submit} novalidate aria-busy=${sending.busy}>
        <p class="muted t-body">${t("configGithubBaseUrlWarning")}</p>
        <div class="field">
          <label for="githubIn">${t("address")} · <code>${GITHUB_KEY}</code></label>
          <input id="githubIn" class="mono" type="url" data-autofocus autocomplete="off" autocapitalize="off" spellcheck="false"
            placeholder=${t("configGithubBaseUrlHint")} aria-describedby="githubProblem" .value=${live(value)}
            @input=${(event: Event) => type((event.target as HTMLInputElement).value)}>
          <div class="t-label bad" id="githubProblem" role="alert">${said}</div>
        </div>
        <div class="row chips" id="githubChips">
          ${chip({ label: t("configGithubBaseUrlHint"), pressed: value.trim() === "", data: "", onClick: () => type("") })}
          ${chip({ label: GITHUB_MIRROR, pressed: value.trim() === GITHUB_MIRROR, data: GITHUB_MIRROR, onClick: () => type(GITHUB_MIRROR) })}
        </div>
        <div class="actions">
          <button type="button" class="btn text" id="githubCancel" @click=${close}>${t("cancel")}</button>
          <button type="submit" class="btn primary" id="githubSave" ?disabled=${sending.busy}>${t("save")}</button>
        </div>
      </form>`;
    },
  });
}

// ---- moving the installed versions ----

/** Whether a task moves the installed versions of the environment that is shown, or puts them back after it was cancelled. */
function moving(): boolean {
  return state.tasks.some(
    (task) => task.operation === "migrate" && (task.environment || LOCAL) === state.environment && (isActive(task) || isEnding(task)),
  );
}

/** Whether text names a folder from the root of a disk, as vfox takes it for the folder to move to. */
export function isAbsolutePath(text: string): boolean {
  return text.startsWith("/") || /^[A-Za-z]:[\\/]/.test(text) || text.startsWith("\\\\");
}

// Whether two paths name one folder, as far as their text says: the separators at their ends aside, and on Windows the case.
function sameFolder(a: string, b: string): boolean {
  const plain = (path: string) => {
    const text = path.replace(/[\\/]+$/, "");
    return /^[A-Za-z]:|^\\\\/.test(text) ? text.replace(/\\/g, "/").toLowerCase() : text;
  };
  return !!b && plain(a) === plain(b);
}

/**
 * The dialog that moves the installed versions to another folder, which says what comes of it: projects keep their links to the
 * old folder, and vfox refuses a folder with other files or while it installs.
 */
export function openMigrate(): void {
  let folder = "";
  let problem = "";
  const sending = notSending();
  openSheet({
    title: () => t("storageMigrateTitle"),
    icon: "drive-file-move",
    onClose: () => (sending.closed = true),
    body: (close) => {
      const current = state.storage.value?.path ?? "";
      const same = sameFolder(folder.trim(), current);
      const projects = (state.projects?.projects ?? []).filter((project) => project.tools.length);
      const submit = (event: Event) => {
        event.preventDefault();
        const chosen = folder.trim();
        problem = !chosen ? t("folderRequired") : !isAbsolutePath(chosen) ? tf("refusalNotAbsolute", { path: chosen }) : "";
        if (problem || same) {
          update();
          return;
        }
        return sendRequest(sending, () => queueTask({ operation: "migrate", path: chosen }), () => {
          close();
          navigate({ page: "tasks" });
        });
      };
      const said = same ? t("storageSameFolder") : problem || sending.refusal;
      return html`<form @submit=${submit} novalidate aria-busy=${sending.busy}>
        <p class="t-body">${t("storageMigrateBody")}</p>
        ${current ? html`<p class="t-body muted"><code class="path">${current}</code></p>` : nothing}
        <ul class="consequences t-body muted">
          <li>${t("storageMigrateProjects")}${projects.length
            ? html`<span class="tags">${repeat(projects, (project) => project.path, (project) => tag(project.name))}</span>`
            : nothing}</li>
          <li>${t("storageMigrateRefused")}</li>
        </ul>
        <div class="field">
          <label for="migrateIn">${t("storageFolderLabel")}</label>
          <input id="migrateIn" class="mono" data-autofocus autocomplete="off" autocapitalize="off" spellcheck="false"
            aria-describedby="migrateProblem" .value=${live(folder)} @input=${(event: Event) => {
              folder = (event.target as HTMLInputElement).value;
              problem = "";
              sending.refusal = "";
              update();
            }}>
          <div class="t-label bad" id="migrateProblem" role="alert">${said}</div>
        </div>
        <div class="actions">
          <button type="button" class="btn text" id="migrateCancel" @click=${close}>${t("cancel")}</button>
          <button type="submit" class="btn primary" id="migrateOk" ?disabled=${same || sending.busy}>${icon("drive-file-move", "sm")}<span>${t("storageMigrateConfirm")}</span></button>
        </div>
      </form>`;
    },
  });
  // The projects that the move leaves behind are named, where they are read, and the folder that holds the versions.
  void loadProjects();
  if (state.storage.stale) void loadStorage();
}

// Runs the move that was interrupted again, which finishes it.
async function resume(pendingFolder: string): Promise<void> {
  if (await runTask({ operation: "migrate", path: pendingFolder })) navigate({ page: "tasks" });
}

// ---- the rows ----

function shell(known: { icon: string }, title: string, key: string, said: unknown, control: unknown) {
  return html`<div class="item setting" data-config=${key}>
    <span class="icon-tile">${icon(known.icon)}</span>
    <span class="grow"><b>${title}</b><code class="muted key">${key}</code>${said}</span>
    ${control}
  </div>`;
}

const line = (text: unknown) => html`<span class="muted t-body">${text}</span>`;

// The menu of a text of the configuration: it is edited in a dialog, or taken back to its default.
function textMenu(entry: ConfigEntry, edit: () => void) {
  if (readOnly()) return nothing;
  return html`<button type="button" class="iconbtn sm" data-more=${entry.Key} aria-haspopup="menu" aria-expanded="false"
    aria-label=${named(t("actions"), entry.Key)} title=${t("actions")}
    @click=${(event: Event) =>
      openMenu(
        event.currentTarget as Element,
        [
          { icon: "tune", label: t("edit"), onclick: edit },
          { icon: "history", label: t("reset"), danger: true, onclick: () => void resetConfig(entry.Key) },
        ],
        { alignEnd: true },
      )}>${icon("more-vert", "sm")}</button>`;
}

function storageRow(known: Known, entry: ConfigEntry, title: string) {
  const storage = state.storage.value;
  const current = storage?.path || entry.Value || "";
  // A move that is under way leaves the same note as one that was interrupted, until it ends.
  const busy = moving();
  const said = html`${current ? html`<code class="path">${current}</code>` : line(t(known.empty!))}
    ${storage?.pending && !busy ? html`<span class="t-body bad" role="alert">${tf("storageInterrupted", { path: storage.pending })}</span>` : nothing}`;
  // An older vfox+ cannot move them.
  const movable = !readOnly() && serverHas("moveStorage");
  let control: unknown = nothing;
  if (busy) control = spinner(t("storageMigrateTitle"), true);
  else if (movable && storage?.pending) {
    const target = storage.pending;
    control = html`<button type="button" class="btn primary" id="storageResume" @click=${() => void resume(target)}>${t("storageResume")}</button>`;
  } else if (movable) {
    control = html`<button type="button" class="btn tonal" id="storageMove" @click=${openMigrate}>${t("storageMigrate")}</button>`;
  }
  return shell(known, title, known.key, said, control);
}

function row(known: Known, entry: ConfigEntry) {
  const title = t(known.title);
  const value = configValue(entry.Key);
  const help = known.help ? line(t(known.help)) : nothing;
  switch (known.kind) {
    case "storage":
      return storageRow(known, entry, title);
    case "switch": {
      const on = value === "true";
      return shell(
        known,
        title,
        known.key,
        help,
        html`<button type="button" class="switch" role="switch" data-config-switch=${known.key} aria-checked=${on} aria-label=${title} ?disabled=${readOnly()}
          @click=${() => void setConfig(known.key, on ? "false" : "true")}></button>`,
      );
    }
    case "choice": {
      const chosen = known.choices!.find(([option]) => option === value);
      const label = chosen ? t(chosen[1]) : value || t("unset");
      return shell(
        known,
        title,
        known.key,
        help,
        html`<button type="button" class="btn tonal choice" data-config-choice=${known.key} aria-haspopup="menu" aria-expanded="false"
          aria-label=${named(title, label)} ?disabled=${readOnly()}
          @click=${(event: Event) =>
            openMenu(
              event.currentTarget as Element,
              known.choices!.map(([option, name]) => ({ icon: option === value ? "check" : "", label: t(name), selected: option === value, onclick: () => void setConfig(known.key, option) })),
              { alignEnd: true },
            )}><span>${label}</span>${icon("keyboard-arrow-down", "sm")}</button>`,
      );
    }
    case "list": {
      const empty = value === "" || value === "[]";
      return shell(
        known,
        title,
        known.key,
        html`${empty ? line(t("empty")) : line(value)} ${help} ${line(t("configListReadOnly"))}`,
        empty || readOnly()
          ? nothing
          : html`<button type="button" class="btn text" data-config-reset=${known.key} aria-label=${named(t("reset"), known.key)}
              @click=${() => void resetList(known.key, value)}>${t("reset")}</button>`,
      );
    }
    default:
      return shell(
        known,
        title,
        known.key,
        html`${line(value || (known.empty ? t(known.empty) : t("unset")))} ${help}`,
        textMenu(entry, () => (known.kind === "github" ? openGithubMirror(value) : openConfigEditor(entry, title))),
      );
  }
}

// A key that the page does not know, as vfox prints it.
function otherRow(entry: ConfigEntry) {
  const said = html`${line(entry.Value || t("empty"))}${entry.List ? line(t("configListReadOnly")) : nothing}`;
  const control = entry.List
    ? readOnly() || entry.Value === "" || entry.Value === "[]"
      ? nothing
      : html`<button type="button" class="btn text" data-config-reset=${entry.Key} aria-label=${named(t("reset"), entry.Key)}
          @click=${() => void resetList(entry.Key, entry.Value)}>${t("reset")}</button>`
    : textMenu(entry, () => openConfigEditor(entry));
  return html`<div class="item setting" data-config=${entry.Key}>
    <span class="icon-tile">${icon("tune")}</span>
    <span class="grow"><code>${entry.Key}</code>${said}</span>
    ${control}
  </div>`;
}

// Whether the keys that change rarely are shown.
let advancedOpen = false;

function advanced(rows: unknown[]) {
  if (!rows.length) return nothing;
  const toggle = () => {
    advancedOpen = !advancedOpen;
    update();
  };
  return html`<div class="grouphead">
      <button type="button" class="btn text foldbtn" id="configAdvanced" aria-expanded=${advancedOpen} aria-controls="configAdvancedList" @click=${toggle}>
        <span>${t("advanced")}</span>${icon(advancedOpen ? "keyboard-arrow-up" : "keyboard-arrow-down", "sm")}
      </button>
    </div>
    <div class=${advancedOpen ? "fold open" : "fold"} id="configAdvancedList"><div><div class="list">${rows}</div></div></div>`;
}

// What the section shows while the configuration is read, or could not be.
function unread(reason: string) {
  return html`<div class="list"><div class="item"><span class="grow bad t-body" role="alert">${reason}</span>
    <button type="button" class="btn tonal" id="configRetry" @click=${() => void loadInventory()}>${t("retry")}</button></div></div>`;
}

function sections() {
  const section = state.inventory?.config;
  if (!state.inventory && state.inventoryError) return unread(state.inventoryError);
  if (!section || (section.loading && !section.value && !section.error)) return spinner();
  if (section.error && !section.value?.length) return unread(section.error);
  const entries = new Map((section.value ?? []).map((entry) => [entry.Key, entry]));
  const rowsOf = (known: Known[]) =>
    known.filter((one) => entries.has(one.key) && (one.shownWhen?.(configValue) ?? true)).map((one) => row(one, entries.get(one.key)!));
  const others = (section.value ?? []).filter((entry) => !KNOWN.has(entry.Key) && !ELSEWHERE.has(entry.Key));
  return html`${GROUPS.map(rowsOf)
      .filter((rows) => rows.length)
      .map((rows) => html`<div class="list">${rows}</div>`)}
    ${advanced(rowsOf(ADVANCED))}
    ${others.length
      ? html`${groupHeader(t("configOther"))}
          <div class="list">${repeat(others, (entry) => entry.Key, otherRow)}</div>`
      : nothing}`;
}

/** The section of the settings with the configuration of vfox. */
export function configSection() {
  return html`<section class="group configgroup">
    ${groupHeader(t("config"), undefined, "h-config")}
    <div id="configList">${sections()}</div>
  </section>`;
}
