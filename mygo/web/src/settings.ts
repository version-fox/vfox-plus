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
import { live } from "lit-html/directives/live.js";
import { repeat } from "lit-html/directives/repeat.js";
import { api, confirmDlg, copyText, messageOf, showError, snack, type ConfigEntry, type Pairing, type WebState } from "./api";
import { MAX_PORT, MIN_PORT, portOf } from "./checks";
import { loadInventory, refreshAll } from "./data";
import { environmentName } from "./environment-text";
import { chosenEnvironment } from "./environments";
import { setLang, systemLang, t, tf, type Lang } from "./i18n";
import { openMenu, openSheet } from "./overlay";
import { update } from "./render";
import { LOCAL } from "./scope";
import { vfoxConfig } from "./sdk-options";
import { state } from "./state";
import { groupHeader, icon, pageHeader, spinner } from "./ui";

/** The settings of the application that the page edits, and the drafts of the fields that are typed into. */
interface Fields {
  vfoxExecutable: string;
  environment: string;
  language: string;
  /** The port as it is typed, until it is set. */
  port: string | null;
}

const fields: Fields = { vfoxExecutable: "", environment: "", language: "system", port: null };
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
    // A field that is being typed into keeps what it has.
    const focused = document.activeElement?.id;
    if (focused !== "setVfox") fields.vfoxExecutable = settings.vfoxExecutable || "";
    fields.language = settings.language || "system";
    if (focused !== "setEnv") {
      fields.environment = Object.entries(settings.extraEnvironment || {})
        .map(([k, v]) => k + "=" + v)
        .join("\n");
    }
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
}

/** Reads what the page of the settings shows and is out of date. */
export function reconcileSettings(): void {
  if (!stale) return;
  stale = false;
  void loadSettings();
  loadWeb();
}

async function save(body: Record<string, unknown>): Promise<void> {
  try {
    await api("/api/settings", { method: "PUT", body: JSON.stringify(body) });
  } catch (error) {
    showError(messageOf(error));
  }
  stale = true;
  void refreshAll();
}

/** The lines `KEY=value` of the field of the variables. */
export function parseEnvironment(text: string): Record<string, string> {
  const variables: Record<string, string> = {};
  for (const line of text.split("\n")) {
    const i = line.indexOf("=");
    if (i > 0) variables[line.slice(0, i).trim()] = line.slice(i + 1);
  }
  return variables;
}

// ---- connections ----

interface WebRow {
  icon: string;
  title: string;
  control: unknown;
  help?: string;
}

// A row of a segmented list of the settings: an icon of its own, its title, what the control cannot say, and the control,
// which goes under them where there is no room beside them.
function webRow(row: WebRow) {
  return html`<div class="item setting">
    <span class="icon-tile">${icon(row.icon)}</span>
    <span class="grow"><b>${row.title}</b>${row.help ? html`<span class="muted t-label">${row.help}</span>` : nothing}</span>
    ${row.control}
  </div>`;
}

const webSwitch = (id: string, on: boolean, title: string, toggle: () => void) =>
  html`<button type="button" class="switch" role="switch" id=${id} aria-checked=${on} aria-label=${title} @click=${toggle}></button>`;

export async function putWeb(change: Record<string, unknown>): Promise<void> {
  try {
    state.web = (await api("/api/web", { method: "PUT", body: JSON.stringify(change) })) as WebState;
  } catch (error) {
    showError(messageOf(error));
  }
  update();
}

async function toggleRemote(web: WebState): Promise<void> {
  if (!web.remote && !(await confirmDlg(t("webRemoteTitle"), t("webRemoteBody"), t("webRemoteOk"), false))) return;
  state.pairing = null;
  await putWeb({ remote: !web.remote });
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
    @input=${(event: Event) => (fields.port = (event.target as HTMLInputElement).value)}
    @change=${(event: Event) => {
      fields.port = null;
      const chosen = portOf((event.target as HTMLInputElement).value);
      if (chosen === null) {
        // What the computer would answer, said before it is asked, and the field shows the port that is set.
        showError(tf("refusalInvalidPort", { min: MIN_PORT, max: MAX_PORT }));
        update();
        return;
      }
      void putWeb({ port: chosen });
    }}>`;
  const pair = html`<button type="button" class="btn tonal" id="webPair" @click=${() => showPairing()}>${t("pairShowCode")}</button>`;
  return html`${webRow({
      icon: "devices",
      title: t("webRemote"),
      control: webSwitch("webRemote", web.remote, t("webRemote"), () => toggleRemote(web)),
    })}
    ${web.remote
      ? html`${webRow({ icon: "tune", title: t("webPort"), control: port, help: t("webPortHelp") })}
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
      control: html`<button type="button" class="btn danger" id="webQuit" @click=${quit}>${t("webQuitBtn")}</button>`,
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

export function setPageLang(mode: string): void {
  state.langMode = mode;
  setLang(mode === "system" ? systemLang() : (mode as Lang));
  try {
    localStorage.setItem("vfox-plus-lang", mode);
  } catch {
    /* private mode */
  }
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
  return html`${pageHeader({ title: t("settings") })}
    <section class="group" id="webCard">
      ${groupHeader(t("webH"), undefined, "h-web")}
      <div class="list" id="webList">${state.web ? webRows(state.web) : spinner()}</div>
    </section>
    <section class="group">
      ${groupHeader(t("app"), undefined, "h-gui")}
      <div class="list" id="appList">
        <div class="item setting tall">
          <span class="icon-tile">${icon("terminal")}</span>
          <span class="grow">
            <b><label id="l-vfox" for="setVfox">${t("vfoxExecutable") + of}</label></b>
            <span class="fieldline">
              <input id="setVfox" class="mono" .value=${live(fields.vfoxExecutable)} @input=${(event: Event) => (fields.vfoxExecutable = (event.target as HTMLInputElement).value)}>
              <button type="button" id="saveVfox" class="btn tonal" @click=${() => save({ vfoxExecutable: fields.vfoxExecutable.trim() })}>${t("save")}</button>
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
            <textarea id="setEnv" rows="3" placeholder="KEY=value" .value=${live(fields.environment)}
              @input=${(event: Event) => (fields.environment = (event.target as HTMLTextAreaElement).value)}></textarea>
            <button type="button" id="saveEnv" class="btn tonal" @click=${() => save({ extraEnvironment: parseEnvironment(fields.environment) })}>${t("save")}</button>
          </span>
        </div>
      </div>
    </section>
    <section class="group">
      ${groupHeader(t("config"), undefined, "h-config")}
      <div class="list" id="configList">${configList()}</div>
    </section>`;
}
