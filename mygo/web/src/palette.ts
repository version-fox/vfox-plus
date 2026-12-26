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

// The command palette: one place that finds a page, a command, an SDK with a version, a project or a plugin of the registry,
// and runs what is chosen, from anywhere with Ctrl+K (⌘K on macOS) or the button of the navigation. What is typed may be an
// intent, such as "node 24", "install java 21", "use go" or "打开 api", which offers what does it straight away.

import { html, nothing, render } from "lit-html";
import { live } from "lit-html/directives/live.js";
import { repeat } from "lit-html/directives/repeat.js";
import type { InstalledSdk, Project } from "./api";
import { openMigrate } from "./config";
import { loadDoctor, loadProjects, refreshAll } from "./data";
import { environmentsShown, openEnvironmentPicker } from "./environments";
import { doctorAvailable } from "./findings";
import { english, t, tf, type Key } from "./i18n";
import { composing, pageKey, shortcutLabel } from "./keys";
import { closeOnScrim, syncModality } from "./modal";
import { markAllRead } from "./notices-actions";
import { noticesOf, unreadOf } from "./notices-model";
import { filterEntries, matchNames, matchVersions, parseIntent, sdkWords, startsWithNumbers, type Entry, type Group, type Intent } from "./palette-match";
import { enterResults, followHeight, heightOf, highlightRanges, leavePanel, openPanel, pieces, RESULTS_AFTER } from "./palette-motion";
import { openProject } from "./project-actions";
import { openAddProject } from "./projects";
import { openAddFromSource } from "./registry";
import { openPlan } from "./plan";
import type { Route } from "./route";
import { navigate } from "./router";
import { detailFor } from "./sdk-data";
import { openInstallByName } from "./sdk-dialogs";
import { readOnly, serverHas, state } from "./state";
import { takeOpener } from "./surfaces";
import { installWithVfox } from "./system";
import { clearFinished, hasEnded, runTask } from "./tasks";
import { leaveCopy } from "./transition";
import { avatar, icon } from "./ui";

export interface PaletteItem extends Entry {
  icon?: string;
  /** The name whose avatar stands for the entry, in the place of an icon. */
  avatar?: string;
  detail?: string;
  run: () => void;
}

export interface PaletteGroup {
  /** The title of the group, empty for what the words ask for. */
  title: string;
  items: PaletteItem[];
}

// How many entries of a group the palette lists, how many SDKs that the words name it answers with, and how many versions of
// each, as on the desktop.
const LIMITS = { sdks: 8, projects: 6, plugins: 6 };
const MATCHES = 3;
const VERSIONS = 5;

const openSdkItem = (group: Group, sdk: InstalledSdk): PaletteItem => ({
  id: "open-sdk:" + sdk.Name,
  group,
  avatar: sdk.Name,
  label: tf("paletteOpenItem", { name: sdk.Name }),
  detail: sdk.HasCurrent ? tf("sdksCurrent", { version: sdk.Current }) : t("sdksNoCurrent"),
  words: sdkWords(sdk.Name),
  run: () => navigate({ page: "toolchain", sdk: sdk.Name, download: false }),
});

const useItem = (group: Group, name: string, version: string): PaletteItem => ({
  id: "use:" + name + "@" + version,
  group,
  avatar: name,
  label: tf("paletteUse", { name, version }),
  detail: t("versionUseGlobally"),
  words: [...sdkWords(name), version],
  run: () => void runTask({ operation: "use", sdk: name, version, scope: "global" }),
});

const projectItem = (group: Group, project: Project): PaletteItem => ({
  id: "open-project:" + project.path,
  group,
  icon: "folder-code",
  label: tf("paletteOpenItem", { name: project.name }),
  detail: project.path,
  words: [project.name, project.path],
  run: () => openProject(project.path),
});

const addPluginItem = (group: Group, name: string): PaletteItem => ({
  id: "add:" + name,
  group,
  avatar: name,
  label: tf("paletteAddPlugin", { name }),
  words: sdkWords(name),
  run: () => void runTask({ operation: "add", source: name }),
});

