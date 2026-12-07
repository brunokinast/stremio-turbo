# 51. Torrent speed on the phone: no gap; the PC's Ethernet is the slow one

2026-12-07. Android roadmap step 6.
- **Earlier measurement:** on 2026-12-04 the S25 got 26 peers and 2–3.5 MB/s, where the PC got 100 peers and 8–11 MB/s on the same 4K HDR torrent. A weak swarm gave the phone 0 peers.
- **The question:** is the phone slower, before the trip has it download and cast 4K on its own?

## How it was measured
- **Tool:** `research/lab/bench/compare.py`, which now has a `phone` row: the Android app's own engine, reached through `adb forward` over USB.
  - The app restarts per round, and the torrent is deleted before and after.
  - USB forwarding carried 42 MB/s from a cached file, so it doesn't cap the phone.
  - Each round also records the phone's Wi-Fi link, thermal status and engine CPU.
- **Rows, alternating within each round:**
  - the S25 on the home Wi-Fi (802.11ac, 433–866 Mbps link);
  - the PC running the same engine commit (`@BIN`, from a firewall-allowed slot), on a port the router doesn't forward (`@PORT=49882`);
  - the PC on the forwarded port 49881.
  - The router forwards 49881 to the PC only. The phone and the non-forwarded PC row get no incoming IPv4 peers, as at a rental.
- **Swarms** (infohashes in `research/data/phone-speed/torrents.txt`):
  - healthy: the 12-04 4K HDR movie, 242 seeders;
  - weak: a 4K HDR episode, 3 seeders listed.
- **Runs:** 60 s per run; mpv plays the stream as the app's player would.

## Results
Healthy swarm, 6 rounds (median, with the range for MB/s):

| Row | MB/s (0–60 s) | Peak MB/s | First frame | Peers (max) | Engine CPU |
|---|---:|---:|---:|---:|---:|
| **S25, no forward** | **20.2** (18.5–42.6) | 51.9 | 5.7 s | 63 | 38 s |
| PC, no forward | 7.3 (6.0–7.7) | 12.0 | 6.5 s | 70 | 25 s |
| PC, forwarded | 10.1 (8.9–10.4) | 13.2 | 4.7 s | 88 | 18 s |

Weak swarm, 3 rounds:
- **The phone and the PC without a forward behaved the same:** 2 peers each, at most 0.3 MB/s.
- **First frame:** the phone reached it in 2 rounds (24 s and 49 s), the PC in none.
- **Why:** the listed seeders weren't reachable outbound. A swarm like this needs incoming connections.

The phone stayed at thermal status 0 throughout.

## What it means
- **The phone has no speed gap.** On a healthy swarm it downloads 2–4× what a 4K remux needs (40–80 Mbps, 5–10 MB/s), with no port forward.
- **The 12-04 numbers came from the harness:** the stream was read through adb over Wi-Fi.
- **The PC is capped by its Ethernet link** (100 Mbps, about 12 MB/s): its peaks sit at 12–16 MB/s.
- **The supply funnel matches:** offered peers, dials, the failure mix, DHT on Android, connections held. The smoke run's `funnel.py` output was nearly identical for both.
- **Incoming connections are worth about 40% on the PC** (7.3 → 10.1 MB/s), and they're what weak swarms need. Neither is available at a rental or on mobile data over IPv4.
  - The levers for later: UPnP/NAT-PMP mapping on Android (a rental's router may accept it; anacrolix can't list interfaces there today), and incoming IPv6 (carriers give phones public addresses).
- **No code change for the trip.** A Wi-Fi lock and Android-specific dial limits were in the plan as possible fixes. Nothing measured calls for them.
