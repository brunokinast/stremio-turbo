# Stremio Turbo for Linux

A thin app, like the Windows and Android ones: it shows the shared UI (`ui/`) in a web view, starts the engine (`engine/`) and plays video with mpv behind the page. It answers the UI over the same bridge (`apps/contract/`). Ours, with no original project.

## What it needs
- A **Wayland** session (the default in GNOME and KDE). On X11 the app says so and doesn't play.
- GTK 4.20 and WebKitGTK 6.0: Fedora 43 or later, or a distribution as recent.
- For H.264 and HEVC, FFmpeg with those decoders. Fedora's own `ffmpeg-free` leaves them out: install RPM Fusion's `ffmpeg`. For hardware decoding, the GPU's VA-API driver (`intel-media-driver`, or `mesa-va-drivers-freeworld`).
- The other Stremio app closed: its server uses the engine's port, 11470, so only one of them runs at a time.

## Install it
[Download the Fedora package](https://github.com/brunokinast/stremio-turbo/releases/latest/download/StremioTurbo-fedora.rpm) (Fedora 45, x64: the release it's built on) and run `sudo dnf install ./StremioTurbo-fedora.rpm`. A newer one installs over it.

## Build it
[mise](https://mise.jdx.dev) installs the pinned toolchains (`mise install`). The libraries come from the distribution; on Fedora:

```
sudo dnf install gcc gcc-c++ git meson ninja-build python3-jinja2 rpm-build \
  alsa-lib-devel ffmpeg-free-devel gtk4-devel lcms2-devel libarchive-devel libass-devel \
  libdisplay-info-devel libdovi-devel libdrm-devel libshaderc-devel libunwind-devel libva-devel \
  libxkbcommon-devel mesa-libEGL-devel mesa-libgbm-devel pipewire-devel pulseaudio-libs-devel \
  vulkan-loader-devel wayland-devel wayland-protocols-devel webkitgtk6.0-devel
```

With RPM Fusion's FFmpeg installed, take its `ffmpeg-devel` instead of `ffmpeg-free-devel`. CI builds and tests the app in Fedora with the same packages: a new one goes in `.github/actions/fedora/action.yml` too.

```
mise run build:linux          # the whole app in out/linux/stage; run stage/stremio-turbo
mise run build:linux -Rpm     # and the Fedora package in out/linux
mise run test:linux           # the tests
mise run test:contract linux  # the bridge, run inside the app (close Stremio Turbo first)
```

## How the video gets under the page
The window is transparent, and so is the page where the video goes. Below the window the app keeps a black Wayland subsurface (`backdrop.rs`), and mpv draws on a subsurface of that one: `--wid` with a `wl_surface`, which we added to `deps/mpv`. So the compositor gets mpv's own Vulkan frames, with their colour space, instead of a copy drawn by GTK. That's what HDR output needs, and it's why the app doesn't use mpv's render API.

mpv draws on the desktop's GPU, the one VA-API decodes on (`gpu.rs`). Left alone, it picks a laptop's faster second GPU, and each frame crosses between the two: frames dropped, colours broke and NVIDIA's driver hung. `vulkan-device` in a custom mpv config still overrides it.

mpv shares GTK's Wayland connection, with these rules:
- It has its own event queue, and it binds no seats or outputs: GDK would see events for objects it doesn't know.
- The app tells it the size (`geometry`, in logical pixels). The scale comes from the compositor.
- Its Vulkan instance stays when a video closes: with NVIDIA's driver, destroying it crashes GTK's next frame.
- It goes before the window does (`App::stopped`). If its driver hangs, the app leaves without it after 3 seconds.

## Where things are
| | |
|---|---|
| Downloads, the registry, the engine's log and key | `~/.local/share/rivulet-engine` |
| The window's size, the web view's data | `~/.local/share/stremio-turbo` |
| The custom mpv config's path (Settings) | `~/.config/Stremio/mpv-config.txt` |

Code the Windows app uses too is in `apps/shared/` (its README says what belongs there).

## Not there
- A tray icon: GNOME has none. With "Quit on close" off, starting the app again shows it.
- Self-update: a package manager's job.
- Audio passthrough and screen mirroring.
