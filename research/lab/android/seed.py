"""A torrent the Android emulator can download: the emulator's app finds no peers in real swarms
(roadmap android.md item 17), so this seeds generated files from the PC.

usage: python -I seed.py [files=3] [mb=1536] [rate=4] [dir=<research/data/emu-seed>]
  files x mb MiB of random data (made once, kept in dir), one multi-file torrent (4 MiB pieces).
  qBittorrent (its bench profile from compare.py, port 49883) seeds it at `rate` MB/s, and a
  tracker on 127.0.0.1:8977 answers every announce with qBittorrent at 10.0.2.2, the emulator's
  address for the PC. Prints the infohash and the tracker URL the engine's peerSearch takes:
    POST /<ih>/create {"torrent":{"infoHash":ih},"peerSearch":{"sources":["tracker:<url>"],"min":1,"max":5}}
  Runs until Ctrl-C; then qBittorrent is closed (the data stays for the next run).
"""
import hashlib, http.server, json, os, socketserver, struct, subprocess, sys, threading, time, urllib.parse

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, '..', 'bench'))
cfg = dict(files='3', mb='1536', rate='4', dir=os.path.join(HERE, '..', '..', 'data', 'emu-seed'))
for a in sys.argv[1:]:
    k, v = a.split('=', 1)
    cfg[k] = v
FILES, MB, RATE, DIR = int(cfg['files']), int(cfg['mb']), float(cfg['rate']), os.path.abspath(cfg['dir'])
PIECE = 4 << 20
QBT_PORT, TRACKER_PORT = 49883, 8977
NAME = 'emu-seed'

# compare.py's qBittorrent helpers. It reads its own arguments on import, so it gets a stand-in
# set; its out dir puts the qBittorrent profile next to the data (DIR/bench-qbt-profile).
_argv, sys.argv = sys.argv, ['compare.py', '0' * 40, '0', 'out=' + os.path.join(DIR, 'qbt')]
import compare  # noqa: E402
sys.argv = _argv


def bencode(v):
    if isinstance(v, int):
        return b'i%de' % v
    if isinstance(v, str):
        v = v.encode()
    if isinstance(v, bytes):
        return b'%d:%s' % (len(v), v)
    if isinstance(v, list):
        return b'l' + b''.join(bencode(x) for x in v) + b'e'
    return b'd' + b''.join(bencode(k) + bencode(v[k]) for k in sorted(v)) + b'e'


def make_data():
    root = os.path.join(DIR, NAME)
    os.makedirs(root, exist_ok=True)
    paths = []
    for i in range(FILES):
        p = os.path.join(root, f'episode-{i + 1:02d}.mkv')
        if not (os.path.exists(p) and os.path.getsize(p) == MB << 20):
            with open(p, 'wb') as f:
                for _ in range(MB):
                    f.write(os.urandom(1 << 20))
        paths.append(p)
    return paths


def make_torrent(paths):
    pieces, buf = [], b''
    for p in paths:
        with open(p, 'rb') as f:
            while chunk := f.read(PIECE - len(buf)):
                buf += chunk
                if len(buf) == PIECE:
                    pieces.append(hashlib.sha1(buf).digest())
                    buf = b''
    if buf:
        pieces.append(hashlib.sha1(buf).digest())
    info = {'name': NAME, 'piece length': PIECE, 'pieces': b''.join(pieces),
            'files': [{'length': os.path.getsize(p), 'path': [os.path.basename(p)]} for p in paths]}
    url = f'http://10.0.2.2:{TRACKER_PORT}/announce'
    meta = {'announce': url, 'info': info}
    path = os.path.join(DIR, NAME + '.torrent')
    with open(path, 'wb') as f:
        f.write(bencode(meta))
    return hashlib.sha1(bencode(info)).hexdigest(), path, url


class Tracker(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        peer = bytes([10, 0, 2, 2]) + struct.pack('>H', QBT_PORT)
        body = bencode({'interval': 30, 'peers': peer})
        self.send_response(200)
        self.send_header('Content-Length', str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *a):
        pass


def main():
    paths = make_data()
    ih, tpath, url = make_torrent(paths)
    srv = socketserver.ThreadingTCPServer(('127.0.0.1', TRACKER_PORT), Tracker)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    compare.BT_PORT = QBT_PORT
    q = compare.Qbt()
    q.start(DIR)
    ui = compare.QBT_UI
    import urllib.request, uuid
    boundary = uuid.uuid4().hex
    parts = []
    for k, v in (('savepath', os.path.join(DIR).replace('\\', '/')), ('skip_checking', 'true'),
                 ('upLimit', str(int(RATE * 1e6)))):
        parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="{k}"\r\n\r\n{v}\r\n'.encode())
    parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="torrents"; filename="t.torrent"\r\n'
                 'Content-Type: application/x-bittorrent\r\n\r\n'.encode() + open(tpath, 'rb').read() + b'\r\n')
    parts.append(f'--{boundary}--\r\n'.encode())
    req = urllib.request.Request(ui + '/api/v2/torrents/add', data=b''.join(parts),
                                 headers={'Content-Type': f'multipart/form-data; boundary={boundary}'})
    urllib.request.urlopen(req, timeout=30).read()
    # Only the emulator, through the tracker: no DHT, peer exchange, local discovery or router mapping.
    compare.http(ui + '/api/v2/app/setPreferences', {'json': json.dumps({
        'listen_port': QBT_PORT, 'upnp': False, 'dht': False, 'pex': False, 'lsd': False})}, form=True)
    print(f'infohash {ih}\ntracker {url}\nfiles {FILES} x {MB} MiB, seeding at {RATE} MB/s', flush=True)
    try:
        while True:
            time.sleep(60)
    except KeyboardInterrupt:
        pass
    finally:
        q.p.terminate()


if __name__ == '__main__':
    main()
