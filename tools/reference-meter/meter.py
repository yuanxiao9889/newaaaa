"""Private, stateless duration endpoint used by the SD video plugin."""
import base64
import concurrent.futures
import hashlib
import hmac
import json
import os
import re
from urllib.parse import urlsplit
from pathlib import Path
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from media_probe import duration_ms

def signing_keys():
    if "SDJ_METER_KEY" in os.environ:  # Isolated host fixture.
        return [os.environ["SDJ_METER_KEY"].encode()]
    return Path("/run/sdj-auth/keys").read_bytes().splitlines()

SLOTS = threading.BoundedSemaphore(4)
POOL = concurrent.futures.ThreadPoolExecutor(max_workers=12)


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def reply(self, code, value):
        raw = json.dumps(value).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def do_GET(self):
        if self.path != "/v1/durations":
            return self.reply(404, {})
        timestamp = self.headers.get("X-Meter-Time", "")
        count = self.headers.get("X-Meter-Parts", "")
        if not count.isdigit() or not 1 <= int(count) <= 28:
            return self.reply(400, {})
        payload = "".join(self.headers.get(f"X-Meter-Media-{i}", "") for i in range(int(count)))
        signature = self.headers.get("X-Meter-Signature", "")
        if not timestamp.isdigit() or abs(time.time()-int(timestamp)) > 90:
            return self.reply(403, {})
        message = (timestamp+"."+payload).encode()
        if not any(hmac.compare_digest(hmac.new(key, message, hashlib.sha256).hexdigest(), signature) for key in signing_keys()):
            return self.reply(403, {})
        started = time.monotonic()
        def trace_id(field):
            value = self.headers.get(field, "")
            return value if re.fullmatch(r"[a-fA-F0-9-]{36}", value) else None

        stats = []
        def finish(code, value, reason):
            print(json.dumps(dict(stage="reference_duration", trace=trace_id("X-Meter-Trace"),
                                  submission=trace_id("X-Meter-Submission"), status=code, reason=reason,
                                  elapsed_ms=round((time.monotonic()-started)*1000),
                                  clips=[v.copy() for v in stats])), flush=True)
            self.reply(code, value)

        if not SLOTS.acquire(blocking=False):
            return finish(503, {}, "busy")
        futures = []
        try:
            urls = json.loads(base64.b64decode(payload, validate=True))
            if not isinstance(urls, list) or not 1 <= len(urls) <= 10 or not all(isinstance(u,str) and 0<len(u)<=8192 for u in urls):
                raise ValueError("invalid media")
            deadline = started + 13
            unique = {}
            for url in urls:
                if url not in unique:
                    host = (urlsplit(url).hostname or "").lower()
                    detail = {"source": hashlib.sha256(host.encode()).hexdigest()[:12]}
                    stats.append(detail)
                    unique[url] = POOL.submit(duration_ms, url, deadline, detail)
                    futures.append(unique[url])
            # A repeated clip is read once but always counted once per occurrence.
            durations = [unique[u].result(timeout=max(0,deadline-time.monotonic())) for u in urls]
            if sum(durations) > 3600000:
                raise ValueError("duration limit exceeded")
            response = (200, {"milliseconds": sum(durations)}, "ok")
        except Exception as exc:
            reason = "deadline" if isinstance(exc, TimeoutError) else "unreadable"
            response = (422, {"error": reason}, type(exc).__name__)
        finally:
            for fut in futures:
                fut.cancel()
            SLOTS.release()
        finish(*response)


if __name__ == "__main__":
    ThreadingHTTPServer(("0.0.0.0", 8040), Handler).serve_forever()
