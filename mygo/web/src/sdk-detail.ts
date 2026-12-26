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

// The details of a plugin: what it is, the button that adds a version, and the
// tabs of the installed versions and the options.

import { html, nothing, render } from "lit-html";
import { keyed } from "lit-html/directives/keyed.js";
import { repeat } from "lit-html/directives/repeat.js";
import { confirmDlg, openExternal, showError, snack, type InstalledSdk } from "./api";
import { countedText } from "./count-text";
import { knownNow, loadTasks, reloadInstalledOf } from "./data";
import { adjacent, quoted, rovingKeys } from "./dom";
import { openFinding, severityText, shadowing, versionFindings } from "./findings";
import { getLang, t, tf, type Key } from "./i18n";
import { openMenu } from "./overlay";
import { update } from "./render";
import { goUp, navigate } from "./router";
import { RowMemory } from "./row-memory";
import { foldingList, rowClock } from "./rows";
import { detect, installedSdk, mayDetect, type DetailState, type Tab } from "./sdk-data";
import { copyDirectory, copyInstallPath, openAliasSet, openCopy, openInstallByName, openLinkManual, openUseInProject } from "./sdk-dialogs";
import { downloadView } from "./sdk-download";
import { chooseFolderButton, detectedList, openLinkDetected, othersOf } from "./sdk-found";
import { optionsTab } from "./sdk-options";
import { readOnly, serverHas, state } from "./state";
import { askedSince, installingAll, installVersions, notUndone, putBack, runTask, runUndoable, type UndoTaken } from "./tasks";
import { progressText, taskTitle } from "./task-text";
import { swapped } from "./tab-motion";
import { arrives, becameGlobal, heldGlobal, holdUse, isFilling, stamped } from "./toolchain-motion";
import { avatar, groupHeader, icon, named, partsLine, spinner, stateBlock, tag, warningTag } from "./ui";
import { canReinstall, isGlobal, linkedTarget, removePluginBody, uninstallBody, versionTags, versionTask, withPendingGlobal } from "./version-model";

/** Asks before a plugin is removed, and says that the versions that it installed go with it. */
export async function removePlugin(name: string): Promise<void> {
  const versions = installedSdk(name)?.Versions?.length ?? 0;
  const projects = (state.projects?.projects ?? []).filter((project) => project.tools.some((tool) => tool.sdk === name && tool.current)).map((project) => project.name);
  if (await confirmDlg(tf("sdkRemoveTitle", { name }), removePluginBody(versions, projects), t("remove"), true)) void runTask({ operation: "remove", sdk: name });
}

/** Asks before a version is uninstalled, and says that its files go, and what comes of the one that is in use. */
export async function uninstallVersion(sdk: InstalledSdk, version: string): Promise<void> {
  const title = tf("versionUninstallTitle", { name: sdk.Name, version });
  const beside = adjacent(sdk.Versions, version);
  if (!(await confirmDlg(title, uninstallBody(sdk, version, state.projects), t("uninstall"), true))) return;
  void runTask({ operation: "uninstall", sdk: sdk.Name, version });
  // The row of the version goes: the focus goes to the buttons of the one beside it, or to those that add one.
  const selector = beside ? `#versionList [data-more-version="${quoted(beside)}"]` : "#addVersionButton";
  globalThis.document?.querySelector<HTMLElement>(selector)?.focus({ preventScroll: true });
}

