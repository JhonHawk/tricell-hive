import json
from pathlib import Path
import struct
import subprocess
import sys
import tempfile
from typing import TypedDict
import unittest
import zlib


SCRIPT = Path(__file__).resolve().parents[2] / "content/skills/hive-core/scripts/walkthrough/captures.py"
BASE = "a" * 40
KEY = "filters-empty-web-1440-light"


class Capture(TypedDict):
    id: str
    path: str


def png(color):
    def chunk(kind, data):
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))

    header = struct.pack(">IIBBBBB", 1, 1, 8, 2, 0, 0, 0)
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header)
            + chunk(b"IDAT", zlib.compress(bytes([0, color, 64, 32]))) + chunk(b"IEND", b""))


class CapturesTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name).resolve()
        self.work = self.root / "_support/workspace/2026-01-02-filters"
        self.work.mkdir(parents=True)
        self.album = self.work / "images/filters"
        self.source = self.root / "source.png"

    def command(self, *args, unit="filters", base=BASE):
        return [sys.executable, "-I", str(SCRIPT), "--work", str(self.work), "--unit", unit,
                "--base", base, *map(str, args)]

    def invoke(self, *args, error=False, **options):
        result = subprocess.run(self.command(*args, **options), capture_output=True, timeout=10, cwd=self.root)
        self.assertLessEqual(len(result.stdout) + len(result.stderr), 8000)
        if error:
            self.assertNotEqual(result.returncode, 0, result.stdout)
            self.assertNotIn(b"Traceback", result.stderr)
            return
        self.assertEqual(result.returncode, 0, result.stderr)
        return json.loads(result.stdout)

    def record(self, color, revision, previous="none", key=KEY, role="current", **options) -> Capture:
        self.source.write_bytes(png(color))
        return self.invoke("record", "--key", key, "--revision", revision, "--source", self.source,
                           "--role", role, "--previous", previous, **options)

    def pair(self, revision, **options):
        return self.invoke("pair", "--key", KEY, "--revision", revision, **options)

    def original(self, receipt):
        return self.work / receipt["path"]

    def test_three_rounds_keep_one_visible_file_per_variant_and_one_pair(self):
        keys = [KEY, "filters-full-web-440-dark", "filters-full-web-440-light",
                "filters-open-web-1280-light", "filters-error-app-440-dark"]
        before = [self.record(i, BASE, key=key, role="before") for i, key in enumerate(keys[:2])]
        latest = {}
        history = []
        for n in range(3):
            for i, key in enumerate(keys):
                color = n * 5 + i + 10
                receipt = self.record(color, f"build-{n}", latest.get(key, "none"), key)
                history.append((self.original(receipt), png(color)))
                latest[key] = receipt["id"]
        self.assertEqual(sorted(p.name for p in (self.album / "current").iterdir()),
                         sorted(key + ".png" for key in keys))
        self.assertEqual(len(list((self.album / "before").iterdir())), 2)
        self.assertEqual(len({p for p, _ in history}), 15)
        for path, data in history:
            self.assertEqual(path.read_bytes(), data)
        for i, key in enumerate(keys):
            self.assertEqual((self.album / "current" / f"{key}.png").read_bytes(), png(20 + i))
        pair = self.pair("build-2")
        self.assertEqual(pair["before"], before[0]["path"])
        self.assertEqual(self.work / pair["after"], history[10][0])
        self.assertEqual(self.invoke("status")["superseded"], 10)
        self.record(31, "build-3", latest[keys[1]], keys[1])
        for i in (0, 2, 3, 4):
            self.assertEqual((self.album / "current" / f"{keys[i]}.png").read_bytes(), png(20 + i))
        self.pair("build-3", error=True)

    def test_late_writers_failures_and_new_bases_cannot_relabel_evidence(self):
        first = self.record(4, "candidate-1")
        other = self.record(5, "candidate-2", first["id"])
        self.record(6, "late", first["id"], error=True)
        failure = self.record(7, "candidate-3", other["id"], role="failure")
        self.pair("candidate-2", error=True)
        self.pair("candidate-3", error=True)
        self.assertFalse((self.album / "current" / f"{KEY}.png").exists())
        self.assertEqual(self.original(failure).read_bytes(), png(7))
        self.assertEqual(self.original(other).read_bytes(), png(5))
        self.record(8, "candidate-4", failure["id"])
        self.assertIsNone(self.pair("candidate-4")["before"])
        next_base = "b" * 40
        self.pair("candidate-4", base=next_base, error=True)
        left = self.record(9, next_base, role="before", base=next_base, unit="next")
        right = self.record(10, "v5", base=next_base, unit="next")
        pair = self.pair("v5", base=next_base, unit="next")
        self.assertEqual((pair["before"], pair["after"]), (left["path"], right["path"]))

    def test_only_unreferenced_superseded_drafts_can_be_retired(self):
        before = self.record(1, BASE, role="before")
        self.record(2, BASE, role="before", error=True)
        previous = "none"
        protected = [before]
        for i, reason in enumerate(("approved", "pending", "reference", "retained")):
            item = self.record(i + 3, f"v{i}", previous)
            self.invoke("protect", "--id", item["id"], "--reason", reason)
            protected.append(item)
            previous = item["id"]
        draft = self.record(11, "v5", previous)
        failed = self.record(12, "v6", draft["id"], role="failure")
        current = self.record(13, "v7", failed["id"])
        protected += [failed, current]
        unknown = self.album / "unmanaged.png"
        unknown.write_bytes(png(11))
        preview = self.invoke("prune", "--full")
        self.assertEqual(preview["ids"], [draft["id"]])
        flags = ("--apply", "--requested-close", "--integrated", "--references-checked")
        for missing in flags[1:]:
            self.invoke("prune", "--snapshot", preview["snapshot"],
                        *(flag for flag in flags if flag != missing), error=True)
        self.assertTrue(self.original(draft).exists())
        for expected in (1, 0):
            result = self.prune()
            self.assertEqual(result["removed"], expected)
        self.assertFalse(self.original(draft).exists())
        self.assertEqual(unknown.read_bytes(), png(11))
        for receipt in protected:
            self.assertTrue(self.original(receipt).exists())

    def prune(self, snapshot=None, **options):
        if not snapshot:
            snapshot = self.invoke("prune", **options)["snapshot"]
        return self.invoke("prune", "--requested-close", "--integrated", "--references-checked",
                           "--apply", "--snapshot", snapshot, **options)

    def test_failure_without_an_image_and_replay_preserve_pending_references(self):
        self.assertEqual(self.invoke("status", "--key", KEY)["id"], "none")
        self.source.write_bytes(png(1))
        args = ("record", "--key", KEY, "--revision", "v1", "--previous", "none",
                "--role", "current", "--source", self.source, "--reason", "pending")
        first = self.invoke(*args)
        self.assertEqual(self.invoke(*args), first)
        pair = self.pair("v1")
        self.assertEqual((pair["before_id"], pair["after_id"]), (None, first["id"]))
        failed = self.invoke("record", "--key", KEY, "--role", "failure", "--revision", "v2",
                             "--previous", first["id"])
        self.assertIsNone(failed["path"])
        self.assertEqual(self.invoke("status", "--key", KEY)["id"], failed["id"])
        self.invoke(*args, error=True)
        self.pair("v1", error=True)
        self.record(2, "v2", failed["id"])
        self.assertEqual(self.prune()["removed"], 0)
        self.assertEqual(self.original(first).read_bytes(), png(1))

    def test_competing_writers_can_only_advance_the_same_predecessor_once(self):
        first = self.record(1, "v1")
        writers = []
        for color in (2, 3):
            source = self.root / f"{color}.png"
            source.write_bytes(png(color))
            writers.append(subprocess.Popen(self.command(
                "record", "--role", "current", "--revision", f"v{color}", "--key", KEY,
                "--previous", first["id"], "--source", source), cwd=self.root,
                stdout=subprocess.PIPE, stderr=subprocess.PIPE))
        results = [process.communicate(timeout=10) for process in writers]
        self.assertEqual(sum(p.returncode == 0 for p in writers), 1, results)
        winner = next(i for i, p in enumerate(writers) if p.returncode == 0)
        self.assertEqual(self.pair(f"v{winner + 2}")["after_id"], json.loads(results[winner][0])["id"])
        self.assertEqual(self.invoke("status")["superseded"], 1)

    def test_prune_rejects_changed_equal_length_and_linked_originals(self):
        draft = self.original(self.record(1, "v1"))
        self.record(2, "v2", self.invoke("status", "--key", KEY)["id"])
        snapshot = self.invoke("prune")["snapshot"]
        self.assertEqual(len(png(1)), len(png(3)))
        draft.chmod(0o600)
        draft.write_bytes(png(3))
        self.prune(snapshot, error=True)
        self.assertEqual(draft.read_bytes(), png(3))
        draft.unlink()
        self.source.write_bytes(png(1))
        draft.symlink_to(self.source)
        self.prune(snapshot, error=True)
        self.assertTrue(draft.is_symlink())
        self.assertEqual(self.source.read_bytes(), png(1))

    def test_paths_must_not_escape_or_overwrite_unowned_files(self):
        self.record(1, "v1", key="../unsafe", error=True)
        self.record(1, "v1", unit="../other", error=True)
        self.record(1, "v1", role="before", error=True)
        self.record(1, "v1", key="x" * 10000, error=True)
        self.invoke("record", "--key", KEY, "--role", "current", "--revision", "v1",
                    "--previous", "none", "--source", self.source, "--key", "other", error=True)
        first = self.record(1, "v1")
        self.assertEqual(self.album.stat().st_mode & 0o077, 0)
        self.assertEqual(self.original(first).stat().st_mode & 0o077, 0)
        path = self.album / "current" / f"{KEY}.png"
        path.unlink()
        path.write_bytes(png(4))
        self.record(2, "v2", first["id"], error=True)
        self.assertEqual(path.read_bytes(), png(4))
        other = self.album.parent / "other"
        other.symlink_to(self.root, target_is_directory=True)
        self.record(1, "v1", unit="other", error=True)
        self.assertFalse((self.root / "current").exists())

    def test_interrupted_publication_recovers_the_same_protected_attempt(self):
        first = self.record(1, "v1")
        self.source.write_bytes(png(2))
        command = self.command("record", "--role", "current", "--revision", "v2", "--key", KEY,
                               "--previous", first["id"], "--source", self.source, "--reason", "approved")
        interrupt = """
import os, runpy, sys
def stop(event, args):
    if event in ('os.rename', 'os.link') and str(args[1]).endswith('filters-empty-web-1440-light.png'):
        os._exit(97)
sys.addaudithook(stop)
sys.argv = sys.argv[1:]
runpy.run_path(sys.argv[0], run_name='__main__')
"""
        stopped = subprocess.run([*command[:2], "-c", interrupt, *command[2:]], cwd=self.root,
                                 capture_output=True, timeout=10)
        self.assertEqual(stopped.returncode, 97, stopped.stderr)
        pair = self.pair("v2")
        self.assertEqual((self.album / "current" / f"{KEY}.png").read_bytes(), png(2))
        self.record(3, "v3", pair["after_id"])
        self.assertEqual(self.prune()["removed"], 1)
        self.assertEqual((self.work / pair["after"]).read_bytes(), png(2))

    def test_corrupt_or_duplicate_index_never_authorizes_deletion(self):
        first = self.record(1, "v1")
        self.record(2, "v2", first["id"])
        index = self.album / ".index.json"
        snapshot = self.invoke("prune")["snapshot"]
        data = index.read_text()
        for invalid in (data[:20], '{"base": "wrong",' + data[1:], data.replace('"v1"', '"v9"')):
            index.write_text(invalid)
            self.prune(snapshot, error=True)
            self.assertEqual(self.original(first).read_bytes(), png(1))

    def test_status_remains_bounded_for_many_variants(self):
        for n in range(45):
            self.record(n, "build-1", key=f"details-{n}-web-1440-dark")
        self.assertEqual(self.invoke("status")["current"], 45)

    def test_interrupted_prune_never_resumes_deletions_on_status(self):
        one = self.record(1, "v1")
        two = self.record(2, "v2", one["id"])
        last = self.record(3, "v3", two["id"])
        interrupt = """
import os, runpy, sys
removed = False
def stop(event, args):
    global removed
    if event == 'os.remove':
        removed = True
    if removed and event == 'os.rename':
        os._exit(98)
sys.addaudithook(stop)
sys.argv = sys.argv[1:]
runpy.run_path(sys.argv[0], run_name='__main__')
"""
        command = self.command("prune", "--apply", "--requested-close", "--integrated", "--references-checked",
                               "--snapshot", self.invoke("prune")["snapshot"])
        stopped = subprocess.run([*command[:2], "-c", interrupt, *command[2:]], cwd=self.root,
                                 capture_output=True, timeout=10)
        self.assertEqual(stopped.returncode, 98, stopped.stderr)
        self.assertEqual(self.invoke("status")["superseded"], 1)
        self.assertEqual(sum(self.original(r).exists() for r in (one, two)), 1)
        self.assertEqual(self.prune()["removed"], 1)
        self.assertEqual(self.original(last).read_bytes(), png(3))

    def test_replaced_view_with_identical_bytes_is_not_owned(self):
        first = self.record(1, "v1")
        path = self.album / "current" / f"{KEY}.png"
        replacement = self.root / "replacement"
        replacement.write_bytes(path.read_bytes())
        replacement.chmod(0o600)
        replacement.replace(path)
        self.record(2, "v2", first["id"], error=True)
        self.assertEqual(path.read_bytes(), png(1))

    def test_prune_needs_the_same_reviewed_inventory_even_for_the_same_count(self):
        a = self.record(1, "v1")
        b = self.record(2, "v2", a["id"])
        preview = self.invoke("prune")
        self.assertEqual(preview["eligible"], 1)
        self.invoke("protect", "--id", a["id"], "--reason", "pending")
        self.record(3, "v3", b["id"])
        self.assertEqual(self.invoke("prune")["eligible"], 1)
        flags = ("--apply", "--requested-close", "--integrated", "--references-checked")
        self.invoke("prune", *flags, "--snapshot", preview["snapshot"], error=True)
        self.invoke("prune", *flags, error=True)
        self.assertTrue(self.original(a).exists() and self.original(b).exists())
        self.assertEqual(self.prune()["removed"], 1)
        self.assertTrue(self.original(a).exists())
        self.assertFalse(self.original(b).exists())

    def test_pending_variant_defers_removal_for_the_whole_unit(self):
        a = self.record(1, "v1")
        self.record(2, "v2", a["id"])
        failed = self.record(3, "v2", role="failure", key="mobile")
        self.assertEqual(self.prune()["removed"], 0)
        self.assertEqual(self.original(a).read_bytes(), png(1))
        self.record(4, "v3", failed["id"], key="mobile")
        self.assertEqual(self.prune()["removed"], 1)

    def test_changed_during_removal_is_preserved(self):
        inject = """
import os, runpy, sys
victim, swap = sys.argv[1:3]
def change(event, args):
    if event in ("os.remove", "os.rename", "os.link") and os.path.exists(swap):
        paths = args[:1] if event == "os.remove" else args[:2]
        if victim in map(str, paths) and str(args[0]) != swap:
            os.replace(swap, victim)
sys.addaudithook(change)
sys.argv = sys.argv[3:]
runpy.run_path(sys.argv[0], run_name="__main__")
"""
        for action in ("current", "failure", "prune"):
            with self.subTest(action=action):
                item = self.record(1, "v1", unit=action)
                root = self.album.parent / action
                if action == "prune":
                    self.record(2, "v2", item["id"], unit=action)
                    target = self.original(item)
                    preview = self.invoke("prune", unit=action)
                    command = self.command("prune", "--apply", "--requested-close", "--integrated",
                                           "--references-checked", "--snapshot", preview["snapshot"], unit=action)
                else:
                    target = root / "current" / (KEY + ".png")
                    self.source.write_bytes(png(2))
                    command = self.command("record", "--role", action, "--revision", "v2", "--key", KEY,
                                           "--previous", item["id"], "--source", self.source, unit=action)
                replacement = self.root / "foreign"
                replacement.write_bytes(png(33))
                replacement.chmod(0o600)
                result = subprocess.run([*command[:2], "-c", inject, str(target), str(replacement),
                                         *command[2:]], cwd=self.root, capture_output=True, timeout=10)
                self.assertFalse(replacement.exists())
                self.assertNotEqual(result.returncode, 0, result.stdout)
                self.assertEqual(target.read_bytes(), png(33))
                if action == "prune":
                    self.invoke("prune", unit=action, error=True)
                else:
                    self.invoke("status", "--key", KEY, unit=action, error=True)
                self.assertEqual(target.read_bytes(), png(33))

    def test_incomplete_image_data_cannot_supersede_valid_evidence(self):
        first = self.record(1, "v1")
        for data in (b"broken", zlib.compress(b""), zlib.compress(b"\x00\x01"),
                     zlib.compress(b"\x05\x01\x02\x03"), zlib.compress(b"\0" * 1000000),
                     zlib.compress(b"\x00\x01\x02\x03") + b"tail"):
            with self.subTest(size=len(data)):
                chunk = b"IDAT" + data
                self.source.write_bytes(png(1)[:33] + struct.pack(">I", len(data)) + chunk
                                        + struct.pack(">I", zlib.crc32(chunk)) + png(1)[-12:])
                self.invoke("record", "--key", KEY, "--role", "current", "--revision", "v2",
                            "--previous", first["id"], "--source", self.source, error=True)
        self.assertEqual(self.pair("v1")["after_id"], first["id"])

    def test_prune_interrupted_after_isolation_restores_the_unremoved_original(self):
        first = self.record(1, "v1")
        self.record(2, "v2", first["id"])
        command = self.command("prune", "--apply", "--requested-close", "--integrated",
                               "--references-checked", "--snapshot", self.invoke("prune")["snapshot"])
        interrupt = """
import os, runpy, sys
def stop(event, args):
    if event == "os.remove":
        os._exit(95)
sys.addaudithook(stop)
sys.argv = sys.argv[1:]
runpy.run_path(sys.argv[0], run_name="__main__")
"""
        result = subprocess.run([*command[:2], "-c", interrupt, *command[2:]], capture_output=True, timeout=10)
        self.assertEqual(result.returncode, 95)
        self.assertEqual(self.invoke("status")["superseded"], 1)
        self.assertEqual(self.original(first).read_bytes(), png(1))
        self.assertEqual(self.prune()["removed"], 1)

    def interrupt_view_retirement(self, role="current", unit="filters"):
        first = self.record(1, "v1", unit=unit)
        self.source.write_bytes(png(2))
        command = self.command("record", "--role", role, "--revision", "v2", "--key", KEY,
                               "--previous", first["id"], "--source", self.source, unit=unit)
        interrupt = """
import os, runpy, sys
def stop(event, args):
    if event == "os.remove" and ".view-" in str(args[0]):
        os._exit(94)
sys.addaudithook(stop)
sys.argv = sys.argv[1:]
runpy.run_path(sys.argv[0], run_name="__main__")
"""
        result = subprocess.run([*command[:2], "-c", interrupt, *command[2:]], capture_output=True, timeout=10)
        self.assertEqual(result.returncode, 94)
        return first

    def test_recovery_never_displays_an_unrelated_file_from_a_pending_slot(self):
        for role in ("current", "failure"):
            with self.subTest(role=role):
                first = self.interrupt_view_retirement(role, role)
                album = self.album.parent / role
                pending, = album.glob(".view-*")
                current = album / "current" / (KEY + ".png")
                parked = pending.rename(self.root / (role + "-parked"))
                pending.write_bytes(png(99))
                pending.chmod(0o600)
                for _ in range(2):
                    self.invoke("status", "--key", KEY, unit=role, error=True)
                    if role == "current":
                        self.assertEqual(current.read_bytes(), png(2))
                    else:
                        self.assertFalse(current.exists())
                    self.assertEqual(pending.read_bytes(), png(99))
                    self.assertEqual(self.original(first).read_bytes(), png(1))
                pending.rename(self.root / (role + "-foreign"))
                parked.rename(pending)
                self.assertEqual(self.invoke("status", "--key", KEY, unit=role)["role"], role)

    def test_interruption_after_exchanging_a_view_can_resume(self):
        self.interrupt_view_retirement()
        original = self.work / self.pair("v2")["after"]
        self.assertEqual(original.read_bytes(), png(2))
        self.assertEqual((self.album / "current" / (KEY + ".png")).stat().st_nlink, 1)
        self.assertEqual(self.invoke("status")["current"], 1)

    def test_replacing_a_staged_view_does_not_publish_the_replacement(self):
        inject = """
import os, runpy, sys
from pathlib import Path
foreign, action, current = Path(sys.argv[1]), sys.argv[2], Path(sys.argv[3])
armed = True
def change(event, args):
    global armed
    if not armed or event not in ("open", "os.rename") or ".view-" not in str(args[0]):
        return
    if action.startswith("target-"):
        if event != "open" or args[2] & os.O_ACCMODE != os.O_RDONLY:
            return
        path = current
    elif event == "os.rename":
        path = Path(args[0])
    else:
        return
    armed = False
    if action.endswith("replace"):
        foreign.replace(path)
    else:
        path.write_bytes(foreign.read_bytes())
sys.addaudithook(change)
sys.argv = sys.argv[4:]
runpy.run_path(sys.argv[0], run_name="__main__")
"""
        for action in ("replace", "edit", "target-replace", "target-edit"):
            with self.subTest(action=action):
                first = self.record(1, "v1", unit=action)
                self.source.write_bytes(png(2))
                foreign = self.root / "foreign"
                foreign.write_bytes(png(33))
                foreign.chmod(0o600)
                command = self.command("record", "--role", "current", "--revision", "v2", "--key", KEY,
                                       "--previous", first["id"], "--source", self.source, unit=action)
                album = self.album.parent / action
                current = album / "current" / f"{KEY}.png"
                result = subprocess.run([*command[:2], "-c", inject, str(foreign), action, str(current), *command[2:]],
                                        cwd=self.root, capture_output=True, timeout=10)
                self.assertNotEqual(result.returncode, 0)
                self.assertEqual(foreign.exists(), action.endswith("edit"))
                self.invoke("status", "--key", KEY, unit=action, error=True)
                changed_target = action.startswith("target-")
                self.assertEqual(current.read_bytes(), png(33 if changed_target else 1))
                pending, = album.glob(".view-*")
                self.assertEqual(pending.read_bytes(), png(2 if changed_target else 33))
                self.assertEqual(self.original(first).read_bytes(), png(1))

    def test_multichunk_capture_crosses_decompression_blocks(self):
        def chunk(tag, data):
            return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data))

        header = struct.pack(">IIBBBBB", 1537, 320, 8, 6, 0, 0, 0)
        pixels = zlib.compress((b"\x04" + b"\x00\x40\x80\xff" * 1537) * 320)
        encoded = (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header) + chunk(b"IDAT", pixels[:50])
                   + chunk(b"IDAT", pixels[50:]) + chunk(b"IEND", b""))
        self.source.write_bytes(encoded)
        receipt = self.invoke("record", "--role", "current", "--key", KEY, "--revision", "v1",
                              "--previous", "none", "--source", self.source)
        self.assertEqual(self.original(receipt).read_bytes(), encoded)

    def test_late_arrivals_in_retirement_storage_are_not_overwritten_or_deleted(self):
        inject = """
import os, runpy, sys
phase, incoming, original = sys.argv[1:4]
armed = True
def change(event, args):
    global armed
    if not armed:
        return
    if phase == "move" and event == "os.rename" and str(args[0]) == original:
        target = args[1]
    elif phase == "remove" and event == "os.remove":
        target = args[0]
    else:
        return
    armed = False
    os.replace(incoming, target)
sys.addaudithook(change)
sys.argv = sys.argv[4:]
runpy.run_path(sys.argv[0], run_name="__main__")
"""
        for phase in ("move", "remove"):
            with self.subTest(phase=phase):
                first = self.record(1, "v1", unit=phase)
                self.record(2, "v2", first["id"], unit=phase)
                preview = self.invoke("prune", unit=phase)
                command = self.command("prune", "--apply", "--requested-close", "--integrated",
                                       "--references-checked", "--snapshot", preview["snapshot"], unit=phase)
                foreign = self.root / "incoming"
                foreign.write_bytes(png(44))
                foreign.chmod(0o600)
                result = subprocess.run([*command[:2], "-c", inject, phase, str(foreign),
                                         str(self.original(first)), *command[2:]], cwd=self.root,
                                        capture_output=True, timeout=10)
                self.assertFalse(foreign.exists())
                self.assertNotEqual(result.returncode, 0, result.stdout)
                self.assertTrue(any(p.read_bytes() == png(44) for p in (self.album.parent / phase).rglob("*")
                                    if p.is_file()))
                if phase == "move":
                    self.assertEqual(self.original(first).read_bytes(), png(1))

    def test_switch_has_no_missing_view_and_never_follows_replaced_storage(self):
        first = self.record(1, "v1")
        self.source.write_bytes(png(2))
        command = self.command("record", "--role", "current", "--revision", "v2", "--key", KEY,
                               "--previous", first["id"], "--source", self.source)
        interrupt = """
import os, runpy, sys
def stop(event, args):
    if event == 'os.remove':
        os._exit(96)
sys.addaudithook(stop)
sys.argv = sys.argv[1:]
runpy.run_path(sys.argv[0], run_name="__main__")
"""
        stopped = subprocess.run([*command[:2], "-c", interrupt, *command[2:]], cwd=self.root,
                                 capture_output=True, timeout=10)
        self.assertEqual(stopped.returncode, 96, stopped.stderr)
        current = self.album / "current" / (KEY + ".png")
        pending = [p for p in self.album.iterdir() if p.name.startswith((".hold-", ".view-"))]
        external = self.root / "other"
        external.mkdir()
        incoming = external / "display"
        incoming.write_bytes(png(99))
        incoming.chmod(0o600)
        visible = current.exists()
        path = sorted(pending)[0]
        is_dir = path.is_dir()
        path.rename(self.root / "parked")
        path.symlink_to(external if is_dir else incoming, target_is_directory=is_dir)
        self.invoke("status", "--key", KEY, error=True)
        self.assertTrue(incoming.exists(), "outside capture was moved")
        self.assertEqual(incoming.read_bytes(), png(99))
        self.assertTrue(visible)
        self.assertEqual(current.read_bytes(), png(2))

    def test_invalid_source_cannot_be_promoted(self):
        self.source.write_bytes(png(1)[:16] + png(1)[-12:])
        args = ("record", "--key", KEY, "--role", "current", "--revision", "v1",
                "--previous", "none", "--source", self.source)
        self.invoke(*args, error=True)
        self.source.unlink()
        target = self.root / "target"
        target.write_bytes(png(1))
        self.source.symlink_to(target)
        self.invoke(*args, error=True)
        self.assertEqual(self.invoke("status", "--key", KEY)["id"], "none")

    def test_no_prune_without_a_verified_replacement_and_registered_unit(self):
        self.invoke("prune", error=True)
        self.prune("0" * 64, error=True)
        self.assertFalse(self.album.parent.exists())
        first = self.record(1, "v1")
        failed = self.record(2, "v2", first["id"], role="failure")
        self.assertEqual(self.prune()["removed"], 0)
        self.assertEqual(self.original(first).read_bytes(), png(1))
        last = self.record(3, "v3", failed["id"])
        snapshot = self.invoke("prune")["snapshot"]
        self.original(last).unlink()
        self.prune(snapshot, error=True)
        self.assertEqual(self.original(first).read_bytes(), png(1))

    def test_failure_does_not_make_previous_success_disposable(self):
        first = self.record(1, "v1")
        failed = self.record(2, "v2", first["id"], role="failure")
        self.assertEqual(self.prune()["removed"], 0)
        last = self.record(3, "v3", failed["id"])
        self.assertEqual(self.prune()["removed"], 1)
        self.record(4, "v4", last["id"], role="failure")
        self.assertEqual(self.prune()["removed"], 0)
        self.assertEqual(self.original(last).read_bytes(), png(3))

    def test_a_replacement_cannot_destroy_the_only_copy_of_a_missing_original(self):
        first = self.record(1, "v1")
        self.original(first).unlink()
        self.record(2, "v2", first["id"], error=True)
        self.assertEqual((self.album / "current" / f"{KEY}.png").read_bytes(), png(1))

    def test_identical_retry_cannot_confirm_or_approve_a_conflicting_display_copy(self):
        for role in ("current", "before"):
            with self.subTest(role=role):
                revision = BASE if role == "before" else "build7"
                self.source.write_bytes(png(12))
                args = ("record", "--role", role, "--key", KEY, "--revision", revision,
                        "--previous", "none", "--source", self.source)
                receipt = self.invoke(*args)
                displayed = self.album / role / f"{KEY}.png"
                displayed.write_bytes(png(13))
                self.invoke(*args, error=True)
                self.invoke(*args, "--reason", "approved", error=True)
                self.invoke("protect", "--id", receipt["id"], "--reason", "approved", error=True)
                self.assertEqual(displayed.read_bytes(), png(13))
                self.assertEqual(self.original(receipt).read_bytes(), png(12))
                displayed.write_bytes(png(12))
                self.assertEqual(self.invoke(*args), receipt)

    def test_a_changed_display_copy_is_not_a_verified_render(self):
        draft = self.record(1, "v1")
        self.record(2, "v2", draft["id"])
        current = self.album / "current" / f"{KEY}.png"
        snapshot = self.invoke("prune")["snapshot"]
        current.write_bytes(png(3))
        self.invoke("status", "--key", KEY, error=True)
        self.pair("v2", error=True)
        self.prune(snapshot, error=True)
        self.assertEqual(self.original(draft).read_bytes(), png(1))
        self.assertEqual(current.read_bytes(), png(3))

    def test_cross_unit_copy_and_hard_links_cannot_authorize_cleanup(self):
        import os
        import shutil

        draft = self.record(1, "v1")
        self.record(2, "v2", draft["id"])
        snapshot = self.invoke("prune")["snapshot"]
        copied = self.album.parent / "copied"
        shutil.copytree(self.album, copied)
        self.prune(snapshot, unit="copied", error=True)
        os.link(self.original(draft), self.root / "saved.png")
        self.prune(snapshot, error=True)
        self.assertEqual(self.original(draft).read_bytes(), png(1))
