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

// The plugin registry, which the toolchain opens to add a plugin: a search, a
// filter, the cards of the plugins, and a plugin from a source of one's own.

import { html, nothing } from "lit-html";
import { live } from "lit-html/directives/live.js";
import { repeat } from "lit-html/directives/repeat.js";
import { api, fetchOk, messageOf, openExternal, type RegistryEntry } from "./api";
import { countedText } from "./count-text";
import { loadInventory, loadTasks, reloadRegistry } from "./data";
import { notSending, sendRequest } from "./dialog-send";
import { t, tf } from "./i18n";
import { openSheet } from "./overlay";
import { update } from "./render";
import { goUp, navigate } from "./router";
import { scopedPath } from "./scope";
import { openPlan, pickedPlugins, togglePick } from "./plan";
import { installedSdk } from "./sdk-data";
import { readOnly, state } from "./state";
import { addingPlugin, runTask } from "./tasks";
import { arrives, noteWork, stamped, workedRecently } from "./toolchain-motion";
import { avatar, icon, named, pageHeader, sectionStatus, spinner, stateBlock } from "./ui";

type Filter = "all" | "official" | "community";

let query = "";
let filter: Filter = "all";
// Whether the registry is read anew, which the refresh button says.
let refreshing = false;

function refresh(): void {
  if (refreshing) return;
  refreshing = true;
  update();
  void Promise.all([reloadRegistry(), loadTasks()]).finally(() => {
    refreshing = false;
    update();
  });
}

