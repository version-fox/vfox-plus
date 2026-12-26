# Other devices and the lightweight mode

> [简体中文](../../zh-CN/user/remote.md)

vfox-plus is a desktop application, and it has no command line: you start it like any
other application, and what else it does is a matter of its settings. This page is about
three of them, in *Settings → Other devices*: whether other devices may connect, the
lightweight mode, and how they reach vfox-plus.

vfox-plus shows no web interface on this computer. Other devices see it through the
[gateway](gateway.md), a Docker image that serves the interface to the browsers that pair
with it, and a phone uses the [phone app](android.md).

## Other devices

Turn on *Other devices* and confirm. A gateway or a phone can then pair with vfox-plus.
It is off by default: it opens vfox-plus to the network, so allow it only in a network
that you trust.

A device that is paired can do more than look: whoever pairs one can run programs on this
computer, as you. They can add a plugin, which is a program that vfox runs, from any address;
and a browser that is paired with the [gateway](gateway.md) can have the gateway connect to any
address that it reaches. The question that comes first says so. Pair a device only for someone
whom you would let use this computer as yourself, and revoke one that you lose (see
[Paired devices](#paired-devices)).

What vfox-plus starts as vfox, and the environment variables that it starts it with, are changed
only here, in the settings of this computer: a paired device shows them, with *Change this on the
computer*, and vfox-plus refuses a change of them from one. Asking you here first would only ask
you to allow what you can do yourself, and would be one click to pass. A paired device still sets
the options of a plugin, such as the mirror that it downloads from, which take only the variables
that the plugin reads, each checked; and it still adds plugins, which is what it is for: a plugin
is a program that vfox runs however it is added.

| The question that comes first | What the settings show once it is allowed |
| --- | --- |
| ![The question that asks whether other devices may connect](https://iili.io/mFpbhvbB.png) | ![The settings with other devices allowed: the port, the code that pairs a phone and the certificate](https://iili.io/K4DeiViV.png) |

- vfox-plus listens on the **port** that the settings show, 8369 unless you change it. The
  firewall of this computer has to allow it. A port that another program has is refused, with the
  reason, before anything is changed: vfox-plus keeps the port that it had, and the devices stay
  connected. Moving to another port ends the connections of the paired devices, which then have to
  pair again, so vfox-plus asks first while devices are paired. Where the port that is set cannot be
  listened on, the settings say why, and vfox-plus tries again when the settings are saved, with the
  same port too, once the other program has let it go.
- Beyond your own network, vfox-plus is only reachable where something else publishes it: a
  reverse proxy, a tunnel, or the [gateway](gateway.md). Put that address — such as
  `https://vfox.example.com` — in **Public address** and the pairing links and the code use
  it instead of the address of this computer, so a phone that is not at home can pair.
  Without it the links name the address of this computer on the network, which only a phone
  on the same network reaches.
- Other devices connect over **HTTPS**. Without a certificate of your own, vfox-plus makes
  one for itself and signs it itself, and the settings show its SHA-256 fingerprint: compare
  it with the one that the browser, the gateway or the phone app shows before you trust it.
  To use your own, choose *Certificate → Browse…*, then the certificate and its private key
  (PEM files). A pair that vfox-plus cannot serve with, such as a file that is no certificate or a key
  that is not the one of the certificate, is refused, with the reason, and the certificate that it had
  stays. Changing the certificate ends the connections of the paired devices, as moving the port does,
  and asks first in the same way.
- *Pair a phone* shows the **QR code** of a pairing link. Read it with the
  [phone app](android.md) (a photo of the code, or a picture of it), or paste the link into
  the [phone app](android.md) or the [gateway](gateway.md). The link is shown under the
  code, and *Copy link* copies it; the fingerprint of the certificate, for whoever wants to
  check it, is in the *Certificate* row of the settings. A computer that is on more than one
  network, or that has a public address, offers each address under the code: choose the one
  that the phone reaches. The link works once and expires after five minutes. Opening it in a
  browser pairs nothing: the browser shows a page that says what the link is and where to paste
  it, and the link still works in the phone app or the gateway, as it does after a preview of it
  in a messenger or a mail.
- A paired device keeps its session for 24 hours. The gateway renews its own by itself, and the
  [phone app](android.md) renews its own each time it starts or comes back to the foreground and every
  six hours while it stays open, so they stay paired for as long as they can reach vfox-plus, and a
  phone that you open once a day never has to pair again. Turning *Other devices* off, changing the
  port or the certificate, or closing vfox-plus ends the sessions sooner, those of all the devices
  at once, and they have to pair again. You can also end the access of one device (see
  [Paired devices](#paired-devices)).

| The code and the link of *Pair a phone*, on the computer | The same code, in the settings of the interface that the gateway shows |
| --- | --- |
| ![The code that pairs a phone, with its link, in the window of vfox-plus](https://iili.io/SgdQfRMt.png) | ![The code that pairs a phone, in the settings of the interface](https://iili.io/JNUGgU8f.png) |

The settings of the phone app and of the interface that the gateway shows have the same
switches: from a paired device you can allow
other devices, change the port and turn the lightweight mode on or off, and *Pair a phone*
shows the code there, too, which is how a computer without a window (lightweight mode)
pairs a phone. The interface shows it in a dialog, with the link, *Copy link*, *New code* and
the fingerprint of the certificate.

Turning *Other devices* off, and moving to another port, end the connection of the device that
does it, too, so both ask first and say that this device and every paired device have to pair
again. Once vfox-plus has done it, the interface says that it lost its connection, and *Pair
again* leads to the page of the gateway, where a new link pairs it. A port that another program
has is refused, with the reason, and nothing changes: the device stays paired.

![The connections in the settings of a paired interface, on a phone](https://iili.io/RqUjhagD.png)

### Paired devices

While devices are paired, *Settings → Other devices* lists them under *Paired devices*: a
browser, the gateway or a phone, with where it paired from, when it paired and when it last
asked for something. The list appears once a device has paired, and a device whose session
ended, because nothing renewed it, drops off it.

To end the access of one device, choose *Revoke* on its row and confirm. Its session ends at
once, and so do the sessions of the devices that it invited: a phone that you paired through the
gateway, say, is revoked with the gateway. The links that they made and nobody used stop
working, too. A device that was revoked can pair again with a new link.

The interface of the gateway lists them too, and marks the one that it is connected through
(*This connection*). Revoking that one, or a device that invited it, ends the connection of the
interface itself: the question says so, and afterwards the interface says that it lost its
connection and where to pair again.

The connection of the interface ends without its asking, too, when the access is revoked on the
computer itself, when vfox-plus is started again, or when the gateway is paired with another
vfox-plus. The interface does not wait for a connection that will not come: it goes to the page
of the gateway, which says what has happened and how to pair again.

## Publishing to the internet

At home, other devices reach vfox-plus at the address of this computer on the network,
which is enough for a phone on the same Wi-Fi. From anywhere else it needs an address on
the internet, and vfox-plus does not run a relay of its own: the address comes from
something that publishes it.

- **A tunnel of your own.** Put the address that a reverse proxy, a tunnel or the
  [gateway](gateway.md) publishes in **Public address**; pairing links and the code use it.
- **The built-in switch.** *Public tunnel* publishes vfox-plus through a free
  [Cloudflare quick tunnel](https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/do-more-with-tunnels/trycloudflare/):
  no account, no configuration, one switch. When the program is not installed yet, turning
  it on downloads it (about 50 MB) from Cloudflare's GitHub release and checks its SHA-256.
  The address is random, such as
  `https://one-two-three.trycloudflare.com`, and changes at every start. It ends when you
  turn the switch off or quit vfox+, and when the tunnel program stops by itself: the switch
  then shows that the tunnel stopped and why, and the address is gone. It ends with vfox+ when
  vfox+ does not end cleanly, too, because it is killed or crashes: on Linux and on Windows the
  system ends the tunnel program with it. macOS, which vfox+ is not released for, has no such
  way: a vfox+ that is killed or crashes there leaves the tunnel program running, and its address
  published, until you end `cloudflared` yourself; ending vfox+ in the ordinary ways ends it.

The tunnel carries the traffic of the gateways, phones and other devices that connect
through it past Cloudflare; quick tunnels are meant for short-lived use, without a promise
of uptime. What protects vfox-plus is the pairing: a device still needs a one-time link, a
session lasts 24 hours unless it is renewed, and you can revoke a device at any time.

## Lightweight mode

Closing the window quits vfox-plus, and the connections of other devices with it. Turn on
*Lightweight mode* (it works without other devices, too: it only keeps the tasks going, and its switch and its icon in the tray
do not wait for *Other devices*) and closing the window leaves vfox-plus running without it. The gateway and the phones that use it stay connected, and
the tasks that run go on.

- **Bring the window back** from the icon that vfox-plus puts in the tray while it has no
  window: choose *Open vfox+* in its menu. Starting vfox-plus again, from the launcher as
  always, does the same, and works without a tray: no second vfox-plus starts, the one that
  runs opens its window and the new one ends.
- **End it for good** with *Quit vfox+*, which the menu of the icon has, and which the
  settings show while the lightweight mode is on (*Settings → Other devices → Quit vfox+*).
  Quitting cancels the tasks that run. Ending the process from the system quits it, too.

Closing the window frees what the window held, but vfox-plus stays a desktop application:
it keeps the toolkit of its window loaded, so it uses a few MB less, not a few tens.

### The tray icon

The icon shows only while there is no window, and goes when the window opens, so a
vfox-plus with a window has none. It is for the two desktops that vfox-plus is made and
tested for:

- **Windows 11.** In the notification area, with the other icons of the taskbar. Click it to
  bring the window back, or right-click it for the menu.
- **GNOME**, the desktop of Ubuntu. In the panel at the top, which shows such icons through
  its AppIndicator extension: Ubuntu has it on, and other distributions have it as the package
  `gnome-shell-extension-appindicator`. Click the icon for the menu.

Other desktops are not supported. KDE Plasma and the desktops whose tray is of the old kind get
no icon that vfox-plus promises: use GNOME. Where there is no icon, nothing else changes:
vfox-plus runs without its window as before, and you bring the window back by starting
vfox-plus again.

## The web interface

The interface that the [gateway](gateway.md) shows to a paired browser has the screens of the desktop application, with these
in its settings, from the top:

- **Appearance**: **Theme** (**System**, **Light**, **Dark**) and **Animation** (**System**, **Full**, **Reduced**). They
  change this browser only.
- **Backup**: **Export settings** (**Export**) saves the settings of the computer as `vfox-plus-settings.json` through the
  browser, and **Import settings** (**Import**) reads such a file, lists the changes in **Import these changes?** and applies
  them with **Apply**, with **Undo** afterwards. What the file holds, and what it leaves out, is as on the
  [desktop](using.md#settings), but an import from a browser changes only what a browser may change: the **Editor command** (the
  computer runs it on **Open in editor**), the extra environment variables (every task of vfox runs with them) and the list of
  projects stay as they are, and a group takes only projects that the computer lists already. **Import these changes?** lists
  only what the import would do. The settings are the computer's, whichever environment is shown.
- **About**: the version that the computer runs, with *Up to date* or *Update … available*, which opens **What's new in …** (the notes
  of the release as plain text, with **Open releases**; downloading the update is done on the computer), the license, **Source code**, **vfox documentation** and **Open-source licenses**, which opens the license
  file on GitHub in a tab of its own; the list of every library is in the desktop application and the phone app.
- **Groups** are on the page of the projects: **New group** while there is none, then the list under the projects, with the
  dialog, the menu entries and the **Undo** of [the desktop](using.md#groups).

It has the [plan](using.md#plan), but no editor and no **Open terminal here**; it has **Copy vfox exec command** and the line that says which
program on the `PATH` runs instead of a version.
