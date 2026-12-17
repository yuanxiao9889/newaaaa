"""Relay-internal Grok submission. No public ports, result storage or polling."""
import base64
import hashlib
import hmac
import json
import os
import re
import threading
import time
import uuid
from http.client import HTTPSConnection, HTTPException
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import urlsplit

SUBMIT = "/api/v1/jobs/createTask"
PREFIX = "grok-imagine-image-2-0/"
UNKNOWN = {"code": 0, "msg": "Grok submission unconfirmed"}
MAX_BYTES = 30 * 1024 * 1024
BUSY = {"error": "Grok image provider unavailable"}


def post(host, path, auth, obj):
    connection = HTTPSConnection(host, timeout=45)
    try:
        connection.request("POST", path, json.dumps(obj, separators=(",", ":")).encode(),
                           {"Authorization": auth, "Content-Type": "application/json"})
        response = connection.getresponse()
        if response.status != 200:
            return response.status, {}
        data = json.loads(response.read(65536))
        return response.status, data if isinstance(data, dict) else {}
    finally:
        connection.close()


def secure_url(value):
    if not isinstance(value, str) or len(value) > 8192 or re.search(r'[\s\\]', value):
        return False
    url = urlsplit(value)
    return url.scheme == "https" and bool(url.hostname) and url.username is None


def upload(auth, value):
    # Do not fetch client URLs here. Only the fixed Kie upload host gets a key.
    if secure_url(value):
        return value
    header, encoded = value.split(",", 1)
    ext = {"data:image/jpeg;base64": "jpg", "data:image/png;base64": "png",
           "data:image/webp;base64": "webp"}.get(header.lower())
    if not ext or not 0 < len(encoded) <= MAX_BYTES * 4 // 3:
        raise ValueError()
    image = base64.b64decode(encoded, validate=True)
    if not image.startswith({"jpg": b"\xff\xd8\xff", "png": b"\x89PNG\r\n\x1a\n", "webp": b"RIFF"}[ext]):
        raise ValueError()
    if ext == "webp" and image[8:12] != b"WEBP":
        raise ValueError()
    status, reply = post("kieai.redpandaai.co", "/api/file-base64-upload", auth,
                         {"base64Data": value, "uploadPath": "images", "fileName": uuid.uuid4().hex + "." + ext})
    url = (reply.get("data") or {}).get("downloadUrl")
    if status != 200 or reply.get("code") != 200 or not secure_url(url):
        raise OSError("Upload failed")
    return url


def validate(job):
    if not isinstance(job, dict) or set(job) != {"model", "input"}:
        raise ValueError()
    edit = job["model"] == PREFIX + "image-edit"
    params = job["input"]
    if not edit and job["model"] != PREFIX + "text-to-image":
        raise ValueError()
    fields = {"prompt", "aspect_ratio"}
    if edit:
        fields.add("image_urls")
    if not isinstance(params, dict) or set(params) != fields:
        raise ValueError()
    if not isinstance(params["prompt"], str) or not params["prompt"].strip() or len(params["prompt"]) > 8000:
        raise ValueError()
    ratio = params["aspect_ratio"]
    if ratio not in ("1:1", "3:2", "2:3", "16:9", "9:16") and not (edit and ratio == "auto"):
        raise ValueError()
    if edit:
        refs = params["image_urls"]
        if not isinstance(refs, list) or not 1 <= len(refs) <= 5 or not all(isinstance(x, str) for x in refs):
            raise ValueError()


def sync_directory(directory):
    if os.name == "nt":  # No directory descriptors in the Windows CRT.
        return
    fd = os.open(directory, os.O_RDONLY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def dispatch(directory, ident, auth, raw):
    if not re.fullmatch(r"task_[A-Za-z0-9_-]{32}", ident):
        raise ValueError()
    job = json.loads(raw)
    validate(job)
    digest = hashlib.sha256(raw).hexdigest()
    marker = directory / ident
    receipt = marker.with_suffix(".receipt")
    # Never let a missing acknowledgement be classified as a confirmed HTTP
    # rejection. A malformed success stops gateway failover after dispatch.
    try:
        with marker.open("x") as f:
            f.write(digest)
            f.flush()
            os.fsync(f.fileno())
    except FileExistsError:
        if marker.read_text() != digest:
            return 409, {"error": "Conflicting image request"}
        return (200, json.loads(receipt.read_bytes())) if receipt.exists() else (200, UNKNOWN)
    sync_directory(directory)
    params = job["input"]
    if "image_urls" in params:
        try:
            params["image_urls"] = [upload(auth, ref) for ref in params["image_urls"]]
        except (OSError, HTTPException, AttributeError):
            return 429, {"error": "Grok reference upload failed"}
    try:
        status, result = post("api.kie.ai", SUBMIT, auth, job)
        code = result.get("code") if status == 200 else status
        task_id = (result.get("data") or {}).get("taskId")
        if code != 200 and not task_id:
            if code in (401, 402, 403, 429):
                return 429, BUSY
            if code in (400, 413, 422):
                return 400, {"error": "Grok image submission rejected"}
        if code != 200 or not isinstance(task_id, str) or not re.fullmatch(r"[A-Za-z0-9_-]{1,256}", task_id):
            return 200, UNKNOWN
        ack = {"code": 200, "data": {"taskId": task_id}}
        temp = marker.with_suffix(".tmp")
        with temp.open("x") as f:
            json.dump(ack, f)
            f.flush()
            os.fsync(f.fileno())
        temp.replace(receipt)
        sync_directory(directory)
        return 200, ack
    except (OSError, HTTPException, ValueError, AttributeError):
        return 200, UNKNOWN


class Handler(BaseHTTPRequestHandler):
    timeout = 60

    def log_message(self, *args):
        pass

    def reply(self, status, data):
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(json.dumps(data).encode())

    def do_POST(self):
        auth = self.headers.get("Authorization", "")
        if not hmac.compare_digest(hashlib.sha256(auth.encode()).hexdigest(), self.server.auth_digest):
            return self.reply(403, {"error": "Forbidden"})
        if self.path != SUBMIT or self.headers.get("Transfer-Encoding"):
            return self.reply(400, {"error": "Invalid Grok request"})
        if not self.server.slots.acquire(False):
            return self.reply(429, BUSY)
        try:
            size = int(self.headers.get("Content-Length", "0"))
            if not 0 < size <= 64 * 1024 * 1024:
                raise ValueError()
            raw = self.rfile.read(size)
            if len(raw) != size:
                raise ValueError()
            self.reply(*dispatch(self.server.directory, self.headers.get("Idempotency-Key", ""), auth, raw))
        except ValueError:
            self.reply(400, {"error": "Invalid Grok image or request"})
        finally:
            self.server.slots.release()


class Server(ThreadingHTTPServer):
    slots = threading.BoundedSemaphore(3)

    def service_actions(self):
        now = time.time()
        if now < getattr(self, "cleanup_at", 0):
            return
        self.cleanup_at = now + 3600
        for path in self.directory.glob("task_*"):
            if path.stat().st_mtime < now - 7 * 86400:
                path.unlink(missing_ok=True)


if __name__ == "__main__":
    with Server(("0.0.0.0", 8080), Handler) as server:
        server.directory = Path("/state")
        server.auth_digest = os.environ["AUTH_DIGEST"]
        server.serve_forever()
