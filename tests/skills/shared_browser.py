"""The browser of the tests that print, and one open browser for all the documents of a class of them.

The skill starts a browser for each print and each measurement, and starting it costs more than the page. `open_browser`
starts one and returns a command to use in place of the installed browser: run with the arguments of one print or one dump,
it has the open browser make the calls Chrome makes for them (its headless_command.js), in a window and a profile of their own.
"""

import argparse
import base64
import json
import os
import shlex
import socket
import subprocess
import sys
import time
import unittest
from pathlib import Path


# What the skill gives the browser in every run; its other arguments belong to one page, and one unknown here stops the run.
FLAGS = ("--headless", "--disable-gpu", "--no-first-run", "--no-default-browser-check", "--disable-extensions",
         "--disable-background-networking", "--proxy-server=127.0.0.1:9", "--proxy-bypass-list=<-loopback>", "--disable-component-update")
# The input of this shell ends when the tests close it or die, and the browser with it.
KEEPER = '"$@" & read -r _; kill $!; wait'


def installed_browser():
    """Return the browser of this machine. Printing loads the computer, so its tests are skipped unless someone asks for them."""
    if os.environ.get("HIVE_CHECKS_PDF") != "1":
        raise unittest.SkipTest("it opens a browser: go run ./tooling/checks pdf")
    code = "import sys; sys.path.insert(0, sys.argv[1]); import print_engine; print(print_engine.find_browser() or '')"
    scripts = Path(__file__).resolve().parents[2] / "content/skills/create-report/scripts"
    found = subprocess.run([sys.executable, "-B", "-I", "-c", code, str(scripts)], stdout=subprocess.PIPE, encoding="utf-8", check=True).stdout.strip()
    if not found:
        raise RuntimeError("no Chromium-family browser on this machine")
    return found


def open_browser(browser, folder):
    """Start the browser with its profile in `folder`; return the command that takes its place and a function that closes it."""
    profile = folder / "shared-profile"
    process = subprocess.Popen(["/bin/sh", "-c", KEEPER, "sh", browser, *FLAGS, "--remote-debugging-port=0", "--user-data-dir=%s" % profile],
                               stdin=subprocess.PIPE, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)

    def close():
        process.stdin.close()
        process.wait(timeout=60)

    address = profile / "DevToolsActivePort"  # its port and its path, in two lines that the browser writes when it is ready
    limit = time.monotonic() + 60
    while not address.is_file() or len(address.read_text(encoding="ascii").split()) < 2:
        if time.monotonic() > limit:
            close()
            raise RuntimeError("the shared browser did not open in 60 seconds: %s" % browser)
        time.sleep(.05)
    command = folder / "shared-browser"
    command.write_text('#!/bin/sh\nexec %s "$@"\n' % " ".join(map(shlex.quote, (sys.executable, "-I", "-B", __file__, str(address)))), encoding="utf-8")
    command.chmod(0o755)
    return command, close


class Connection:
    """A connection to the open browser: its messages are JSON over the part of WebSocket they need."""

    def __init__(self, address):
        port, path = Path(address).read_text(encoding="ascii").split()
        self.socket = socket.create_connection(("127.0.0.1", int(port)), timeout=100)
        self.socket.sendall(("GET %s HTTP/1.1\r\nHost: 127.0.0.1:%s\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\n"
                             "Sec-WebSocket-Key: %s\r\n\r\n" % (path, port, base64.b64encode(bytes(16)).decode("ascii"))).encode("ascii"))
        self.stream = self.socket.makefile("rb")
        while self.stream.readline().strip():  # the headers of the answer
            pass
        self.session, self.asked, self.heard = {}, 0, []

    def ask(self, method, **values):
        """Make a call of the DevTools protocol and return its result."""
        self.asked += 1
        data = json.dumps(dict(self.session, id=self.asked, method=method, params=values)).encode("utf-8")
        size = bytes([128 + len(data)]) if len(data) < 126 else b"\xfe" + len(data).to_bytes(2, "big")
        self.socket.sendall(b"\x81" + size + bytes(4) + data)  # a mask of zeros leaves the text as it is
        said = self.hear(lambda said: said.get("id") == self.asked)
        if "error" in said:
            sys.exit("%s: %s" % (method, said["error"]["message"]))
        return said["result"]

    def hear(self, wanted):
        """Return the first message that is `wanted`, among those that came and those to come."""
        while not any(map(wanted, self.heard)):
            kind, size = self.stream.read(2) or (0, 0)
            if kind != 0x81:  # one whole text
                sys.exit("the shared browser closed the connection")
            if size > 125:
                size = int.from_bytes(self.stream.read(2 if size == 126 else 8), "big")
            self.heard.append(json.loads(self.stream.read(size)))
        return self.heard.pop(list(map(wanted, self.heard)).index(True))


def main():
    parser = argparse.ArgumentParser(allow_abbrev=False)
    parser.add_argument("address")
    parser.add_argument("--user-data-dir", help="not used: the window of each run has a new profile")
    parser.add_argument("--window-size", type=lambda size: dict(zip(("width", "height"), map(int, size.split(",")))), default={})
    parser.add_argument("--virtual-time-budget", type=int)
    parser.add_argument("--dump-dom", action="store_true")
    parser.add_argument("--print-to-pdf", type=Path)
    parser.add_argument("--no-pdf-header-footer", action="store_true")
    parser.add_argument("--generate-pdf-document-outline", action="store_true")
    parser.add_argument("page")
    run = parser.parse_args([argument for argument in sys.argv[1:] if argument not in FLAGS])

    browser = Connection(run.address)
    profile = browser.ask("Target.createBrowserContext", disposeOnDetach=True)["browserContextId"]
    window = browser.ask("Target.createTarget", url="about:blank", newWindow=True, browserContextId=profile, **run.window_size)["targetId"]
    browser.session = {"sessionId": browser.ask("Target.attachToTarget", targetId=window, flatten=True)["sessionId"]}
    browser.ask("Page.enable")
    browser.ask("Page.setLifecycleEventsEnabled", enabled=True)
    opened = browser.ask("Page.navigate", url=run.page)
    if "errorText" in opened:
        sys.exit("%s: %s" % (run.page, opened["errorText"]))
    # The empty page of the new window sends its own “load”: only the one of this page counts.
    browser.hear(lambda said: said.get("method") == "Page.lifecycleEvent" and (said["params"]["name"], said["params"]["loaderId"]) == ("load", opened["loaderId"]))
    if run.virtual_time_budget:
        browser.ask("Emulation.setVirtualTimePolicy", policy="pauseIfNetworkFetchesPending", budget=run.virtual_time_budget, maxVirtualTimeTaskStarvationCount=9999)
        browser.hear(lambda said: said.get("method") == "Emulation.virtualTimeBudgetExpired")
    if run.dump_dom:
        text = "(document.doctype ? new XMLSerializer().serializeToString(document.doctype) + '\\n' : '') + document.documentElement.outerHTML"
        sys.stdout.buffer.write(browser.ask("Runtime.evaluate", expression=text)["result"]["value"].encode("utf-8") + b"\n")
    if run.print_to_pdf:
        printed = browser.ask("Page.printToPDF", printBackground=True, preferCSSPageSize=True, generateTaggedPDF=True,
                              displayHeaderFooter=not run.no_pdf_header_footer, generateDocumentOutline=run.generate_pdf_document_outline)
        run.print_to_pdf.write_bytes(base64.b64decode(printed["data"]))


if __name__ == "__main__":
    main()