// Installing a version: from the list of those to download, which the version filters, and by its name, as of a plugin that
// vfox adds with it.
function installItems(version: string, matches: string[], missing: string[]): PaletteItem[] {
  const versions = matches.map((name): PaletteItem => ({
    id: "install:" + name + ":" + version,
    group: "asked",
    avatar: name,
    label: version ? tf("paletteInstall", { name, version }) : tf("paletteVersions", { name }),
    run: () => installWithVfox(name, version),
  }));
  const byName = version
    ? [...matches, ...missing].map((name): PaletteItem => ({
        id: "install-by-name:" + name + "@" + version,
        group: "asked",
        icon: "terminal",
        label: tf("paletteInstallByName", { name, version }),
        run: () => openInstallByName(detailFor(name), version),
      }))
    : [];
  return [...versions, ...byName];
}

// What the words of the query ask for: a version to use, one to install, a project or a plugin to open, or a plugin to add.
// Where vfox is only read, what would change it is not offered, and the plugin that is named opens instead.
function askedItems(intent: Intent, installed: InstalledSdk[], addable: string[], projects: Project[]): PaletteItem[] {
  if (!intent.subject || (!intent.verb && !intent.version)) return [];
  const change = !readOnly();
  const matches = matchNames(intent.subject, installed.map((sdk) => sdk.Name)).slice(0, MATCHES);
  const missing = matchNames(intent.subject, addable).slice(0, MATCHES);
  const named = matches.map((name) => installed.find((sdk) => sdk.Name === name)!);
  const opened = named.map((sdk) => openSdkItem("asked", sdk));
  if (intent.verb === "open") {
    const wanted = intent.subject.toLowerCase();
    const named = projects.filter((project) => project.name.toLowerCase().includes(wanted)).map((project) => projectItem("asked", project));
    // A page that is named in full goes before the projects and the plugins that the words name, and one that they only
    // start after them, as on the desktop.
    const pages = commandItems(installed)
      .filter((item) => item.id.startsWith("go:") && item.words!.some((word) => word.toLowerCase().startsWith(wanted)))
      .map((item): PaletteItem => ({ ...item, group: "asked" }));
    const full = pages.some((page) => page.words!.some((word) => word.toLowerCase() === wanted));
    return full ? [...pages, ...named, ...opened] : [...named, ...opened, ...pages];
  }
  if (!change) return opened;
  if (intent.verb === "add") return missing.map((name) => addPluginItem("asked", name));
  if (intent.verb === "install") return installItems(intent.version, matches, missing);
  const found = named.flatMap((sdk) =>
    matchVersions(intent.version, sdk.Versions)
      .slice(0, VERSIONS)
      .filter((version) => !sdk.HasCurrent || version !== sdk.Current)
      .map((version) => ({ name: sdk.Name, version })),
  );
  const uses = found.map(({ name, version }) => useItem("asked", name, version));
  if (!intent.version) return uses;
  // A version that is named and not installed is looked for among those to download: first, where those that are installed
  // only hold its numbers somewhere, as 20.18.1 holds 18. Where it is the one in use, there is nothing to do but open its
  // plugin.
  const inUse = named.some((sdk) => sdk.HasCurrent && startsWithNumbers(sdk.Current, intent.version));
  if (!uses.length) return inUse ? opened : installItems(intent.version, matches, missing);
  const holding = /^v?\d/i.test(intent.version) && !found.some(({ version }) => startsWithNumbers(version, intent.version));
  return holding ? [...installItems(intent.version, matches, missing), ...uses] : uses;
}

