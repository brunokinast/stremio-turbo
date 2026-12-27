# 59. The Linux player: the desktop's GPU, one Vulkan instance

2026-12-27. The Linux app plays with mpv on a Wayland subsurface under the page (`apps/linux/README.md`). In its first real use, on a laptop with two GPUs, 4K stuttered, some films were green or had false colours, recording the screen made it worse, and once closed the app stayed frozen in the background, holding the engine's port.

## How it was measured
- **The laptop:** an Intel Iris Xe (i5-11300H) that draws the desktop and a GeForce GTX 1650 Mobile (driver 620.85.02). Fedora 45, GNOME 51 on Wayland, Mesa 26.3.2.
- **A private GNOME session** on a virtual 1920x1080 SDR screen, with its own network and settings. Hiding the Intel nodes of `/dev/dri` in it makes a PC with only the NVIDIA GPU.
- **Clips:** test patterns at 23.976 fps: 4K HDR10 HEVC at 60 Mbit/s, 1080p H.264, 1920x804 10-bit HEVC.
- mpv's counters (dropped and delayed frames), screenshots against the source, the kernel's log (Xid), `/proc/<pid>/status`.

## Results

| | Before | After |
|---|---|---|
| 4K HDR | 204 of about 307 frames dropped | 0 |
| 1080p H.264 | false colours, then a GPU fault (Xid 13) that hung the player | right, 0 dropped |
| A 4K film | after 4 minutes the app crashed, once, in Intel's VA-API driver | frames no longer take that path (cause 1) |
| 4K HDR, fullscreen, 10 s while recording the screen | 365 dropped by the end, 21 holds of 3 frames or more | 0 and 0 |
| Closing while the graphics driver hangs | stays for as long as it hangs | gone after 3.1 s (0.2–0.9 s when nothing hangs) |
| Only the NVIDIA GPU | the second video ends the app | 44 in one run; 4K HDR drops 4–7 frames as it starts |
| Memory after four videos (251 MB at start) | 820 MB | 302 MB |
| Memory while playing, after 16 more that replaced each other | 1160 MB | 489 MB |

Sound, on a virtual PipeWire output: a 1 kHz tone arrives at its pitch and level; volume, mute and pause act on it.

## Causes
1. **mpv drew on the other GPU.** libplacebo prefers the discrete one; VA-API decodes on the desktop's. Every frame crossed to the NVIDIA GPU and back, and its driver misread some of the layouts Intel decodes to. In that 4K film mpv also had the Intel GPU convert each frame to RGB first, and the crash was there: `vaSyncSurface` in Intel's driver (26.3.5) read a conversion context that was already freed. The app now asks the compositor which GPU it draws with (`zwp_linux_dmabuf_feedback_v1`, `main_device`) and gives mpv that one (`gpu.rs`). It takes the decoder's own format, so nothing is converted.
2. **Closing waited for the driver.** mpv's calls wait for its core, which waits for the video output. The app's main thread no longer makes any, and it gives the output 3 s to close.
3. **NVIDIA's driver can't lose an instance.** GTK and mpv each have a Vulkan instance on the same Wayland connection. After mpv's is destroyed, GTK's next present calls a null pointer inside the driver. Destroying an instance that never drew on Wayland is harmless. In `deps/mpv`, `--wid` outputs on Wayland share one instance that stays.
4. **glibc keeps what mpv frees.** `malloc_trim` when a video ends gives it back, in 6–25 ms.

## Still to check
HDR on a real HDR screen, 5.1 sound, an AMD GPU, KDE Plasma, casting from Linux.
