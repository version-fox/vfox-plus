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

// The export and the import of the settings: a file with the preferences, the projects and their groups, which another
// computer reads, with what an import would change shown before it is applied (docs/en/dev/remote-protocol.md, "Groups, backup
// and plan"; the desktop's mygo/ui/backup.go does the same). They are the computer's, whichever environment is shown.

import { html, nothing } from "lit-html";
import { api, ApiError, messageOf, showError, snack } from "./api";
import { notSending, sendRequest } from "./dialog-send";
import { LANGUAGE_NAMES, t, tf, type Key } from "./i18n";
import { openSheet } from "./overlay";
import { update } from "./render";
import { onTurn } from "./settings-motion";
import { icon } from "./ui";

/** A change that an import makes (core/settings Difference). */
export interface Difference {
  field: string;
  subject?: string;
  was?: string;
  now?: string;
}

/** What an import says it changes, and whether it did. */
interface Backup {
  differences: Difference[];
  applied: boolean;
}

const dash = (text: string | undefined) => (text ? text : "—");

/** The entry of a table that the table itself has, and not one that every object has (a name that a file gives, such as "constructor"). */
const own = <T>(table: Record<string, T>, key: string): T | undefined => (Object.prototype.hasOwnProperty.call(table, key) ? table[key] : undefined);

// The messages that name what an import changes, by the name that the file gives it: the title of the row of the settings page where this
// page has one, and else the words that the settings page of the desktop has for it (mygo/ui/backup.go says them the same). The language
// of the application is the row that this page titles by the application, as it has the language of the page beside it.
const differenceNames: Record<string, Key> = {
  theme: "settingsTheme",
  useSystemColor: "settingsSystemColor",
  seedColor: "settingsColor",
  motion: "settingsMotion",
  language: "applicationLanguage",
  railExpanded: "navExpand",
  overviewList: "overview",
  lightweight: "webLight",
  editor: "settingsEditor",
  updateMirror: "updateMirror",
  searches: "backupSearches",
  extraEnvironment: "extraEnv",
  projects: "projects",
  ignoredFindings: "backupIgnored",
  groups: "projectGroups",
};

const onOff: Record<string, Key> = { true: "backupOn", false: "backupOff" };

// The messages that say a value of a setting that is one of a few, by the value that the file has.
const differenceChoices: Record<string, Record<string, Key>> = {
  theme: { system: "themeSystem", light: "themeLight", dark: "themeDark" },
  motion: { system: "motionSystem", full: "motionFull", reduced: "motionReduced" },
  language: { system: "langSystem" },
  overviewList: { true: "viewList", false: "viewMap" },
  useSystemColor: onOff,
  railExpanded: onOff,
  lightweight: onOff,
};

/** What an import changes, as the settings page names it, and as the file names it where the page has no word for it. */
function differenceName(field: string): string {
  const key = own(differenceNames, field);
  return key ? t(key) : field;
}

/**
 * A value that an import sets, as the settings page shows it: a colour as the #RRGGBB that the pickers of colours write, a choice by
 * its words, and a switch as on or off. What the person typed (an editor, a mirror, a variable) is as it was typed.
 */
function differenceValue(field: string, value: string | undefined): string {
  const text = value ?? "";
  if (field === "seedColor") {
    // The file holds the colour as ARGB, in hexadecimal and in 32 bits, of which the person knows the RGB.
    const argb = /^[0-9a-f]+$/i.test(text) ? Number.parseInt(text, 16) : Number.NaN;
    if (argb <= 0xffffffff) return "#" + (argb & 0xffffff).toString(16).toUpperCase().padStart(6, "0");
  } else if (field === "language") {
    // The languages are called as they call themselves, as the settings page offers them.
    const name = own(LANGUAGE_NAMES, text);
    if (name) return name;
  }
  const key = own(own(differenceChoices, field) ?? {}, text);
  return key ? t(key) : text;
}

/** A change of an import in a line, as the desktop says it: in the words of the settings page. */
export function differenceText(d: Difference): string {
  const field = differenceName(d.field);
  const subject = d.subject ?? "";
  if (subject === "" || d.was) {
    return tf("backupSet", { what: subject ? field + " " + subject : field, was: dash(differenceValue(d.field, d.was)), now: dash(differenceValue(d.field, d.now)) });
  }
  if (!d.now) return tf("backupAdded", { field, subject });
  return tf("backupSet", { what: field + " " + subject, was: "—", now: differenceValue(d.field, d.now) });
}

/**
 * How long the address of the file that is saved stays valid after the link was clicked, in milliseconds. Firefox and Safari read the
 * file once the click has returned, and an address that is revoked by then cancels the download.
 */
export const REVOKE_AFTER_MS = 10_000;

/** Saves text as a file of the browser. */
function download(name: string, text: string): void {
  const address = URL.createObjectURL(new Blob([text], { type: "application/json" }));
  const link = document.createElement("a");
  link.href = address;
  link.download = name;
  document.body.appendChild(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(address), REVOKE_AFTER_MS);
}

/** Writes the settings to a file of the browser. */
export async function exportSettings(): Promise<void> {
  try {
    const bundle = await api("/api/backup");
    download("vfox-plus-settings.json", JSON.stringify(bundle, null, 2) + "\n");
  } catch (error) {
    showError(tf("backupFailed", { reason: messageOf(error) }));
  }
}

/**
 * The largest file that an import reads: what the computer takes for an export (core/settings MaxExportSize, 1 MiB). A file beyond it is
 * none, and is not read into memory to be told so, as the desktop reads no more than that and one byte beyond.
 */
export const MAX_IMPORT_SIZE = 1 << 20;

