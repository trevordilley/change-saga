import importlib.util
import json
from pathlib import Path
import tempfile
import unittest

spec=importlib.util.spec_from_file_location("seed",Path(__file__).with_name("saga-artifact-seed.py"))
seed=importlib.util.module_from_spec(spec)
spec.loader.exec_module(seed)


class SeedTests(unittest.TestCase):
    def test_scheduling_seed_keeps_original_context_and_wire_records(self):
        target="a"*40
        with tempfile.TemporaryDirectory() as d:
            root=Path(d)
            records=[{"key":"owned/wire","sha256":"untouched"}]
            report={"saga_commit":target,"source_commit":target,"progress":{"context":"same"},"units":{"sample":1},"diagnostics":{"sample":2}}
            manifest={"version":1,"report":report,"frontiers":{"same":{"nodes":[1]},"other":{"nodes":[2]}},"records":records}
            (root/'manifest.json').write_text(json.dumps(manifest))
            result=seed.prepare(root,target,"b"*40)
            after=json.loads((root/'manifest.json').read_text())
            self.assertEqual(after['records'],records)
            self.assertEqual(after['frontiers'],{'same':{'nodes':[1]}})
            self.assertEqual(after['report']['progress'],{'context':'same'})
            self.assertEqual(json.loads((root/'seed-report.json').read_text())['diagnostics'],{'sample':2})
            self.assertEqual(result['producer_commit'],"b"*40)
            self.assertEqual(seed.prepare(root,target,"c"*40)['producer_commit'],"b"*40)

    def test_mismatched_target_is_refused_without_rewriting(self):
        with tempfile.TemporaryDirectory() as d:
            root=Path(d);path=root/'manifest.json'
            original=json.dumps({'version':1,'report':{'saga_commit':'wrong','source_commit':'wrong'},'records':[]})
            path.write_text(original)
            with self.assertRaises(ValueError):seed.prepare(root,'a'*40,'b'*40)
            self.assertEqual(path.read_text(),original)
