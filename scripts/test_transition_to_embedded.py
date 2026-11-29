import importlib.util
import unittest
from pathlib import Path

spec = importlib.util.spec_from_file_location("transition", Path(__file__).with_name("transition-to-embedded.py"))
migration = importlib.util.module_from_spec(spec)
spec.loader.exec_module(migration)

class TransitionTests(unittest.TestCase):
    def fixture(self):
        old = Path("/opt/npm-improved-secondary")
        app = {"image": "${NPM_IMAGE}", "environment": {"NPM_ADMIN_PORT": "81", "TZ": "America/New_York"},
               "ports": [{"target": 80, "published": "80"}, {"target": 443, "published": "443"},
                         {"target": 81, "published": "8181"}],
               "volumes": [{"type": "bind", "source": str(old / "data"), "target": "/data"},
                           {"type": "bind", "source": str(old / "letsencrypt"), "target": "/etc/letsencrypt"}]}
        return old, {"name": "legacy", "services": {"app": app}}

    def test_preserve_mounts_and_management_port(self):
        old, model = self.fixture()
        candidate = migration.candidate_model(model, model, old)
        app = candidate["services"]["app"]
        self.assertEqual(candidate["name"], "npm-improved")
        self.assertEqual(app["image"], "${NPM_IMAGE}")
        self.assertEqual(app["container_name"], "npm-improved")
        self.assertEqual(app["network_mode"], "host")
        self.assertNotIn("ports", app)
        self.assertEqual(app["environment"]["NPM_ADMIN_PORT"], "8181")
        self.assertEqual(app["environment"]["TZ"], "America/New_York")
        self.assertEqual({x["target"]: x["source"] for x in app["volumes"]}, {
            "/data": "/opt/npm-improved/data", "/etc/letsencrypt": "/opt/npm-improved/letsencrypt",
            "/run/npm-improved/project": "/opt/npm-improved", "/var/run/docker.sock": "/var/run/docker.sock"})

    def test_bundled_database_keeps_engine_and_data(self):
        for image, port, directory, target, prefix in [
            ("mariadb:11", 3306, "mariadb", "/var/lib/mysql", "DB_MYSQL_"),
            ("postgres:17", 5432, "postgres", "/var/lib/postgresql/data", "DB_POSTGRES_"),
        ]:
            old, model = self.fixture()
            model["services"]["app"]["environment"][prefix + "HOST"] = "db"
            model["services"]["app"]["environment"][prefix + "PORT"] = str(port)
            model["services"]["app"]["depends_on"] = {"db": {"condition": "service_healthy"}}
            model["services"]["db"] = {"image": image, "volumes": [{"type":"bind", "source":str(old / directory), "target":target}]}
            candidate = migration.candidate_model(model, model, old)
            self.assertEqual(candidate["services"]["db"]["image"], image)
            self.assertEqual(candidate["services"]["db"]["volumes"][0]["source"], "/opt/npm-improved/" + directory)
            self.assertEqual(candidate["services"]["db"]["ports"], [{"host_ip":"127.0.0.1","target":port,"published":str(port),"protocol":"tcp"}])
            self.assertEqual(candidate["services"]["app"]["environment"][prefix + "HOST"], "127.0.0.1")
            self.assertEqual(candidate["services"]["app"]["environment"][prefix + "PORT"], str(port))

    def test_remapped_proxy_ports_rejected(self):
        old, model = self.fixture()
        model["services"]["app"]["ports"][0]["published"] = "8080"
        with self.assertRaises(RuntimeError):
            migration.candidate_model(model, model, old)

    def test_restricted_port_not_expanded(self):
        old, model = self.fixture()
        model["services"]["app"]["ports"][2]["host_ip"] = "127.0.0.1"
        with self.assertRaises(RuntimeError):
            migration.candidate_model(model, model, old)

    def test_unrelated_environment_retained(self):
        out = migration.candidate_env("TZ=America/New_York\nNPM_IMAGE=old\n# preserved\nCOMPOSE_FILE=old\n", "new")
        self.assertIn("TZ=America/New_York\n", out)
        self.assertIn("# preserved\n", out)
        self.assertNotIn("NPM_IMAGE=old", out)
        self.assertNotIn("COMPOSE_FILE=", out)

    def test_cluster_identity_and_peer_loss_rejected(self):
        row = {"value": "enabled", "meta": {"role": "primary", "node_id": "primary", "peers": [{"node_id": "secondary"}]}}
        before = ({"proxy_host": 2}, row, "secret")
        migration.verify_identity(before, before)
        for changed in [
            ({"proxy_host": 1}, row, "secret"),
            (before[0], {"value": "enabled", "meta": dict(row["meta"], role="secondary")}, "secret"),
            (before[0], {"value": "enabled", "meta": dict(row["meta"], peers=[])}, "secret"),
            (before[0], row, "changed")
        ]:
            with self.assertRaises(RuntimeError):
                migration.verify_identity(before, changed)

if __name__ == "__main__":
    unittest.main()
