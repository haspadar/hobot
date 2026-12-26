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
    solver_calls = 0

    def log_message(self, *_):
        pass

    def do_POST(self):
        self.rfile.read(int(self.headers.get("Content-Length", 0)))
        if self.path == "/retry/v1":
            Fixture.solver_calls += 1
            if Fixture.solver_calls == 2:
                time.sleep(10)
            if Fixture.solver_calls <= 2:
                self.send_response(503)
                self.end_headers()
                return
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
            if Fixture.sequence >= 5:
                time.sleep(15)
        elif self.path == "/early":
            Fixture.sequence += 1
            if Fixture.sequence >= 2:
                time.sleep(2)
        elif self.path == "/hang":
            time.sleep(15)
        elif self.path != "/stable":
            status = 204
        self.send_response(status)
        self.send_header("Content-Type", "text/html")
        self.end_headers()
        try:
            self.wfile.write(b"<main>pear</main>")
        except (BrokenPipeError, ConnectionResetError):
            pass


class Terminal:
    read_size = 65536
    drain_limit = 32
    read_bytes = staticmethod(os.read)

    def __init__(self, binary, args, env, stdin=None, stdout=None, background=False):
        import pyte
        gate_read, gate_write = os.pipe()
        self.pid, self.fd = pty.fork()
        if self.pid == 0:
            os.close(gate_write)
            os.read(gate_read, 1)
            os.close(gate_read)
            if background:
                # Preserve a foreground controlling terminal while the command
                # executes in a separate background process group.
                child = os.fork()
                if child:
                    _, status = os.waitpid(child, 0)
                    os._exit(os.waitstatus_to_exitcode(status))
                os.setpgid(0, 0)
            if stdin is not None:
                os.dup2(stdin.fileno(), 0)
            if stdout is not None:
                os.dup2(stdout.fileno(), 1)
            os.execve(binary, [binary, *args], env)
        os.close(gate_read)
        self.original = termios.tcgetattr(self.fd)
        self.raw = bytearray()
        self.status = None
        self.screen = pyte.Screen(100, 24)
        self.stream = pyte.ByteStream(self.screen)
        self.resize(100, 24)
        os.write(gate_write, b"1")
        os.close(gate_write)

    @property
    def text(self):
        return "\n".join(self.screen.display)

    def resize(self, width, height):
        self.screen.resize(height, width)
        fcntl.ioctl(self.fd, termios.TIOCSWINSZ, struct.pack("HHHH", height, width, 0, 0))
        os.kill(self.pid, signal.SIGWINCH)

    def read(self, timeout=0.1, deadline=None):
        if deadline is not None:
            if time.monotonic() >= deadline:
                return True
            timeout = min(timeout, max(0, deadline - time.monotonic()))
        if not select.select([self.fd], [], [], timeout)[0]:
            return True
        received = False
        # A PTY read can stop halfway through an already queued redraw. Drain
        # a bounded batch so continuous output cannot starve the outer deadline.
        for _ in range(self.drain_limit):
            if deadline is not None and time.monotonic() >= deadline:
                return True
            try:
                data = self.read_bytes(self.fd, self.read_size)
            except OSError as exc:
                if exc.errno != errno.EIO:
                    raise
                return received
            if not data:
                return received
            received = True
            self.raw.extend(data)
            self.stream.feed(data)
            if not select.select([self.fd], [], [], 0)[0]:
                return True
        return True

    def wait(self, predicate, timeout=35):
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            if predicate(self.text):
                return
            if not self.read(deadline=deadline):
                raise AssertionError("CLI exited before expected screen: " + self.text)
        raise AssertionError("Timed out waiting for screen: " + self.text)

    def send(self, data):
        os.write(self.fd, data)

    def click(self, label):
        self.wait(lambda text: label in text)
        row = next(i for i, line in enumerate(self.screen.display) if label in line)
        self.send(f"\x1b[<0;3;{row + 1}M\x1b[<0;3;{row + 1}m".encode())

    def finish(self, tree=True, timeout=35):
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            if not self.read(deadline=deadline):
                break
        else:
            raise AssertionError("CLI did not exit: " + self.text)
        _, self.status = os.waitpid(self.pid, 0)
        assert termios.tcgetattr(self.fd) == self.original, "terminal modes not restored"
        if tree:
            assert b"?1049l" in self.raw and b"?25h" in self.raw, "screen/cursor not restored"
        return os.waitstatus_to_exitcode(self.status)

    def close(self):
        if self.status is None:
            try:
                os.kill(self.pid, signal.SIGKILL)
                os.close(self.fd)
                self.fd = -1
                os.waitpid(self.pid, 0)
            except ProcessLookupError:
                pass
        if self.fd >= 0:
            os.close(self.fd)




