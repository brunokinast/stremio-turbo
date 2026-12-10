"""Frame pacing of the Android app's video layer, from a Perfetto trace (research/findings/54).

usage: python framepacing.py <trace.pftrace> [package]  (default: the app; another player's package to compare)

Reads when each decoded frame was handed to the display (the app's queueBuffer on the video
SurfaceView), SurfaceFlinger's vsync (VSYNC-sf) and the layer's queue, and reports:
  - the frame cadence and the display's refresh period;
  - how each frame's position within the refresh drifts over time (ms per second);
  - refreshes that got two frames (one is discarded) or none (the previous frame repeats), and
    the bursts they come in, with the time between bursts.
Needs `pip install perfetto` (it downloads trace_processor on first use).
"""
import bisect
import re
import statistics as st
import sys

from perfetto.trace_processor import TraceProcessor

APP = 'br.com.kinast.stremioturbo'


def main(path, app=APP):
    tp = TraceProcessor(trace=path)
    q = lambda sql: list(tp.query(sql))
    frames = [r.ts for r in q(f"""select s.ts from slice s join thread_track tt on s.track_id = tt.id
        join thread using(utid) join process using(upid)
        where process.name like '%{app}%' and s.name = 'queueBuffer' order by s.ts""")]
    vsync = [r.ts for r in q("""select c.ts from counter c join counter_track t on c.track_id = t.id
        where t.name = 'VSYNC-sf' order by c.ts""")]
    if len(frames) < 10 or len(vsync) < 10:
        print('not enough frames or vsyncs in the trace')
        return
    gaps = [(b - a) / 1e6 for a, b in zip(frames, frames[1:])]
    periods = [(b - a) / 1e6 for a, b in zip(vsync, vsync[1:])]
    rough = st.median(periods)
    # SurfaceFlinger skips ticks while it has nothing to do, so the refreshes are a regular grid
    # fitted to the ticks it did log: tick k at a + k * period.
    ks = [round((v - vsync[0]) / 1e6 / rough) for v in vsync]
    mk, mv = sum(ks) / len(ks), sum(vsync) / len(vsync)
    slope_ns = sum((k - mk) * (v - mv) for k, v in zip(ks, vsync)) / sum((k - mk) ** 2 for k in ks)
    a = mv - slope_ns * mk
    period = slope_ns / 1e6
    kmax = int((frames[-1] - a) / slope_ns) + 2
    vsync = [int(a + k * slope_ns) for k in range(0, kmax)]
    # SurfaceFlinger names each frame of the layer 'setBuffer <layer> - N' when it arrives and
    # 'latchBuffer <layer> - N' when it's shown: a frame set but never latched was discarded.
    def numbered(kind):
        return {int(r.name.rsplit(' - ', 1)[1]): r.ts for r in q(f"""select s.ts, s.name from slice s join thread_track tt on s.track_id = tt.id
            join thread using(utid) join process using(upid)
            where process.name like '%surfaceflinger%' and s.name glob '{kind} *SurfaceView?{app}* - [0-9]*'""")}
    set_, latched = numbered('setBuffer'), numbered('latchBuffer')
    last_latched = max(latched) if latched else 0
    discards = sorted(ts for n, ts in set_.items() if n not in latched and n < last_latched)
    print(f'frames {len(frames)}: every {st.mean(gaps):.3f} ms (sd {st.pstdev(gaps):.2f}, {min(gaps):.1f}-{max(gaps):.1f}); '
          f'{1000 / st.mean(gaps):.3f} fps')
    print(f'display: one refresh every {period:.4f} ms ({1000 / period:.4f} Hz), fitted to {len(ks)} logged ticks')
    print(f'SurfaceFlinger discarded {len(discards)} frames, at (s):', [round((d - frames[0]) / 1e9, 2) for d in discards])
    # Time each frame stayed on screen (latch to next latch), in refreshes: the result that counts.
    latch_ts = [latched[n] for n in sorted(latched)]
    shown = {}
    for a, b in zip(latch_ts, latch_ts[1:]):
        k = round((b - a) / 1e6 / (st.median(periods) or 41.7))
        shown[k] = shown.get(k, 0) + 1
    print('time on screen (refreshes: frames):', dict(sorted(shown.items())))
    # The display times the app attached (frame-timed output); absent when frames render at once.
    desired = []
    for r in q(f"""select s.name from slice s where s.name like '%SurfaceView_{app}%desiredPresentTime=%' order by s.ts"""):
        m = re.search(r' desiredPresentTime= (\d+) mLastdesiredPresentTime= (\d+)', r.name)
        if m and 0 < (d := (int(m.group(1)) - int(m.group(2))) / 1e6) < 1000:
            desired.append(d)
    if desired:
        print(f'attached display times: every {st.mean(desired):.4f} ms (sd {st.pstdev(desired):.3f})')
    print('(the phase and burst lines below measure hand-over against vsync: meaningful when frames render at once)')

    t0 = frames[0]
    phase = []  # (seconds, ms after the refresh before it)
    per_refresh = {}
    for ts in frames:
        i = bisect.bisect_right(vsync, ts)
        if 0 < i < len(vsync):
            phase.append(((ts - t0) / 1e9, (ts - vsync[i - 1]) / 1e6))
            per_refresh[i] = per_refresh.get(i, 0) + 1
    # Drift: the phase's slope, unwrapped across the refresh boundary.
    unwrapped, last, offset = [], None, 0.0
    for s, p in phase:
        if last is not None and p - last < -period / 2:
            offset += period
        elif last is not None and p - last > period / 2:
            offset -= period
        unwrapped.append((s, p + offset))
        last = p
    n = len(unwrapped)
    mx = sum(s for s, _ in unwrapped) / n
    my = sum(p for _, p in unwrapped) / n
    slope = sum((s - mx) * (p - my) for s, p in unwrapped) / max(1e-9, sum((s - mx) ** 2 for s, _ in unwrapped))
    print(f'drift: {slope:+.3f} ms per second'
          + (f' (frames cross a refresh boundary every {period / abs(slope):.1f} s)' if abs(slope) > 1e-3 else ' (none)'))

    lo, hi = bisect.bisect_right(vsync, frames[0]), bisect.bisect_right(vsync, frames[-1])
    doubles = [i for i in range(lo, hi) if per_refresh.get(i, 0) >= 2]
    empties = [i for i in range(lo, hi) if per_refresh.get(i, 0) == 0]
    print(f'refreshes {hi - lo}: {len(doubles)} got two frames (one discarded), {len(empties)} got none (a repeat)')
    times = sorted((vsync[i] - t0) / 1e9 for i in doubles + empties)
    bursts = []
    for s in times:
        if bursts and s - bursts[-1][-1] < 3:
            bursts[-1].append(s)
        else:
            bursts.append([s])
    print('bursts (start s, events, length s):', [(round(b[0], 1), len(b), round(b[-1] - b[0], 1)) for b in bursts])
    if len(bursts) > 1:
        starts = [b[0] for b in bursts]
        print('time between bursts (s):', [round(b - a, 1) for a, b in zip(starts, starts[1:])])
    # The phase every ~2 s, to see where the frames sit in the refresh.
    step = max(1, len(phase) // 20)
    print('phase (s, ms after refresh):', [(round(s, 1), round(p, 1)) for s, p in phase[::step]])


if __name__ == '__main__':
    main(sys.argv[1], *(sys.argv[2:3]))
