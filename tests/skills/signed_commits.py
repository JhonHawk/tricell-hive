"""Signed commits without a key, for the tests of scripts that read `git log`."""

import os
import shutil
import tempfile
import unittest.mock
from pathlib import Path

SIGNER = """#!/bin/sh
case "$*" in
  *--verify*) echo "gpg: Signature made Mon" >&2; echo "[GNUPG:] GOODSIG 0 A" ;;
  *) cat > /dev/null; echo "[GNUPG:] SIG_CREATED " >&2; printf -- '-----BEGIN PGP SIGNATURE-----\\n\\n-----END PGP SIGNATURE-----\\n' ;;
esac
"""


def sign_commits(test, git):
    """Sign the next commits of the repository where `git` runs, and have `git log` print each signature.

    Until the test ends, Git reads none of the user's own settings, whose signing format could be another.
    """
    home = Path(tempfile.mkdtemp())
    test.addCleanup(shutil.rmtree, home)
    environment = unittest.mock.patch.dict(os.environ, HOME=str(home), XDG_CONFIG_HOME=str(home))
    environment.start()
    test.addCleanup(environment.stop)
    signer = home / "signer"
    signer.write_text(SIGNER)
    signer.chmod(0o755)
    for key, value in (("gpg.program", str(signer)), ("user.signingkey", "A"), ("commit.gpgsign", "true"), ("log.showSignature", "true")):
        git("config", key, value)