def proxies_expanded(text):
    rows = text.splitlines()
    direct = next((i for i, line in enumerate(rows) if "Selected: direct" in line), None)
    headers = next((i for i, line in enumerate(rows) if "Headers" in line), None)
    return "▼ Proxies" in text and direct is not None and headers is not None and headers > direct


def check_busy_terminal_budget():
    """An actually infinite, always-readable source must yield to the caller."""
    import pyte
    with open("/dev/zero", "rb", buffering=0) as source:
        terminal = Terminal.__new__(Terminal)
        terminal.fd = source.fileno()
        terminal.read_size = 1
        terminal.drain_limit = 3
        terminal.raw = bytearray()
        terminal.stream = pyte.ByteStream(pyte.Screen(1, 1))
        reads = 0

        def guarded_read(fd, size):
            nonlocal reads
            reads += 1
            if reads > terminal.drain_limit:
                raise AssertionError("continuous output did not yield at the drain budget")
            return os.read(fd, size)

        terminal.read_bytes = guarded_read
        terminal.read(timeout=0)
        counts = [reads]
        # An expired outer deadline must not consume even one more byte.
        terminal.read(timeout=0, deadline=-1)
        counts.append(reads)
        assert counts == [3, 3], counts


def check_proxy_redraw_predicate():
    partial = "▼ Proxies\n▶ Headers\n▼ Attempts"
    complete = "▼ Proxies\n  ▶ Selected: direct\n▶ Headers\n▼ Attempts"
    assert [proxies_expanded(partial), proxies_expanded(complete)] == [False, True]


def check_fragmented_redraw():
    """A visible fold marker is not a complete redraw or a stable mouse row."""
    import pyte
    read_fd, write_fd = os.pipe()
    terminal = Terminal.__new__(Terminal)
    terminal.fd = read_fd
    terminal.read_size = 1024
    terminal.raw = bytearray()
    terminal.screen = pyte.Screen(100, 24)
    terminal.stream = pyte.ByteStream(terminal.screen)
    clicks = []
    terminal.send = clicks.append
    terminal.stream.feed(("\x1b[1;1H▶ Proxies\x1b[2;1H▶ Headers"
                          "\x1b[3;1H▼ Attempts").encode())
    # Model the actual macOS PTY split: the expanded marker arrives before
    # the inserted detail row and the moved Headers row, all already queued.
    first = "\x1b[1;1H▼ Proxies".encode().ljust(1024, b"\x00")
    rest = ("\x1b[2;1H\x1b[2K  ▶ Selected: direct\x1b[3;1H\x1b[2K▶ Headers"
            "\x1b[4;1H\x1b[2K▼ Attempts").encode()
    try:
        os.write(write_fd, first + rest)
        terminal.wait(lambda text: "▼ Proxies" in text)
        terminal.click("Headers")
        expected = b"\x1b[<0;3;3M\x1b[<0;3;3m"
        assert clicks == [expected], f"fragmented redraw used a stale mouse row: {clicks!r}"
    finally:
        os.close(read_fd)
        os.close(write_fd)


