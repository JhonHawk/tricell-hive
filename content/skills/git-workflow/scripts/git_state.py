#!/usr/bin/env python3
"""Report a work branch's Git and pull-request state as one JSON object.

Usage:
  python3 -I git_state.py --base BRANCH [--repo DIR] [--remote NAME] [--fetch]
                          [--pr N | --no-pr] [--since ISO-8601] [--timeout SECONDS] [--full]
  python3 -I git_state.py merge-gate --pr N [--repo DIR] [--remote NAME] [--timeout SECONDS]
  python3 -I git_state.py commit --repo DIR -m MESSAGE [--output-root RELATIVE_PATH]...
                          [--previous-output SHA256] [--full] -- PATH...

Except for commit, it changes nothing but the remote-tracking refs that --fetch
updates. It reports facts and decides nothing: which commits belong to the
work, which reviewer is a bot and whether a thread still applies stay with the
git-workflow skill. Each review and comment carries `on_head` (its commit is
the pull request's head) and `after_since` (later than --since).

By default the JSON is a summary: at most 20 commits (12-character SHA, subject,
author name); only the checks that are not `success`, with `checks_count`; no
body for an inline comment whose thread the pull request's author answered
last, unless it is later than --since (`bodies_omitted` counts them), and other
bodies cut at 1,200 characters; and only the reviews and comments that fit in
what the other fields leave of 8,192 bytes, at least one: those later than
--since first, then those with text by someone other than the pull request's
author, newest first (`<list>_omitted` counts the rest of each list). --full
prints every field.

Exit status: 0 when every source answered, 1 when one failed (its field holds
`error`; the others are kept), 2 on invalid usage or when DIR is not a Git
repository.

`merge-gate` reads one pull request from GitHub, changes nothing and never
merges. It prints one JSON line: `repo` and `head` (what it read),
`base_current` (the head contains the live base branch, or merging the two
leaves the head's files as they are and GitHub does not require the head to
contain it; null while GitHub's test merge is not of both), `holds` (what
stops the merge), `to_check` (what needs a decision, such as a check that failed or
still runs, a workflow that waits for approval or an approval of an earlier
commit),
`pending_bots` (bots asked for a review, which hold nothing), `auto_merge` and
the counts of checks, reviews and comments. `verdict` is `clear`, `hold`, `check` or, when a
source failed, `unknown` with its `errors`. The merge-gate rule decides what a
grant or a delivery mode lifts. Exit status: 0 only for `clear`, 3 for `hold`
or `check`, 1 for `unknown`, 2 on invalid usage.
"""

import argparse
import codecs
import json
import os
import re
import runpy
import shutil
import signal
import stat
import subprocess
import sys
import tempfile
from datetime import datetime, timezone
from pathlib import Path
from urllib.parse import quote

FETCH_TIMEOUT = 60
COMMAND_TIMEOUT = 20
MAX_OUTPUT = 8 * 1024 * 1024
MAX_COMMITS = 200
SUMMARY_COMMITS = 20
SHA_LENGTH = 12
BODY_LIMIT = 1200
SUMMARY_CAP = 8192
SUMMARY_MARGIN = 256
COMMENT_LISTS = ("reviews", "review_comments", "comments")
GATE_NAMES = 10
GATE_NAME_LENGTH = 60
PASSED_CHECKS = ("success", "neutral", "skipped")
FILE_SCAN_OVERLAP = 4096
EMPTY_TREE = {
    "sha1": "4b825dc642cb6eb9a060e54bf8d69288fbee4904",
    "sha256": "6ef19b41225c5369f1c104d45d8d85efa9b057b53b14b4b9b939dd74decc5321",
}

SAFE_ENV = {
    "GIT_OPTIONAL_LOCKS": "0",
    "GIT_TERMINAL_PROMPT": "0",
    "GCM_INTERACTIVE": "never",
    "GH_PROMPT_DISABLED": "1",
    "GH_NO_UPDATE_NOTIFIER": "1",
    "GH_PAGER": "cat",
    "PAGER": "cat",
    "NO_COLOR": "1",
    "LC_ALL": "C",
}


class Runner:
    """Runs one program per call: no shell, no stdin, no controlling terminal,
    a time limit that kills the whole process group, and a capped output."""

    def __init__(self, cap):
        self.cap = cap
        self.env = None
        self.truncated = False

    def environment(self, git):
        if self.env is None:
            env = dict(os.environ)
            # Drop the variables that would point git at another repository,
            # so --repo always decides which one is read.
            try:
                listed = subprocess.run(
                    [git, "rev-parse", "--local-env-vars"],
                    capture_output=True, text=True, timeout=COMMAND_TIMEOUT,
                    stdin=subprocess.DEVNULL, cwd=os.path.abspath(os.sep),
                ).stdout.split()
            except (OSError, subprocess.SubprocessError):
                listed = []
            for key in listed:
                env.pop(key, None)
            env.update(SAFE_ENV)
            self.env = env
        return self.env

    def run(self, argv, timeout, env):
        limit = min(timeout, self.cap) if self.cap else timeout
        try:
            proc = subprocess.Popen(
                argv, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                stderr=subprocess.PIPE, env=env, start_new_session=True,
            )
        except OSError as exc:
            return None, "", f"cannot run {os.path.basename(argv[0])}: {exc.strerror}"
        try:
            out, err = proc.communicate(timeout=limit)
        except subprocess.TimeoutExpired:
            try:
                os.killpg(proc.pid, signal.SIGKILL)
            except OSError:
                pass
            proc.communicate()
            return None, "", f"{os.path.basename(argv[0])} {argv[1] if len(argv) > 1 else ''} timed out after {limit:g}s".replace("  ", " ")
        self.truncated = len(out) > MAX_OUTPUT
        out = out[:MAX_OUTPUT].decode("utf-8", "replace")
        err = err[:4096].decode("utf-8", "replace").strip()
        return proc.returncode, out, err


