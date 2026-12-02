#!/usr/bin/env python3
"""Select branches from all pages of the authenticated provider's closed pull requests."""

import argparse
import json
import re
import subprocess
import sys


def provider_id(record):
    if not isinstance(record, dict) or type(record.get("id")) is not int or record["id"] <= 0:
        raise ValueError("missing provider identity")
    return record["id"]


def candidates(pages, repo_id, author_id, base):
    if not isinstance(pages, list) or not pages or not all(isinstance(page, list) for page in pages):
        raise ValueError("expected a complete list of pages")
    heads = {}
    other_authors = set()
    uncertain = set()
    for page in pages:
        for pull in page:
            if pull["base"]["ref"] != base:
                continue
            if provider_id(pull["base"]["repo"]) != repo_id:
                raise ValueError("base repository does not match the selected destination")
            name, oid = pull["head"]["ref"], pull["head"]["sha"]
            try:
                source = provider_id(pull["head"]["repo"])
                author = provider_id(pull["user"])
            except ValueError:
                uncertain.add(name)
                continue
            if source != repo_id:
                continue
            if author != author_id:
                other_authors.add(name)
                continue
            if pull["merged_at"] is None:
                continue
            if isinstance(name, str) and "=" in name:
                uncertain.add(name)
                continue
            if not isinstance(name, str) or not name or name.startswith("-"):
                raise ValueError("branch cannot be encoded as a cleanup candidate")
            if subprocess.run(["git", "check-ref-format", f"refs/heads/{name}"]).returncode:
                raise ValueError("invalid branch name")
            if not re.fullmatch(r"[0-9a-f]{40}(?:[0-9a-f]{24})?", oid):
                raise ValueError("missing merged head")
            if heads.setdefault(name, oid) != oid:
                uncertain.add(name)
    for name in sorted(uncertain):
        print(f"Kept {json.dumps(name)}: incomplete or ambiguous PR evidence.", file=sys.stderr)
    excluded = uncertain | other_authors
    return [{"branch": branch, "oid": oid} for branch, oid in sorted(heads.items()) if branch not in excluded]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repo-id", type=int, required=True)
    parser.add_argument("--author-id", type=int, required=True)
    parser.add_argument("--base", required=True)
    args = parser.parse_args()
    try:
        rows = candidates(json.load(sys.stdin), args.repo_id, args.author_id, args.base)
    except (KeyError, TypeError, ValueError, OSError):
        parser.exit(1, "Incomplete or ambiguous pull request evidence. Keep the sweep pending.\n")
    print(json.dumps(rows))


if __name__ == "__main__":
    main()
