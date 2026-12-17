import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import submit


class DispatchTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.directory = Path(tmp.name)
        self.job = {"model": submit.PREFIX + "text-to-image", "input": {"prompt": "cup", "aspect_ratio": "1:1"}}

    def send(self):
        return submit.dispatch(self.directory, "task_" + "a" * 32, "test", json.dumps(self.job).encode())

    @patch("submit.post")
    def test_upload_before_single_dispatch_and_replay(self, post):
        self.job["model"] = submit.PREFIX + "image-edit"
        self.job["input"]["image_urls"] = ["data:image/jpeg;base64,/9j/", "https://example.org/img"]
        ack = 200, {"code": 200, "data": {"taskId": "id"}}
        post.side_effect = [(200, {"code": 200, "data": {"downloadUrl": "https://example.org/new"}}), ack]
        self.assertEqual(self.send(), ack)
        self.assertEqual(self.send(), ack)
        self.job["input"]["prompt"] = "another"
        self.assertEqual(self.send()[0], 409)
        self.assertEqual(post.call_count, 2)
        self.assertEqual(post.call_args.args[-1]["input"]["image_urls"], ["https://example.org/new", "https://example.org/img"])
        for path in self.directory.iterdir():
            self.assertNotIn("image/jpeg", path.read_text())

    @patch("submit.post", side_effect=TimeoutError)
    def test_lost_ack_is_not_retried(self, post):
        for _ in range(2):
            self.assertEqual(self.send(), (200, submit.UNKNOWN))
        post.assert_called_once()

    @patch("submit.post")
    def test_reject_override_and_malformed_reference(self, post):
        self.job["input"]["n"] = 9
        with self.assertRaises(ValueError):
            self.send()
        for value in ["file:///a", "data:image/png;base64,AAAA", "https://user@host/img"]:
            with self.assertRaises(ValueError):
                submit.upload("test", value)
        post.assert_not_called()

    @patch("submit.post", return_value=(200, {"code": 403}))
    def test_explicit_denial_is_safe_to_route(self, post):
        self.assertEqual(self.send()[0], 429)
        post.assert_called_once()


if __name__ == "__main__":
    unittest.main()