class State:
    def __init__(self, args):
        self.args = args
        self.runner = Runner(args.timeout)
        self.git = shutil.which("git")
        self.gh = shutil.which("gh")
        self.failed = False

    # -- git ---------------------------------------------------------------

    def git_run(self, *args, timeout=COMMAND_TIMEOUT, extra_env=None):
        env = self.runner.environment(self.git)
        if extra_env:
            env = {**env, **extra_env}
        argv = [self.git, "-C", self.args.repo, "-c", "gc.auto=0", "-c", "maintenance.auto=false",
                "-c", "log.showSignature=false", *args]
        return self.runner.run(argv, timeout, env)

    def git_out(self, *args):
        code, out, err = self.git_run(*args)
        if code != 0:
            return None, err or f"git {args[0]} exited {code}"
        return out.strip(), None

    def is_ancestor(self, ancestor, ref):
        code, _, err = self.git_run("merge-base", "--is-ancestor", ancestor, ref)
        if code == 0:
            return True, None
        if code == 1:
            return False, None
        return None, err or "git merge-base failed"

    def git_state(self):
        a = self.args
        state = {"repo": None, "branch": None, "head": None, "upstream": None, "dirty": None,
                 "base": f"{a.remote}/{a.base}", "fetch": {"ran": False, "ok": None, "error": None},
                 "ahead": None, "behind": None, "commits_ahead": None, "commits_ahead_truncated": False,
                 "base_in_head": None, "pushed_head": None, "base_in_pushed_head": None, "errors": []}
        top, err = self.git_out("rev-parse", "--show-toplevel")
        if top is None:
            return None, err
        state["repo"] = top
        code, out, _ = self.git_run("symbolic-ref", "--quiet", "--short", "HEAD")
        state["branch"] = out.strip() if code == 0 else None
        state["head"], err = self.git_out("rev-parse", "--verify", "--quiet", "HEAD")
        if err:
            state["errors"].append(f"head: {err}")
        code, out, _ = self.git_run("rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
        state["upstream"] = out.strip() if code == 0 else None
        state["dirty"] = self.dirty(state)

        compare = True
        if a.fetch:
            state["fetch"]["ran"] = True
            code, _, err = self.git_run("fetch", "--quiet", "--no-tags", "--no-write-fetch-head",
                                        "--no-recurse-submodules", a.remote, timeout=FETCH_TIMEOUT)
            state["fetch"]["ok"] = code == 0
            if code != 0:
                state["fetch"]["error"] = err or "git fetch failed"
                compare = False

        base_ref = f"refs/remotes/{a.remote}/{a.base}"
        if compare and state["head"]:
            exists, _ = self.git_out("rev-parse", "--verify", "--quiet", base_ref)
            if exists is None:
                state["errors"].append(f"compare: {state['base']} not found; fetch it or check --base")
            else:
                self.compare(state, base_ref)

        if state["branch"]:
            pushed_ref = f"refs/remotes/{a.remote}/{state['branch']}"
            state["pushed_head"], _ = self.git_out("rev-parse", "--verify", "--quiet", pushed_ref)
            if compare and state["pushed_head"] and state["behind"] is not None:
                state["base_in_pushed_head"], err = self.is_ancestor(base_ref, pushed_ref)
                if err:
                    state["errors"].append(f"base_in_pushed_head: {err}")
        if state["errors"] or state["fetch"]["ok"] is False:
            self.failed = True
        return state, None

    def dirty(self, state):
        code, out, err = self.git_run("status", "--porcelain=v1", "-z", "--untracked-files=all")
        if code != 0:
            state["errors"].append(f"dirty: {err or 'git status failed'}")
            return None
        staged = unstaged = untracked = 0
        tokens = out.split("\0")
        i = 0
        while i < len(tokens):
            entry = tokens[i]
            i += 1
            if len(entry) < 3:
                continue
            x, y = entry[0], entry[1]
            if x == "?" and y == "?":
                untracked += 1
                continue
            if x not in " ?":
                staged += 1
            if y not in " ?":
                unstaged += 1
            if x in "RC":
                i += 1  # the rename or copy source follows as its own token
        return {"staged": staged, "unstaged": unstaged, "untracked": untracked}

    def compare(self, state, base_ref):
        counts, err = self.git_out("rev-list", "--left-right", "--count", f"{base_ref}...HEAD")
        if counts is None:
            state["errors"].append(f"ahead/behind: {err}")
            return
        behind, ahead = (int(n) for n in counts.split())
        state["behind"], state["ahead"] = behind, ahead
        log, err = self.git_out("log", f"--max-count={MAX_COMMITS}", "--format=%H%x1f%s%x1f%an <%ae>%x1f%cI%x1e",
                                f"{base_ref}..HEAD")
        if log is None:
            state["errors"].append(f"commits_ahead: {err}")
        else:
            commits = []
            for record in log.split("\x1e"):
                record = record.strip("\n")
                if not record:
                    continue
                sha, subject, author, date = record.split("\x1f")
                commits.append({"sha": sha, "subject": subject, "author": author, "date": date})
            state["commits_ahead"] = commits
            state["commits_ahead_truncated"] = ahead > len(commits)
        state["base_in_head"], err = self.is_ancestor(base_ref, "HEAD")
        if err:
            state["errors"].append(f"base_in_head: {err}")

    # -- pull request ----------------------------------------------------

    def gh_api(self, path, paginate=False):
        env = self.runner.environment(self.git) if self.git else dict(os.environ, **SAFE_ENV)
        argv = [self.gh, "api"]
        if self.host and self.host != "github.com":
            argv += ["--hostname", self.host]
        if paginate:
            argv += ["--paginate", "--slurp"]
        argv.append(path)
        code, out, err = self.runner.run(argv, COMMAND_TIMEOUT, env)
        if code != 0:
            raise ApiError(err or f"gh api {path} exited {code}")
        try:
            return json.loads(out)
        except ValueError:
            raise ApiError(f"gh api {path} returned no JSON")

    def github_repo(self):
        """The remote's owner and name; sets the host gh_api calls."""
        if not self.gh:
            raise ApiError("gh not found")
        code, url, err = self.git_run("remote", "get-url", self.args.remote)
        if code != 0:
            raise ApiError(err or "no remote")
        slug = parse_remote(url.strip())
        if not slug:
            raise ApiError(f"remote {self.args.remote} is not a GitHub repository")
        self.host, owner, name = slug
        return owner, name

    def pr_state(self, git):
        pr = {"available": False, "reason": None}
        try:
            owner, name = self.github_repo()
            repo = f"repos/{owner}/{name}"
            if self.args.pr is not None:
                data = self.gh_api(f"{repo}/pulls/{self.args.pr}")
            else:
                if not git["branch"]:
                    pr.update(available=True, reason="detached HEAD: pass --pr", number=None)
                    return pr
                found = self.gh_api(f"{repo}/pulls?state=open&head={quote(owner + ':' + git['branch'], safe='')}")
                if not found:
                    pr.update(available=True, reason="no open pull request for this branch", number=None)
                    return pr
                data = found[0]
        except ApiError as exc:
            pr["reason"] = str(exc)
            self.failed = True
            return pr

        head = data.get("head", {}).get("sha")
        pr.update(available=True, number=data.get("number"), state=data.get("state"),
                  author=(data.get("user") or {}).get("login"),
                  merged=bool(data.get("merged_at")), head_ref_oid=head,
                  head_matches_local=head is not None and head == git["head"],
                  head_matches_pushed=head is not None and head == git["pushed_head"])
        number = data.get("number")
        since = self.args.since
        pr["checks"] = self.collect(lambda: self.checks(repo, head))
        pr["reviews"] = self.collect(lambda: [
            dict(item_facts(r), state=r.get("state"), commit_id=r.get("commit_id"),
                 on_head=r.get("commit_id") == head, after_since=after(r.get("submitted_at"), since))
            for r in flatten(self.gh_api(f"{repo}/pulls/{number}/reviews?per_page=100", paginate=True))])
        pr["review_comments"] = self.collect(lambda: [
            dict(item_facts(c), path=c.get("path"), commit_id=c.get("commit_id"),
                 original_commit_id=c.get("original_commit_id"), in_reply_to_id=c.get("in_reply_to_id"),
                 on_head=c.get("original_commit_id") == head,
                 after_since=after(c.get("created_at") if c.get("in_reply_to_id") else c.get("updated_at"), since))
            for c in flatten(self.gh_api(f"{repo}/pulls/{number}/comments?per_page=100", paginate=True))])
        pr["comments"] = self.collect(lambda: [
            dict(item_facts(c), on_head=None, after_since=after(c.get("updated_at"), since))
            for c in flatten(self.gh_api(f"{repo}/issues/{number}/comments?per_page=100", paginate=True))])
        return pr

    def checks(self, repo, head):
        if not head:
            return []
        runs = []
        for page in self.gh_api(f"{repo}/commits/{head}/check-runs?per_page=100", paginate=True):
            runs += [{"name": r.get("name"), "status": r.get("status"), "conclusion": r.get("conclusion")}
                     for r in page.get("check_runs", [])]
        for page in self.gh_api(f"{repo}/commits/{head}/status?per_page=100", paginate=True):
            runs += [{"name": s.get("context"), "status": "completed" if s.get("state") != "pending" else "pending",
                      "conclusion": s.get("state")} for s in page.get("statuses", [])]
        return runs

    def merge_gate(self):
        number = self.args.pr
        gate = {"pr": number, "verdict": "unknown", "holds": [], "to_check": [], "errors": []}
        try:
            owner, name = self.github_repo()
            gate["repo"] = f"{owner}/{name}"
            repo = f"repos/{owner}/{name}"
            pr = self.gh_api(f"{repo}/pulls/{number}")
        except ApiError as exc:
            gate["errors"].append(f"pull request: {exc}")
            return gate
        head, base = pr["head"]["sha"], pr["base"]["ref"]
        gate.update(head=head, base=base, auto_merge=pr.get("auto_merge") is not None)
        if pr["state"] != "open":
            gate["holds"].append("already merged" if pr.get("merged_at") else "closed")
            gate["verdict"] = "hold"
            return gate

        # The second page of a comparison leaves out its files and patches.
        compared = self.collect(lambda: self.gh_api(
            f"{repo}/compare/{quote(base)}...{head}?per_page=1&page=2"))
        checks = self.collect(lambda: self.checks(repo, head))
        suites = self.collect(lambda: self.suites_without_runs(repo, head))
        reviews, review_comments, comments = (
            self.collect(lambda path=path: flatten(self.gh_api(f"{repo}/{path}?per_page=100", paginate=True)))
            for path in (f"pulls/{number}/reviews", f"pulls/{number}/comments", f"issues/{number}/comments"))
        if pr.get("mergeable") is None:
            # GitHub computes it after the first read asks for it.
            again = self.collect(lambda: self.gh_api(f"{repo}/pulls/{number}"))
            if "error" not in again and again["head"]["sha"] == head:
                pr = again
        for source, value in (("base comparison", compared), ("checks", checks), ("check suites", suites),
                              ("reviews", reviews),
                              ("review comments", review_comments), ("comments", comments)):
            if isinstance(value, dict) and "error" in value:
                gate["errors"].append(f"{source}: {value['error']}")
            elif source not in ("base comparison", "check suites"):
                gate[source.replace(" ", "_") + "_count"] = len(value)

        holds, to_check = gate["holds"], gate["to_check"]
        if "error" not in compared:
            behind = compared["behind_by"]
            if behind == 0:
                current = True
            elif pr.get("mergeable") is False or pr.get("mergeable_state") == "behind":
                current = False
            else:
                current = self.collect(
                    lambda: self.merge_keeps_head_files(repo, pr, compared["base_commit"]["sha"], head))
            if isinstance(current, dict):
                gate["errors"].append(f"test merge: {current['error']}")
            else:
                gate["base_current"] = current
                if current is None:
                    to_check.append(f"base: {behind} commits of {base} are missing from the head and GitHub has "
                                    "no test merge of both yet; run it again, or compare the trees with git")
                elif not current:
                    holds.append(f"base: {behind} commits of {base} are missing from the head")
        if pr.get("draft"):
            holds.append("draft")
        if pr.get("mergeable") is False:
            holds.append("conflicts with the base")
        elif pr.get("mergeable") is None:
            to_check.append("GitHub is still computing conflicts; run it again")
        if pr.get("mergeable_state") == "blocked":
            holds.append("blocked by a branch protection or ruleset requirement")
        if isinstance(checks, list):
            pending = [c["name"] for c in checks if c["status"] != "completed"]
            failed = [c["name"] for c in checks if c["status"] == "completed" and c["conclusion"] not in PASSED_CHECKS]
            if pending:
                to_check.append(f"checks running: {name_list(pending)}")
            if failed:
                to_check.append(f"checks failed: {name_list(failed)}")
            if not checks:
                to_check.append("no check reported on the head")
        if isinstance(suites, list) and suites:
            to_check.append(f"check suites that ran nothing: {name_list(suites)}")
        requested = pr.get("requested_reviewers") or []
        people = [r["login"] for r in requested if r.get("type") != "Bot"]
        teams = [t["slug"] for t in pr.get("requested_teams") or []]
        gate["pending_bots"] = [r["login"] for r in requested if r.get("type") == "Bot"][:GATE_NAMES]
        if people:
            holds.append(f"review requested from: {name_list(people)}")
        if teams:
            holds.append(f"review requested from teams: {name_list(teams)}")
        if isinstance(reviews, list):
            unapproved, earlier = human_approvals(reviews, (pr.get("user") or {}).get("login"), head)
            if unapproved:
                holds.append(f"reviewed without a standing approval: {name_list(unapproved)}")
            if earlier:
                to_check.append(f"approved an earlier commit: {name_list(earlier)}")
        merge_state = pr.get("mergeable_state")
        if not holds and not to_check and merge_state not in ("clean", "has_hooks"):
            to_check.append(f"GitHub reports the merge state {merge_state}")
        gate["verdict"] = ("unknown" if gate["errors"] else "hold" if holds else "check" if to_check else "clear")
        return gate

    def merge_keeps_head_files(self, repo, pr, base_head, head):
        """Whether GitHub's test merge of the live base and the head has the
        head's tree, so the checks that passed on the head cover the result;
        None when GitHub has no test merge of those two commits."""
        if not pr.get("merge_commit_sha"):
            return None
        merge = self.gh_api(f"{repo}/git/commits/{pr['merge_commit_sha']}")
        # GitHub can still name the test merge of an earlier base or head.
        if [parent["sha"] for parent in merge["parents"]] != [base_head, head]:
            return None
        return merge["tree"]["sha"] == self.gh_api(f"{repo}/git/commits/{head}")["tree"]["sha"]

    def suites_without_runs(self, repo, head):
        """The check suites that ended with no check run and did not pass, such
        as a fork's workflows that wait for a maintainer's approval."""
        found = []
        for page in self.gh_api(f"{repo}/commits/{head}/check-suites?per_page=100", paginate=True):
            found += [f"{(s.get('app') or {}).get('slug')} ({s.get('conclusion')})" for s in page.get("check_suites", [])
                      if s.get("status") == "completed" and not s.get("latest_check_runs_count")
                      and s.get("conclusion") not in PASSED_CHECKS]
        return found

    def collect(self, read):
        try:
            return read()
        except ApiError as exc:
            self.failed = True
            return {"error": str(exc)}


class ApiError(Exception):
    pass


REMOTE = re.compile(r"^(?:[a-z+]+://)?(?:[^@/]+@)?([^:/]+)(?::\d+)?[:/]([^/]+)/([^/]+?)(?:\.git)?/?$")


def parse_remote(url):
    m = REMOTE.match(url)
    if not m:
        return None
    host = m.group(1)
    if "github" not in host:
        return None
    return host, m.group(2), m.group(3)


def flatten(pages):
    items = []
    for page in pages:
        items += page if isinstance(page, list) else [page]
    return items


def name_list(names):
    """Names other people chose, cut and without control or direction marks."""
    names = sorted({"".join(c if c.isprintable() else "?" for c in str(n))[:GATE_NAME_LENGTH] for n in names})
    more = f" and {len(names) - GATE_NAMES} more" if len(names) > GATE_NAMES else ""
    return ", ".join(names[:GATE_NAMES]) + more


def human_approvals(reviews, author, head):
    """The people whose latest review other than a comment is not an approval,
    and those whose approval is of a commit other than the head."""
    latest = {}
    for review in reviews:
        user = review.get("user") or {}
        login = user.get("login")
        if login is None:
            # Nobody can review again from a deleted account, so only the
            # changes it requested count, until someone dismisses them.
            if review["state"] == "CHANGES_REQUESTED":
                latest[f"a deleted account (review {review.get('id')})"] = review
            continue
        # A pending review is an unsent draft that only its writer sees.
        if user.get("type") == "Bot" or login == author or review["state"] == "PENDING":
            continue
        latest.setdefault(login, None)
        if review["state"] != "COMMENTED":
            latest[login] = review
    unapproved = [login for login, r in latest.items() if r is None or r["state"] != "APPROVED"]
    earlier = [login for login, r in latest.items()
               if r is not None and r["state"] == "APPROVED" and r.get("commit_id") != head]
    return unapproved, earlier


def item_facts(item):
    user = item.get("user") or {}
    return {"id": item.get("id"), "user": user.get("login"), "user_type": user.get("type"),
            "created_at": item.get("created_at") or item.get("submitted_at"),
            "updated_at": item.get("updated_at"), "url": item.get("html_url"), "body": item.get("body")}


def answered_roots(comments, author):
    """Ids of the review threads whose latest reply is by the pull request
    author and newer than the root: the agent answered them."""
    if not isinstance(comments, list) or not author:
        return set()
    by_id = {c.get("id"): c for c in comments}
    latest = {}
    for c in comments:
        root = c.get("in_reply_to_id")
        if root is None or root not in by_id:
            continue
        stamp = parse_time(c.get("created_at")) if c.get("created_at") else None
        if stamp and (root not in latest or stamp > latest[root][0]):
            latest[root] = (stamp, c.get("user"))
    answered = set()
    for root, (stamp, user) in latest.items():
        created = by_id[root].get("created_at")
        if user == author and created and stamp > parse_time(created):
            answered.add(root)
    return answered


def summarize(result):
    """The default output: the same fields, with the commit list, the passing
    checks and the bodies of settled comments cut down."""
    out = dict(result)
    commits = out.get("commits_ahead")
    if isinstance(commits, list):
        shown = [{"sha": c["sha"][:SHA_LENGTH], "subject": c["subject"],
                  "author": c["author"].split(" <", 1)[0]} for c in commits[:SUMMARY_COMMITS]]
        out["commits_ahead"] = shown
        out["commits_ahead_truncated"] = (out.get("ahead") or 0) > len(shown)
    pr = out.get("pr")
    if not isinstance(pr, dict):
        return out
    pr = dict(pr)
    checks = pr.get("checks")
    if isinstance(checks, list):
        pr["checks_count"] = len(checks)
        pr["checks"] = [c for c in checks if c.get("conclusion") != "success"]
    answered = answered_roots(pr.get("review_comments"), pr.get("author"))
    omitted = 0
    for key in COMMENT_LISTS:
        items = pr.get(key)
        if not isinstance(items, list):
            continue
        kept = []
        for item in items:
            if key == "review_comments" and item.get("after_since") is not True and item.get("id") in answered:
                item = {k: v for k, v in item.items() if k != "body"}
                omitted += 1
            elif isinstance(item.get("body"), str) and len(item["body"]) > BODY_LIMIT:
                n = len(item["body"])
                item = dict(item, body=f"{item['body'][:BODY_LIMIT]}... [cut, {n} chars; --full for all]")
            kept.append(item)
        pr[key] = kept
    if omitted:
        pr["bodies_omitted"] = omitted
    out["pr"] = pr
    rest = dict(pr, **{key: [] for key in COMMENT_LISTS if isinstance(pr.get(key), list)})
    cap_comments(pr, SUMMARY_CAP - SUMMARY_MARGIN - json_size(dict(out, pr=rest)))
    return out


def json_size(value):
    return len(json.dumps(value, separators=(",", ":"), ensure_ascii=False).encode())


def cap_comments(pr, budget):
    """Keep the reviews and comments that fit `budget` bytes, at least one,
    choosing first those later than --since, then those with text by someone
    other than the pull request's author, then the author's, then those
    without text, newest first within each; each list keeps its order and
    `<list>_omitted` counts the rest."""
    entries = []
    for key in COMMENT_LISTS:
        items = pr.get(key)
        if isinstance(items, list):
            entries += [(key, n, item) for n, item in enumerate(items)]

    def tier(item):
        has_text = isinstance(item.get("body"), str) and item["body"] != ""
        if item.get("after_since") is True:
            return 0
        if has_text and item.get("user") != pr.get("author"):
            return 1
        return 2 if has_text else 3

    entries.sort(key=lambda e: str(e[2].get("created_at") or ""), reverse=True)
    entries.sort(key=lambda e: tier(e[2]))
    used, kept = 0, set()
    for key, n, item in entries:
        size = json_size(item) + 1
        if kept and used + size > budget:
            continue
        used += size
        kept.add((key, n))
    for key in COMMENT_LISTS:
        items = pr.get(key)
        if not isinstance(items, list):
            continue
        pr[key] = [item for n, item in enumerate(items) if (key, n) in kept]
        if len(pr[key]) < len(items):
            pr[f"{key}_omitted"] = len(items) - len(pr[key])


ZONE = re.compile(r"([zZ]|[+-]\d{2}:?\d{2})$")


def parse_time(text, naive_is_local=False):
    """Parse ISO-8601, accepting `Z`/`z` and `+HHMM` on Python before 3.11.
    GitHub's times carry `Z`; a time without a zone is UTC there, and local
    time for --since, which the agent notes on this machine."""
    if text is None:
        return None
    zone = ZONE.search(text)
    if zone:
        mark = zone.group(1)
        offset = "+00:00" if mark in "zZ" else f"{mark[:3]}:{mark[-2:]}"
        text = text[:zone.start()] + offset
    value = datetime.fromisoformat(text)
    if value.tzinfo:
        return value
    return value.astimezone() if naive_is_local else value.replace(tzinfo=timezone.utc)


def after(stamp, since):
    if since is None or stamp is None:
        return None
    return parse_time(stamp) > since


def valid_name(text):
    return bool(text) and not text.startswith("-") and "\0" not in text and ".." not in text


SECRET_PATTERNS = [
    ("github-token", re.compile(r"\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})\b")),
    ("gitlab-token", re.compile(r"\bglpat-[A-Za-z0-9_-]{20,}\b")),
    ("aws-access-key", re.compile(r"\b(?:AKIA|ASIA)[0-9A-Z]{16}\b")),
    ("google-api-key", re.compile(r"\bAIza[0-9A-Za-z_-]{35}\b")),
    ("slack-token", re.compile(r"\bxox[baprs]-[A-Za-z0-9-]{10,}\b")),
    ("api-secret-key", re.compile(r"\bsk-(?:ant-|proj-|live-)?[A-Za-z0-9_-]{20,}\b")),
    ("private-key", re.compile(r"-----BEGIN (?:[A-Z0-9 ]+ )?PRIVATE KEY-----")),
]

SECRET_ASSIGNMENT_RE = re.compile(
    r"(?i)\b[A-Za-z0-9_-]*(?:api[_-]?key|apikey|secret|token|password|passwd|pwd|credential|private[_-]?key|client[_-]?secret)\b\s*[:=]\s*(['\"]?)([^\s'\";,)]{8,})\1"
)
PLACEHOLDER_PREFIXES = ("<", "$", "os.", "env.", "process.env", "self.", "args.")
PLACEHOLDER_WORDS = {"none", "null", "true", "false", "nil", "example", "placeholder", "redacted", "changeme", "undefined"}


def is_likely_secret_value(val):
    low = val.lower()
    if low in PLACEHOLDER_WORDS or low.startswith(PLACEHOLDER_PREFIXES):
        return False
    # Ignore pure lowercase snake/dotted code identifiers like foo_bar or module.attr
    if re.fullmatch(r"[a-z][a-z0-9_.]*", val):
        return False
    classes = sum(
        [
            any("a" <= c <= "z" for c in val),
            any("A" <= c <= "Z" for c in val),
            any("0" <= c <= "9" for c in val),
            any(not c.isalnum() for c in val),
        ]
    )
    has_digit_or_sym = any("0" <= c <= "9" or not c.isalnum() for c in val)
    return (has_digit_or_sym and classes >= 3) or len(val) >= 24


FORBIDDEN_COMMIT_FLAGS = {"-a", "-A", "--all", "--no-verify", "-n", "--amend"}


HUNK_HEADER_RE = re.compile(r"^@@ -\d+(?:,(\d+))? \+\d+(?:,(\d+))? @@")


def scan_line_secret(text):
    for label, pattern in SECRET_PATTERNS:
        if pattern.search(text):
            return label
    for m in SECRET_ASSIGNMENT_RE.finditer(text):
        if is_likely_secret_value(m.group(2)):
            return "secret-assignment"
    return None


def gitleaks_findings(path, content):
    """What gitleaks says of some bytes. It skips those that start as an archive, a font or a database does, so a line goes before them."""
    gitleaks = shutil.which("gitleaks")
    if not gitleaks:
        return []
    try:
        code = subprocess.run(
            [gitleaks, "stdin", "--no-banner", "--exit-code", "1", "--redact=100"],
            input=b"\n" + content, capture_output=True, timeout=COMMAND_TIMEOUT,
        ).returncode
    except (OSError, subprocess.TimeoutExpired):
        code = None
    return [] if code == 0 else [{"path": path, "rule": "gitleaks" if code == 1 else "gitleaks-failed"}]


def scan_file_secrets(abs_path, rel_path):
    """Scan a whole file by parts that overlap: a binary one whose diff is too large."""
    before = b""
    try:
        with open(abs_path, "rb") as fh:
            while part := fh.read(MAX_OUTPUT):
                content = before + part
                for line in content.split(b"\n"):
                    rule = scan_line_secret(line.decode("utf-8", "replace"))
                    if rule:
                        return [{"path": rel_path, "rule": rule}]
                findings = gitleaks_findings(rel_path, content)
                if findings:
                    return findings
                before = content[-FILE_SCAN_OVERLAP:]
    except FileNotFoundError:
        pass
    return []


def scan_diff_secrets(path, diff_text):
    """Scan the lines that the diff of one path adds."""
    findings, added_lines = [], []
    old_left = new_left = 0
    for line in diff_text.split("\n"):
        if old_left <= 0 and new_left <= 0:
            hunk = HUNK_HEADER_RE.match(line)
            if hunk:
                old_left = int(hunk.group(1) or "1")
                new_left = int(hunk.group(2) or "1")
            continue
        if line.startswith("\\"):
            continue
        if line == "" or line.startswith(" "):
            old_left -= 1
            new_left -= 1
        elif line.startswith("-"):
            old_left -= 1
        elif line.startswith("+"):
            new_left -= 1
        else:
            old_left = new_left = -1
        if old_left < 0 or new_left < 0:
            findings.append({"path": path, "rule": "diff-unparsed"})
            old_left = new_left = 0
            continue
        if not line.startswith("+"):
            continue
        added_lines.append(line[1:])
        rule = scan_line_secret(line[1:])
        if rule:
            findings.append({"path": path, "rule": rule})
    if old_left > 0 or new_left > 0:
        findings.append({"path": path, "rule": "diff-unparsed"})
    if findings or not added_lines:
        return findings
    return gitleaks_findings(path, ("\n".join(added_lines) + "\n").encode("utf-8", "replace"))


WORK_MATERIAL = re.compile(r"(?:^|/)_support/(?:workspace|evidence)/|^evidence/")


def literal_paths(paths):
    return [f":(literal){path}" for path in paths]


def work_material_refusals(state, top, paths):
    def git_top(*args):
        env = state.runner.environment(state.git)
        return state.runner.run([state.git, "-C", top, *args], COMMAND_TIMEOUT, env)

    on_disk = [p for p in paths if os.path.lexists(os.path.join(top, p))]
    known = set()
    code, _, _ = git_top("rev-parse", "--verify", "--quiet", "HEAD")
    if code == 0:
        code, out, err = git_top("--literal-pathspecs", "ls-tree", "-r", "-z", "--name-only", "HEAD", "--", *paths)
        if code != 0 or state.runner.truncated:
            return [f"cannot read HEAD: {err}"]
        known = {p for p in out.split("\0") if p}
        if known.difference(paths):
            return ["a directory or ambiguous path selected other files"]
    elif code != 1:
        return ["cannot verify HEAD"]
    new = [p for p in on_disk if p not in known]
    if not new:
        return []
    def ancestors(path):
        parts = path.split("/")
        return ["/".join(parts[:i]) for i in range(len(parts), 0, -1)]

    candidates = dict.fromkeys(a for path in new for a in ancestors(path))
    code, out, err = git_top("check-ignore", "-v", "--no-index", "--", *("./" + path for path in candidates))
    if code not in (0, 1) or state.runner.truncated:
        return [f"git check-ignore failed: {err}"]
    rules = {}
    for line in out.splitlines():
        rule, _, matched = line.partition("\t")
        if len(matched) > 1 and matched[0] == matched[-1] == '"':
            matched = codecs.escape_decode(matched[1:-1].encode())[0].decode("utf-8", "replace")
        found = re.match(r"(.*?):(\d+):(.*)", rule)
        if found:
            rules[matched.removeprefix("./")] = (found.group(3), rule)
    refusals = []
    for path in new:
        pattern, rule = rules.get(path, ("", ""))
        if rule and not pattern.startswith("!"):
            refusals.append(f"{path} is ignored by {rule}")
            continue
        match = WORK_MATERIAL.search(path)
        if not match:
            continue
        folder = path[:match.end() - 1]
        inside = [a for a in ancestors(path) if a == folder or a.startswith(folder + "/")]
        if not any(rules.get(a, ("", ""))[0].startswith("!") for a in inside):
            refusals.append(f"{path} lies in a work-material folder")
    return refusals


def commit_position(state):
    code, branch, _ = state.git_run("symbolic-ref", "--quiet", "HEAD")
    if code not in (0, 1):
        return None
    status, head, _ = state.git_run("rev-parse", "--verify", "--quiet", "HEAD")
    if status == 0:
        return branch.strip(), head.strip()
    if status == 1 and branch:
        return branch.strip(), None
    return None


def commit_outcome(state, before, after, expected, action):
    if not before or not after or before[0] != after[0]:
        return "unknown"
    if before == after:
        return "unchanged"
    if not after[1]:
        return "unknown"
    if action:
        entries, _ = state.git_out("reflog", "show", "-2", "--format=%H%x00%gs", "HEAD")
        entry, _, prior = (entries or "").partition("\n")
        if (not entry.startswith(f"{after[1]}\0{action}: ")
                or (prior and not prior.startswith(f"{before[1]}\0"))):
            return "unknown"
    parents, _ = state.git_out("rev-list", "--parents", "-n", "1", after[1])
    if not parents or parents.split() != [head for head in (after[1], before[1]) if head]:
        return "unknown"
    code, changed, _ = state.git_run("diff-tree", "--root", "-r", "--no-renames", "--no-commit-id",
                                     "--name-only", "-z", after[1])
    if code != 0 or state.runner.truncated or not changed or set(changed.rstrip("\0").split("\0")) != expected:
        return "unknown"
    return "committed"


def staged_snapshot(state):
    code, records, _ = state.git_run("diff", "--cached", "--raw", "--no-abbrev", "--no-renames",
                                     "--no-ext-diff", "--ignore-submodules=none", "-z")
    if code != 0 or state.runner.truncated or "\ufffd" in records:
        return None
    fields = records.split("\0")
    if fields.pop() or len(fields) % 2:
        return None
    return dict(zip(fields[1::2], fields[::2]))


def commit_with_output(state, args, before, expected, command, expected_index, action):
    source = Path(__file__).resolve().parents[2] / "flow-close/scripts/cleanup_branches.py"
    try:
        supervisor = runpy.run_path(str(source))["collect_output"]
    except (ImportError, KeyError, OSError):
        return {"exit": 2, "started": False, "proof": None, "reason": "supervisor_unavailable"}

    def produce(tree, folder):
        if commit_position(state) != before:
            raise OSError("commit target changed")
        code, _, _ = state.git_run(*command, extra_env={"GIT_REFLOG_ACTION": action})
        return (1 if code is None else code), None, "executed"

    def accept_head(old, new):
        return (old == before[1] and commit_outcome(state, before, (before[0], new), expected, action) == "committed"
                and staged_snapshot(state) == expected_index)

    return supervisor(args.repo, args.output_root, args.previous_output, command, produce, accept_head)


def intent_snapshot(state, paths):
    paths = literal_paths(paths)
    code, staged, _ = state.git_run("ls-files", "--stage", "-z", "--", *paths)
    if code != 0 or state.runner.truncated or not staged:
        return None
    code, cached, _ = state.git_run("diff", "--cached", "--ita-invisible-in-index", "--name-only", "-z", "--", *paths)
    return staged if code == 0 and not state.runner.truncated and not cached else None


def restore_intent(state, before, paths, intent):
    location, _ = state.git_out("rev-parse", "--path-format=absolute", "--git-path", "index")
    if not location or not os.path.isabs(location):
        return
    index = Path(location)
    lock = index.with_name(index.name + ".lock")
    try:
        initial = index.lstat()
        if not stat.S_ISREG(initial.st_mode) or initial.st_nlink != 1 or intent_snapshot(state, paths) != intent:
            return
        with tempfile.TemporaryDirectory(prefix="hive-index-", dir=index.parent) as folder:
            private = Path(folder) / "index"
            shutil.copyfile(index, private)
            code, _, _ = state.git_run("reset", "-q", "--", *literal_paths(paths),
                                        extra_env={"GIT_INDEX_FILE": str(private)})
            if code != 0:
                return
            private.chmod(stat.S_IMODE(initial.st_mode))
            os.link(private, lock)
            try:
                current = index.lstat()
                if (os.path.samestat(initial, current) and current.st_ctime_ns == initial.st_ctime_ns
                        and commit_position(state) == before):
                    os.replace(lock, index)
                    return
            finally:
                if lock.exists() and lock.samefile(private):
                    lock.unlink()
    except OSError:
        return


def print_commit(result, args):
    if not args.full:
        for field in ("preserved_staged", "paths", "secret_findings"):
            private = field == "preserved_staged" and args.output_root
            if result[field] and (private or len(json.dumps(result).encode()) > SUMMARY_CAP - SUMMARY_MARGIN):
                result[field + "_omitted"] = len(result[field])
                result[field] = []
    print(json.dumps(result, separators=(",", ":"), ensure_ascii=False))


def run_commit(argv):
    for token in argv:
        if token == "--":
            break
        if token in FORBIDDEN_COMMIT_FLAGS:
            print(f"git_state.py commit: forbidden flag {token}", file=sys.stderr)
            return 2

    parser = argparse.ArgumentParser(prog="git_state.py commit")
    parser.add_argument("--repo", default=".", help="repository directory (default: current)")
    parser.add_argument("-m", "--message", required=True, help="commit message")
    parser.add_argument("--unreviewed-fix", default=None, help="reason for an unreviewed post-review fix")
    parser.add_argument("--output-root", action="append", help="isolated generated output in a linked tree")
    parser.add_argument("--previous-output", help="previous verified output digest for this tree")
    parser.add_argument("--full", action="store_true", help="include complete path lists in the receipt")
    parser.add_argument("--timeout", type=float, default=None, help="command timeout in seconds")
    parser.add_argument("paths", nargs="*", help="explicit file paths to commit")
    try:
        args = parser.parse_args(argv)
    except SystemExit as exc:
        return 2 if exc.code else 0

    paths = [p for p in args.paths if p != "--"]
    if args.previous_output is not None and not args.output_root:
        print("git_state.py commit: --previous-output requires --output-root", file=sys.stderr)
        return 2
    if not paths or not args.message.strip():
        print("git_state.py commit: explicit file paths and a non-empty -m message are required", file=sys.stderr)
        return 2
    if args.unreviewed_fix is not None and not args.unreviewed_fix.strip():
        print("git_state.py commit: --unreviewed-fix requires a non-empty reason", file=sys.stderr)
        return 2

    state = State(argparse.Namespace(repo=args.repo, timeout=args.timeout))
    if not state.git:
        print("git_state.py commit: git not found", file=sys.stderr)
        return 2
    top, err = state.git_out("rev-parse", "--show-toplevel")
    if top is None:
        print(f"git_state.py commit: {args.repo} is not a Git repository: {err}", file=sys.stderr)
        return 2

    norm_paths = []
    real_top = os.path.realpath(top)
    abs_repo = os.path.abspath(args.repo)
    for raw in paths:
        if raw in (".", "./", "..") or raw.startswith("-") or "\0" in raw:
            print(f"git_state.py commit: invalid or whole-tree path {raw!r}", file=sys.stderr)
            return 2
        joined = os.path.normpath(os.path.join(abs_repo, raw))
        if os.path.islink(joined):
            candidate = os.path.join(os.path.realpath(os.path.dirname(joined)), os.path.basename(joined))
        else:
            candidate = os.path.realpath(joined)
            if os.path.isdir(candidate):
                print(f"git_state.py commit: directory path {raw!r} is not allowed; name each file", file=sys.stderr)
                return 2
        rel = os.path.relpath(candidate, real_top).replace(os.sep, "/")
        if rel in (".", "..") or rel.startswith("../"):
            print(f"git_state.py commit: path {raw!r} is outside repository", file=sys.stderr)
            return 2
        norm_paths.append(rel)

    state.args.repo = real_top
    for key in ("GIT_LITERAL_PATHSPECS", "GIT_GLOB_PATHSPECS", "GIT_NOGLOB_PATHSPECS", "GIT_ICASE_PATHSPECS"):
        state.runner.environment(state.git).pop(key, None)
    refusals = work_material_refusals(state, real_top, norm_paths)
    if refusals:
        for reason in refusals:
            print(f"git_state.py commit: {reason}", file=sys.stderr)
        print(
            "git_state.py commit: work material, such as captures and evidence, stays unversioned in "
            "_support/workspace/<date>-<work>/ (project-layout); to version such a file, the project "
            "first un-ignores its folder in .gitignore with a ! pattern",
            file=sys.stderr,
        )
        return 2

    staged_before = staged_snapshot(state)
    if staged_before is None:
        print("git_state.py commit: cannot read the complete staged index", file=sys.stderr)
        return 2
    expected_preserved = {path: staged_before[path] for path in staged_before.keys() - set(norm_paths)}

    requested = literal_paths(norm_paths)
    code, files, _ = state.git_run("ls-files", "-tz", "--cached", "--others", "--exclude-standard", "--", *requested)
    entries = [item for item in files.split("\0") if item]
    if (code != 0 or state.runner.truncated or "\ufffd" in files
            or any(item[1:2] != " " for item in entries) or {item[2:] for item in entries}.difference(norm_paths)):
        print("git_state.py commit: cannot select the exact index and untracked files", file=sys.stderr)
        return 2
    untracked_targets = [item[2:] for item in entries if item.startswith("? ")]
    before = commit_position(state)
    if not before:
        print("git_state.py commit: cannot verify the initial branch and revision", file=sys.stderr)
        return 1
    intent = None
    try:
        if untracked_targets:
            code, _, add_err = state.git_run("add", "-N", "--", *literal_paths(untracked_targets))
            if code != 0:
                print(f"git_state.py commit: git add -N failed: {add_err}", file=sys.stderr)
                return 1

            intent = intent_snapshot(state, untracked_targets)
        head = before[1]
        if head is None:
            fmt, _ = state.git_out("rev-parse", "--show-object-format")
            head = EMPTY_TREE.get(fmt or "sha1", EMPTY_TREE["sha1"])
        findings = []
        expected = set()
        for path, spec in zip(norm_paths, requested):
            code, numstat, diff_err = state.git_run(
                "diff", "--numstat", "--no-ext-diff", "--no-textconv", head, "--", spec,
            )
            if code != 0:
                print(f"git_state.py commit: git diff failed: {diff_err}", file=sys.stderr)
                return 1
            if numstat:
                expected.add(path)
            binary = numstat.startswith("-\t-\t")
            whole = os.path.join(real_top, path)
            fits = not binary or not os.path.isfile(whole) or os.path.getsize(whole) <= MAX_OUTPUT
            if fits:
                code, diff_out, diff_err = state.git_run(
                    "-c", "diff.suppressBlankEmpty=false",
                    "diff", "--text", "--no-color", "--no-ext-diff", "--no-textconv",
                    "--src-prefix=a/", "--dst-prefix=b/", head, "--", spec,
                )
                if code != 0:
                    print(f"git_state.py commit: git diff failed: {diff_err}", file=sys.stderr)
                    return 1
                fits = not state.runner.truncated
            if fits:
                findings += scan_diff_secrets(path, diff_out)
            elif binary:
                findings += scan_file_secrets(whole, path)
            else:
                print(
                    f"git_state.py commit: the diff of {path} exceeds {MAX_OUTPUT} bytes, "
                    "too large to scan for secrets whole; scan and commit it another way",
                    file=sys.stderr,
                )
                return 1
        if findings:
            print_commit({"ok": False, "paths": norm_paths, "secret_findings": findings,
                          "preserved_staged": sorted(expected_preserved)}, args)
            return 1

        message = args.message.strip()
        if args.unreviewed_fix:
            trailer = f"Unreviewed: {args.unreviewed_fix.strip()}"
            if "Unreviewed:" not in message:
                message = f"{message}\n\n{trailer}"

        command = ("commit", "--only", "-m", message, "--", *requested)
        action = f"commit (hive-{os.urandom(12).hex()})"
        output = None
        if args.output_root:
            output = commit_with_output(state, args, before, expected, command, expected_preserved, action)
            code = output["exit"]
        else:
            code, _, _ = state.git_run(*command, extra_env={"GIT_REFLOG_ACTION": action})
        after = commit_position(state)
        outcome = commit_outcome(state, before, after, expected, action if output or code != 0 else None)
    finally:
        if intent is not None and commit_position(state) == before:
            restore_intent(state, before, untracked_targets, intent)

    staged_after = staged_snapshot(state)
    ok = code == 0 and outcome == "committed" and staged_after == expected_preserved
    result = {
        "ok": ok,
        "sha": after[1] if after else None,
        "commit_state": outcome,
        "paths": norm_paths,
        "preserved_staged": sorted(path for path, entry in expected_preserved.items()
                                   if staged_after is not None and staged_after.get(path) == entry),
        "secret_findings": [],
    }
    if output is not None:
        result["output"] = output
    if not ok:
        if outcome == "committed":
            result["error"] = "commit recorded, check output and staged index, do not retry"
        elif outcome == "unknown":
            result["error"] = "commit outcome unverified, inspect branch and index, do not retry"
        else:
            result["error"] = "commit did not advance HEAD"
    print_commit(result, args)
    return 0 if ok else 1


def run_merge_gate(argv):
    parser = argparse.ArgumentParser(prog="git_state.py merge-gate",
                                     description="Print what holds a pull request's merge, as one JSON line.")
    parser.add_argument("--pr", type=int, required=True, help="pull request number")
    parser.add_argument("--repo", default=".", help="repository directory (default: current)")
    parser.add_argument("--remote", default="origin")
    parser.add_argument("--timeout", type=float, help="cap every command at this many seconds")
    try:
        args = parser.parse_args(argv)
    except SystemExit as exc:
        return 2 if exc.code else 0
    if args.pr <= 0 or not valid_name(args.remote) or (args.timeout is not None and args.timeout <= 0):
        print("git_state.py merge-gate: --pr and --timeout must be positive and --remote a plain name", file=sys.stderr)
        return 2
    state = State(args)
    if not state.git:
        print("git_state.py: git not found", file=sys.stderr)
        return 2
    gate = state.merge_gate()
    print(json.dumps(gate, separators=(",", ":"), ensure_ascii=False))
    return {"clear": 0, "unknown": 1}.get(gate["verdict"], 3)


def extract_commit_argv(argv):
    """If 'commit' is the subcommand (at index 0 or right after --repo DIR), return the remaining args."""
    if not argv:
        return None
    if argv[0] == "commit":
        return argv[1:]
    if len(argv) >= 3 and argv[0] == "--repo" and argv[2] == "commit":
        return ["--repo", argv[1], *argv[3:]]
    return None


def main(argv=None):
    raw_argv = list(sys.argv[1:] if argv is None else argv)
    commit_argv = extract_commit_argv(raw_argv)
    if commit_argv is not None:
        return run_commit(commit_argv)
    if raw_argv[:1] == ["merge-gate"]:
        return run_merge_gate(raw_argv[1:])

    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--base", required=True, help="base branch name, such as development")
    parser.add_argument("--repo", default=".", help="repository directory (default: current)")
    parser.add_argument("--remote", default="origin")
    parser.add_argument("--fetch", action="store_true", help="fetch the remote before comparing")
    group = parser.add_mutually_exclusive_group()
    group.add_argument("--pr", type=int, help="pull request number (default: the branch's open one)")
    group.add_argument("--no-pr", action="store_true", help="skip the pull-request read")
    parser.add_argument("--since", help="push time, ISO-8601; without a zone it is local time")
    parser.add_argument("--timeout", type=float, help="cap every command at this many seconds")
    parser.add_argument("--full", action="store_true", help="print every field instead of the summary")
    try:
        args = parser.parse_args(argv)
    except SystemExit as exc:
        return 2 if exc.code else 0
    if not valid_name(args.base) or not valid_name(args.remote):
        print("git_state.py: --base and --remote must be plain names", file=sys.stderr)
        return 2
    if args.pr is not None and args.pr <= 0:
        print("git_state.py: --pr must be a positive number", file=sys.stderr)
        return 2
    if args.timeout is not None and args.timeout <= 0:
        print("git_state.py: --timeout must be positive", file=sys.stderr)
        return 2
    if args.since is not None and not args.since.strip():
        print("git_state.py: --since is empty; omit it or pass the push time", file=sys.stderr)
        return 2
    try:
        args.since = parse_time(args.since, naive_is_local=True) if args.since else None
    except ValueError:
        print(f"git_state.py: --since is not ISO-8601: {args.since}", file=sys.stderr)
        return 2

    state = State(args)
    state.host = None
    if not state.git:
        print("git_state.py: git not found", file=sys.stderr)
        return 2
    git, err = state.git_state()
    if git is None:
        print(f"git_state.py: {args.repo} is not a Git repository: {err}", file=sys.stderr)
        return 2
    result = dict(git)
    if not args.no_pr:
        result["pr"] = state.pr_state(git)
    if not args.full:
        result = summarize(result)
    print(json.dumps(result, separators=(",", ":"), ensure_ascii=False))
    return 1 if state.failed else 0


if __name__ == "__main__":
    sys.exit(main())
