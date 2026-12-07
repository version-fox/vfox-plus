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

// The settings: how other devices connect, the application on the computer, and
// the configuration of vfox.

import { html, nothing } from "lit-html";
import { ifDefined } from "lit-html/directives/if-defined.js";
import { live } from "lit-html/directives/live.js";
import { repeat } from "lit-html/directives/repeat.js";
import { api, confirmDlg, copyText, messageOf, showError, snack, type ConfigEntry, type Pairing, type WebState } from "./api";
import { MAX_PORT, MIN_PORT, portOf } from "./checks";
import { loadInventory, refreshAll } from "./data";
import { devicesSection, loadDevices } from "./devices";
import { formatEnvironmentLines, invalidLinesText, parseEnvironmentLines } from "./environment-lines";
import { environmentName } from "./environment-text";
import { chosenEnvironment } from "./environments";
import { setLang, systemLang, t, tf, type Lang } from "./i18n";
import { openMenu, openSheet } from "./overlay";
import { rememberLanguage } from "./page-language";
import { update } from "./render";
import { LOCAL } from "./scope";
import { vfoxConfig } from "./sdk-options";
import { sessionEnded } from "./session";
import { state } from "./state";
import { groupHeader, icon, pageHeader, spinner } from "./ui";

/** The settings of the application that the page edits, as the computer has them, and the draft of the port that is typed into. */
interface Fields {
  vfoxExecutable: string;
  environment: string;
  language: string;
  /** The port as it is typed, until it is set. */
  port: string | null;
  /** Why the port that was typed is not set, until it is edited again: the computer refused it, or it is none. */
  portProblem: string;
}

const fields: Fields = { vfoxExecutable: "", environment: "", language: "system", port: null, portProblem: "" };

/**
 * What was typed into a field of the application and not saved yet, which the field shows in the place of what the computer
 * has: null where nothing was typed. What the page reads never overwrites it, whatever has the page read again: Save beside
 * another field, a language that was chosen, a task of another client that ended. Each environment has its own, which another
 * one neither shows nor loses.
 */
interface Draft {
  vfoxExecutable: string | null;
  environment: string | null;
  /** The lines of the variables that are not KEY=VALUE, which is why they were not saved; none where they were. */
  invalidLines: number[];
}

const drafts = new Map<string, Draft>();

function draftOf(environment: string): Draft {
  let draft = drafts.get(environment);
  if (!draft) drafts.set(environment, (draft = { vfoxExecutable: null, environment: null, invalidLines: [] }));
  return draft;
}
// Whether the settings are to be read again, for a change of them or of the environment.
let stale = true;

/** Has the page read the settings again, once it shows them. */
export function settingsChanged(): void {
  stale = true;
}

/** Forgets the settings of an environment that is shown no longer. */
export function forgetSettings(): void {
  fields.vfoxExecutable = "";
  fields.environment = "";
  stale = true;
}

async function loadSettings(): Promise<void> {
  // The executable and the variables of another environment than the computer are its own.
  const environment = state.environment;
  try {
    const settings = (await api("/api/settings")) as { vfoxExecutable?: string; language?: string; extraEnvironment?: Record<string, string> };
    if (environment !== state.environment) return;
    // What the computer has. What was typed is a draft of its own, which this leaves alone.
    fields.vfoxExecutable = settings.vfoxExecutable || "";
    fields.language = settings.language || "system";
    fields.environment = formatEnvironmentLines(settings.extraEnvironment || {});
    update();
  } catch {
    /* the fields keep what they had */
  }
}

export function loadWeb(): void {
  api("/api/web")
    .then((web: WebState) => {
      state.web = web;
      update();
    })
    .catch(() => {
      /* the card keeps what it had */
    });
  // The devices that are paired change with the connections, and the computer says so by the same event.
  void loadDevices();
}

/** Reads what the page of the settings shows and is out of date. */
export function reconcileSettings(): void {
  if (!stale) return;
  stale = false;
  void loadSettings();
  loadWeb();
}

/** Changes the settings of the application; whether the computer took the change, which has the page read them again. */
async function save(body: Record<string, unknown>): Promise<boolean> {
  let saved = true;
  try {
    await api("/api/settings", { method: "PUT", body: JSON.stringify(body) });
  } catch (error) {
    showError(messageOf(error));
    saved = false;
  }
  stale = true;
  void refreshAll();
  return saved;
}

