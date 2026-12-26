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

// The devices that are paired with the computer, in the settings: what each is, when it paired and was seen last, from where
// and who invited it, with a button that revokes it, as the settings of the desktop have (docs/en/dev/ui-spec.md, "Settings").
// The computer lists them (GET /api/devices) and revokes one with the devices that it invited (DELETE /api/devices/<id>).

import { html, nothing } from "lit-html";
import { api, ApiError, confirmDlg, messageOf, showError, type Device } from "./api";
import { t, tf, type Key } from "./i18n";
import { update } from "./render";
import { RowMemory } from "./row-memory";
import { foldingList, rowClock } from "./rows";
import { sessionEnded } from "./session";
import { state } from "./state";
import { avatar, groupHeader, named, tag } from "./ui";

const KINDS: Record<string, Key> = { browser: "webDeviceBrowser", gateway: "webDeviceGateway", phone: "webDevicePhone" };

/** What a paired device is called: its kind, and what else it says of itself, such as `Browser · Firefox · Windows`. */
export function deviceName(device: Device): string {
  const kind = t(KINDS[device.kind] ?? "webDeviceOther");
  return device.name ? kind + " · " + device.name : kind;
}

const two = (n: number) => String(n).padStart(2, "0");

/** A time of the list as it is written there, in the time of this browser and the same way in every language: 2026-12-01 09:00. */
export function deviceTime(utc: string): string {
  const time = new Date(utc);
  if (Number.isNaN(time.getTime())) return utc;
  return `${time.getFullYear()}-${two(time.getMonth() + 1)}-${two(time.getDate())} ${two(time.getHours())}:${two(time.getMinutes())}`;
}

/** What the rows say under the name of a device: when it paired and was seen last, from where, and which device invited it. */
export function deviceLines(device: Device, devices: Device[]): string[] {
  const lines = [tf("webDeviceSeen", { paired: deviceTime(device.pairedAt), seen: deviceTime(device.lastSeenAt) })];
  if (device.address) lines.push(tf("webDeviceFrom", { address: device.address }));
  if (device.invitedBy) {
    const inviter = devices.find((other) => other.id === device.invitedBy);
    lines.push(inviter ? tf("webDeviceInvitedBy", { device: deviceName(inviter) }) : t("webDeviceInvitedByGone"));
  }
  return lines;
}

/**
 * Whether revoking a device ends the connection of this page: it is the device that the page is connected through, or one that
 * invited it, directly or through others, since revoking a device revokes those that it invited.
 */
export function endsThisConnection(device: Device, devices: Device[]): boolean {
  const seen = new Set<string>();
  for (let at = devices.find((other) => other.current); at && !seen.has(at.id); at = devices.find((other) => other.id === at?.invitedBy)) {
    if (at.id === device.id) return true;
    seen.add(at.id);
  }
  return false;
}

// Reads the list once at a time, and once more when it was asked for meanwhile.
let reading = false;
let again = false;

async function read(): Promise<void> {
  try {
    const answer = (await api("/api/devices")) as { devices: Device[] | null };
    state.devices = answer.devices ?? [];
    state.devicesError = "";
    state.devicesUnsupported = false;
  } catch (error) {
    // A computer with an older vfox+ has no such route: the settings leave the list out. Else the list that was read stays.
    if (error instanceof ApiError && error.status === 404) state.devicesUnsupported = true;
    else state.devicesError = messageOf(error);
  }
  update();
}

/** Reads the paired devices from the computer. */
export async function loadDevices(): Promise<void> {
  if (reading) {
    again = true;
    return;
  }
  reading = true;
  try {
    do {
      again = false;
      await read();
    } while (again);
  } finally {
    reading = false;
  }
}

/**
 * Revokes a device, once it is confirmed, which says that the devices that it invited lose access with it, and, where the
 * connection of this page is among them, that it does: the page cannot go on then, and says where it pairs again.
 */
export async function revokeDevice(device: Device): Promise<void> {
  const devices = state.devices ?? [];
  const name = deviceName(device);
  const own = endsThisConnection(device, devices);
  // Where the connection of this page is among what is revoked, the confirmation says so: the page cannot go on after it.
  const body = tf(own ? "webDeviceRevokeThisBody" : "webDeviceRevokeBody", { device: name });
  if (!(await confirmDlg(t("webDeviceRevokeTitle"), body, t("webDeviceRevoke"), true))) return;
  let revoked: string[];
  // The stream of the events ends before the answer, where the connection of this page is among what is revoked.
  state.revoking++;
  try {
    const answer = (await api("/api/devices/" + encodeURIComponent(device.id), { method: "DELETE" })) as { revoked?: string[] } | null;
    revoked = answer?.revoked ?? [];
  } catch (error) {
    state.revoking--;
    // The device may be gone already: the list that the page has is out of date.
    showError(messageOf(error));
    await loadDevices();
    return;
  }
  const current = devices.find((other) => other.current);
  const ended = own || (!!current && revoked.includes(current.id));
  // The page notes that its session ended as the revocation stops being on its way, so that nothing asks between the two.
  if (ended) sessionEnded(tf("webDeviceRevoked", { device: name }));
  state.revoking--;
  if (!ended) await loadDevices();
}

// The rows of the list, which fold away as a device is revoked.
const deviceRows = new RowMemory<Device>(rowClock);

function row(device: Device, devices: Device[]) {
  const name = deviceName(device);
  return html`<div class="item device" data-device=${device.id}>
    ${avatar(name)}
    <span class="grow">
      <span class="titleline"><b>${name}</b>${device.current ? tag(t("webDeviceThis")) : nothing}</span>
      ${deviceLines(device, devices).map((line) => html`<span class="muted t-body">${line}</span>`)}
    </span>
    <button type="button" class="btn danger" data-revoke=${device.id} aria-label=${named(t("webDeviceRevoke"), name)} @click=${() => revokeDevice(device)}>${t("webDeviceRevoke")}</button>
  </div>`;
}

/**
 * The group of the settings that lists the paired devices, each with the button that revokes it. It is left out until the
 * computer has said them, where it has no list (an older vfox+) and while none is paired: an empty list would say nothing that
 * the code of the pairing above does not.
 */
export function devicesSection() {
  const devices = state.devices;
  if (state.devicesUnsupported || (!devices?.length && !state.devicesError)) return nothing;
  return html`<section class="group" id="devicesCard">
    ${groupHeader(t("webDevices"), undefined, "h-devices")}
    <div class="list nlist" id="deviceList">
      ${devices?.length
        ? foldingList(deviceRows, devices, (device) => device.id, (device) => row(device, devices))
        : html`<div class="item"><span class="grow bad t-body" role="alert">${state.devicesError}</span>
            <button type="button" class="btn tonal" id="devicesRetry" @click=${() => void loadDevices()}>${t("retry")}</button></div>`}
    </div>
  </section>`;
}
