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
import { api, messageOf, showError, snack } from "./api";
import { notSending, sendRequest } from "./dialog-send";
import { t, tf } from "./i18n";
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

/** A change of an import in a line, as the desktop says it. */
export function differenceText(d: Difference): string {
  const subject = d.subject ?? "";
  if (subject === "" || d.was) {
    return tf("backupSet", { what: subject ? d.field + " " + subject : d.field, was: dash(d.was), now: dash(d.now) });
  }
  if (!d.now) return tf("backupAdded", { field: d.field, subject });
  return tf("backupSet", { what: d.field + " " + subject, was: "—", now: d.now });
}

/** Saves text as a file of the browser. */
function download(name: string, text: string): void {
  const address = URL.createObjectURL(new Blob([text], { type: "application/json" }));
  const link = document.createElement("a");
  link.href = address;
  link.download = name;
  document.body.appendChild(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(address), 0);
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

/** Reads the file of an export, shows what applying it would change, and applies it where the person says so. */
export async function importSettings(file: File, changed: () => void): Promise<void> {
  let preview: Backup;
  let text: string;
  try {
    text = await file.text();
    preview = (await api("/api/backup", { method: "POST", body: JSON.stringify({ bundle: text, apply: false }) })) as Backup;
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
            try {
              await api("/api/backup", { method: "POST", body: JSON.stringify({ bundle: text, apply: true }) });
              return null;
            } catch (error) {
              return messageOf(error);
            }
          },
          () => {
            close();
            changed();
            snack(t("backupApplied"), t("actionUndo"), () => void undoImport(changed), false, true);
          },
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
    return;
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