// The commands of the pages, those that can be run as things are, each found by its name in either language.
function commandItems(installed: InstalledSdk[]): PaletteItem[] {
  const ready = state.inventory?.vfox.availability === "ready";
  const change = !readOnly();
  const goTo = (route: Route, name: Key, glyph: string): PaletteItem => {
    const key = pageKey(route.page);
    return {
      id: "go:" + route.page,
      group: "commands",
      icon: glyph,
      label: tf("paletteGoTo", { page: t(name) }),
      detail: key ? shortcutLabel(String(key)) : undefined,
      words: [t(name), english(name)],
      run: () => navigate(route),
    };
  };
  const command = (id: string, name: Key, glyph: string, run: () => void): PaletteItem => ({ id, group: "commands", icon: glyph, label: t(name), words: [english(name)], run });
  const when = (condition: boolean, item: PaletteItem) => (condition ? [item] : []);
  return [
    goTo({ page: "overview" }, "overview", "space-dashboard"),
    goTo({ page: "projects", project: null }, "projects", "folder-code"),
    goTo({ page: "toolchain", sdk: null, download: false }, "toolchain", "construction"),
    goTo({ page: "settings" }, "settings", "settings"),
    goTo({ page: "tasks" }, "tasks", "pending-actions"),
    goTo({ page: "notices" }, "noticesTitle", "notifications"),
    ...when(doctorAvailable(), command("health", "doctorCheck", "health-and-safety", () => {
      state.doctor.stale = true;
      void loadDoctor();
      navigate({ page: "overview" });
    })),
    command("refresh", "refresh", "refresh", () => void refreshAll(true)),
    ...when(change && installed.length > 0, command("update-all", "pluginsUpdateAll", "update", () => void runTask({ operation: "update" }))),
    ...when(state.tasks.some(hasEnded), command("clear-tasks", "clear", "check-circle", () => void clearFinished())),
    ...when(ready, command("add-plugin", "add", "add", () => navigate({ page: "registry" }))),
    ...when(ready, command("plan", "planTitle", "checklist", () => {
      navigate({ page: "registry" });
      openPlan();
    })),
    ...when(ready && change, command("add-from-source", "addFromSource", "add", () => {
      navigate({ page: "registry" });
      openAddFromSource();
    })),
    ...when(ready, command("system", "systemTitle", "travel-explore", () => navigate({ page: "system" }))),
    ...when(ready && change && serverHas("moveStorage"), command("migrate", "storageMigrateTitle", "drive-file-move", () => openMigrate())),
    command("add-project", "addProject", "create-new-folder", () => {
      navigate({ page: "projects", project: null });
      openAddProject();
    }),
    ...when(unreadOf(noticesOf(state.notices)) > 0, command("mark-read", "noticesMarkAllRead", "done-all", () => void markAllRead())),
    ...when(environmentsShown(), command("environment", "envSwitch", "unfold-more", () => openEnvironmentPicker())),
  ];
}

// All the entries of the palette, which those that answer the query are taken from: what its words ask for, the commands,
// the installed SDKs, their versions, the projects and the plugins of the registry.
function entries(text: string): PaletteItem[] {
  const installed = state.inventory?.installed.value ?? [];
  const projects = state.projects?.projects ?? [];
  const names = new Set(installed.map((sdk) => sdk.Name));
  const addable = (state.inventory?.registry.value ?? []).map((plugin) => plugin.Name).filter((name) => !names.has(name));
  const change = !readOnly();
  const listed = [
    ...askedItems(parseIntent(text), installed, addable, projects),
    ...commandItems(installed),
    ...installed.map((sdk) => openSdkItem("sdks", sdk)),
    // A version is switched to, and a plugin added, once something is typed.
    ...(text && change
      ? installed.flatMap((sdk) => sdk.Versions.filter((version) => !sdk.HasCurrent || version !== sdk.Current).map((version) => useItem("sdks", sdk.Name, version)))
      : []),
    ...projects.map((project) => projectItem("projects", project)),
    ...(text && change ? addable.map((name) => addPluginItem("plugins", name)) : []),
  ];
  // What the words ask for is listed once.
  const seen = new Set<string>();
  return listed.filter((item) => !seen.has(item.id) && !!seen.add(item.id));
}

const TITLES: Record<Group, Key | null> = {
  asked: null,
  commands: "paletteGroupCommands",
  sdks: "paletteGroupSdks",
  projects: "paletteGroupProjects",
  plugins: "paletteGroupPlugins",
};