def tty_run(binary, args, env, exercise=False, cancel=None, stdin=None, tree=True,
            background=False, narrow=False):
    terminal = Terminal(binary, args, env, stdin=stdin, background=background)
    try:
        if exercise:
            terminal.wait(lambda text: "Headers  capturing" in text or "running" in text)
            terminal.wait(lambda text: "Selected: direct" in text)
            terminal.click("Proxies")
            terminal.wait(lambda text: "▶ Proxies" in text)
            terminal.click("Proxies")
            terminal.wait(proxies_expanded)
            terminal.wait(lambda text: "User-Agent:" in text)
            terminal.click("Headers")
            terminal.wait(lambda text: "▶ Headers" in text)
            terminal.click("Headers")
            terminal.wait(lambda text: "▼ Headers" in text)
            terminal.click("Attempts")
            terminal.wait(lambda text: "▶ Attempts" in text)
            # Two clicks within the library's double-click interval must both toggle.
            time.sleep(0.1)
            terminal.click("Attempts")
            terminal.wait(lambda text: "▼ Attempts" in text)
            terminal.resize(24, 8)
            terminal.read(0.2)
            terminal.resize(100, 24)
        if cancel:
            terminal.wait(lambda text: "1/3" in text and "HTTP" in text)
            if cancel == "key":
                terminal.send(b"\x03")
            else:
                os.kill(terminal.pid, signal.SIGTERM)
        elif narrow:
            terminal.wait(lambda text: "Chromium headless" in text and "running" in text)
            terminal.click("TLS profile")
            terminal.wait(lambda text: "[ Copy JSON ]" in text and "▶ JSON" in text)
            terminal.click("▶ JSON")
            terminal.wait(lambda text: "▼ JSON" in text and '"mode"' in text)
            terminal.click("▼ JSON")
            terminal.click("TLS profile")
            terminal.resize(24, 16)
            terminal.wait(lambda text: "403 HTTP" in text and "200 TLS" in text and "429 HTTP+S" in text)
            terminal.resize(100, 24)
            terminal.wait(lambda text: any("Skip (s)" in line and "Total" in line
                                           for line in terminal.screen.display))
            row = next(i for i, line in enumerate(terminal.screen.display) if "Skip (s)" in line)
            assert row > 0 and "Chromium" in terminal.screen.display[row-1], terminal.screen.display
            col = terminal.screen.display[row].index("Skip (s)") + 1
            assert col <= 4, terminal.screen.display
            terminal.send(f"\x1b[<0;{col};{row+1}M\x1b[<0;{col};{row+1}m".encode())
        code = terminal.finish(tree=tree)
        text = ANSI.sub("", terminal.raw.decode(errors="replace")).replace("\r", "")
        if cancel:
            restored = ANSI.sub("", terminal.raw.split(b"?1049l")[-1].decode(errors="replace"))
            assert code == 1 and "Stopped: cancelled" in restored, restored
            assert "Attempts  1/3" in restored and "HTTP" in restored and "Cancelled" in restored, restored
        return text, bytes(terminal.raw), code
    finally:
        terminal.close()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", required=True)
    args = parser.parse_args()
    binary = os.path.abspath(args.binary)
    check_fragmented_redraw()
    check_busy_terminal_budget()
    check_proxy_redraw_predicate()
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Fixture)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        with tempfile.TemporaryDirectory(prefix="hobot-terminal-") as temporary:
            root = pathlib.Path(temporary)
            env = dict(os.environ, HOME=temporary, TMPDIR=temporary, HOBOT_REPORT_DIR="", XDG_CONFIG_HOME=temporary, XDG_CACHE_HOME=temporary,
                       TERM="xterm-256color", NO_COLOR="1")
            config_root = root / "Library/Application Support" if sys.platform == "darwin" else root
            config_dir = config_root / "hobot"
            config_dir.mkdir(parents=True)
            source = f"http://127.0.0.1:{server.server_port}"
            config = {"request_defaults": {"timeout_ms": 10000},
                      "diagnose": {"budget": "45s", "solvers": []}}
            config_file = config_dir / "diagnose.json"
            config_file.write_text(json.dumps(config))
            # JSON must remain portable and must never create local replay IDs.
            structured = subprocess.run([binary, "discover", "--url", source + "/stable", "--json"],
                                        env=env, capture_output=True, timeout=40)
            report = json.loads(structured.stdout)
            if report.get("stop_reason") == "headers_unavailable":
                if os.environ.get("HOBOT_REQUIRE_CHROME") == "1":
                    raise AssertionError("Chromium is required for terminal integration checks")
                print("Terminal fixture skipped: Chromium unavailable")
                return
            assert structured.returncode == 0 and len(report["attempts"]) == 3, report
            assert not (config_dir / "replays").exists(), "JSON created replay records"
            assert b"\x1b" not in structured.stdout
            text, raw, code = tty_run(binary, ["discover", source + "/early"], env, exercise=True)
            assert code == 0 and "200 Matched" in text, text
            assert not re.search(rb"\x1b\[(?:[0-9]+;)*(?:3[0-8]|4[0-8]|9[0-7]|10[0-7])(?:;[0-9]+)*m", raw), "NO_COLOR ignored: " + repr(re.findall(rb"\x1b\[[0-9;]*m",raw)[:30])
            assert "hobot fetch --replay" not in text, text
            assert not (config_dir / "replays").exists(), "terminal created local records"
            permanent = ANSI.sub("", raw.split(b"?1049l")[-1].decode(errors="replace")).replace("\r", "")
            assert "Attempts  3/3" in permanent and "Chromium" in permanent, permanent
            assert "curl -sS" not in permanent and "HTTP · direct" in permanent, permanent
            report_path = root / "hobot.json"
            assert "\n\nReport: " + str(report_path) in permanent, permanent
            payload = json.loads(permanent[permanent.index("{"):permanent.index("\n\nReport:")])
            assert payload["request"]["url"] == source + "/early", payload
            assert report_path.stat().st_mode & 0o077 == 0
            tested = json.loads(report_path.read_text())["report"]["operation"]
            assert tested["mode"] == "plain" and not {"timeout_ms", "idle_timeout_ms", "retry"}.intersection(tested), tested
            assert payload == tested, (payload, tested)
            assert payload["request"]["headers"]["User-Agent"], payload
            Fixture.sequence = 0
            config["diagnose"]["solvers"] = [{"name": "fixture", "url": source}]
            config_file.write_text(json.dumps(config))
            text, _, code = tty_run(binary, ["discover", "--url", source + "/sequence"], env,
                                    narrow=True)
            assert code == 0, text
            report = json.loads(report_path.read_text())["report"]
            assert report["method"] == "tls_fingerprint" and report["attempts"][-1]["outcome"] == "skipped", report
            assert all("command" not in item for item in report["attempts"])
            config["diagnose"]["solver_attempts"] = 3
            config["diagnose"]["solvers"] = [{"name": "fixture", "url": source + "/retry"}]
            config_file.write_text(json.dumps(config))
            terminal = Terminal(binary, ["discover", source + "/stable"], env)
            try:
                terminal.resize(64, 16)
                terminal.wait(lambda text: "try 2/3" in text)
                timer = lambda: next(line for line in terminal.screen.display if "try 2/3" in line)
                before = timer()
                terminal.wait(lambda text: "try 2/3" in text and timer() != before, timeout=3)
                terminal.send(b"s")
                assert terminal.finish(timeout=8) == 0
            finally:
                terminal.close()
            attempts = json.loads(report_path.read_text())["report"]["attempts"]
            assert [(a["method"], a["outcome"]) for a in attempts[-3:]] == [
                ("cloudflare", "skipped"), ("cloudflare_tls", "success"), ("browser", "success")], attempts
            assert Fixture.solver_calls == 3
            del config["diagnose"]["solver_attempts"]
            config["diagnose"]["solvers"] = []
            # Header capture launches Chromium under the same request deadline.
            # Keep enough startup time while /hang still exceeds every attempt.
            config["request_defaults"]["timeout_ms"] = 5000
            config_file.write_text(json.dumps(config))
            timed = subprocess.run([binary, "discover", source + "/hang", "--json"],
                                   env=env, capture_output=True, timeout=35)
            timed_report = json.loads(timed.stdout)
            assert timed.returncode == 1 and timed_report["stop_reason"] == "no_match", timed_report
            assert len(timed_report["attempts"]) == 3, timed_report
            assert all(item["outcome"] == "timeout" and "source_status" not in item
                       for item in timed_report["attempts"]), timed_report
            timed_text = subprocess.run([binary, "discover", source + "/hang"],
                                        env=env, capture_output=True, timeout=35)
            assert timed_text.returncode == 1 and b"3 attempts timed out" in timed_text.stdout, timed_text
            assert b"matching content" not in timed_text.stdout + timed_text.stderr, timed_text
            config["request_defaults"]["timeout_ms"] = 10000
            config_file.write_text(json.dumps(config))
            tty_run(binary, ["discover", "--url", source + "/hang"], env, cancel="key")
            interrupted = json.loads(report_path.read_text())["report"]
            assert interrupted["stop_reason"] == "cancelled" and "operation" not in interrupted, interrupted
            with tempfile.TemporaryFile() as redirected:
                redirected.write(b"untouched stdin")
                redirected.seek(0)
                colored_env = {key: value for key, value in env.items() if key != "NO_COLOR"}
                text, raw, code = tty_run(binary, ["discover", "--url", source + "/stable"], colored_env, stdin=redirected, tree=False)
                assert b"?1049h" not in raw and code == 0, text
                assert redirected.read() == b"untouched stdin", "redirected stdin was consumed"
            # Explicit auto exit remains compatible.
            _, _, code = tty_run(binary, ["discover", source + "/stable", "--auto-exit"], env)
            assert code == 0
            tty_run(binary, ["discover", source + "/hang"], env, cancel="signal")
            with tempfile.TemporaryFile() as output:
                terminal=Terminal(binary,["discover",source+"/stable"],env,stdout=output)
                try:
                    assert terminal.finish(tree=False)==0
                    output.seek(0)
                    data=output.read()
                    assert b"Matched content" in data and b"\x1b" not in data
                finally:
                    terminal.close()
            # Loss of the controlling TTY must terminate rather than strand a UI queue.
            terminal=Terminal(binary,["discover",source+"/hang"],env)
            terminal.wait(lambda text:"HTTP" in text and "1/3" in text)
            os.close(terminal.fd)
            for _ in range(100):
                pid,status=os.waitpid(terminal.pid,os.WNOHANG)
                if pid:
                    terminal.status=status
                    break
                time.sleep(0.05)
            else:
                os.kill(terminal.pid,signal.SIGKILL)
                os.waitpid(terminal.pid,0)
                raise AssertionError("CLI hung after terminal loss")
            colored = {key: value for key, value in env.items() if key != "NO_COLOR"}
            _, raw, code = tty_run(binary, ["discover", source + "/stable", "--auto-exit"], colored)
            assert code == 0 and re.search(rb"\x1b\[[0-9;]*3[012][0-9;]*m", raw), "colors missing"
            for extra_env, extra_args, background in [
                    ({"TERM": "dumb"}, [], False), ({}, ["-v"], False),
                    ({}, ["-vv"], False), ({}, [], True)]:
                _, raw, code = tty_run(binary, ["discover", source + "/stable", *extra_args],
                                       dict(env, **extra_env), tree=False, background=background)
                assert code == 0 and b"?1049h" not in raw
            print("Terminal fixtures passed: mouse, fast clicks, resize, single attempt rows, 24-column statuses and command hint, timeout summaries, automatic exit and Skip, auto-exit, active Ctrl+C/SIGTERM, restoration, colors, clipboard hints, JSON, verbosity, background and redirected stdin")
    finally:
        server.shutdown()
        server.server_close()


if __name__ == "__main__":
    main()
