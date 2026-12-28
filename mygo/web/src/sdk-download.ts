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

// The versions of a plugin that can be downloaded: the choice of what is listed,
// a search, the filter chips of the profile and the list.

import { html, nothing } from "lit-html";
import { live } from "lit-html/directives/live.js";
import { repeat } from "lit-html/directives/repeat.js";
import type { VersionEntry } from "./api";
import { countedText } from "./count-text";
import { txt } from "./dom";
import { getLang, t, tf, tn } from "./i18n";
import { openMenu } from "./overlay";
import { goUp } from "./router";
import { neededBy } from "./project-model";
import { installedSdk, PAGE, readVersions, searchChoice, type DetailState } from "./sdk-data";
import { openChooser, openInstallByName } from "./sdk-dialogs";
import { readOnly, state } from "./state";
import { cancelTask, runTask } from "./tasks";
import { progressText, taskTitle } from "./task-text";
import { update } from "./render";
import { chip, icon, named, pageHeader, spinner, stateBlock, tag, wavy } from "./ui";
import { facetGroups, filterVersions, type Kind } from "./search-model";
import { arrives, noteWork, stamped, workedRecently } from "./toolchain-motion";
import { INSTALLS, versionTask } from "./version-model";

/** Whether a chip of any facet is on. */
const filtered = (detail: DetailState) => Object.values(detail.facets).some((values) => Object.keys(values).length > 0);

// The filter chips: a row for each facet of the profile that some listed version has a value of, with the label of the facet in
// front, and a button that clears them while one is on. The chips of one facet are alternatives, and the facets narrow each other.
function chips(detail: DetailState) {
  const groups = facetGroups(detail.profile?.facets ?? [], detail.versions ?? []);
  if (!groups.length) return nothing;
  return html`<div class="facets" id="vChips">
    ${repeat(
      groups,
      (group) => group.id,
      (group) => html`<div class="facet" role="group" aria-label=${txt(group.label, getLang())} data-facet=${group.id}>
        <span class="t-label-l muted facetlabel">${txt(group.label, getLang())}</span>
        ${repeat(
          group.values,
          (value) => value,
          (value) =>
            chip({
              label: value,
              value,
              pressed: !!detail.facets[group.id]?.[value],
              onClick: () => {
                const chosen = (detail.facets[group.id] ??= {});
                if (chosen[value]) delete chosen[value];
                else chosen[value] = true;
                detail.limit = PAGE;
                update();
              },
            }),
        )}
      </div>`,
    )}
    ${filtered(detail)
      ? html`<button type="button" class="btn text" id="vClear" @click=${() => {
          detail.facets = {};
          detail.limit = PAGE;
          update();
        }}>${t("clearFilters")}</button>`
      : nothing}
  </div>`;
}

// The kinds of version that the list can be narrowed to: all of them, those with a note such as LTS, and those that are installed.
function kinds(detail: DetailState) {
  const choices: [Kind, string][] = [
    ["all", t("all")],
    ["tagged", t("filterTagged")],
    ["installed", t("installed")],
  ];
  return html`<div class="seg" id="vKind" role="group" aria-label=${t("filterVersions")}>${choices.map(
    ([kind, label]) => html`<button type="button" data-kind=${kind} aria-pressed=${detail.kind === kind}
      @click=${() => {
        detail.kind = kind;
        detail.limit = PAGE;
        update();
      }}>${label}</button>`,
  )}</div>`;
}

function row(detail: DetailState, version: VersionEntry, installed: boolean, source: string) {
  // Only an installation is drawn as one: a use or a removal of the version is no progress of this list.
  const task = versionTask(state.tasks, state.environment, detail.name, version.Version, INSTALLS);
  const additions = (version.Additions || []).map((a) => (a.Version ? a.Name + " " + a.Version : a.Name)).join(", ");
  const install = (use: boolean) => runTask({ operation: "install", sdk: detail.name, version: version.Version, ...(use ? { use } : {}) });
  // The work ends before the list of what is installed is read again: the check that comes soon after the progress is stamped on where
  // the progress was, and one that the row is made with is not (toolchain-motion.ts).
  const work = detail.name + "@" + version.Version;
  if (task) noteWork(work);
  return html`<div class="item vrow">
    <span class="grow">
      <span class="titleline">
        <code>${version.Version}</code>
        ${source ? tag(source) : nothing}
        ${neededBy(state.projects, detail.name, version.Version).map((project) => tag(tf("neededBy", { project })))}
        ${version.HasNote ? tag(version.Note) : nothing}
      </span>
      ${additions ? html`<span class="muted t-body">${additions}</span>` : nothing}
    </span>
    ${task
      ? html`<span class="busy" data-installing=${version.Version} ${arrives("self", 1)}>
          <span class="installing">
            ${wavy(task.status === "running" ? (task.progress ?? null) : null, taskTitle(task))}
            <span class="t-label muted">${progressText(task)}</span>
          </span>
          <button type="button" class="iconbtn sm" data-cancel-install=${version.Version} aria-label=${named(t("cancel"), version.Version)} title=${t("cancel")}
            @click=${() => cancelTask(task.id)}>${icon("close", "sm")}</button>
        </span>`
      : installed
        ? html`<button type="button" class="btn text installed" data-installed=${version.Version} disabled ${stamped(workedRecently(work))}>
            ${icon("check", "sm")}<span>${t("installed")}</span></button>`
        : readOnly()
          ? nothing
          : html`<span class="split">
            <button type="button" class="btn tonal" data-install=${version.Version} aria-label=${named(t("install"), version.Version)}
              @click=${() => install(false)}>${t("install")}</button>
            <button type="button" class="btn tonal" data-install-more=${version.Version} aria-haspopup="menu" aria-expanded="false"
              aria-label=${named(t("versionInstallOptions"), version.Version)} title=${t("versionInstallOptions")}
              @click=${(event: Event) => openMenu(event.currentTarget as Element, [{ icon: "check", label: t("installUse"), onclick: () => void install(true) }])}>
              ${icon("keyboard-arrow-down", "sm")}
            </button>
          </span>`}
  </div>`;
}

