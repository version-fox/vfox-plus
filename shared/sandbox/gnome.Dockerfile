# syntax=docker/dockerfile:1
# Copyright 2026 Han Li and contributors
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#   http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# The image of a GNOME Shell with no screen (`vfxtool gnome-session`, see README.md next to this
# file), as Ubuntu 26.04 has it: the shell, the extension of Ubuntu that puts the icons of
# applications in its panel, the settings, the Yaru themes and the wallpaper of its session, the
# libraries that the application loads, and an ordinary user to run the session as. The end-to-end
# tests of the icon in the tray meet the shell in it, and the pictures of the documentation are
# taken in it (`vfxtool sandbox screenshots`). The build context is this directory; nothing is
# copied into the image: vfxtool and the build of the application are mounted into it.
FROM ubuntu:26.04@sha256:a8417def3fc37c2d8cf513fe69ef871d415a45a27847779fae461c5047710edd

# An Ubuntu archive mirror such as http://mirrors.aliyun.com/ubuntu/, if the
# default archive is slow from where the image is built.
ARG UBUNTU_MIRROR=

ENV DEBIAN_FRONTEND=noninteractive

# GNOME Shell with mutter, which serves Wayland without a GPU, and Xwayland, which it starts;
# gnome-shell-ubuntu-extensions has the AppIndicator extension (ubuntu-appindicators@ubuntu.com);
# ubuntu-settings has the settings that Ubuntu sets over those of GNOME (the buttons of the title
# bar, its fonts and themes, its wallpaper), and the Yaru themes of GTK, of the icons and of the shell
# are the ones that those settings name; a system bus, which the shell looks for, and the session
# bus and dconf that its settings use; the software drivers of Mesa that mutter draws with; the
# settings portal (xdg-desktop-portal, with the backend of GTK, which reads the settings of the
# session), through which GTK 4 on Wayland takes the theme, the fonts and the style of the desktop:
# without it GTK 4 takes its own defaults, where GTK 3 read the settings itself; and what the
# application loads: GTK 4, fontconfig and the fonts (the icon in the tray needs no library of its own).
RUN if [ -n "$UBUNTU_MIRROR" ]; then \
      sed -i "s|http://archive.ubuntu.com/ubuntu/|$UBUNTU_MIRROR|g; s|http://security.ubuntu.com/ubuntu/|$UBUNTU_MIRROR|g" /etc/apt/sources.list.d/ubuntu.sources; \
    fi \
 && apt-get update \
 && apt-get install -y --no-install-recommends \
      gnome-shell gnome-shell-ubuntu-extensions mutter xwayland \
      ubuntu-settings yaru-theme-gtk yaru-theme-icon yaru-theme-gnome-shell \
      dbus dbus-bin dbus-daemon dbus-user-session dbus-x11 \
      dconf-gsettings-backend dconf-service gsettings-desktop-schemas adwaita-icon-theme accountsservice \
      libgl1-mesa-dri libegl1 libgles2 mesa-vulkan-drivers \
      xdg-desktop-portal xdg-desktop-portal-gtk \
      libgtk-4-1 fontconfig fonts-ubuntu fonts-noto-cjk \
      xdg-utils ca-certificates procps \
 && rm -rf /var/lib/apt/lists/* \
 && useradd --create-home --shell /bin/bash tester