/** What the palette lists for what is typed, in groups; a group without anything is left out. */
export function paletteGroups(query: string): PaletteGroup[] {
  const text = query.trim();
  const groups: PaletteGroup[] = [];
  let last: Group | null = null;
  for (const item of filterEntries(text, entries(text), LIMITS)) {
    if (item.group !== last) {
      last = item.group;
      const title = TITLES[item.group];
      groups.push({ title: title ? t(title) : "", items: [] });
    }
    groups[groups.length - 1].items.push(item);
  }
  return groups;
}

// ---- the dialog ----

let open = false;
let query = "";
// The entry that the person moved to, by its id, so that it stays highlighted as the list changes, as where a task ends and
// puts a command before it; null for the first, which answers best.
let movedTo: string | null = null;
// What had the focus before the palette opened.
let before: HTMLElement | null = null;
// The control that opened it, which it grows from and goes back into; none where the keys opened it.
let openedBy: Element | null = null;
// The keys of the entries that are drawn, which tell the entries that come from those that were there, and whether the palette is
// being drawn for the first time since it opened.
let drawnKeys = new Set<string>();
let opening = false;

const dialog = () => document.getElementById("palette");

/** Whether the palette is open. */
export function paletteShown(): boolean {
  return open;
}

// A press on what is no entry, such as the title of a group or the key hints, takes the focus from the field, which is what is
// typed into: it is given back. A browser tells of it by the event alone, which has no handler property.
function keepField(event: Event): void {
  const field = dialog()?.querySelector<HTMLElement>("#paletteInput");
  if (field && event.target !== field) field.focus({ preventScroll: true });
}

/** Opens the palette, or empties it where it is open. */
export function openPalette(): void {
  const element = dialog();
  if (!element) return;
  if (!open) before = document.activeElement as HTMLElement | null;
  const wasOpen = open;
  const opener = wasOpen ? null : takeOpener();
  if (!wasOpen) {
    openedBy = opener?.element ?? null;
    opening = true;
  }
  open = true;
  query = "";
  movedTo = null;
  element.classList.add("open");
  closeOnScrim(element, closePalette);
  // The keys are the dialog's wherever in it the focus is, and what a press takes the focus to gives it back to the field.
  element.onkeydown = onKey;
  element.addEventListener("focusin", keepField);
  renderPalette();
  // It grows from the control that opened it, and its results come in once it has.
  if (!wasOpen) openPanel(element, opener);
  syncModality();
  element.querySelector<HTMLElement>("#paletteInput")?.focus({ preventScroll: true });
  // The projects that it finds are read where no page has read them.
  if (!state.projects) void loadProjects();
}

export function closePalette(): void {
  const element = dialog();
  if (!open || !element) return;
  open = false;
  // It goes back into the control that it came from; where it cannot play, a copy that the style sheet moves goes instead.
  if (!leavePanel(element, openedBy)) leaveCopy(element);
  openedBy = null;
  element.classList.remove("open");
  closeOnScrim(element, null);
  element.onkeydown = null;
  element.removeEventListener("focusin", keepField);
  renderPalette();
  syncModality();
  if (before?.isConnected) before.focus({ preventScroll: true });
  before = null;
}

function choose(item: PaletteItem): void {
  closePalette();
  item.run();
}

// Where the highlighted entry is among these.
function highlighted(items: PaletteItem[]): number {
  const at = items.findIndex((item) => item.id === movedTo);
  // One that went is not looked for any more: the highlight is the first one's, and stays there where it comes again.
  if (at < 0) movedTo = null;
  return Math.max(0, at);
}

function onKey(event: KeyboardEvent): void {
  if (composing(event)) return;
  const items = paletteGroups(query).flatMap((group) => group.items);
  switch (event.key) {
    case "ArrowDown":
    case "ArrowUp": {
      event.preventDefault();
      if (!items.length) break;
      const at = (highlighted(items) + (event.key === "ArrowDown" ? 1 : -1) + items.length) % items.length;
      movedTo = items[at].id;
      renderPalette();
      document.getElementById("palette-option-" + at)?.scrollIntoView({ block: "nearest" });
      break;
    }
    case "Enter": {
      event.preventDefault();
      const item = items[highlighted(items)];
      if (item) choose(item);
      break;
    }
    case "Escape":
      event.preventDefault();
      closePalette();
      break;
    case "Tab":
      // The field is the one stop of the Tab key: what it lists is chosen with the arrows.
      event.preventDefault();
      break;
  }
}

