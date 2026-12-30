"""Keep local PNG originals and recoverable current/before views for one delivery."""
import argparse
from contextlib import contextmanager
import ctypes
from dataclasses import asdict, dataclass
import fcntl
from hashlib import sha256
import json
import os
from pathlib import Path
import re
import stat
import struct
import sys
import uuid
import zlib


REASONS = ("approved", "pending", "retained", "reference")
ROLES = ("current", "before", "failure")
SLUG = r"[a-z0-9][a-z0-9_-]{0,119}"
REVISION = r"[A-Za-z0-9][A-Za-z0-9_.:+-]{0,159}"
IDENTIFIER = r"[0-9a-f]{32}"
DIGEST = r"[0-9a-f]{64}"


class Conflict(Exception):
    pass


def require(ok, message="Invalid or conflicting capture state. Preserve the folder and check the receipt."):
    if not ok:
        raise Conflict(message)


def matches(pattern, value):
    return isinstance(value, str) and re.fullmatch(pattern, value) is not None


def directory(path, private=True):
    if private:
        path.mkdir(mode=0o700, exist_ok=True)
    info = path.lstat()
    require(path.resolve(strict=True) == path and stat.S_ISDIR(info.st_mode)
            and info.st_uid == os.getuid() and not info.st_mode & (0o077 if private else 0o022),
            "Use an owned directory without links or shared write access and a private unit folder.")
    return [info.st_dev, info.st_ino]


def read(path, *, source=False):
    require(path.resolve(strict=True) == path)
    with os.fdopen(os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK), "rb") as stream:
        info = os.fstat(stream.fileno())
        require(stat.S_ISREG(info.st_mode) and info.st_nlink == 1 and info.st_uid == os.getuid()
                and (source or not info.st_mode & 0o077) and info.st_size <= 128 * 1024 * 1024,
                "Expected a single owned regular file of at most 128 MiB.")
        data = stream.read(info.st_size + 1)
        require(len(data) == info.st_size and info.st_ctime_ns == os.fstat(stream.fileno()).st_ctime_ns
                and os.path.samestat(info, path.lstat()))
    return data, info.st_ino


