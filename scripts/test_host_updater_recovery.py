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
    def test_installer_uses_guarded_completed_update_bridge(self):
        source = SOURCE.with_name("install-host-updater").read_text()
        self.assertNotIn("--normalize-app-name", source)
        self.assertIn('--reconcile-completed-update-name "$ROOT" "$VERSION"', source)

    def test_completed_update_bridge_only_accepts_matching_update(self):
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            data = root / "data"
            data.mkdir()
            path = data / "update-status.json"
            with mock.patch.object(dispatch, "normalize_app_name") as normalize:
                self.assertFalse(dispatch.reconcile_completed_update_name(root, "1.8.8"))
                for state, action, target in (
                    ("rolling_back", "update", "v1.8.8"),
                    ("failed", "update", "v1.8.8"),
                    ("completed", "restart", "v1.8.8"),
                    ("completed", "update", "v1.8.0"),
                ):
                    path.write_text(json.dumps({"state": state, "action": action,
                                                "target_version": target}))
                    self.assertFalse(dispatch.reconcile_completed_update_name(root, "1.8.8"))
                normalize.assert_not_called()
                path.write_text(json.dumps({"state": "completed", "action": "update",
                                            "target_version": "v1.8.8"}))
                self.assertTrue(dispatch.reconcile_completed_update_name(root, "1.8.8"))
                normalize.assert_called_once_with(root, "1.8.8")

    def test_completed_update_bridge_preserves_older_or_unhealthy_container(self):
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            (root / "data").mkdir()
            (root / "data/update-status.json").write_text(json.dumps(
                {"state": "completed", "action": "update", "target_version": "v1.8.8"}))
            for label, env, health in (
                ("1.8.0", "1.8.0", "healthy"),
                ("1.8.8", "1.8.0", "healthy"),
                ("1.8.8", "1.8.8", "starting"),
            ):
                actual = {"Config": {"Labels": {"org.opencontainers.image.version": label},
                                      "Env": ["NPM_BUILD_VERSION=" + env]},
                          "State": {"Health": {"Status": health}}}
                with mock.patch.object(dispatch, "inspect_container", return_value=actual), \
                     mock.patch.object(dispatch.subprocess, "check_output", return_value="cid"), \
                     mock.patch.object(dispatch.subprocess, "run") as run, \
                     mock.patch.object(dispatch, "compose_model") as compose:
                    self.assertFalse(dispatch.reconcile_completed_update_name(root, "1.8.8"))
                    run.assert_not_called()
                    compose.assert_not_called()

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