/** The repository as its owner names it: github.com/version-fox/vfox-java, not a URL. */
export function shortSource(url: string): string {
  const m = /^https?:\/\/github\.com\/([^/?#]+)\/([^/?#]+)/i.exec(url || "");
  if (m) return m[1] + "/" + m[2].replace(/\.git$/i, "");
  return (url || "").replace(/^https?:\/\//i, "").replace(/\/$/, "");
}

/** The plugins of the registry that the filter and the search leave. */
export function matchingPlugins(plugins: RegistryEntry[], search: string, which: Filter): RegistryEntry[] {
  const q = search.toLowerCase();
  return plugins.filter((p) => {
    if (which === "official" && !p.Official) return false;
    if (which === "community" && p.Official) return false;
    return !q || p.Name.toLowerCase().includes(q) || (p.Homepage || "").toLowerCase().includes(q);
  });
}

function card(plugin: RegistryEntry) {
  const source = shortSource(plugin.Homepage);
  // The work ends before the plugin is listed as installed: the button that says so is stamped on where the progress was, soon after,
  // and one that the card is made with is not (toolchain-motion.ts).
  const work = "add:" + plugin.Name;
  const adding = addingPlugin(plugin.Name);
  if (adding) noteWork(work);
  return html`<div class="pcard" data-plugin=${plugin.Name}>
    <div class="lead">
      ${avatar(plugin.Name)}
      <span class="names">
        <b class="nameline"><code>${plugin.Name}</code>${plugin.Official
          ? html`<span class="seal" role="img" aria-label=${t("official")} title=${t("official")}>${icon("verified", "sm")}</span>`
          : ""}</b>
        ${source ? html`<span class="muted source">${source}</span>` : ""}
      </span>
    </div>
    <div class="actions">
      ${plugin.Homepage
        ? html`<button type="button" class="iconbtn sm" data-home=${plugin.Homepage} aria-label=${named(t("homepage"), plugin.Name)} title=${t("homepage")}
            @click=${() => openExternal(plugin.Homepage)}>${icon("open-in-new", "sm")}</button>`
        : ""}
      <button type="button" class="iconbtn sm" data-pick=${plugin.Name} aria-pressed=${pickedPlugins().includes(plugin.Name)}
        aria-label=${named(t(pickedPlugins().includes(plugin.Name) ? "planUnpick" : "planPick"), plugin.Name)} title=${t(pickedPlugins().includes(plugin.Name) ? "planUnpick" : "planPick")}
        @click=${() => togglePick(plugin.Name)}>${icon("checklist", "sm")}</button>
      <span class="grow"></span>
      ${installedSdk(plugin.Name)
        ? html`<button type="button" class="btn tonal" data-open=${plugin.Name} aria-label=${named(t("added"), plugin.Name)} ${stamped(workedRecently(work))}
            @click=${() => navigate({ page: "toolchain", sdk: plugin.Name, download: false })}>${t("added")}</button>`
        : adding
          ? spinner(plugin.Name, true)
          : readOnly()
            ? nothing
            : html`<button type="button" class="btn tonal" data-addname=${plugin.Name} aria-label=${named(t("registryAdd"), plugin.Name)}
              @click=${() => runTask({ operation: "add", source: plugin.Name })}>
              ${icon("add", "sm")}<span>${t("registryAdd")}</span></button>`}
    </div>
  </div>`;
}

/** Sends what the form collected, and has the tasks and the plugins read again; what the computer refused it with, or null. */
async function post(request: () => Promise<unknown>): Promise<string | null> {
  let refusal: string | null = null;
  try {
    await request();
  } catch (error) {
    refusal = messageOf(error);
  }
  await Promise.all([loadTasks(), loadInventory()]);
  return refusal;
}

/**
 * The form of "Add from source", in a sheet: a URL of a repository, or a file to upload. It stays until the computer has taken
 * the plugin, and says why where it did not, with what was typed: a path of a file of the computer is refused, as is a file
 * that cannot be read.
 */
export function openAddFromSource(): void {
  let source = "";
  let alias = "";
  const sending = notSending();
  openSheet({
    title: () => t("addPluginTitle"),
    icon: "add",
    onClose: () => (sending.closed = true),
    body: (close) => {
      const submit = (event: Event) => {
        event.preventDefault();
        if (!source.trim()) return;
        return sendRequest(sending, () => post(() => api("/api/plugins", { method: "POST", body: JSON.stringify({ source: source.trim(), alias: alias.trim() }) })), close);
      };
      const upload = (event: Event) => {
        const chosen = event.target as HTMLInputElement;
        const file = chosen.files?.[0];
        if (!file) return;
        // The same file can be chosen again after a refusal.
        chosen.value = "";
        const form = new FormData();
        form.append("file", file);
        form.append("alias", alias.trim());
        return sendRequest(
          sending,
          () =>
            post(async () => {
              await fetchOk(scopedPath("/api/plugins", "POST", state.environment), { method: "POST", body: form, credentials: "same-origin" });
            }),
          close,
        );
      };
      const typed = (change: (text: string) => void) => (event: Event) => {
        change((event.target as HTMLInputElement).value);
        sending.refusal = "";
        update();
      };
      return html`<form @submit=${submit} aria-busy=${sending.busy}>
        <div class="field">
          <label for="addSource">${t("sourceUrl")}</label>
          <input id="addSource" data-autofocus placeholder="https://…" autocomplete="off" spellcheck="false" .value=${live(source)}
            aria-describedby="addProblem" @input=${typed((text) => (source = text))}>
          ${sending.refusal ? html`<div class="t-label bad" id="addProblem" role="alert">${sending.refusal}</div>` : nothing}
        </div>
        <div class="field">
          <label for="addAlias">${t("aliasLabel")}</label>
          <input id="addAlias" autocomplete="off" spellcheck="false" .value=${live(alias)} @input=${typed((text) => (alias = text))}>
        </div>
        <div class="actions">
          <button type="button" class="btn text" id="addCancel" @click=${close}>${t("cancel")}</button>
          <button type="submit" class="btn primary" id="addBtn" ?disabled=${sending.busy}>${t("add")}</button>
        </div>
        <div class="field upload">
          <label for="addFile">${t("uploadAdd")}</label>
          <input type="file" id="addFile" accept=".zip,.lua" ?disabled=${sending.busy} @change=${upload}>
        </div>
      </form>`;
    },
  });
}

function cards() {
  const section = state.inventory?.registry;
  const status = sectionStatus(section, () => void reloadRegistry());
  if (status) return status;
  const list = matchingPlugins(section!.value ?? [], query, filter);
  if (!list.length) return stateBlock({
      icon: "search-off",
      title: t("noPlugins"),
      // A plugin that the list lacks is added from its source: the way on from a search that found nothing.
      actions: readOnly() ? undefined : html`<button type="button" class="btn tonal" id="noPluginsAdd" @click=${openAddFromSource}>${icon("add", "sm")}<span>${t("addFromSource")}</span></button>`,
    });
  return html`<div class="grid-cards" id="pluginList" ${arrives("rise")}>${repeat(list, (p) => p.Name, (p) => card(p))}</div>`;
}

/**
 * The label of the button that opens the plan: "Plan (3)" for the plugins that are picked, whose number rolls as the person picks and
 * unpicks (count-text.ts), and "Plan" for none, which has no number to roll. The button is named by the whole label, as before.
 */
export function planLabel(picked: number) {
  return countedText(picked ? tf("planOpenPicked", { count: picked }) : t("planOpen"), picked);
}

export function registryPage() {
  const filters: [Filter, string][] = [
    ["all", t("all")],
    ["official", t("official")],
    ["community", t("community")],
  ];
  return html`${pageHeader({
    title: t("plugins"),
    back: () => goUp({ page: "toolchain", sdk: null, download: false }),
    backId: "registryBack",
    actions: html`${refreshing
        ? spinner(t("refresh"), true)
        : html`<button type="button" class="iconbtn" id="regRefresh" aria-label=${t("refresh")} title=${t("refresh")} @click=${refresh}>${icon("refresh")}</button>`}
      <button type="button" class="btn tonal" id="planBtn" @click=${openPlan}>${icon("checklist", "sm")}<span>${planLabel(pickedPlugins().length)}</span></button>
      ${readOnly() ? nothing : html`<button type="button" class="btn tonal" id="addPluginBtn" @click=${openAddFromSource}>${icon("add", "sm")}<span>${t("addFromSource")}</span></button>`}`,
  })}
  <div class="row searchrow">
    <div class="search grow">
      ${icon("search", "sm muted")}
      <input id="pluginSearch" type="search" aria-label=${t("searchPlugins")} placeholder=${t("searchPlugins")} .value=${live(query)}
        @input=${(event: Event) => {
          query = (event.target as HTMLInputElement).value;
          update();
        }}>
    </div>
    <div class="seg" id="pluginFilter" role="group" aria-label=${t("plugins")}>${filters.map(
      ([value, label]) => html`<button type="button" data-f=${value} aria-pressed=${filter === value}
        @click=${() => {
          filter = value;
          update();
        }}>${label}</button>`,
    )}</div>
  </div>
  ${cards()}`;
}
