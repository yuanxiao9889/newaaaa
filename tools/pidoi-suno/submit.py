"""Single-dispatch POST for Pidoi Suno on the relay's internal network."""
import hashlib
import hmac
import json
import os
import re
import time
from http.client import HTTPSConnection, HTTPException
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

SUBMIT = "/v1/audio/generations"
UNKNOWN = {"error": "Suno submission unconfirmed. Check the existing task before resubmitting."}


def submit_once(directory, request_id, authorization, body):
    # Exclusive creation precedes the network write. Never resend on a lost
    # response, 5xx, process restart or another gateway attempt for this ID.
    marker = directory / request_id
    receipt = marker.with_suffix(".receipt")
    try:
        with marker.open("xb") as pending:
            os.fsync(pending.fileno())
    except FileExistsError:
        if receipt.exists():
            return 200, json.loads(receipt.read_bytes())
        return 400, UNKNOWN
    fd = os.open(directory, os.O_RDONLY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)
    connection = HTTPSConnection("pidoi.com", timeout=45)
    try:
        connection.request("POST", SUBMIT, body, {"Authorization": authorization, "Content-Type": "application/json"})
        response = connection.getresponse()
        if 400 <= response.status < 500 and response.status != 408:
            return 400, {"error": f"Suno submission rejected (HTTP {response.status})"}
        if not 200 <= response.status < 300:
            return 400, UNKNOWN
        result = json.loads(response.read(65536))
        if not isinstance(result, dict):
            return 400, UNKNOWN
        task_id = result.get("task_id") or result.get("id")
        if not isinstance(task_id, str) or not re.fullmatch(r"[a-zA-Z0-9_-]{1,256}", task_id):
            return 400, UNKNOWN
        data = {"task_id": task_id}
        temp = marker.with_suffix(".tmp")
        temp.write_text(json.dumps(data))
        temp.replace(receipt)
        return 200, data
    except (OSError, HTTPException, ValueError):
        return 400, UNKNOWN
    finally:
        connection.close()


class Handler(BaseHTTPRequestHandler):
    timeout = 55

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
        ident = self.headers.get("Idempotency-Key", "")
        if self.path != SUBMIT or not re.fullmatch(r"task_[A-Za-z0-9_-]{32}", ident):
            return self.reply(400, {"error": "Invalid Suno dispatch"})
        try:
            length = int(self.headers.get("Content-Length", "0"))
            if not 0 < length <= 131072:
                raise ValueError()
            body = self.rfile.read(length)
            if len(body) != length or json.loads(body).get("model") != "suno":
                raise ValueError()
        except (ValueError, AttributeError):
            return self.reply(400, {"error": "Invalid Suno request"})
        self.reply(*submit_once(self.server.directory, ident, auth, body))


class Server(ThreadingHTTPServer):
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
