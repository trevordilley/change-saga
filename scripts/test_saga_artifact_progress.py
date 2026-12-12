import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

SCRIPT = Path(__file__).with_name("saga-artifact-progress.py")
spec = importlib.util.spec_from_file_location("progress", SCRIPT)
progress = importlib.util.module_from_spec(spec)
spec.loader.exec_module(progress)


class ProgressTests(unittest.TestCase):
    def test_counts_are_labeled_and_stale_context_is_ignored(self):
        event = {"at": "now", "state": "running", "elapsed_seconds": 95,
                 "progress": {"origin_accepted": 42, "discovery": {"queued": 12}},
                 "activity": {"active": [{"stage": "native_facts", "elapsed_seconds": 20}]}}
        output = progress.check_output(event)
        self.assertIn("42 accepted", output["title"])
        self.assertIn("last pass boundary", output["summary"])
        self.assertIn("native_facts", output["summary"])
        event["activity"]["active"] = None
        self.assertIn("42 accepted", progress.check_output(event)["title"])
        with tempfile.TemporaryDirectory() as d:
            path = Path(d) / "progress.json"
            path.write_text(json.dumps({"version": 1, "commit": "old", "state": "complete"}))
            self.assertEqual(progress.read_event(path, "new", event), event)
            path.write_text("[]")
            self.assertEqual(progress.read_event(path, "new", event), event)
            path.write_text('{"version":')
            self.assertEqual(progress.read_event(path, "new", event), event)

    def test_check_is_readable_during_execution_and_completion_requires_full_result(self):
        requests = []

        class Handler(BaseHTTPRequestHandler):
            def do_POST(self):
                requests.append((self.command, json.loads(self.rfile.read(int(self.headers["Content-Length"])))))
                self.send_response(200)
                self.end_headers()
                self.wfile.write(b'{"id":123}')

            do_PATCH = do_POST

            def log_message(self, *_):
                pass

        server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            with tempfile.TemporaryDirectory() as d:
                path = Path(d) / "progress.json"
                env = dict(os.environ, GITHUB_TOKEN="test-token", GITHUB_REPOSITORY="owner/repo",
                           SYNC_COMMIT="abc", GITHUB_API_URL=f"http://127.0.0.1:{server.server_port}")
                for state in ("partial", "complete"):
                    requests.clear()
                    child = ("import os,json,pathlib,time; assert 'GITHUB_TOKEN' not in os.environ; "
                             f"pathlib.Path({str(path)!r}).write_text(json.dumps({{'version':1,'commit':'abc','state':'running','progress':{{'origin_accepted':42}},'activity':{{'active':None}}}})); time.sleep(0.2); "
                             f"pathlib.Path({str(path)!r}).write_text(json.dumps({{'version':1,'commit':'abc','state':{state!r}}}))")
                    result = subprocess.run([sys.executable, str(SCRIPT), "--file", str(path), "--check-interval", "0.02", "--", sys.executable, "-c", child],
                                            env=env, capture_output=True, text=True, timeout=10)
                    self.assertEqual(result.returncode, 0, result.stderr)
                    start, finish = requests[0], requests[-1]
                    self.assertEqual(start[0], "POST")
                    self.assertEqual(start[1]["status"], "in_progress")
                    self.assertEqual(start[1]["head_sha"], "abc")
                    self.assertEqual(finish[0], "PATCH")
                    self.assertNotIn("head_sha", finish[1])
                    self.assertTrue(any(r[1]["status"] == "in_progress" and "42 accepted" in r[1]["output"]["title"] for r in requests[1:-1]))
                    self.assertEqual(finish[1]["conclusion"], "success" if state == "complete" else "failure")
        finally:
            server.shutdown()
            server.server_close()
            thread.join()

    def test_telemetry_formatting_failure_cannot_abort_preparation(self):
        check = progress.Check({"GITHUB_TOKEN":"test", "GITHUB_REPOSITORY":"owner/repo", "SYNC_COMMIT":"abc"})
        check.update({"elapsed_seconds": "malformed"})
        self.assertFalse(check.enabled)

    def test_original_renderer_pass_output_and_terminal_manifest(self):
        with tempfile.TemporaryDirectory() as d:
            path=Path(d)/'progress.json'
            manifest=path.with_name('manifest.json')
            script=("import json,pathlib; print('pass=7 accepted=9763 pending=4 state=incomplete',flush=True); "
                    f"pathlib.Path({str(manifest)!r}).write_text(json.dumps({{'report':{{'saga_commit':'abc','state':'complete','elapsed_seconds':12,'passes':8,'progress':{{'origin_accepted':9800}}}}}}))")
            env=dict(os.environ,SYNC_COMMIT='abc');env.pop('GITHUB_TOKEN',None)
            result=subprocess.run([sys.executable,str(SCRIPT),'--file',str(path),'--',sys.executable,'-c',script],env=env,capture_output=True,text=True,timeout=10)
            self.assertEqual(result.returncode,0,result.stderr)
            self.assertIn('pass=7 accepted=9763',result.stdout)
            event=json.loads(path.read_text())
            self.assertEqual(event['state'],'complete')
            self.assertEqual(event['progress']['origin_accepted'],9800)


if __name__ == "__main__":
    unittest.main()