/** Saves the executable of vfox, and nothing else: the draft of another field is none of this button's. */
async function saveExecutable(): Promise<void> {
  const environment = state.environment;
  const draft = draftOf(environment);
  const typed = (draft.vfoxExecutable ?? fields.vfoxExecutable).trim();
  if (!(await save({ vfoxExecutable: typed }))) return;
  draft.vfoxExecutable = null;
  // The field shows what the computer has now, before the page has read it again.
  if (environment === state.environment) fields.vfoxExecutable = typed;
}

/**
 * Saves the variables, which the lines say as the desktop reads them. Saving replaces every variable, so a line that is not
 * KEY=VALUE is named and nothing is saved while there is one: dropping it would delete its variable.
 */
async function saveEnvironment(): Promise<void> {
  const environment = state.environment;
  const draft = draftOf(environment);
  const parsed = parseEnvironmentLines(draft.environment ?? fields.environment);
  draft.invalidLines = parsed.invalidLines;
  if (parsed.invalidLines.length) {
    update();
    return;
  }
  if (!(await save({ extraEnvironment: parsed.variables }))) return;
  draft.environment = null;
  if (environment === state.environment) fields.environment = formatEnvironmentLines(parsed.variables);
}

// ---- connections ----

interface WebRow {
  icon: string;
  title: string;
  control: unknown;
  help?: string;
  /** Why what the control holds is not set, which takes the place of the help. */
  problem?: string;
}

// A row of a segmented list of the settings: an icon of its own, its title, what the control cannot say, and the control,
// which goes under them where there is no room beside them.
function webRow(row: WebRow) {
  return html`<div class="item setting">
    <span class="icon-tile">${icon(row.icon)}</span>
    <span class="grow"><b>${row.title}</b>${row.problem
      ? html`<span class="bad t-label" role="alert">${row.problem}</span>`
      : row.help
        ? html`<span class="muted t-label">${row.help}</span>`
        : nothing}</span>
    ${row.control}
  </div>`;
}

const webSwitch = (id: string, on: boolean, title: string, toggle: () => void) =>
  html`<button type="button" class="switch" role="switch" id=${id} aria-checked=${on} aria-label=${title} @click=${toggle}></button>`;

/** Changes how other devices connect; what the computer refused with, in its words, or null where it took the change. */
export async function changeWeb(change: Record<string, unknown>): Promise<string | null> {
  try {
    state.web = (await api("/api/web", { method: "PUT", body: JSON.stringify(change) })) as WebState;
  } catch (error) {
    return messageOf(error);
  }
  update();
  return null;
}

/** Changes how other devices connect, and says in a message what the computer refused with. */
export async function putWeb(change: Record<string, unknown>): Promise<void> {
  const refusal = await changeWeb(change);
  if (refusal === null) return;
  showError(refusal);
  update();
}

// Turning other devices off, and moving them to another port, end every session of the computer, this browser's too: the
// computer answers first and ends them a moment later. Both ask first, and say that this browser and every paired device pair
// again; once the computer has changed, the page says that it lost its connection, where it pairs again, instead of reconnecting.
async function toggleRemote(web: WebState): Promise<void> {
  if (web.remote) {
    if (!(await confirmDlg(t("webRemoteOffTitle"), t("webRemoteOffBody"), t("webRemoteOffOk"), true))) return;
    const refusal = await changeWeb({ remote: false });
    if (refusal !== null) {
      showError(refusal);
      return;
    }
    state.pairing = null;
    sessionEnded(t("webRemoteOffDone"));
    return;
  }
  if (!(await confirmDlg(t("webRemoteTitle"), t("webRemoteBody"), t("webRemoteOk"), false))) return;
  state.pairing = null;
  await putWeb({ remote: true });
}

/** Moves other devices to another port, once that is confirmed. A port that the computer cannot listen on is refused and saved nowhere: the settings say why. */
async function changePort(port: number): Promise<void> {
  if (!(await confirmDlg(tf("webPortTitle", { port }), t("webPortBody"), t("webPortOk"), true))) {
    update();
    return;
  }
  const refusal = await changeWeb({ port });
  if (refusal !== null) {
    fields.portProblem = refusal;
    update();
    return;
  }
  sessionEnded(tf("webPortChanged", { port }));
}

async function quit(): Promise<void> {
  if (!(await confirmDlg(t("webQuitTitle"), t("webQuitBody"), t("webQuitBtn"), true))) return;
  try {
    await api("/api/quit", { method: "POST" });
    snack(t("webQuitting"));
  } catch (error) {
    showError(messageOf(error));
  }
}

