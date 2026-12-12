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

// The installs of the computer that a plugin can link: those that it detects, and those of other tools that it does not
// report (see the SDKs of the system), in the page of the plugin and in the dialog that links one.

import { html, nothing } from "lit-html";
import { repeat } from "lit-html/directives/repeat.js";
import type { Detected, OutsideInstall } from "./api";
import { notSending, sendRequest, type Sending } from "./dialog-send";
import { t } from "./i18n";
import { installAbout, linkable, unreported } from "./outside-model";
import { openSheet } from "./overlay";
import { detect, mayDetect, type DetailState } from "./sdk-data";
import { openLinkManual } from "./sdk-dialogs";
import { readOnly, state } from "./state";
import { installAction, reconcileSystem } from "./system";
import { queueTask, runTask } from "./tasks";
import { icon, named, spinner } from "./ui";
import { versionTask } from "./version-model";

/** The installs of other tools that a plugin can link besides those that its detection reported. */
export function othersOf(detail: DetailState): OutsideInstall[] {
  return unreported(state.system.value, detail.name, detail.detection.found);
}

/**
 * The dialog that a list of installs is in: what it holds while a link is sent, which says why where the computer refused it, and
 * what it does once the computer has taken a link. A list on a page has none, and says a refusal in a message.
 */
interface Here {
  sending: Sending;
  linked: () => void;
}

function detectedRow(detail: DetailState, found: Detected, here?: Here) {
  const task = versionTask(state.tasks, state.environment, detail.name, found.version);
  const request = { operation: "link", sdk: detail.name, version: found.version, path: found.path };
  // In a dialog, the dialog stays until the computer has taken the link: it may refuse the name, and the reason is for the dialog.
  const link = () => (here ? sendRequest(here.sending, () => queueTask(request), here.linked) : runTask(request));
  return html`<div class="item detected">
    <span class="grow">
      <code>${found.version}</code>
      <code class="path muted">${found.path}</code>
      ${found.note ? html`<span class="muted t-body">${found.note}</span>` : nothing}
    </span>
    ${task
      ? spinner(found.version, true)
      : readOnly()
        ? nothing
        : html`<button type="button" class="btn tonal" data-link=${found.version} aria-label=${named(t("link"), found.version)} ?disabled=${!!here?.sending.busy} @click=${link}>${icon("link", "sm")}<span>${t("link")}</span></button>`}
  </div>`;
}

// An install of another tool, which the plugin did not report, with what can be done with it.
function otherRow(detail: DetailState, install: OutsideInstall, linked: () => void) {
  return html`<div class="item detected other">
    <span class="grow">
      ${install.version ? html`<code>${install.version}</code>` : html`<span>${t("systemUnknownVersion")}</span>`}
      <code class="path muted">${install.path}</code>
      <span class="muted t-body">${installAbout(install)}</span>
    </span>
    ${installAction({ plugin: detail.name, added: true }, install, linked)}
  </div>`;
}

const row = (said: unknown) => html`<div class="item"><span class="grow muted">${said}</span></div>`;

// Why looking for installs failed, with the button that looks again.
const failure = (detail: DetailState, reason: string) => html`<div class="detectfailed" role="alert">
  <span class="bad t-body">${reason}</span>
  <button type="button" class="btn text" data-detect-again @click=${() => void detect(detail)}>${icon("refresh", "sm")}<span>${t("retry")}</span></button>
</div>`;

/**
 * What can be linked of the computer: what detection found, each with the button that links it, that it looks, or that
 * there are none, and the installs of other tools that it did not report.
 */
export function detectedList(detail: DetailState, id: string, here?: Here) {
  const detection = detail.detection;
  const others = othersOf(detail);
  const cannotLook = detection.status === "unsupported" || (detail.profileRead && !mayDetect(detail));
  const looking = !cannotLook && (detection.status === "idle" || (detection.status === "loading" && !detection.found.length));
  const error = detection.status === "error" ? failure(detail, detection.error) : nothing;
  const detecting = html`<div class="item detecting">${spinner(t("detecting"), true)}<span class="grow muted">${t("detecting")}</span></div>`;
  if (!others.length) {
    if (looking) return html`<div class="list">${detecting}</div>`;
    if (detection.status === "error") return error;
    if (cannotLook) return html`<div class="list">${row(t("systemCannotLook"))}</div>`;
    if (!detection.found.length) return html`<div class="list">${row(t("nothingFound"))}</div>`;
  }
  const shared = others.some((install) => !linkable(install));
  // What the plugin found, where it can look: the installs of other tools have a heading of their own under it.
  const own = looking
    ? detecting
    : cannotLook || detection.status === "error" || !detection.found.length
      ? nothing
      : repeat(detection.found, (found) => found.version + "\n" + found.path, (found) => detectedRow(detail, found, here));
  return html`${error} ${shared ? html`<p class="t-body muted note" id=${id + "Shared"}>${t("systemSharedNote")}</p>` : nothing}
    <div id=${id}>
      ${own === nothing ? nothing : html`<div class="list">${own}</div>`}
      ${others.length
        ? html`<h3 class="sectionlabel" id=${id + "Others"}>${t("systemByOtherTools")}</h3>
            <div class="list" aria-labelledby=${id + "Others"}>${repeat(others, (install) => install.path, (install) => otherRow(detail, install, here?.linked ?? (() => {})))}</div>`
        : nothing}
    </div>`;
}

/** The button that links a folder that is chosen, by its path. */
export const chooseFolderButton = (detail: DetailState, id: string) =>
  html`<button type="button" class="btn text" id=${id} @click=${() => openLinkManual(detail.name)}>${icon("folder", "sm")}<span>${t("chooseFolder")}</span></button>`;

/** The dialog that links an install of the computer: what detection finds, an install of another tool, or a folder that is chosen. */
export function openLinkDetected(detail: DetailState): void {
  detail.linking = true;
  const sending = notSending();
  openSheet({
    title: () => t("linkLocalTitle"),
    icon: "travel-explore",
    onClose: () => {
      detail.linking = false;
      sending.closed = true;
    },
    body: (close) => html`${sending.refusal ? html`<p class="t-body bad" id="linkProblem" role="alert">${sending.refusal}</p>` : nothing}
      ${detectedList(detail, "linkList", { sending, linked: close })}
      <div class="actions">
        ${readOnly() ? nothing : chooseFolderButton(detail, "linkChoose")}
        <button type="button" class="btn text" data-autofocus @click=${close}>${t("close")}</button>
      </div>`,
  });
  reconcileSystem();
  // It looks again each time that the dialog opens, where the plugin can.
  if (!detail.profileRead || mayDetect(detail)) void detect(detail);
}
