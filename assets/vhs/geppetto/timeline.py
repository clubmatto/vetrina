#!/usr/bin/env python3
"""Show when the pieces of a Geppetto answer arrive.

Run requirements.sh first, then `python3 timeline.py`. It starts the loop and
stream builds, sends a warm-up to each, and prints one warm request per build.
"""
import http.client
import json
import os
import socket
import subprocess
import time
import urllib.request

ROOT = os.path.dirname(os.path.abspath(__file__))
DEMO_DIR = os.environ.get("GEPPETTO_DEMO_DIR", "/tmp/geppetto-demo")
BIN_DIR = os.path.join(DEMO_DIR, "bin")
URL = "http://127.0.0.1:8081/v1/commit"


def load_config():
    with open(os.path.join(DEMO_DIR, "config.json")) as f:
        return json.load(f)


def start(stage):
    config = load_config()
    env = dict(os.environ, YZMA_LIB=config["lib"], GEPPETTO_MODEL=config["model"])
    log_path = os.path.join(DEMO_DIR, stage + ".log")
    log = open(log_path, "wb")
    proc = subprocess.Popen(
        [os.path.join(BIN_DIR, stage)],
        env=env,
        stdout=log,
        stderr=subprocess.STDOUT,
    )
    log.close()

    deadline = time.time() + 60
    while time.time() < deadline:
        if proc.poll() is not None:
            raise RuntimeError("%s exited; see %s" % (stage, log_path))
        try:
            with socket.create_connection(("127.0.0.1", 8081), 0.2):
                return proc
        except OSError:
            time.sleep(0.05)
    proc.terminate()
    raise TimeoutError("waiting for %s to listen" % stage)


def stop(proc):
    proc.terminate()
    try:
        proc.wait(timeout=5)
    except subprocess.TimeoutExpired:
        proc.kill()
        proc.wait()


def blocking(body):
    started = time.perf_counter()
    req = urllib.request.Request(URL, data=body, headers={"content-type": "application/json"})
    with urllib.request.urlopen(req, timeout=60) as resp:
        answer = json.loads(resp.read())
    return round((time.perf_counter() - started) * 1000), answer["message"]


def streaming(body):
    conn = http.client.HTTPConnection("127.0.0.1", 8081, timeout=60)
    started = time.perf_counter()
    conn.request(
        "POST",
        "/v1/commit",
        body=body,
        headers={"content-type": "application/json"},
    )
    resp = conn.getresponse()
    if resp.status != 200:
        raise RuntimeError("unexpected status %s" % resp.status)

    events = []
    while True:
        line = resp.readline()
        if not line:
            break
        line = line.decode().strip()
        if line == "data: [DONE]":
            break
        if not line.startswith("data: "):
            continue
        event = json.loads(line[6:])
        if "text" in event:
            at = round((time.perf_counter() - started) * 1000)
            events.append((at, event["text"]))

    conn.close()
    return events


def main():
    with open(os.path.join(ROOT, "commit.json"), "rb") as f:
        body = f.read()

    proc = start("loop")
    try:
        blocking(body)  # warm-up
        elapsed, message = blocking(body)
    finally:
        stop(proc)

    print("blocking", flush=True)
    print("  %4d ms  %s" % (elapsed, message), flush=True)
    print(flush=True)

    proc = start("stream")
    try:
        streaming(body)  # warm-up
        events = streaming(body)
    finally:
        stop(proc)

    print("streaming", flush=True)
    for at, text in events:
        print("  %4d ms  %s" % (at, text), flush=True)


if __name__ == "__main__":
    main()