function webRows(web: WebState) {
  const port = html`<input id="webPort" type="number" min="1024" max="65535" .value=${live(fields.port ?? String(web.port))} aria-label=${t("webPort")}
    @input=${(event: Event) => {
      fields.port = (event.target as HTMLInputElement).value;
      fields.portProblem = "";
      update();
    }}
    @change=${(event: Event) => {
      // The field shows the port that is set again, whatever comes of this, until it is edited.
      fields.port = null;
      fields.portProblem = "";
      const chosen = portOf((event.target as HTMLInputElement).value);
      if (chosen === null) {
        // What the computer would answer, said before it is asked.
        fields.portProblem = tf("refusalInvalidPort", { min: MIN_PORT, max: MAX_PORT });
        update();
        return;
      }
      if (chosen === web.port) {
        update();
        return;
      }
      return changePort(chosen);
    }}>`;
  const pair = html`<button type="button" class="btn tonal" id="webPair" @click=${() => showPairing()}>${t("pairShowCode")}</button>`;
  return html`${webRow({
      icon: "devices",
      title: t("webRemote"),
      control: webSwitch("webRemote", web.remote, t("webRemote"), () => toggleRemote(web)),
    })}
    ${web.remote
      ? html`${webRow({ icon: "tune", title: t("webPort"), control: port, help: t("webPortHelp"), problem: fields.portProblem })}
          ${web.error
            ? html`<div class="item"><span class="grow bad t-label">${webError(web.error)}</span></div>`
            : web.listening
              ? webRow({ icon: "hub", title: t("webPairBtn"), control: pair })
              : nothing}`
      : nothing}
    ${webRow({
      icon: "eco",
      title: t("webLight"),
      control: webSwitch("webLight", web.lightweight, t("webLight"), () => putWeb({ lightweight: !web.lightweight })),
      help: t("webLightHelp"),
    })}
    ${webRow({
      icon: "power",
      title: t("webQuit"),
      // A tonal button, as on the desktop and the phone: the confirmation that it asks is the one in the colour of errors.
      control: html`<button type="button" class="btn tonal" id="webQuit" @click=${quit}>${t("webQuitBtn")}</button>`,
    })}`;
}

// Why other devices cannot connect.
const webError = (error: string) => t("webError").replace("{error}", () => error);

// Makes a link that pairs a device, with its code, for an address of the computer, the likeliest one for "". Whether the
// computer made one.
async function newPairing(host: string): Promise<boolean> {
  try {
    const web = state.web;
    const pairing = (await api("/api/web/pairing", { method: "POST", body: JSON.stringify({ host }) })) as Pairing;
    pairing.host = host || (web && (web.publicAddress || web.addresses[0])) || "";
    state.pairing = pairing;
  } catch (error) {
    showError(messageOf(error));
    return false;
  }
  update();
  return true;
}

/** Shows the code that pairs a phone in a sheet, with its link and the fingerprint of the certificate. */
export async function showPairing(): Promise<void> {
  state.pairing = null;
  if (!(await newPairing(""))) return;
  openSheet({
    title: () => t("webPairBtn"),
    icon: "devices",
    onClose: () => {
      state.pairing = null;
    },
    body: pairingView,
  });
}

/** The code that pairs a phone, as an image: an SVG in a data address, which runs nothing. */
export function codeAddress(svg: string): string {
  return "data:image/svg+xml;charset=utf-8," + encodeURIComponent(svg);
}

// A fingerprint as a certificate has it, which breaks after its colons where it does not fit a line.
const fingerprintText = (fingerprint: string) =>
  fingerprint.split(":").map((byte, index, all) => (index < all.length - 1 ? html`${byte}:<wbr>` : byte));