function list(detail: DetailState) {
  if (detail.versions && !detail.versions.length) return html`<div id="vList">${stateBlock({ icon: "search-off", title: t("noVersionsListed") })}</div>`;
  const installed = new Set(installedSdk(detail.name)?.Versions ?? []);
  const rows = filterVersions(detail.versions ?? [], detail.facets, detail.query, detail.kind, installed);
  const choice = searchChoice(detail);
  const showSource = !!choice?.everything;
  const shown = rows.slice(0, detail.limit);
  return html`${chips(detail)}
    <div class="filterline"><span class="muted t-label-l" id="vCount" role="status">${countedText(tn("oneVersion", "nVersions", rows.length), rows.length)}</span></div>
    ${rows.length
      ? html`<div id="vList" class="list" ${arrives("rise")}>${repeat(
          shown,
          // A plugin may list one version more than once: each entry of the answer is a row of its own.
          (version) => version,
          (version) => row(detail, version, installed.has(version.Version), showSource && version.parts?.source ? txt(version.parts.source.name, getLang()) : ""),
        )}</div>
        ${rows.length > shown.length
          ? html`<button type="button" class="btn showmore" id="showMore" @click=${() => {
              detail.limit += 400;
              update();
            }}>${countedText(tf("showMore", { n: rows.length - shown.length }), rows.length - shown.length)}</button>`
          : nothing}`
      : html`<div id="vList">${stateBlock({ icon: "search-off", title: t("noMatch") })}</div>`}`;
}

function body(detail: DetailState) {
  if (detail.versionsError) {
    return stateBlock({
      error: true,
      icon: "error",
      title: t("failed"),
      body: detail.versionsError,
      actions: html`<button type="button" class="btn" @click=${() => void readVersions(detail)}>${t("retry")}</button>`,
    });
  }
  if (detail.versions === null) return html`${spinner()}<p class="muted t-body centered">${t("fetching")}</p>`;
  return html`<div class="row searchrow">
      <div class="search grow">
        ${icon("search", "sm muted")}
        <input id="vSearch" type="search" aria-label=${t("search")} placeholder=${t("search")} .value=${live(detail.query)}
          @input=${(event: Event) => {
            detail.query = (event.target as HTMLInputElement).value;
            detail.limit = PAGE;
            update();
          }}>
      </div>
      ${kinds(detail)}
    </div>
    ${list(detail)}`;
}

/** The page of the versions to download, which leads back to the details of the plugin. */
export function downloadView(detail: DetailState) {
  const search = detail.profile?.search;
  const choice = searchChoice(detail);
  return html`<div class="download">
    ${pageHeader({
      title: t("downloadVersion"),
      subtitle: detail.name,
      back: () => goUp({ page: "toolchain", sdk: detail.name, download: false }),
      backId: "downloadBack",
    })}
    <div class="row actions">
      ${search
        ? html`<button type="button" class="btn tonal" id="chooseBtn" aria-haspopup="dialog" @click=${() => openChooser(detail)}>
            ${icon("hub", "sm")}<span>${tf("choiceButton", { what: txt(search.label, getLang()), choice: choice ? txt(choice.name, getLang()) : detail.search })}</span>${icon("keyboard-arrow-down", "sm")}
          </button>`
        : nothing}
      ${readOnly()
        ? nothing
        : html`<button type="button" class="btn text" id="installByName" @click=${() => openInstallByName(detail)}>${icon("terminal", "sm")}<span>${t("installByName")}</span></button>`}
    </div>
    ${body(detail)}
  </div>`;
}
