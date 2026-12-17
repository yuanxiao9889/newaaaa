"""Read public video metadata using bounded, DNS-pinned HTTP range requests."""
import hashlib
import threading
import http.client
import ipaddress
import io
import math
import re
import socket
import ssl
import time
from urllib.parse import urljoin, urlsplit

import av

TLS = ssl.create_default_context()
BLOCK = 256 * 1024
LIMIT = 8 * 1024 * 1024


def public_ip(address):
    ip = ipaddress.ip_address(address)
    if isinstance(ip, ipaddress.IPv6Address):
        if ip.ipv4_mapped or ip.sixtofour or ip.teredo or ip in ipaddress.ip_network("64:ff9b::/96") or ip in ipaddress.ip_network("64:ff9b:1::/48"):
            return False
    return ip.is_global and not ip.is_multicast


class Connection:
    """Keep one validated connection per clip, never across origins or requests."""
    def __init__(self, deadline):
        self.deadline = deadline
        self.conn = self.origin = self.etag = None
        self.retries = self.requests = self.received = 0

    def close(self):
        if self.conn:
            self.conn.close()
            self.conn = None

    def get(self, u, port, path, start):
        for attempt in range(2):
            try:
                origin = (u.scheme, u.hostname, port)
                timeout = min(4, self.deadline - time.monotonic())
                if timeout <= 0:
                    raise TimeoutError("media deadline")
                if self.origin != origin or not self.conn or not self.conn.sock:
                    self.close()
                    addresses = [x[4][0] for x in socket.getaddrinfo(u.hostname, port, type=socket.SOCK_STREAM)]
                    if not addresses or any(not public_ip(ip) for ip in addresses):
                        raise ValueError("non-public media address")
                    ip = next((a for a in addresses if ":" not in a), addresses[0])
                    if u.scheme == "https":
                        self.conn = http.client.HTTPSConnection(u.hostname, port, timeout=timeout, context=TLS)
                    else:
                        self.conn = http.client.HTTPConnection(u.hostname, port, timeout=timeout)
                    self.conn._create_connection = lambda _addr, timeout, *_: socket.create_connection((ip, port), timeout)
                    self.origin = origin
                else:
                    self.conn.sock.settimeout(timeout)
                headers = {"Range": f"bytes={start}-{start + BLOCK - 1}", "Accept-Encoding": "identity"}
                if self.etag:
                    headers["If-Match"] = self.etag
                self.requests += 1
                self.conn.request("GET", path, headers=headers)
                res = self.conn.getresponse()
                if res.status in (502, 503, 504):
                    res.close()
                    raise ConnectionError("temporary response")
                return res
            except (OSError, http.client.HTTPException) as exc:
                self.close()
                if attempt or self.retries or isinstance(exc, ssl.SSLCertVerificationError) or time.monotonic() + .25 >= self.deadline:
                    raise
                self.retries += 1


def read_range(url, start, client):
    for _ in range(4):
        u = urlsplit(url)
        if u.scheme not in ("http", "https") or not u.hostname or u.username is not None or u.password is not None or "%" in u.hostname or "\\" in url:
            raise ValueError("invalid media URL")
        port = u.port or (443 if u.scheme == "https" else 80)
        if port not in (80, 443) or len(url) > 8192:
            raise ValueError("unsupported media URL")
        path = (u.path or "/") + ("?" + u.query if u.query else "")
        with client.get(u, port, path, start) as res:
            if res.status in (301, 302, 303, 307, 308):
                location = res.getheader("Location")
                if not location:
                    raise ValueError("empty redirect")
                client.close()
                url = urljoin(url, location)
                continue
            etag = res.getheader("ETag", "")
            if client.etag and client.etag != etag:
                raise ValueError("media changed while probing")
            if re.fullmatch(r'"[!#-~]{1,256}"', etag):
                client.etag = etag
            if res.status == 206:
                match = re.fullmatch(r"bytes (\d+)-(\d+)/(\d+)", res.getheader("Content-Range", ""), re.I)
                if not match:
                    raise ValueError("invalid media range")
                first, last, size = map(int, match.groups())
                if first != start or not first <= last < size or last != min(size - 1, start + BLOCK - 1):
                    raise ValueError("inconsistent media range")
                data = res.read(last - first + 1)
                if len(data) != last - first + 1:
                    raise ValueError("incomplete media range")
                client.received += len(data)
                return url, size, data
            if res.status == 200 and start == 0:
                size = int(res.getheader("Content-Length") or 0)
                if not 0 < size <= 2**40:
                    raise ValueError("unknown media size")
                # Small non-seekable responses can be probed completely in memory.
                amount = size if size <= LIMIT else BLOCK
                data = res.read(amount)
                if len(data) != amount:
                    raise ValueError("incomplete media")
                client.received += len(data)
                return url, size, data
            raise ValueError("unavailable media range")
    raise ValueError("too many redirects")


