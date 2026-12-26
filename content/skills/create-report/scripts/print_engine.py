"""Print an HTML page to PDF with a Chromium-family browser already installed.

Standard library only; installs nothing. The browser runs with a temporary
profile that is removed afterwards, with component updates off and every
request it makes on its own sent to a closed local port, so it reaches no
remote host unless a managed browser policy sets its proxy.
"""

import os
import shutil
import subprocess
import tempfile
from pathlib import Path


def find_browser(override=None):
    """Return the path of a Chromium-family browser, or None. `override` skips the search."""
    if override:
        path = Path(override)
        if path.is_file() and os.access(path, os.X_OK):
            return str(path)
        return shutil.which(override)
    for name in ("google-chrome", "google-chrome-stable", "chromium", "chromium-browser",
                 "microsoft-edge", "microsoft-edge-stable", "brave-browser", "chrome", "msedge"):
        found = shutil.which(name)
        if found:
            return found
    candidates = []
    for root in (Path("/Applications"), Path.home() / "Applications"):
        for app, binary in (("Google Chrome", "Google Chrome"), ("Chromium", "Chromium"),
                            ("Microsoft Edge", "Microsoft Edge"), ("Brave Browser", "Brave Browser")):
            candidates.append(root / (app + ".app") / "Contents" / "MacOS" / binary)
    for variable in ("PROGRAMFILES", "PROGRAMFILES(X86)", "LOCALAPPDATA"):
        base = os.environ.get(variable)
        if base:
            for parts in (("Google", "Chrome", "Application", "chrome.exe"),
                          ("Microsoft", "Edge", "Application", "msedge.exe"),
                          ("BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
                          ("Chromium", "Application", "chrome.exe")):
                candidates.append(Path(base).joinpath(*parts))
    for path in candidates:
        if path.is_file() and os.access(path, os.X_OK):
            return str(path)
    return None


def print_pdf(browser, page, stem, pdf):
    """Print the page to `pdf` with a temporary browser profile. Return an error text or None."""
    work = Path(tempfile.mkdtemp(prefix="print-pdf-"))
    try:
        source = work / (stem + ".html")
        source.write_text(page, encoding="utf-8")
        profile = work / "profile"
        profile.mkdir()
        printed = work / "printed.pdf"  # never the destination: an older PDF there must not pass for this run's
        command = [browser, "--headless", "--disable-gpu", "--no-first-run", "--no-default-browser-check",
                   "--disable-extensions", "--disable-background-networking", "--no-pdf-header-footer",
                   # The browser's own requests go to a closed local port and fail at once, so no
                   # remote host is reached and shutdown has no network work left to wait on.
                   "--proxy-server=127.0.0.1:9", "--proxy-bypass-list=<-loopback>", "--disable-component-update",
                   "--user-data-dir=%s" % profile, "--print-to-pdf=%s" % printed, source.as_uri()]
        try:
            result = subprocess.run(command, capture_output=True, timeout=120)
        except (OSError, subprocess.TimeoutExpired) as error:
            return str(error)
        if result.returncode != 0:
            said = result.stderr.decode("utf-8", errors="replace").strip().splitlines()
            return "the browser exited with code %d%s" % (result.returncode, ": " + said[-1] if said else "")
        if not printed.is_file() or printed.stat().st_size == 0:
            return "the browser wrote no PDF"
        try:
            shutil.move(str(printed), str(pdf))
        except OSError as error:
            return "cannot write %s: %s" % (pdf, error.strerror or error)
        return None
    finally:
        shutil.rmtree(work, ignore_errors=True)