def check_png(data):
    message = "Use a complete non-interlaced gray or RGB PNG, up to 128 MiB decoded."
    require(data.startswith(b"\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), message)
    width, height, depth, color, compression, filtering, interlace = struct.unpack(">IIBBBBB", data[16:29])
    channels = {0: 1, 2: 3, 4: 2, 6: 4}.get(color)
    require(channels and width and height and depth in (8, 16)
            and not (compression or filtering or interlace), message)
    stride = 1 + width * channels * (depth // 8)
    remaining = stride * height
    require(remaining <= 128 * 1024 * 1024, message)
    stream = zlib.decompressobj()
    offset = 8
    ended = started = palette = False
    while offset + 12 <= len(data):
        size = int.from_bytes(data[offset:offset + 4], "big")
        kind = data[offset + 4:offset + 8]
        end = offset + 8 + size
        payload = memoryview(data)[offset + 8:end]
        require(end + 4 <= len(data) and re.fullmatch(rb"[a-zA-Z]{2}[A-Z][a-zA-Z]", kind)
                and zlib.crc32(memoryview(data)[offset + 4:end]) == int.from_bytes(data[end:end + 4], "big"),
                message)
        if kind == b"IDAT":
            require(not ended, message)
            started = True
            for start in range(0, size, 65536):
                part = payload[start:start + 65536]
                while part:
                    pixels = stream.decompress(part, min(remaining + 1, 1 << 20))
                    require(not stream.unused_data and len(pixels) <= remaining
                            and all(n <= 4 for n in pixels[remaining % stride::stride]), message)
                    remaining -= len(pixels)
                    part = stream.unconsumed_tail
        elif kind == b"IEND":
            require(size == 0 and stream.eof and not remaining and end + 4 == len(data), message)
            return
        elif kind == b"PLTE":
            require(not palette and not started and color in (2, 6) and 0 < size <= 768 and size % 3 == 0, message)
            palette = True
        else:
            require(offset == 8 or kind[0] & 32, message)
            ended = started
        offset = end + 4
    raise Conflict(message)


@contextmanager
def parent_fd(path):
    identity = directory(path.parent)
    fd = os.open(path.parent, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        info = os.fstat(fd)
        require([info.st_dev, info.st_ino] == identity)
        yield fd
    finally:
        os.close(fd)


def move(source, target, source_inode, *, exchange_inode=None):
    libc = ctypes.CDLL(None)
    if sys.platform == "darwin":
        rename = libc.renameatx_np
        exclusive = 4  # RENAME_EXCL in sys/stdio.h.
    elif sys.platform.startswith("linux"):
        rename = libc.renameat2
        exclusive = 1  # RENAME_NOREPLACE in linux/fs.h.
    else:
        raise Conflict("Missing exclusive rename or exchange. Keep the captures separately.")
    flags = 2 if exchange_inode is not None else exclusive  # RENAME_SWAP and RENAME_EXCHANGE share the same value.
    with parent_fd(source) as src, parent_fd(target) as dst:
        sys.audit("os.rename", str(source), str(target), -1, -1)
        require(os.stat(source.name, dir_fd=src, follow_symlinks=False).st_ino == source_inode,
                "The source changed before the move. Preserve both files and check the receipt.")
        if exchange_inode is not None:
            require(os.stat(target.name, dir_fd=dst, follow_symlinks=False).st_ino == exchange_inode,
                    "The displayed capture changed before the exchange. Preserve both files.")
        if rename(src, os.fsencode(source.name), dst, os.fsencode(target.name), flags):
            raise Conflict("Atomic move failed. Preserve both files and check storage and ownership.")


def discard(slot, inode, digest):
    libc = ctypes.CDLL(None)
    with parent_fd(slot) as fd:
        sys.audit("os.remove", str(slot), -1)
        data, actual = read(slot)
        require(actual == inode and sha256(data).hexdigest() == digest
                and os.stat(slot.name, dir_fd=fd, follow_symlinks=False).st_ino == inode,
                "A file changed during retirement. Preserve the unit and inspect the receipt.")
        require(libc.unlinkat(fd, os.fsencode(slot.name), 0) == 0, "Could not retire the isolated file.")


def withdraw(path, slot, inode, digest):
    if not os.path.lexists(slot):
        move(path, slot, inode)
    require(not os.path.lexists(path), "Another file appeared. Preserve both and reconcile the receipt.")
    discard(slot, inode, digest)


def create(path, data):
    with path.open("xb") as output:
        output.write(data)
        output.flush()
        os.fsync(output.fileno())
        return os.fstat(output.fileno()).st_ino


def encode(data):
    return json.dumps(data, sort_keys=True, separators=(",", ":")).encode()


def unique(pairs):
    result = dict(pairs)
    require(len(result) == len(pairs))
    return result


@dataclass
class Capture:
    id: str
    key: str
    revision: str
    role: str
    previous: str
    digest: str
    inode: int
    reasons: list
    view_inode: int = 0
    removed: bool = False

    @property
    def slot(self):
        return ("before" if self.role == "before" else "current", self.key)

    def validate(self, base):
        require(matches(IDENTIFIER, self.id) and matches(SLUG, self.key)
                and matches(REVISION, self.revision) and self.role in ROLES
                and (self.role != "before" or (self.revision == base and self.previous == "none"))
                and type(self.view_inode) is int and (self.view_inode > 0) == (self.role != "failure")
                and type(self.inode) is int and
                ((self.inode > 0 and matches(DIGEST, self.digest))
                 or (self.role == "failure" and self.inode == 0 and self.digest == ""))
                and type(self.removed) is bool and isinstance(self.reasons, list)
                and all(reason in REASONS for reason in self.reasons))


class Album:
    def __init__(self, root, base, owner, *, initialize):
        self.root = root
        self.originals = root / ".originals"
        self.index = root / ".index.json"
        self.owner = dict(version=1, base=base, unit=root.name, owner=owner)
        self.entries = {}
        self.heads = {}
        self.publishing = None
        self.retiring = None
        if not os.path.lexists(self.index):
            require(initialize, "Unknown capture unit.")
            require(all(p.name.startswith(".stage-") for p in root.iterdir()),
                    "An unregistered folder already exists. Choose a new unit.")
            self.save()
        data = json.loads(read(self.index)[0], object_pairs_hook=unique)
        self.checksum = data.pop("checksum")
        require(self.checksum == sha256(encode(data)).hexdigest())
        rows = data.pop("entries")
        self.retiring = data.pop("retiring")
        self.publishing = data.pop("publishing")
        require(data == self.owner and isinstance(rows, list),
                "Work, unit or base differs from the registered delivery.")
        for row in rows:
            item = Capture(**row)
            item.validate(base)
            self.add(item)
        require(all(not item.removed or self.eligible(item) for item in self.entries.values()))
        for path in (self.originals, root / "before", root / "current"):
            directory(path)
        if self.retiring is not None:
            identifier, nonce = self.retiring
            require(matches(IDENTIFIER, nonce))
            item = self.entries[identifier]
            require(self.publishing is None and self.eligible(item) and not item.removed)
            parked = self.root / (".retire-" + nonce)
            if os.path.lexists(parked):
                data, inode = read(parked)
                require(inode == item.inode and sha256(data).hexdigest() == item.digest)
                move(parked, self.original(item), inode)
                self.verified(item)
            item.removed = not os.path.lexists(self.original(item))
            self.retiring = None
            self.save()
        if self.publishing is not None:
            item = self.entries[self.publishing]
            require(self.heads[item.slot] == item)
            self.publish(item)

    def save(self):
        data = dict(self.owner, entries=[asdict(i) for i in self.entries.values()], publishing=self.publishing,
                    retiring=self.retiring)
        self.checksum = data["checksum"] = sha256(encode(data)).hexdigest()
        temporary = self.root / (".stage-" + uuid.uuid4().hex)
        create(temporary, encode(data))
        temporary.replace(self.index)

    def add(self, item):
        head = self.heads.get(item.slot)
        require(item.id not in self.entries and item.previous == (head.id if head else "none"),
                "Predecessor conflict. Inspect status --key before retrying.")
        self.heads[item.slot] = item
        self.entries[item.id] = item

    def original(self, item):
        return self.originals / (item.id + ".png")

    def receipt(self, item):
        path = str(self.original(item).relative_to(self.root.parent.parent)) if item.digest else None
        return dict(id=item.id, path=path, role=item.role, revision=item.revision, key=item.key,
                    unit=self.root.name, base=self.owner["base"], previous=item.previous)

    def verified(self, item):
        data, inode = read(self.original(item))
        require(inode == item.inode and sha256(data).hexdigest() == item.digest,
                "An original changed. Preserve the files and reconcile the receipt.")

    def view(self, item):
        return self.root / item.slot[0] / (item.key + ".png")

    def verify_view(self, item):
        data, inode = read(self.view(item))
        require(inode == item.view_inode and sha256(data).hexdigest() == item.digest,
                "A displayed capture changed. Preserve the files and reconcile the receipt.")

    def verify_receipt(self, item):
        if item.digest:
            self.verified(item)
        if self.heads[item.slot] == item:
            if item.role == "failure":
                require(not os.path.lexists(self.view(item)), "A pending variant has an unexpected display copy.")
            else:
                self.verify_view(item)

    def check_view(self, item):
        path = self.view(item)
        if not os.path.lexists(path):
            return None
        data, inode = read(path)
        digest = sha256(data).hexdigest()
        previous = self.entries.get(item.previous)
        require(previous and previous.role == "current" and previous.digest == digest
                and previous.view_inode == inode,
                "The destination is not the registered predecessor. Keep it and inspect the conflict.")
        self.verified(previous)
        return inode

    def publish(self, item):
        path = self.view(item)
        pending = self.root / (".view-" + item.id)
        previous = self.entries.get(item.previous)
        if item.digest:
            self.verified(item)
        if item.role == "failure":
            if os.path.lexists(pending) or self.check_view(item):
                self.verified(previous)
                withdraw(path, pending, previous.view_inode, previous.digest)
        elif os.path.lexists(pending):
            data, inode = read(pending)
            if inode == item.view_inode:
                require(sha256(data).hexdigest() == item.digest)
                move(pending, path, item.view_inode, exchange_inode=self.check_view(item))
            self.verify_view(item)
            if os.path.lexists(pending):
                self.verified(previous)
                discard(pending, previous.view_inode, previous.digest)
        self.verify_receipt(item)
        self.publishing = None
        self.save()

    def record(self, args):
        require(args.source or args.role == "failure", "Only a failed attempt may omit --source.")
        data = read(args.source.absolute(), source=True)[0] if args.source else None
        if data is not None:
            check_png(data)
        digest = sha256(data).hexdigest() if data else ""
        item = Capture(uuid.uuid4().hex, args.key, args.revision, args.role, args.previous,
                       digest, 0, [args.reason] if args.reason else [])
        head = self.heads.get(item.slot)
        if head and (head.previous, head.revision, head.role, head.digest) == (
                item.previous, item.revision, item.role, item.digest):
            if args.reason and head.digest:
                return self.protect(head.id, args.reason)
            self.verify_receipt(head)
            return self.receipt(head)
        self.add(item)
        self.check_view(item)
        if data:
            item.inode = create(self.original(item), data)
            if item.role != "failure":
                item.view_inode = create(self.root / (".view-" + item.id), data)
        item.validate(self.owner["base"])
        self.publishing = item.id
        self.save()
        self.publish(item)
        return self.receipt(item)

    def protect(self, identifier, reason):
        item = self.entries[identifier]
        require(not item.removed and item.digest, "No original available to protect.")
        self.verify_receipt(item)
        if reason not in item.reasons:
            item.reasons.append(reason)
            self.save()
        return self.receipt(item)

    def pair(self, key, revision):
        before = self.heads.get(("before", key))
        after = self.heads.get(("current", key))
        require(after and after.role == "current" and after.revision == revision,
                "Missing current capture for this variant and revision.")
        self.verify_receipt(after)
        if before:
            self.verify_receipt(before)
        return dict(before=self.receipt(before)["path"] if before else None,
                    before_id=before.id if before else None, after=self.receipt(after)["path"], after_id=after.id)

    def superseded(self, item):
        return item.role == "current" and self.heads[item.slot] != item

    def eligible(self, item):
        return self.superseded(item) and not item.reasons

    def status(self, key):
        items = [i for i in self.entries.values() if not i.removed]
        counts = {role: sum(i.role == role for i in self.heads.values()) for role in ROLES}
        counts["superseded"] = sum(self.superseded(i) for i in items)
        counts["protected"] = sum(bool(i.reasons) or i.role != "current" for i in items)
        counts["pending"] = counts.pop("failure")
        if key:
            before = self.heads.get(("before", key))
            if before:
                self.verify_receipt(before)
                counts.update(before_id=before.id, before_path=self.receipt(before)["path"])
            head = self.heads.get(("current", key))
            if head:
                self.verify_receipt(head)
            counts.update(self.receipt(head) if head else dict(id="none", path=None))
        return counts

    def prune(self, apply, snapshot, full):
        pending = any(i.role == "failure" for i in self.heads.values())
        drafts = [] if pending else [i for i in self.entries.values() if self.eligible(i) and not i.removed]
        for item in self.entries.values():
            if not item.removed:
                self.verify_receipt(item)
        ids = [item.id for item in drafts]
        fingerprint = sha256(encode([self.checksum, ids])).hexdigest()
        if apply:
            require(snapshot == fingerprint, "The reviewed inventory changed. Check references and preview again.")
            for item in drafts:
                nonce = uuid.uuid4().hex
                self.retiring = [item.id, nonce]
                self.save()
                withdraw(self.original(item), self.root / (".retire-" + nonce), item.inode, item.digest)
                self.retiring = None
                item.removed = True
                self.save()
        result = dict(eligible=len(drafts), removed=len(drafts) if apply else 0, pending=pending,
                      snapshot=fingerprint)
        if full:
            result["ids"] = ids
        return result


class Parser(argparse.ArgumentParser):
    def error(self, message):
        raise Conflict("Invalid arguments. See --help for usage.")


def arguments():
    parser = Parser(allow_abbrev=False, description=__doc__)
    parser.add_argument("--work", type=Path, required=True)
    parser.add_argument("--unit", required=True)
    parser.add_argument("--base", required=True)
    commands = parser.add_subparsers(dest="command", required=True)
    record = commands.add_parser("record", allow_abbrev=False)
    record.add_argument("--role", choices=ROLES, required=True)
    record.add_argument("--previous", required=True)
    record.add_argument("--source", type=Path)
    record.add_argument("--reason", choices=REASONS)
    pair = commands.add_parser("pair", allow_abbrev=False)
    for command in (record, pair):
        command.add_argument("--key", required=True)
        command.add_argument("--revision", required=True)
    commands.add_parser("status", allow_abbrev=False).add_argument("--key")
    protect = commands.add_parser("protect", allow_abbrev=False)
    protect.add_argument("--id", required=True)
    protect.add_argument("--reason", choices=REASONS, required=True)
    prune = commands.add_parser("prune", allow_abbrev=False)
    prune.add_argument("--snapshot")
    prune.add_argument("--full", action="store_true")
    for option in ("apply", "integrated", "requested-close", "references-checked"):
        prune.add_argument("--" + option, action="store_true")
    flags = [a.split("=")[0] for a in sys.argv[1:] if a.startswith("--")]
    require(len(flags) == len(set(flags)), "Duplicate option.")
    args = parser.parse_args()
    require(matches(SLUG, args.unit) and matches(r"[0-9a-f]{40}([0-9a-f]{24})?", args.base)
            and (getattr(args, "key", None) is None or matches(SLUG, args.key))
            and matches(REVISION, getattr(args, "revision", "x")),
            "Use lowercase unit and key slugs, a full base hash and a short build identifier.")
    if args.command == "record" and args.role == "before":
        require(args.revision == args.base and args.previous == "none", "Use the original base for before.")
    if args.command == "prune" and args.apply:
        require(args.integrated and args.requested_close and args.references_checked and args.snapshot,
                "Removal needs confirmed integration, requested close, checked references and a preview snapshot.")
    return args


def main():
    args = arguments()
    os.umask(0o077)
    work = directory(args.work, private=False)
    images = args.work / "images"
    root = images / args.unit
    if args.command in ("prune", "pair", "protect"):
        require(os.path.lexists(root / ".index.json"), "Unknown capture unit.")
    images.mkdir(mode=0o700, exist_ok=True)
    directory(images, private=False)
    identity = directory(root)
    fd = os.open(root, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        fcntl.flock(fd, fcntl.LOCK_EX)
        require(os.path.samestat(os.fstat(fd), root.lstat()))
        album = Album(root, args.base, [work, identity], initialize=args.command in ("record", "status"))
        if args.command == "record":
            return album.record(args)
        if args.command == "pair":
            return album.pair(args.key, args.revision)
        if args.command == "protect":
            return album.protect(args.id, args.reason)
        if args.command == "prune":
            return album.prune(args.apply, args.snapshot, args.full)
        return album.status(args.key)
    finally:
        os.close(fd)


if __name__ == "__main__":
    try:
        print(json.dumps(main()))
    except Conflict as exc:
        sys.exit(str(exc))
    except (OSError, struct.error, zlib.error, ValueError, KeyError, TypeError, AttributeError, RecursionError, RuntimeError):
        sys.exit("Cannot verify capture storage or input. Preserve the files and check permissions and receipts.")
