import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import submit


class SunoDispatchTests(unittest.TestCase):
    def test_at_most_once(self):
        for status in (200, 400, 503, "timeout", "bad_receipt"):
            with self.subTest(status=status), tempfile.TemporaryDirectory() as d, patch.object(submit, "HTTPSConnection") as client:
                connection = client.return_value
                if status == "timeout":
                    connection.getresponse.side_effect = TimeoutError()
                else:
                    response = connection.getresponse.return_value
                    response.status = 200 if status == "bad_receipt" else status
                    response.read.return_value = b"{}" if status == "bad_receipt" else b'{"id":"task_sample"}'
                args = (Path(d), "task_test", "test-only", b'{"model":"suno"}')
                first = submit.submit_once(*args)
                second = submit.submit_once(*args)
                self.assertEqual(connection.request.call_count, 1)
                if status == 200:
                    self.assertEqual(first, (200, {"task_id": "task_sample"}))
                    self.assertEqual(first, second)
                else:
                    self.assertEqual(first[0], 400)
                    self.assertEqual(second, (400, submit.UNKNOWN))
                for item in Path(d).iterdir():
                    self.assertNotIn(b"test-only", item.read_bytes())
                    self.assertNotIn(b"model", item.read_bytes())


if __name__ == "__main__":
    unittest.main()