class MediaFile(io.RawIOBase):
    def __init__(self, url, client):
        self.client = client
        self.deadline = client.deadline
        self.url, self.size, initial = read_range(url, 0, client)
        self.blocks = {i: initial[i:i+BLOCK] for i in range(0, len(initial), BLOCK)}
        self.position = 0

    def readable(self):
        return True

    def seekable(self):
        return True

    def tell(self):
        return self.position

    def seek(self, offset, whence=0):
        pos = (0, self.position, self.size)[whence] + offset
        if pos < 0:
            raise ValueError("invalid seek")
        self.position = pos
        return pos

    def read(self, size=-1):
        remaining = min(size if size >= 0 else LIMIT, self.size-self.position)
        out = bytearray()
        while remaining > 0:
            if time.monotonic() >= self.deadline:
                raise TimeoutError("video metadata timed out")
            start = self.position // BLOCK * BLOCK
            if start not in self.blocks:
                if len(self.blocks) >= LIMIT // BLOCK:
                    raise ValueError("video metadata exceeds probe budget")
                self.url, size_now, block = read_range(self.url, start, self.client)
                if size_now != self.size:
                    raise ValueError("media changed while probing")
                self.blocks[start] = block
            offset = self.position-start
            part = self.blocks[start][offset:offset+remaining]
            if not part:
                raise ValueError("incomplete media block")
            out.extend(part)
            self.position += len(part)
            remaining -= len(part)
        return bytes(out)


# Never reuse a duration solely because a URL matches. Revalidate the final URL,
# strong ETag, length and initial bytes. Only digests and successful values survive.
_cache = {}
_lock = threading.Lock()


def duration_ms(url, deadline, stats):
    client = Connection(deadline)
    try:
        file = MediaFile(url, client)
        key = None
        if client.etag:
            key = hashlib.sha256(repr((file.url, client.etag, file.size)).encode() + file.blocks[0]).digest()
            with _lock:
                expires, cached = _cache.get(key, (0, None))
            if expires > time.monotonic():
                stats["cached"] = True
                return cached
        result = probe(file)
        if key and time.monotonic() < deadline:
            with _lock:
                if len(_cache) >= 512:
                    _cache.pop(next(iter(_cache)))
                _cache[key] = (time.monotonic() + 300, result)
        return result
    finally:
        stats.update(requests=client.requests, retries=client.retries, bytes=client.received)
        client.close()


def probe(file):
    head = file.blocks[0][:16]
    if head[4:8] in (b"ftyp", b"moov", b"wide", b"mdat", b"free"):
        fmt = "mov"
    elif head.startswith(b"\x1a\x45\xdf\xa3"):
        fmt = "matroska"
    elif head.startswith(b"RIFF") and head[8:12] == b"AVI ":
        fmt = "avi"
    elif head.startswith(b"FLV"):
        fmt = "flv"
    else:
        raise ValueError("unsupported video container")
    # Only the caller-owned file object supplies data. No playlists, external tracks or nested protocols.
    options = {"protocol_whitelist": "", "enable_drefs": "0", "use_absolute_path": "0"}
    if fmt == "mov":
        # The demuxer seeks directly to moov (including at EOF). Minimize
        # stream analysis after it has read track metadata, especially at high bitrates.
        options.update(probesize="32768", analyzeduration="1")
    with av.open(file, mode="r", format=fmt, options=options) as media:
        videos = [s for s in media.streams.video if not (s.disposition & av.stream.Disposition.attached_pic)]
        if not videos:
            raise ValueError("reference contains no video")
        lengths = [float(s.duration*s.time_base) for s in videos if s.duration and s.time_base]
        seconds = max(lengths) if lengths else (media.duration or 0)/av.time_base
        if not math.isfinite(seconds) or not 0 < seconds <= 3600:
            raise ValueError("invalid reference duration")
        return max(1, round(seconds*1000))