function pairingView(close: () => void) {
  const pairing = state.pairing;
  const web = state.web;
  const closeButton = html`<button type="button" class="btn text" id="pairClose" data-autofocus @click=${close}>${t("close")}</button>`;
  if (!pairing || !web?.listening) {
    // Such as when another device turns the other devices off while the sheet is open.
    return html`<p class="t-body bad">${web?.error ? webError(web.error) : t("failed")}</p>
      <div class="actions">${closeButton}</div>`;
  }
  // The addresses a phone may reach, the public one first: the same link with
  // another address, and the same code.
  const choices: { value: string; label: string }[] = [];
  if (web.publicAddress) choices.push({ value: web.publicAddress, label: web.publicAddress.replace(/^https?:\/\//, "") });
  web.addresses.forEach((a) => choices.push({ value: a, label: a }));
  return html`<div class="pairing" id="pairBox">
    <div class="qr"><img src=${codeAddress(pairing.svg)} alt=${t("pairScan")}></div>
    <p class="muted t-body">${t("pairScan")}</p>
    ${choices.length > 1
      ? html`<div class="seg" id="pairHosts" role="group" aria-label=${t("address")}>${repeat(
          choices,
          (c) => c.value,
          (c) => html`<button type="button" data-host=${c.value} aria-pressed=${c.value === pairing.host} @click=${() => newPairing(c.value)}>${c.label}</button>`,
        )}</div>`
      : nothing}
    <div class="pairtext"><code id="pairLink">${pairing.url}</code></div>
    <div class="pairtext">
      <span class="muted t-label">${t("webFingerprint")}</span>
      <code id="pairFingerprint">${fingerprintText(web.fingerprint)}</code>
    </div>
    <div class="actions">
      <button type="button" class="btn text" id="pairNew" @click=${() => newPairing(pairing.host)}>${t("pairNewCode")}</button>
      <button type="button" class="btn text" id="pairCopy" @click=${() => copyText(pairing.url)}>${t("webCopyLink")}</button>
      ${closeButton}
    </div>
  </div>`;
}

// ---- the application ----

/** Shows the page in the language that the person chose, which the pages of the gateway are in from now on, too. */
export function setPageLang(mode: string): void {
  state.langMode = mode;
  setLang(mode === "system" ? systemLang() : (mode as Lang));
  rememberLanguage(mode);
}

function applicationLanguage(language: string): void {
  fields.language = language;
  update();
  void api("/api/settings", { method: "PUT", body: JSON.stringify({ language }) })
    .catch((error: unknown) => showError(messageOf(error)))
    .finally(() => {
      stale = true;
      update();
    });
}

function segment(id: string, label: string, choices: [string, string][], chosen: string, choose: (value: string) => void) {
  return html`<div class="seg" id=${id} role="group" aria-labelledby=${label}>${choices.map(
    ([value, text]) => html`<button type="button" data-l=${value} aria-pressed=${chosen === value} @click=${() => choose(value)}>${text}</button>`,
  )}</div>`;
}

// ---- the configuration of vfox ----

// Sets a key of the configuration of vfox, or takes it back to its default where the value is empty, as the desktop does, and
// reads the configuration again.
async function storeConfig(key: string, value: string): Promise<void> {
  if (value) await api("/api/config", { method: "PUT", body: JSON.stringify({ key, value }) });
  else await api("/api/config?key=" + encodeURIComponent(key), { method: "DELETE" });
  await loadInventory();
}

/** The dialog that edits a key of the configuration of vfox, which stays open with what the computer says where it refuses the value. */
export function openConfigEditor(entry: ConfigEntry): void {
  let value = entry.Value;
  let problem = "";
  let saving = false;
  openSheet({
    title: () => entry.Key,
    icon: "tune",
    body: (close) => {
      const submit = async (event: Event) => {
        event.preventDefault();
        if (saving) return;
        saving = true;
        try {
          await storeConfig(entry.Key, value.trim());
          close();
        } catch (error) {
          problem = messageOf(error);
        }
        saving = false;
        update();
      };
      return html`<form @submit=${submit} novalidate>
        <div class="field">
          <label for="configValue">${t("variableValue")}</label>
          <input id="configValue" class="mono" data-autofocus autocomplete="off" autocapitalize="off" spellcheck="false"
            placeholder=${t("unset")} aria-describedby="configProblem" .value=${live(value)}
            @input=${(event: Event) => {
              value = (event.target as HTMLInputElement).value;
              problem = "";
              update();
            }}>
          <div class="t-label bad" id="configProblem" role="status">${problem}</div>
        </div>
        <div class="actions">
          <button type="button" class="btn text" id="configCancel" @click=${close}>${t("cancel")}</button>
          <button type="submit" class="btn primary" id="configSave">${t("save")}</button>
        </div>
      </form>`;
    },
  });
}

function configList() {
  const section = state.inventory?.config;
  if (!section || (section.loading && !section.value && !section.error)) return spinner();
  if (section.error && !section.value?.length) return html`<p class="bad">${section.error}</p>`;
  return repeat(
    section.value ?? [],
    (c) => c.Key,
    (c) => html`<div class="item" data-config=${c.Key}>
      <span class="grow"><code>${c.Key}</code><span class="muted t-label">${c.Value || t("empty")}</span>${c.List
        ? html`<span class="muted t-label">${t("configListReadOnly")}</span>`
        : nothing}</span>
      <button type="button" class="iconbtn sm" data-more=${c.Key} aria-haspopup="menu" aria-expanded="false" aria-label=${t("actions") + ": " + c.Key} title=${t("actions")}
        @click=${(event: Event) =>
          openMenu(
            event.currentTarget as Element,
            [
              // vfox cannot set a list with `vfox config`: it is reset only.
              ...(c.List ? [] : [{ icon: "tune", label: t("edit"), onclick: () => openConfigEditor(c) }]),
              { icon: "history", label: t("reset"), danger: true, onclick: () => void vfoxConfig(c.Key, null) },
            ],
            { alignEnd: true },
          )}>${icon("more-vert", "sm")}</button>
    </div>`,
  );
}

export function settingsPage() {
  // The labels of the settings that are of the environment name it, when it is not the computer.
  const of = state.environment === LOCAL ? "" : " · " + environmentName(chosenEnvironment());
  const draft = draftOf(state.environment);
  return html`${pageHeader({ title: t("settings") })}
    <section class="group" id="webCard">
      ${groupHeader(t("webH"), undefined, "h-web")}
      <div class="list" id="webList">${state.web ? webRows(state.web) : spinner()}</div>
    </section>
    ${devicesSection()}
    <section class="group">
      ${groupHeader(t("app"), undefined, "h-gui")}
      <div class="list" id="appList">
        <div class="item setting tall">
          <span class="icon-tile">${icon("terminal")}</span>
          <span class="grow">
            <b><label id="l-vfox" for="setVfox">${t("vfoxExecutable") + of}</label></b>
            <span class="fieldline">
              <input id="setVfox" class="mono" .value=${live(draft.vfoxExecutable ?? fields.vfoxExecutable)}
                @input=${(event: Event) => (draft.vfoxExecutable = (event.target as HTMLInputElement).value)}>
              <button type="button" id="saveVfox" class="btn tonal" @click=${saveExecutable}>${t("save")}</button>
            </span>
          </span>
        </div>
        <div class="item setting">
          <span class="icon-tile">${icon("translate")}</span>
          <div class="grow stack">
            <b id="l-lang">${t("applicationLanguage")}</b>
            ${segment("langSeg", "l-lang", [["system", t("langSystem")], ["english", "English"], ["simplifiedChinese", "简体中文"]], fields.language, applicationLanguage)}
          </div>
        </div>
        <div class="item setting">
          <span class="icon-tile">${icon("language")}</span>
          <div class="grow stack">
            <b id="l-pageLang">${t("pageLang")}</b>
            ${segment("pageLangSeg", "l-pageLang", [["system", t("langSystem")], ["en", "English"], ["zh", "简体中文"]], state.langMode, (value) => {
              setPageLang(value);
              update();
              void refreshAll();
            })}
          </div>
        </div>
        <div class="item setting tall">
          <span class="icon-tile">${icon("data-object")}</span>
          <span class="grow">
            <b><label id="l-env" for="setEnv">${t("extraEnv") + of}</label></b>
            <textarea id="setEnv" rows="3" placeholder="KEY=value" aria-invalid=${draft.invalidLines.length ? "true" : "false"}
              aria-describedby=${ifDefined(draft.invalidLines.length ? "envProblem" : undefined)} .value=${live(draft.environment ?? fields.environment)}
              @input=${(event: Event) => {
                draft.environment = (event.target as HTMLTextAreaElement).value;
                draft.invalidLines = [];
                update();
              }}></textarea>
            ${draft.invalidLines.length
              ? html`<span class="t-label bad" id="envProblem" role="alert">${invalidLinesText(draft.invalidLines)}</span>`
              : nothing}
            <button type="button" id="saveEnv" class="btn tonal" @click=${saveEnvironment}>${t("save")}</button>
          </span>
        </div>
      </div>
    </section>
    <section class="group">
      ${groupHeader(t("config"), undefined, "h-config")}
      <div class="list" id="configList">${configList()}</div>
    </section>`;
}
