#!/usr/bin/env python3
"""Exercise discovery's real foreground TTY against private loopback fixtures."""

import argparse
import errno
import fcntl
import http.server
import json
import os
import pathlib
import pty
import re
import select
import signal
import struct
import subprocess
import sys
import tempfile
import termios
import threading
import time

ANSI = re.compile(r"\x1b\[[0-?]*[ -/]*[@-~]")


class Fixture(http.server.BaseHTTPRequestHandler):
    sequence = 0

    def log_message(self, *_):
        pass

    def do_POST(self):
        self.rfile.read(int(self.headers.get("Content-Length", 0)))
        self.send_response(200)
        self.end_headers()
        self.wfile.write(json.dumps({"status": "ok", "solution": {
            "cookies": [{"name": "cf_clearance", "value": "fixture"}],
            "userAgent": "Fixture/1",
        }}).encode())

    def do_GET(self):
        status = 200
        if self.path == "/sequence":
            Fixture.sequence += 1
            status = {1: 403, 2: 200, 3: 429}.get(Fixture.sequence, 200)
            if Fixture.sequence >= 4:
                time.sleep(3)
        elif self.path == "/hang":
            time.sleep(3)
        elif self.path != "/stable":
            status = 204
        self.send_response(status)
        self.send_header("Content-Type", "text/html")
        self.end_headers()
        try:
            self.wfile.write(b"<main>pear</main>")
        except (BrokenPipeError, ConnectionResetError):
            pass


def tty_run(binary, args, env, keys=False, cancel=False, stdin=None):
    gate_read, gate_write = os.pipe()
    pid, master = pty.fork()
    if pid == 0:
        os.close(gate_write)
        os.read(gate_read, 1)
        os.close(gate_read)
        if stdin is not None:
            os.dup2(stdin.fileno(), 0)
        os.execve(binary, [binary, *args], env)
    os.close(gate_read)
    original = termios.tcgetattr(master)
    fcntl.ioctl(master, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 100, 0, 0))
    os.write(gate_write, b"1")
    os.close(gate_write)
    data = bytearray()
    toggled = collapsed = interrupted = resized = False
    deadline = time.monotonic() + 25
    status = None
    try:
        while time.monotonic() < deadline:
            ready, _, _ = select.select([master], [], [], 0.1)
            if ready:
                try:
                    chunk = os.read(master, 65536)
                except OSError as exc:
                    if exc.errno != errno.EIO:
                        raise
                    break
                if not chunk:
                    break
                data.extend(chunk)
            text = ANSI.sub("", data.decode(errors="replace"))
            if keys and "d show details" in text and not toggled:
                os.write(master, b"d")
                toggled = True
            if toggled and "d hide details" in text and not resized:
                fcntl.ioctl(master, termios.TIOCSWINSZ, struct.pack("HHHH", 8, 24, 0, 0))
                os.kill(pid, signal.SIGWINCH)
                resized = True
            if resized and "User-Agent:" in text and not collapsed:
                fcntl.ioctl(master, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 100, 0, 0))
                os.write(master, b"d")
                collapsed = True
            if cancel and "/3 plain" in text and not interrupted:
                os.write(master, b"\x03")
                interrupted = True
        else:
            raise AssertionError("interactive discovery did not exit without waiting")
        _, status = os.waitpid(pid, 0)
        assert termios.tcgetattr(master) == original, "terminal modes were not restored"
    finally:
        if status is None:
            os.kill(pid, signal.SIGKILL)
            os.waitpid(pid, 0)
        os.close(master)
    text = ANSI.sub("", data.decode(errors="replace")).replace("\r", "")
    if keys:
        assert toggled and collapsed, "details did not expand and collapse"
    if cancel:
        assert interrupted and os.waitstatus_to_exitcode(status) == 1, text
        assert "Stopped: cancelled" in text, text
    assert b"\x1b[?25h\x1b[?1049l" in data, "terminal screen/cursor not restored"
    return text, bytes(data), os.waitstatus_to_exitcode(status)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", required=True)
    args = parser.parse_args()
    binary = os.path.abspath(args.binary)
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Fixture)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        with tempfile.TemporaryDirectory(prefix="hobot-terminal-") as temporary:
            root = pathlib.Path(temporary)
            env = dict(os.environ, HOME=temporary, XDG_CONFIG_HOME=temporary,
                       TERM="xterm-256color", NO_COLOR="1")
            config_root = root / "Library/Application Support" if sys.platform == "darwin" else root
            config_dir = config_root / "hobot"
            config_dir.mkdir(parents=True)
            source = f"http://127.0.0.1:{server.server_port}"
            config = {"request_defaults": {"timeout_ms": 2000},
                      "diagnose": {"budget": "15s", "solvers": []}}
            config_file = config_dir / "diagnose.json"
            config_file.write_text(json.dumps(config))
            # JSON must remain portable and must never create local replay IDs.
            structured = subprocess.run([binary, "discover", "--url", source + "/stable", "--json"],
                                        env=env, capture_output=True, timeout=20)
            report = json.loads(structured.stdout)
            if report.get("stop_reason") == "headers_unavailable":
                if os.environ.get("HOBOT_REQUIRE_CHROME") == "1":
                    raise AssertionError("Chromium is required for terminal integration checks")
                print("Terminal fixture skipped: Chromium/display unavailable")
                return
            assert structured.returncode == 0 and len(report["attempts"]) == 3, report
            assert not (config_dir / "replays").exists(), "JSON created replay records"
            assert b"\x1b" not in structured.stdout
            text, raw, code = tty_run(binary, ["discover", "--url", source + "/stable"], env, keys=True)
            assert code == 0 and "200 Matched" in text, text
            assert not re.search(rb"\x1b\[[0-9;]*m", raw), "NO_COLOR ignored"
            ids = re.findall(r"hobot fetch --replay ([0-9a-f]{24})", text)
            assert len(ids) == 3, text
            for replay_id in ids:
                replay = subprocess.run([binary, "fetch", "--replay", replay_id], env=env,
                                        capture_output=True, timeout=15)
                assert replay.returncode == 0 and b"<main>pear</main>" in replay.stdout, replay
            config["diagnose"]["solvers"] = [{"name": "fixture", "url": source}]
            config_file.write_text(json.dumps(config))
            text, _, code = tty_run(binary, ["discover", "--url", source + "/sequence"], env)
            assert code == 0, text
            for verdict in ["403 Forbidden", "200 Matched", "429 Rate limit", "Timeout"]:
                assert verdict in text, (verdict, text)
            config["diagnose"]["solvers"] = []
            config_file.write_text(json.dumps(config))
            tty_run(binary, ["discover", "--url", source + "/hang"], env, cancel=True)
            with tempfile.TemporaryFile() as redirected:
                redirected.write(b"untouched stdin")
                redirected.seek(0)
                colored_env = {key: value for key, value in env.items() if key != "NO_COLOR"}
                text, raw, code = tty_run(binary, ["discover", "--url", source + "/stable"], colored_env, stdin=redirected)
                assert b"\x1b[32m" in raw, "default colors missing"
                assert code == 0 and "stdin is not interactive" in text, text
                assert redirected.read() == b"untouched stdin", "redirected stdin was consumed"
            print("Terminal fixtures passed: resize, d, Ctrl+C, NO_COLOR, replay, JSON and redirected stdin")
    finally:
        server.shutdown()
        server.server_close()


if __name__ == "__main__":
    main()
