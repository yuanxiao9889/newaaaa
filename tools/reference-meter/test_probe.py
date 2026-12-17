"""Run with the meter image. HTTP stays on an isolated in-process fixture."""
import io
import http.server
import random
import threading
import time
import unittest
from unittest.mock import patch
import av
import media_probe as probe


def clip(seconds, fmt="mp4", fast=False):
    buffer = io.BytesIO()
    with av.open(buffer, mode="w", format=fmt, options={"movflags": "faststart"} if fast else {}) as media:
        stream = media.add_stream("mpeg4", rate=10)
        stream.width = stream.height = 192
        stream.pix_fmt = "yuv420p"
        rng = random.Random(1)
        for i in range(seconds * 10):
            frame = av.VideoFrame(192, 192, "yuv420p")
            for plane in frame.planes:
                plane.update(rng.randbytes(plane.buffer_size))
            for packet in stream.encode(frame):
                media.mux(packet)
        for packet in stream.encode():
            media.mux(packet)
    return buffer.getvalue()


class Fixture(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *_):
        pass

    def do_GET(self):
        self.server.ports.add(self.client_address[1])
        if self.server.fail:
            self.server.fail -= 1
            self.send_response(503)
            self.send_header("Content-Length", "0")
            self.end_headers()
            return
        data = self.server.clip
        start, end = map(int, self.headers["Range"].split("=")[1].split("-"))
        end = min(end, len(data)-1)
        self.send_response(206)
        self.send_header("Content-Range", f"bytes {start}-{end}/{len(data)}")
        self.send_header("Content-Length", str(end-start+1))
        if self.server.etag:
            self.send_header("ETag", self.server.etag)
        self.end_headers()
        self.wfile.write(data[start:end+1])


class TestProbe(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Fixture)
        threading.Thread(target=cls.server.serve_forever, daemon=True).start()
        cls.long = clip(45)
        assert len(cls.long) > 2 * probe.BLOCK

    @classmethod
    def tearDownClass(cls):
        cls.server.shutdown()
        cls.server.server_close()

    def setUp(self):
        self.server.ports = set()
        self.server.fail = 0
        self.server.etag = '"v1"'
        self.server.clip = self.long
        probe._cache.clear()

    def measure(self, expected=45000):
        stats = {}
        import socket
        dial = socket.create_connection
        lookup = socket.getaddrinfo
        def resolve(host, *a, **kw):
            return lookup("8.8.8.8" if host == "fixture.invalid" else host, *a, **kw)
        with patch.object(socket, "getaddrinfo", resolve), patch.object(socket, "create_connection",
                lambda addr, timeout: dial(self.server.server_address, timeout)):
            value = probe.duration_ms("http://fixture.invalid/video", time.monotonic()+8, stats)
        self.assertEqual(value, expected)
        print("duration", value, "size", len(self.server.clip), "connections", len(self.server.ports), stats)
        return stats

    def test_tail_index_connection_cache_and_new_version(self):
        first = self.measure()
        self.assertGreater(first["requests"], 1)
        self.assertLess(first["bytes"], len(self.long))
        self.assertEqual(len(self.server.ports), 1)
        self.assertTrue(self.measure()["cached"])
        self.server.etag = '"v2"'
        self.assertNotIn("cached", self.measure())

    def test_retry_and_no_weak_cache(self):
        self.server.etag = 'W/"weak"'
        self.server.fail = 1
        self.assertEqual(self.measure()["retries"], 1)
        self.assertNotIn("cached", self.measure())
        self.server.fail = 2
        with self.assertRaises(ConnectionError):
            self.measure()

    def test_invalid_and_expired(self):
        self.server.clip = b"not a movie"
        with self.assertRaises(ValueError):
            self.measure()
        self.assertFalse(probe._cache)
        with self.assertRaises(TimeoutError):
            probe.duration_ms("https://fixture.invalid/test", time.monotonic()-1, {})
        with self.assertRaises(ValueError):
            probe.duration_ms("https://127.0.0.1/test", time.monotonic()+1, {})

    def test_mov(self):
        self.server.clip = clip(2, "mov")
        self.measure(2000)


if __name__ == "__main__":
    unittest.main()