/** The label of an entry, with the words that were typed marked in it: plain text where none is. */
function marked(label: string) {
  const ranges = highlightRanges(label, query);
  if (!ranges.length) return label;
  return pieces(label, ranges).map((part, at) => (at % 2 === 1 ? html`<mark>${part}</mark>` : part));
}

function view() {
  const groups = paletteGroups(query);
  const items = groups.flatMap((group) => group.items);
  const active = highlighted(items);
  const option = (item: PaletteItem) => {
    const index = items.indexOf(item);
    return html`<div class="paletteitem" role="option" id=${"palette-option-" + index} data-key=${item.id} aria-selected=${index === active}
      @pointermove=${() => {
        if (movedTo === item.id) return;
        movedTo = item.id;
        renderPalette();
      }}
      @click=${() => choose(item)}>${item.avatar ? avatar(item.avatar) : icon(item.icon ?? "")}<span class="grow"><span>${marked(item.label)}</span>${item.detail
        ? html`<span class="muted t-body">${item.detail}</span>`
        : nothing}</span></div>`;
  };
  return html`<div class="palettesearch">
      ${icon("search")}
      <input id="paletteInput" type="text" role="combobox" aria-expanded="true" aria-controls="paletteList" aria-autocomplete="list"
        aria-activedescendant=${items.length ? "palette-option-" + active : nothing} aria-label=${t("paletteTitle")} placeholder=${t("paletteHint")}
        autocomplete="off" autocapitalize="off" spellcheck="false" .value=${live(query)}
        @input=${(event: Event) => {
          query = (event.target as HTMLInputElement).value;
          movedTo = null;
          renderPalette();
        }}>
    </div>
    <div class="paletteresults" id="paletteList" role="listbox" aria-label=${t("paletteTitle")}>
      ${groups.length
        ? repeat(
            groups,
            (group) => group.title,
            (group, at) => html`<div role="group" aria-labelledby=${group.title ? "palette-group-" + at : nothing}>
              ${group.title ? html`<div class="sectionlabel" id=${"palette-group-" + at}>${group.title}</div>` : nothing}
              ${repeat(group.items, (item) => item.id, option)}
            </div>`,
          )
        : html`<p class="palettenothing muted t-body" role="status">${tf("paletteNothing", { query })}</p>`}
    </div>
    <div class="palettekeys muted t-label" aria-hidden="true">${t("paletteKeys")}</div>`;
}

/** Draws the palette while it is open, with what the pages know now. */
export function renderPalette(): void {
  const host = document.getElementById("paletteBody");
  // The palette follows what it lists: it is drawn at the height that it had, and goes to the one that its entries give it.
  const panel = open && host ? (host.closest?.(".palette") as HTMLElement | null) : null;
  const height = panel ? heightOf(panel) : 0;
  if (host) render(open ? view() : nothing, host);
  if (!open) {
    drawnKeys = new Set();
    opening = false;
  } else if (host && typeof host.querySelectorAll === "function") {
    // The entries that are new come in; those that were there stay as they are.
    const first = opening;
    opening = false;
    const now = Array.from(host.querySelectorAll<HTMLElement>(".paletteitem"));
    const fresh = now.filter((entry) => !drawnKeys.has(entry.dataset.key ?? ""));
    drawnKeys = new Set(now.map((entry) => entry.dataset.key ?? ""));
    if (fresh.length > 0) enterResults(fresh, first ? RESULTS_AFTER : 0);
    if (panel && !first) followHeight(panel, height);
  }
  // The title of the dialog is not drawn, and index.html cannot say it in the language of the page.
  document.getElementById("paletteDialog")?.setAttribute("aria-label", t("paletteTitle"));
}