/**
 * The export that the text of a file holds, as the JSON that it is: the request carries it as an object, which the computer takes as it takes
 * a string (docs/en/dev/remote-protocol.md), so that nothing of the file is escaped inside a string, which would make a file under the
 * limit of the computer's body over it. A text that is no JSON is no export, and says so in the words that the computer has for it.
 */
function bundleOf(text: string): unknown {
  try {
    return JSON.parse(text);
  } catch {
    throw new Error(t("refusalNotExport"));
  }
}

/** Whether the computer put a change of the settings in force and could not write the settings that say so (500 settingsNotSaved): it is used until vfox+ ends. */
const unsaved = (error: unknown): boolean => error instanceof ApiError && error.code === "settingsNotSaved";

/** Reads the file of an export, shows what applying it would change, and applies it where the person says so. */
export async function importSettings(file: File, changed: () => void): Promise<void> {
  if (file.size > MAX_IMPORT_SIZE) {
    showError(t("refusalNotExport"));
    return;
  }
  let preview: Backup;
  let bundle: unknown;
  try {
    bundle = bundleOf(await file.text());
    preview = (await api("/api/backup", { method: "POST", body: JSON.stringify({ bundle, apply: false }) })) as Backup;
  } catch (error) {
    showError(messageOf(error));
    return;
  }
  const differences = preview.differences ?? [];
  const sending = notSending();
  openSheet({
    title: () => t("backupPreviewTitle"),
    icon: "file-open",
    onClose: () => (sending.closed = true),
    body: (close) => {
      const apply = () =>
        sendRequest(
          sending,
          async () => {
            let answer: Backup;
            let notKept: string | null = null;
            try {
              answer = (await api("/api/backup", { method: "POST", body: JSON.stringify({ bundle, apply: true }) })) as Backup;
            } catch (error) {
              if (!unsaved(error)) return messageOf(error);
              // The computer put the import in force and could not write the settings that say so, as it does for a change of one setting:
              // it is applied all the same, and the person may want it back, so the page goes on as for an import that was saved, and says
              // what failed (mygo/ui/backup.go does the same: the button that undoes it is shown before the failure to save is).
              answer = { differences, applied: true };
              notKept = messageOf(error);
            }
            // What the computer did is told to the page whether or not the sheet is still open to say it: only the sheet is closed by the
            // request (`sendRequest` closes it where it is open and the computer took the request).
            changed();
            if (!answer.applied) {
              // What the file says is so already, as another device imported it while the sheet was open: nothing was changed, and nothing is taken back.
              snack(t("backupNothing"));
            } else {
              // The settings are the computer's, whichever environment is shown: a change of the environment within the seconds that the
              // snack bar stays must not take away the button that undoes the import (`ofEnvironment` would, dismissEnvironmentSnacks).
              snack(t("backupApplied"), t("actionUndo"), () => void undoImport(changed), false, false);
            }
            if (notKept !== null) showError(notKept);
            return null;
          },
          close,
        );
      // The lines of what would change come in one after another as the sheet opens, the first eight (settings-motion.ts), as they do on the desktop.
      return html`${differences.length
          ? html`<div class="list" id="backupDifferences">${differences.map((one, turn) => html`<div class="item" ${onTurn(turn)}><span class="grow t-body">${differenceText(one)}</span></div>`)}</div>`
          : html`<p class="t-body muted" id="backupNothing">${t("backupNothing")}</p>`}
        ${sending.refusal ? html`<p class="t-label bad" id="backupProblem" role="alert">${sending.refusal}</p>` : nothing}
        <div class="actions">
          <button type="button" class="btn text" data-autofocus @click=${close}>${t("cancel")}</button>
          <button type="button" class="btn primary" id="backupApply" ?disabled=${sending.busy || !differences.length} @click=${apply}>${icon("check", "sm")}<span>${t("backupApply")}</span></button>
        </div>`;
    },
  });
}

// Takes the last import back, which the computer does while the settings are as the import made them.
async function undoImport(changed: () => void): Promise<void> {
  try {
    await api("/api/backup/undo", { method: "POST" });
  } catch (error) {
    showError(messageOf(error));
    // The computer put the settings back and could not write them: they are as they were all the same, and the record of the import is gone
    // with it, so the page shows them as they are and has said that they were not kept.
    if (!unsaved(error)) return;
  }
  changed();
  update();
}

/** The group of the settings that writes the settings to a file and reads them from one. */
export function backupSection(changed: () => void) {
  const choose = () => document.getElementById("backupFile")?.click();
  return html`<section class="group" id="backupCard">
    <div class="grouphead"><h2 class="sectionlabel" id="h-backup">${t("backupTitle")}</h2></div>
    <div class="list" id="backupList">
      <div class="item setting">
        <span class="icon-tile">${icon("upload-file")}</span>
        <span class="grow"><b>${t("backupExport")}</b><span class="muted t-body">${t("backupExportHelp")}</span></span>
        <button type="button" class="btn tonal" id="backupExport" @click=${() => void exportSettings()}>${t("backupExportAction")}</button>
      </div>
      <div class="item setting">
        <span class="icon-tile">${icon("file-open")}</span>
        <span class="grow"><b>${t("backupImport")}</b><span class="muted t-body">${t("backupImportHelp")}</span></span>
        <button type="button" class="btn tonal" id="backupImport" @click=${choose}>${t("backupImportAction")}</button>
        <input type="file" id="backupFile" accept=".json,application/json" hidden
          @change=${(event: Event) => {
            const input = event.target as HTMLInputElement;
            const file = input.files?.[0];
            input.value = "";
            if (file) void importSettings(file, changed);
          }}>
      </div>
    </div>
  </section>`;
}