// Makes a version the global one again, as Undo of giving it up with the task `since` does, unless anything was asked for
// since that chooses or removes a version, or another one was chosen elsewhere meanwhile, or waits to be. The computer is
// asked first: the page may not have heard of it, as of what a terminal did. Every request is about `environment`, that of
// the change, whatever the page shows by then; `item` names what is left as it is.
async function makeGlobalAgain(environment: string, item: string, name: string, version: string, since: number | undefined, taken: UndoTaken): Promise<void> {
  // The computer read what the task took as it ran. Use it even where the page showed an older version because a
  // terminal changed it before the task. Newer servers decline an undo if they could not read it; the legacy variant falls back.
  if (taken.kind === "known") version = taken.version;
  // The tasks first: what one that ends meanwhile did shows in the versions that are read after.
  const tasks = await loadTasks();
  const read = tasks && (await reloadInstalledOf(environment));
  const known = knownNow(read, "installed", environment);
  if (!known) {
    notUndone(environment, item, t("undoUnchecked"));
    return;
  }
  // A plugin that is not listed was removed; and another version may be the global one, or a task may be making it so.
  const elsewhere = known.some((inventory) => {
    const installed = inventory.installed.value?.find((sdk) => sdk.Name === name);
    if (!installed) return true;
    const chosen = withPendingGlobal(installed, state.tasks, environment);
    return chosen.HasCurrent && chosen.Current !== version;
  });
  const changed = askedSince(
    since,
    (task) =>
      task.sdk === name &&
      !task.path &&
      (task.operation === "unuse" ||
        task.operation === "removePlugin" ||
        (task.operation === "uninstall" && task.version === version) ||
        ((task.operation === "use" || task.operation === "installUse") && task.version !== version)),
    environment,
  );
  if (changed || elsewhere) notUndone(environment, item, t("undoChangedSince"));
  else await putBack(environment, item, { operation: "use", sdk: name, version, scope: "global" });
}

function download(detail: DetailState): void {
  navigate({ page: "toolchain", sdk: detail.name, download: true });
}

/** Links an install of the computer: what detection or other tools find, or a folder where there is neither. */
function linkLocal(detail: DetailState): void {
  if (detail.profileRead && !mayDetect(detail) && !othersOf(detail).length) openLinkManual(detail.name);
  else openLinkDetected(detail);
}

function header(detail: DetailState, sdk: InstalledSdk | undefined) {
  const info = detail.info;
  const updating = state.tasks.some(
    (task) =>
      (task.status === "queued" || task.status === "running") &&
      (task.environment || "local") === state.environment &&
      task.operation === "updatePlugin" &&
      task.sdk === detail.name,
  );
  const homepage = info?.Homepage;
  const menu = (event: Event) =>
    openMenu(event.currentTarget as Element, [
      ...(homepage ? [{ id: "homepage", icon: "open-in-new", label: t("homepageOpen"), onclick: () => openExternal(homepage) }] : []),
      ...(readOnly() ? [] : [{ id: "remove", icon: "delete", label: t("remove"), danger: true, onclick: () => void removePlugin(detail.name) }]),
    ]);
  return html`<div class="detailhead sdkhead">
    <button type="button" class="iconbtn back" id="detailBack" aria-label=${t("back")} title=${t("back")}
      @click=${() => goUp({ page: "toolchain", sdk: null, download: false })}>${icon("arrow-back")}</button>
    ${avatar(detail.name, true)}
    <div class="headtext">
      <h2 class="t-title-l"><code>${detail.name}</code></h2>
      <div class="headtags">
        ${sdk?.HasCurrent ? tag(sdk.Current, true) : nothing}
        ${info?.Version ? tag(tf("pluginVersionTag", { version: info.Version })) : nothing}
      </div>
      ${info?.Description ? html`<p class="t-body muted desc">${info.Description}</p>` : nothing}
    </div>
    <div class="headactions">
      ${updating
        ? spinner(t("updatePlugin"), true)
        : readOnly()
          ? nothing
          : html`<button type="button" class="iconbtn" id="detailUpdate" aria-label=${t("updatePlugin")} title=${t("updatePlugin")}
              @click=${() => runTask({ operation: "update", sdk: detail.name })}>${icon("update")}</button>`}
      ${homepage || !readOnly()
        ? html`<button type="button" class="iconbtn" id="detailMenu" aria-haspopup="menu" aria-expanded="false" aria-label=${t("actions")} title=${t("actions")}
            @click=${menu}>${icon("more-vert")}</button>`
        : nothing}
    </div>
  </div>`;
}

