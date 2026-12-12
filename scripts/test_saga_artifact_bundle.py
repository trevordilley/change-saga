import hashlib
import importlib.util
import io
from pathlib import Path
import tarfile
import tempfile
import unittest

spec = importlib.util.spec_from_file_location("bundle", Path(__file__).with_name("saga-artifact-bundle.py"))
bundle = importlib.util.module_from_spec(spec)
spec.loader.exec_module(bundle)


class BundleTests(unittest.TestCase):
    def pack(self, root, entries):
        archive = root / bundle.NAME
        with tarfile.open(archive, "w:gz") as output:
            for name, value, kind in entries:
                entry = tarfile.TarInfo(name)
                entry.type = kind
                entry.size = len(value) if kind == tarfile.REGTYPE else 0
                output.addfile(entry, io.BytesIO(value))
        (root / "saga-bundle.sha256").write_text(hashlib.sha256(archive.read_bytes()).hexdigest() + "  " + bundle.NAME + "\n")

    def test_round_trip_keeps_exact_bytes(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            self.pack(root, [("./manifest.json", b'{"version":1}', tarfile.REGTYPE), ("./blobs/abc", b"actual bytes", tarfile.REGTYPE)])
            result = bundle.unpack(root)
            self.assertTrue(result["packed"])
            self.assertEqual((root / "blobs/abc").read_bytes(), b"actual bytes")
            self.assertFalse((root / bundle.NAME).exists())
            self.assertFalse(bundle.unpack(root)["packed"])

    def test_refuses_paths_links_and_missing_manifest(self):
        for name, kind in [("../escape", tarfile.REGTYPE), ("/escape", tarfile.REGTYPE), ("..\\escape", tarfile.REGTYPE), ("C:/escape", tarfile.REGTYPE), ("link", tarfile.SYMTYPE), ("missing", tarfile.REGTYPE)]:
            with self.subTest(name=name), tempfile.TemporaryDirectory() as temp:
                root = Path(temp)
                self.pack(root, [(name, b"refused", kind)])
                with self.assertRaises(ValueError):
                    bundle.unpack(root)
                self.assertEqual(sorted(p.name for p in root.iterdir()), sorted([bundle.NAME, "saga-bundle.sha256"]))

    def test_checksum_and_collision_refused_before_exposing_files(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            self.pack(root, [("manifest.json", b"{}", tarfile.REGTYPE)])
            (root / bundle.NAME).write_bytes(b"damaged")
            with self.assertRaisesRegex(ValueError, "checksum mismatch"):
                bundle.unpack(root)
            self.assertFalse((root / "manifest.json").exists())
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            self.pack(root, [("manifest.json", b"{}", tarfile.REGTYPE)])
            (root / "manifest.json").write_bytes(b"original")
            with self.assertRaises(ValueError):
                bundle.unpack(root)
            self.assertEqual((root / "manifest.json").read_bytes(), b"original")
