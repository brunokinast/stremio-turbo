"""How much of a torrent's download a stream gets while the whole file downloads alongside.

A played file is kept, so the engine downloads all of it at Normal priority while the stream reads
ahead through its readahead window. This reads one continuous span from a part of the file not yet
on disk, as fast as it comes (what mpv's 1 GiB cache does), and samples the torrent's total rate
meanwhile. It reports the read's MB/s, its share of the total, the time to its first byte (the
seek cost) and the reader waits /debug/trace recorded during the read.

usage: stream_share.py --base http://127.0.0.1:11570 --ih <infohash> --idx 0 --label <name>
                       [--offsets 0.71,0.83,0.95] [--mb 200] [--out research/data/stream-share]
"""
import argparse
import json
import os
import threading
import time
import urllib.request


def http(url, body=None, timeout=30):
    req = urllib.request.Request(url, data=body, headers={'content-type': 'application/json'} if body else {})
    with urllib.request.urlopen(req, timeout=timeout) as r:
        return r.read()


def stats(base, ih):
    try:
        return json.loads(http(f'{base}/{ih}/stats.json', timeout=5))
    except Exception:
        return {}


def read_span(url, start, n, res):
    """Reads n bytes from start; records the first byte's time and a per-second byte count."""
    t0 = time.perf_counter()
    req = urllib.request.Request(url, headers={'Range': f'bytes={start}-{start + n - 1}'})
    got, marks = 0, []
    with urllib.request.urlopen(req, timeout=300) as r:
        while got < n:
            b = r.read(1 << 20)
            if not b:
                break
            if not got:
                res['firstByteS'] = round(time.perf_counter() - t0, 2)
            got += len(b)
            marks.append((time.perf_counter() - t0, got))
    res['seconds'] = round(time.perf_counter() - t0, 2)
    res['bytes'] = got
    res['marks'] = marks


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--base', required=True)
    ap.add_argument('--ih', required=True)
    ap.add_argument('--idx', type=int, default=0)
    ap.add_argument('--label', required=True)
    ap.add_argument('--offsets', default='0.71,0.83,0.95')
    ap.add_argument('--mb', type=int, default=200)
    ap.add_argument('--out', default='research/data/stream-share')
    a = ap.parse_args()
    os.makedirs(a.out, exist_ok=True)
    body = json.dumps({'torrent': {'infoHash': a.ih}, 'peerSearch': {'sources': [f'dht:{a.ih}'], 'min': 40, 'max': 200}}).encode()
    http(f'{a.base}/{a.ih}/create', body, timeout=120)
    url = f'{a.base}/{a.ih}/{a.idx}'
    size = None
    for _ in range(60):
        s = stats(a.base, a.ih)
        files = s.get('files') or []
        if files:
            size = files[a.idx]['length']
            break
        time.sleep(1)
    if not size:
        raise SystemExit('no metadata')
    urllib.request.urlopen(urllib.request.Request(url, headers={'Range': 'bytes=0-1'}), timeout=120).read()  # plays: the file is kept
    time.sleep(10)  # the kept file's whole download gets going
    rows, seen = [], 0
    for frac in [float(x) for x in a.offsets.split(',')]:
        start = int(size * frac) // (1 << 20) << 20
        res, samples = {}, []
        th = threading.Thread(target=read_span, args=(url, start, a.mb << 20, res))
        t0 = time.perf_counter()
        th.start()
        while th.is_alive():
            th.join(2)
            s = stats(a.base, a.ih)
            samples.append((time.perf_counter() - t0, s.get('downloadSpeed') or 0, s.get('peers')))
        try:
            trace = json.loads(http(f'{a.base}/debug/trace/{a.ih}', timeout=30))
        except Exception:
            trace = {}
        allw = trace.get('readerWaits') or []
        waits, seen = allw[seen:], len(allw)  # this read's waits only
        secs = res.get('seconds') or 1
        total = sum(v for _, v, _ in samples) / max(1, len(samples)) / 1e6
        rate = res.get('bytes', 0) / secs / 1e6
        row = {
            'label': a.label, 'offset': frac, 'readMBs': round(rate, 1), 'totalMBs': round(total, 1),
            'share': round(rate / total, 2) if total else None, 'firstByteS': res.get('firstByteS'),
            'seconds': secs, 'peers': samples[-1][2] if samples else None,
            'waits': len(waits), 'waitS': round(sum(w.get('waitedMs', 0) for w in waits) / 1000, 1),
            'aheadOtherPieces': sum(w.get('aheadOtherPieces', 0) for w in waits),
            'aheadLater': sum(w.get('aheadLater', 0) for w in waits),
        }
        rows.append(row)
        print(json.dumps(row), flush=True)
        with open(os.path.join(a.out, f'{a.label}-{frac}.json'), 'w', encoding='utf-8') as f:
            json.dump({'row': row, 'samples': samples, 'marks': res.get('marks'), 'trace': trace}, f)
    with open(os.path.join(a.out, 'rows.jsonl'), 'a', encoding='utf-8') as f:
        for r in rows:
            f.write(json.dumps(r) + '\n')


if __name__ == '__main__':
    main()
