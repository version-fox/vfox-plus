# The gateway (Docker)

> [简体中文](../../zh-CN/user/gateway.md)

The Docker image is not vfox-plus in a container: it has no vfox, no window and no SDKs of
its own, and it takes no arguments. It is a *gateway*. Like the [phone app](android.md), it
connects to one vfox-plus that runs on a computer (with *Other devices* turned on, see
[Other devices and the lightweight mode](remote.md)), and shows the interface of that vfox-plus
to the browsers that you pair with the gateway. To those browsers it is a server: it serves
the web interface, and it forwards what that interface asks to the vfox-plus. To the
computer it is a client, as the phone app is. Use it to put the interface at
an address of your choice, for example on a container host that your browsers reach and your
phone does not.

There is no published image yet. Build it from the repository, on an amd64 or arm64
computer, and run it with the port mapped:

```sh
docker build -f mygo/Dockerfile -t vfox-plus-gateway mygo
docker run --rm -p 8080:8080 -v vfox-plus-gateway:/home/vfoxplus/.config/vfox-plus-gateway vfox-plus-gateway
```

The volume keeps what the gateway remembers between runs: the vfox-plus it is paired with,
its session there, and the certificate of the gateway itself. Without it, the gateway starts
from nothing each time the container is made.

1. **Pair a browser with the gateway.** The gateway prints (see `docker logs`) the SHA-256
   fingerprint of its certificate, and a one-time link such as
   `https://localhost:8080/auth/connect/…`. Replace `localhost` with the address that reaches
   the container, and `8080` with the port that you mapped it to if that is another (with
   `-p 9443:8080`, `https://<address>:9443/auth/connect/…`): the gateway knows only its port
   inside the container. Open the link in a browser. The gateway serves HTTPS with a certificate
   that it makes for itself, so the browser warns about it: compare the fingerprint that the
   browser shows with the printed one before you go on. The link works once and expires after
   five minutes; restart the container for a new one, which is the last in the log. It opens the
   page *Pair this browser?*, which shows the fingerprint again: choose *Pair this browser* there.
   Opening the link pairs nothing by itself, so a preview of it in a messenger or a mail does not
   use it up.

   A browser that is not paired sees the page *Pair this browser*, which says the same and
   shows the fingerprint too, in four lines of eight bytes that are easy to compare with the
   log. Select it with one click, or use the *Copy* button beside it:

   | The page that the link opens | The page of a browser that is not paired |
   | --- | --- |
   | ![The page Pair this browser? that the pairing link of the gateway opens, with the fingerprint of its certificate and the button that pairs the browser](https://basepic.com/M4tFbwzw/gateway-connect.png) | ![The page of the gateway for a browser that is not paired, with the fingerprint of its certificate](https://basepic.com/e9BpHh26/gateway-intro.png) |

2. **Pair the gateway with vfox-plus.** The page of the gateway has a field for the pairing
   link of a vfox-plus. On the PC, choose *Settings → Other devices → Pair a phone → Show
   code → Copy link*, and paste the link there. The gateway then asks *Trust this vfox+?* and
   shows the fingerprint of the certificate of vfox-plus: compare it with the one in the
   settings of vfox-plus (*Certificate*), and choose *They are the same: trust and pair*.
   From then on the gateway trusts that certificate and no other, and asks again, with a
   warning that shows the fingerprint that it trusted before, if the one at the address
   changes. A certificate that an authority signed needs no comparison. If the link does not
   work, the page says why (it is not a link of vfox-plus, it was used already or has
   expired, or the computer cannot be reached) and keeps what you pasted in the field, for
   you to correct.

   | The page of a gateway that is paired with nothing | The link of vfox-plus, pasted |
   | --- | --- |
   | ![The page of a gateway that is paired with no vfox-plus yet, with the field for its link](https://basepic.com/9xEYa2D2/gateway-home.png) | ![The field with the pairing link of vfox-plus pasted in](https://basepic.com/RRB5xwHx/gateway-link.png) |

   ![The page that asks to compare the fingerprint of the certificate of vfox-plus with the one in its settings](https://basepic.com/PGcmhk4B/gateway-trust.png)

3. **Use it.** The browser is taken to the interface of vfox-plus: the one a paired browser
   has, served by the gateway itself: keep the gateway at the version of the vfox-plus that it
   pairs with, since a page of another version may call routes that the running vfox-plus
   does not have. The page of the gateway (the address of the gateway, with no path) then has
   the button *Open vfox+* and a short list:

   - **Trusted certificate**: the fingerprint of the certificate that the gateway trusts, with
     *Copy*.
   - **Pair another browser**: *Make link* shows a one-time link for one more browser, with
     *Copy*. It works once and expires after five minutes, and opens the same question,
     *Pair this browser?*, in that browser.
   - **Pair with another vfox+**: the form that pairs is folded away here, and opens when you
     choose the row. Paste the link of another vfox-plus there, and the gateway pairs with
     that one instead.
   - **Forget this vfox+**: asks first. The question says what happens: the gateway forgets
     the address, the session and the certificate that you trusted, the browsers that are
     paired with the gateway stay paired and show no interface until it is paired again, and
     vfox-plus is not told: it keeps listing the gateway under *Paired devices* until you
     revoke it there or its session ends. Choose *Forget* to do it, or *Cancel*.

   Under the list, *Paired browsers* lists every browser that is paired with the gateway: by
   its browser and system (*Firefox · Windows*), when it paired and last asked for something,
   and where from, with *This browser* on the one that you are using. *Revoke* ends the
   session of another browser at once, and those of the browsers that were paired with a link
   that it made, which is what to do with a browser that you shared a link with by mistake, or
   a laptop that you lost; the others stay paired. *Sign out* does the same for the browser
   that you are using. Either needs a new link to be paired again.

   | The interface of vfox-plus, through the gateway | The page of a gateway that is paired |
   | --- | --- |
   | ![The interface of vfox-plus in a browser, served through the gateway](https://basepic.com/UpqU5FMH/gateway-app.png) | ![The page of the gateway once it is paired: the address of vfox-plus and the certificate that it trusts](https://basepic.com/xw9KYReC/gateway-paired.png) |

The session of the gateway at vfox-plus lasts a day, like that of a phone, and the gateway
renews it every few hours for as long as it runs. It stays the same device of vfox-plus all
along: its settings list it as a gateway under *Paired devices*. The session ends, and the
page of the gateway says *The session has ended*, when vfox-plus quits or starts again, when
the gateway cannot reach it for a day, or when you revoke the gateway under *Settings →
Other devices → Paired devices*: you then paste a new link on that page. Revoking the
gateway revokes the phones that were paired through the interface that it shows, too. A
vfox-plus that is older than the gateway cannot renew its session, which then ends after a
day, so keep the two at one version. While vfox-plus is not running, the interface says
that it cannot be reached.

The pages of the gateway are in English or in Simplified Chinese, one at a time. They are in
the language that your browser asks for first, and in English when it asks for neither.
*English* and *简体中文* at the top of every page change it, and the gateway remembers the
choice for a year in a cookie of its own, which holds nothing else. The interface of
vfox-plus that the gateway shows is in the same language: its *Page language*, in its
settings, is the same choice, and choosing one there changes the pages of the gateway too.
Its *Application language* is that of vfox-plus on your computer. When something goes wrong,
such as a pairing link that does not work, a request that comes from another site or a page
that is not there, the page says so in the same layout, with what to do.

Good to know:

- **A vfox-plus on the same computer.** It needs no `--network host`: keep the mapped port
  (`-p`). Its pairing link names an address of the computer on the network, never `127.0.0.1`
  or `localhost`, which would name the container itself, so the container reaches the computer
  with that address, as it reaches any other computer. If the firewall of the computer blocks
  the container, allow the port of other devices (8369 by default) for it too.
- **A certificate of your own.** Put a certificate that browsers trust in the volume, as
  `cert.pem` and `key.pem` (PEM files), and the gateway serves with it and makes none of its
  own. The gateway runs as the user with the ID `10001`, which must be able to read both
  files, or it stops at once. `docker cp` does not give the files that it copies to that
  user, so a `key.pem` that only its owner may read stays closed to the gateway. Copy the
  two with a container that gives them to that user, from the folder that holds them:

  ```sh
  docker run --rm -v vfox-plus-gateway:/config -v "$PWD:/certs:ro" alpine \
    sh -c 'cd /config && cp /certs/cert.pem /certs/key.pem . && chown 10001:10001 . cert.pem key.pem && chmod 600 key.pem'
  ```

  The gateway reads the two files again when they change, and serves the new certificate
  from the next connection on, without a restart: a gateway that is running takes them as
  one that starts does. So a certificate of an authority, which lasts a few months, is
  renewed by copying the new pair the same way, or by having the tool that renews it write
  the two files into the volume. While the key is not the one of the certificate, as
  between the copy of the first file and that of the second, the gateway goes on with the
  certificate that it had, and says why in its log. The page *Pair this browser* shows the
  fingerprint of the certificate that the gateway serves now. Taking the two files away
  changes nothing until the gateway starts again, which then makes a certificate of its own.

- **Who may use it.** A browser that is paired with the gateway has the interface of the
  vfox-plus it is paired with, as a paired phone does, and with it it can run programs on the
  computer of vfox-plus, as the person who runs vfox-plus there: it can add a plugin, which is a
  program that vfox runs, from any address. The program that vfox-plus starts as vfox, and the
  variables that it starts it with, are changed only on that computer: the settings of the
  interface show them (see [Other devices](remote.md#other-devices)). It can also have the
  gateway connect to any address that the container can reach (that is how the gateway is paired
  with a vfox-plus). So pair a browser only for someone whom you would let use that computer as
  yourself. The gateway keeps its session at vfox-plus in the volume, in a
  file that only its user can read: keep the volume as you keep a password. The log of the
  container shows the link that pairs a browser, so whoever can read the log can pair one.
- **The port.** The port inside the container is 8080; map it as you like (`-p 9443:8080`),
  and allow it in the firewall of the host. The link that the gateway prints names 8080:
  replace it with the port that you mapped.