// A word that a shell reads as the characters that it has, and nothing more (plainWord of mygo/ui/launch.go).
const PLAIN_WORD = /^[A-Za-z0-9_@%+=:,./-]+$/;

/**
 * One word of a command line of a shell of Unix: as it is where it has nothing but plain characters, and else between single quotes,
 * with `'\''` for a quote in it, which holds back what the shell reads as more than text (`$(…)`, `;`, a space). The versions that vfox
 * takes are plain, and this guards a word that is not.
 *
 * It is the quoting for a Unix shell only. The desktop quotes for the shell of the environment, which for cmd.exe is double quotes and the
 * characters that cmd reads as more than text (`quoteWord` of mygo/ui/launch.go), but the page is told no operating system of an
 * environment (the environments of the API have an id, a kind, a name and the state of vfox), so it cannot tell which it is: a version with a
 * `^` or a `%`, which vfox takes, is read differently by cmd.exe from what is copied here.
 */
export function quoteWord(word: string): string {
  return word !== "" && PLAIN_WORD.test(word) ? word : "'" + word.replace(/'/g, `'\\''`) + "'";
}

/** The command line that runs a command in the environment of a version of a plugin, which the person types after it: `vfox exec nodejs@22.21.0 -- `. */
export const execCommandLine = (sdk: string, version: string): string => ["vfox", "exec", quoteWord(sdk + "@" + version), "--"].join(" ") + " ";

// The version that the settings ask for and that is not installed, with the button that installs it.
/** Copies the command that runs a program in a version, to which the person types the program. */
export async function copyExec(sdk: string, version: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(execCommandLine(sdk, version));
    snack(t("versionExecCopied"));
  } catch {
    showError(t("failed"));
  }
}

// Which program a shell runs for the commands of the plugin where it is not the one of vfox, as `vfox doctor` found it
// (path.shadowed): nothing where nothing hides them.
function whichLine(name: string) {
  const found = shadowing(name);
  return found
    ? html`<p class="t-body bad" id="sdkWhich" role="status">${tf("sdkWhichShadowed", { commands: found.commands, path: found.winner, version: found.version })}</p>`
    : nothing;
}

function missingBanner(sdk: InstalledSdk | undefined) {
  const version = sdk?.Missing;
  if (!version) return nothing;
  const missing = [{ sdk: sdk!.Name, required: version }];
  return html`<div class="missingbanner" id="missingVersion" role="status">
    ${icon("deployed-code-alert", "sm")}<span class="grow">${tf("versionMissingGlobal", { version })}</span>
    ${installingAll(missing)
      ? spinner(version, true)
      : readOnly()
        ? nothing
        : html`<button type="button" class="btn primary" id="installMissingGlobal" @click=${() => void installVersions(missing)}>
            ${icon("download", "sm")}<span>${t("install")}</span></button>`}
  </div>`;
}

function addVersion(detail: DetailState) {
  const button = (label: Key, glyph: string) =>
    html`<button type="button" class="btn primary" id="addVersionButton" @click=${() => download(detail)}>${icon(glyph, "sm")}<span>${t(label)}</span></button>`;
  // Where vfox is only read, the versions that there are can still be looked at, and the ways that change something go.
  if (readOnly()) return html`<div class="split primary" id="addVersion">${button("browseVersions", "search")}</div>`;
  const menu = (event: Event) =>
    openMenu(event.currentTarget as Element, [
      { id: "download", icon: "download", label: t("downloadVersionMenu"), onclick: () => download(detail) },
      { id: "link", icon: "link", label: t("linkLocalMenu"), onclick: () => linkLocal(detail) },
      { id: "by-name", icon: "terminal", label: t("installByName"), onclick: () => openInstallByName(detail) },
    ]);
  return html`<div class="split primary" id="addVersion">
    ${button("addVersion", "add")}
    <button type="button" class="btn primary" id="addVersionMore" aria-haspopup="menu" aria-expanded="false" aria-label=${t("moreAddVersion")}
      title=${t("moreAddVersion")} @click=${menu}>${icon("keyboard-arrow-down", "sm")}</button>
  </div>`;
}

function tabs(detail: DetailState, sdk: InstalledSdk | undefined) {
  // The count in the label of the versions rolls where a version comes or goes (count-text.ts).
  const installed = sdk?.Versions.length ?? 0;
  const items: { tab: Tab; label: string; count?: number; icon: string }[] = [
    { tab: "versions", label: tf("versionsTab", { n: installed }), count: installed, icon: "deployed-code" },
  ];
  if (detail.profile) items.push({ tab: "options", label: t("optionsTab"), icon: "tune" });
  const choose = (tab: Tab) => {
    if (detail.tab === tab) return;
    // The rows of the tab that comes are from the end where it is after the one that goes, and from the start where it is before.
    const order = items.map((item) => item.tab);
    detail.tabSide = order.indexOf(tab) > order.indexOf(detail.tab) ? 1 : -1;
    detail.tab = tab;
    detail.tabChanged = true;
    update();
  };
  const shown: Tab = detail.tab === "options" && detail.profile ? "options" : "versions";
  return html`<div class="seg" id="detailTabs" role="tablist" @keydown=${rovingKeys}>${repeat(
    items,
    (item) => item.tab,
    (item) => html`<button type="button" role="tab" data-tab=${item.tab} aria-selected=${shown === item.tab} tabindex=${shown === item.tab ? 0 : -1}
      @click=${() => choose(item.tab)}>
      ${icon(item.icon, "sm")}<span>${item.count === undefined ? item.label : countedText(item.label, item.count)}</span></button>`,
  )}</div>`;
}

// The version that became the global one as the page was drawn last, whose mark is stamped on (toolchain-motion.ts).
function versionRow(detail: DetailState, sdk: InstalledSdk, version: string, becameCurrent = "") {
  const parts = detail.profile?.installed?.[version];
  const line = parts ? partsLine(parts, getLang()) : "";
  const target = linkedTarget(sdk, version);
  // While the button that makes a version global is filled across, the page shows the version that was the global one still.
  const held = heldGlobal(sdk.Name);
  const current = held === undefined ? isGlobal(sdk, version) : held === version;
  const task = versionTask(state.tasks, state.environment, sdk.Name, version);
  const finding = versionFindings(sdk.Name, version)[0];
  const reinstall = async () => {
    // vfox removes the copy first: a download that fails leaves no version.
    const name = sdk.Name + "@" + version;
    if (await confirmDlg(tf("findingReinstallTitle", { name }), t("findingReinstallBody"), t("versionReinstall"), true)) {
      void runTask({ operation: "install", sdk: sdk.Name, version, reinstall: true });
    }
  };
  // The button is filled across as it is pressed, and the row shows the work once the fill has crossed.
  const useGlobally = (event?: Event) => {
    const pressed = event?.currentTarget as HTMLElement | undefined;
    const split = pressed?.closest<HTMLElement>(".split") ?? null;
    holdUse(sdk.Name + "@" + version, split, (fill) => render(icon("check"), fill), update, sdk.HasCurrent ? sdk.Current : "");
    return runTask({ operation: "use", sdk: sdk.Name, version, scope: "global" });
  };
  const useInProject = () => openUseInProject(sdk.Name, version);
  // The version in use can be used in a project and given up, as the desktop does; its actions are those of the others besides.
  // Where vfox is only read, what the menu offers only reads.
  const change = !readOnly();
  const menu = (event: Event) =>
    openMenu(event.currentTarget as Element, [
      ...(finding ? [{ icon: "health-and-safety", label: t("findingDetails"), onclick: () => openFinding(finding) }] : []),
      ...(current && change
        ? [
            { icon: "folder-code", label: t("versionUseInProject"), onclick: useInProject },
            {
              icon: "close",
              label: t("versionUnuse"),
              onclick: () => {
                const item = tf("undoItemGlobal", { name: sdk.Name });
                void runUndoable({ operation: "unuse", sdk: sdk.Name, scope: "global" }, tf("versionUnused", { name: sdk.Name }), item, (environment, since, taken) => void makeGlobalAgain(environment, item, sdk.Name, version, since, taken));
              },
            },
          ]
        : []),
      { icon: "content-copy", label: t("versionCopyPath"), onclick: () => void copyInstallPath(sdk.Name, version) },
      { icon: "terminal", label: t("versionCopyExec"), onclick: () => void copyExec(sdk.Name, version) },
      ...(detail.profile?.capabilities?.paths
        ? [
            { icon: "folder-code", label: t("versionCopyInclude"), onclick: () => void copyDirectory(sdk.Name, version, "include") },
            { icon: "folder-data", label: t("versionCopyLib"), onclick: () => void copyDirectory(sdk.Name, version, "lib") },
          ]
        : []),
      // A second copy under a name of its own; a link is no copy that vfox made.
      ...(!target && change && serverHas("installCopy") ? [{ icon: "library-add", label: t("versionInstallCopy"), onclick: () => openCopy(detail, version) }] : []),
      ...(canReinstall(sdk, version) && change ? [{ icon: "refresh", label: t("versionReinstall"), onclick: () => void reinstall() }] : []),
      ...(change
        ? [
            { icon: "tag", label: t("aliasSet"), onclick: () => openAliasSet(detail, version) },
            { icon: "delete", label: t("uninstall"), danger: true, onclick: () => void uninstallVersion(sdk, version) },
          ]
        : []),
    ]);
  // Another version has a split button: use it globally, or in a project.
  const useMenu = (event: Event) =>
    openMenu(event.currentTarget as Element, [
      { icon: "check", label: t("versionUseGlobally"), onclick: () => void useGlobally() },
      { icon: "folder-code", label: t("versionUseInProject"), onclick: useInProject },
    ]);
  return html`<div class=${current ? "item version inuse" : "item version"} data-version=${version}>
    ${current ? html`<span class="currentmark" aria-hidden="true" ${stamped(becameCurrent === version)}>${icon("check-circle-fill")}</span>` : nothing}
    <span class="grow">
      <span class="titleline">
        <code>${version}</code>
        ${versionTags(sdk, version, state.projects, detail.aliases).map((item) =>
          item.kind === "global" ? html`<span class="tag cur" ${stamped(becameCurrent === version)}>${item.label}</span>` : tag(item.label, false),
        )}
        ${finding ? warningTag(finding.id === "sdk.drift" ? t("driftTag") : severityText(finding.severity)) : nothing}
      </span>
      ${line ? html`<span class="muted t-body">${line}</span>` : nothing}
      ${target ? html`<code class="path muted">${target}</code>` : nothing}
    </span>
    <span class="rowactions">
      ${task && !isFilling(sdk.Name + "@" + version)
        ? spinner(named(taskTitle(task), progressText(task)), true)
        : html`${current || !change
              ? nothing
              : html`<span class="split">
                  <button type="button" class="btn tonal" data-use=${version} aria-label=${named(t("use"), version)} @click=${useGlobally}>
                    ${icon("check", "sm")}<span>${t("use")}</span></button>
                  <button type="button" class="btn tonal" data-use-more=${version} aria-haspopup="menu" aria-expanded="false"
                    aria-label=${named(t("versionUseOptions"), version)} title=${t("versionUseOptions")} @click=${useMenu}>${icon("keyboard-arrow-down", "sm")}</button>
                </span>`}
            <button type="button" class="iconbtn sm" data-more-version=${version} aria-haspopup="menu" aria-expanded="false"
              aria-label=${tf("versionMoreActions", { version })} title=${t("actions")} @click=${menu}>${icon("more-vert", "sm")}</button>`}
    </span>
  </div>`;
}

// The rows of the installed versions as they were drawn last: those that go fold away, and those that come grow in.
const versionRows = new RowMemory<string>(rowClock);

// The installs of the computer that a plugin finds, and those of other tools, which a plugin with no version offers to
// link.
function foundHere(detail: DetailState) {
  const looking = mayDetect(detail) && (detail.detection.status === "idle" || detail.detection.status === "loading");
  // The installs may have changed since they were looked for: the person has them looked for again.
  const refresh = mayDetect(detail)
    ? html`<button type="button" class="iconbtn sm" id="foundRefresh" aria-label=${t("refresh")} title=${t("refresh")}
        ?disabled=${detail.detection.status === "loading"} @click=${() => void detect(detail)}>${icon("refresh", "sm")}</button>`
    : nothing;
  return html`<section class="group" id="foundHere">
    ${groupHeader(t("foundHere"), refresh, "h-found")}
    ${detectedList(detail, "detectedList")}
    ${looking || readOnly() ? nothing : html`<div class="row">${chooseFolderButton(detail, "foundChoose")}</div>`}
  </section>`;
}

function versionsTab(detail: DetailState, sdk: InstalledSdk | undefined, becameCurrent: string) {
  if (!sdk && !state.inventory) return spinner();
  const versions = sdk?.Versions ?? [];
  if (!versions.length) {
    if (!detail.profileRead) return spinner();
    if (mayDetect(detail) || othersOf(detail).length) return foundHere(detail);
    return stateBlock({
      icon: "download",
      title: t("noVersions"),
      actions: html`<button type="button" class="btn primary" id="browseVersions" @click=${() => download(detail)}>${icon("download", "sm")}<span>${t("browseVersions")}</span></button>`,
    });
  }
  return html`<div class="list nlist" id="versionList">${foldingList(versionRows, versions, (v) => v, (v) => versionRow(detail, sdk!, v, becameCurrent))}</div>`;
}

/** The details of a plugin, or its versions to download. */
export function detailView(detail: DetailState) {
  if (state.route.page === "toolchain" && state.route.download) return downloadView(detail);
  const installed = installedSdk(detail.name);
  const sdk = installed && withPendingGlobal(installed, state.tasks, state.environment);
  const tab: Tab = detail.tab === "options" && detail.profile ? "options" : "versions";
  // The version that became the global one since the page was drawn last has its mark stamped on; one that the page is made with does not.
  // What the page shows as the global version stays as it was while a button is filled across: the change is seen once it has crossed.
  const becameCurrent = sdk && heldGlobal(sdk.Name) === undefined ? becameGlobal(sdk.Name, sdk.HasCurrent ? sdk.Current : undefined) : "";
  return html`<div class="detail" data-sdk-detail=${detail.name}>
    ${header(detail, sdk)} ${whichLine(detail.name)} ${missingBanner(sdk)} ${addVersion(detail)} ${tabs(detail, sdk)}
    <div id="detailBody" ${swapped({ tab, side: detail.tabChanged ? (detail.tabSide ?? 1) : 0 })}>${keyed(
      tab,
      // The rows of a tab that the person chose come in from the side that the tab is on, and those of the tab that goes leave to the other
      // (tab-motion.ts); those of the page that comes do with the page.
      html`<div class="tabpane" role="tabpanel" ${arrives("side", detail.tabChanged ? (detail.tabSide ?? 1) : 0)}>${tab === "options" ? optionsTab(detail) : versionsTab(detail, sdk, becameCurrent)}</div>`,
    )}</div>
  </div>`;
}
