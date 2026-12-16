import hashlib
import io
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from vortelio_cli import __main__ as launcher


class LauncherTests(unittest.TestCase):
    def test_verified_download(self):
        body = b"sample"
        manifest = (hashlib.sha256(body).hexdigest() + "  app\n").encode()
        with tempfile.TemporaryDirectory() as root:
            target = Path(root) / "app"
            for data in (body, b"wrong"):
                with patch("urllib.request.urlopen", side_effect=[io.BytesIO(manifest), io.BytesIO(data)]):
                    if data == body:
                        launcher._download("https://example.org/app", target)
                    else:
                        with self.assertRaises(ValueError):
                            launcher._download("https://example.org/app", target)
                self.assertEqual(target.read_bytes(), body)

    def test_cache_pruning_keeps_newer_versions_and_other_data(self):
        with tempfile.TemporaryDirectory() as root:
            base = Path(root)
            for name in ("0.1.0", "999.0.0", "models", launcher.VERSION):
                (base / name).mkdir()
            with patch.object(launcher, "_cache_dir", return_value=base / launcher.VERSION):
                launcher._prune_old_cache()
            self.assertEqual({p.name for p in base.iterdir()}, {"999.0.0", "models", launcher.VERSION})
