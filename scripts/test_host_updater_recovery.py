import importlib.util
from pathlib import Path
import datetime
import json
import tempfile
import unittest
from unittest import mock

SOURCE = Path(__file__).with_name("host-update-dispatch.py")
spec = importlib.util.spec_from_file_location("dispatcher", SOURCE)
dispatch = importlib.util.module_from_spec(spec)
spec.loader.exec_module(dispatch)


class RecoveryTests(unittest.TestCase):
    def test_installer_does_not_rename_older_application(self):
        self.assertNotIn("--normalize-app-name", SOURCE.with_name("install-host-updater").read_text())

    def test_pending_request_never_reconciles(self):
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            data = root / "data"
            data.mkdir()
            (data / "host-updater-ready.json").write_text(json.dumps(
                {"mode": "native-host-service", "project_dir": td}))
            (data / "host-update-request.json").write_text("{}")
            with mock.patch.object(dispatch.subprocess, "check_output", return_value="inactive") as run:
                self.assertFalse(dispatch.recover_abandoned(root))
                self.assertEqual(run.call_count, 1)

    def test_active_executor_never_reconciles(self):
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            data = root / "data"
            data.mkdir()
            (data / "host-updater-ready.json").write_text(json.dumps(
                {"mode": "native-host-service", "project_dir": td}))
            with mock.patch.object(dispatch.subprocess, "check_output", return_value="activating"):
                self.assertFalse(dispatch.recover_abandoned(root))

    def test_recent_state_remains_active(self):
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            data = root / "data"
            data.mkdir()
            (data / "host-updater-ready.json").write_text(json.dumps(
                {"mode": "native-host-service", "project_dir": td}))
            status = data / "update-status.json"
            status.write_text(json.dumps({"state": "rolling_back", "started_at":
                datetime.datetime.now(datetime.timezone.utc).isoformat()}))
            raw = status.read_bytes()
            with mock.patch.object(dispatch.subprocess, "check_output", return_value="inactive"):
                self.assertFalse(dispatch.recover_abandoned(root))
            self.assertEqual(status.read_bytes(), raw)


if __name__ == "__main__":
    unittest.main()
