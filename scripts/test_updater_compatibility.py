import importlib.util
from pathlib import Path
import unittest

def module(name, filename):
    spec = importlib.util.spec_from_file_location(name, Path(__file__).with_name(filename))
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod

dispatch = module("dispatch", "host-update-dispatch.py")

class CompatibilityTests(unittest.TestCase):
    def setUp(self):
        self.tag = "v1.8.5"
        self.asset = {"name": "npm-improved-v1.8.5-transition.py", "size": 123,
                      "digest": "sha256:" + "b" * 64}
        self.release = {"tag_name": self.tag, "draft": False, "prerelease": False,
                        "target_commitish": "a" * 40, "assets": [self.asset]}
        self.image = {"Config": {"Labels": {
            "io.gigabytegrove.npmi.deployment": "self-contained-host",
            "org.opencontainers.image.revision": "a" * 40,
            "org.opencontainers.image.version": "1.8.5"}},
            "RootFS": {"Layers": ["layer"]}}

    def test_exact_official_embedded_asset(self):
        self.assertEqual(dispatch.transition_asset(self.release, self.tag, self.image), self.asset)

    def test_wrong_label_rejected_by_transition_route(self):
        self.image["Config"]["Labels"]["io.gigabytegrove.npmi.deployment"] = "single-container-host"
        with self.assertRaises(ValueError):
            dispatch.transition_asset(self.release, self.tag, self.image)

    def test_wrong_revision_rejected(self):
        self.image["Config"]["Labels"]["org.opencontainers.image.revision"] = "c" * 40
        with self.assertRaises(ValueError):
            dispatch.transition_asset(self.release, self.tag, self.image)

    def test_missing_or_duplicate_asset_rejected(self):
        for assets in ([], [self.asset, self.asset]):
            self.release["assets"] = assets
            with self.assertRaises(ValueError):
                dispatch.transition_asset(self.release, self.tag, self.image)

    def test_unbounded_or_unsigned_asset_rejected(self):
        for asset in (dict(self.asset, size=2*1024*1024), dict(self.asset, digest=None)):
            self.release["assets"] = [asset]
            with self.assertRaises(ValueError):
                dispatch.transition_asset(self.release, self.tag, self.image)

if __name__ == "__main__":
    unittest.main()
