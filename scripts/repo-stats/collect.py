#!/usr/bin/env python3
"""Record daily download, issue and PR counts for public GitHub repositories.

  python3 collect.py --data DIR --releases OWNER/REPO --activity OWNER/REPO [OWNER/REPO ...]

Reads through `gh api` and writes to DIR:

  releases.csv   one row per release ever seen: tag, prerelease, published,
                 downloads recorded so far, first and last day it was listed
  downloads.csv  date, tag, new: downloads gained since the previous run.
                 The first run is the baseline and has no rows; a release that
                 gained nothing on a day has no row for it
  activity.csv   date, repo, issues, issues_bot, prs, prs_bot: items created that
                 UTC day (the _bot columns are part of the total). Rebuilt from
                 the full listing every run, so it has history from day one
  state.json     last download count per release asset

GitHub keeps no download history, only a running count per asset, and that
count goes when the asset does. `nightly` is deleted and recreated for every
build and dated nightlies are pruned, so gains are counted per asset id and a
release's total here outlives the release. Downloads made between the last run
and a deletion cannot be seen.

Running more than once a day is safe: gains add to that day's row.
"""
import argparse
import collections
import csv
import datetime
import json
import pathlib
import subprocess
import sys
import time

RELEASES = ["tag", "prerelease", "published", "downloads", "first_seen", "last_seen"]
DOWNLOADS = ["date", "tag", "new"]
ACTIVITY = ["date", "repo", "issues", "issues_bot", "prs", "prs_bot"]
SHRINK_LIMIT = 5  # items that may vanish between runs (deleted or transferred)


def api(path):
    for attempt in range(4):
        r = subprocess.run(["gh", "api", path], capture_output=True, text=True)
        if r.returncode == 0:
            return json.loads(r.stdout)
        err = r.stderr.lower()
        if attempt < 3 and any(s in err for s in ("rate limit", "http 502", "http 503", "http 504")):
            time.sleep(30 * (attempt + 1))
            continue
        raise RuntimeError(f"GET {path} failed: {r.stderr.strip()[:400]}")


def paged(path):
    sep = "&" if "?" in path else "?"
    out, page = [], 1
    while True:
        batch = api(f"{path}{sep}per_page=100&page={page}")
        out += batch
        if len(batch) < 100:
            return out
        page += 1


def merge_downloads(state, releases, downloads, listing, today):
    """Fold a release listing into the recorded data, in place."""
    if releases and not listing:
        raise RuntimeError("the release listing is empty but releases are on record")
    baseline = not releases
    by_tag = {r["tag"]: r for r in releases}
    by_day = {(d["date"], d["tag"]): d for d in downloads}
    for rel in listing:
        if rel["draft"]:
            continue
        tag, gained = rel["tag_name"], 0
        for asset in rel["assets"]:
            key = str(asset["id"])
            gained += max(0, asset["download_count"] - state.get(key, 0))
            state[key] = max(asset["download_count"], state.get(key, 0))
        row = by_tag.get(tag)
        if row is None:
            row = by_tag[tag] = {"tag": tag, "downloads": 0, "first_seen": today}
            releases.append(row)
        row["prerelease"] = str(rel["prerelease"]).lower()
        row["published"] = (rel["published_at"] or rel["created_at"])[:10]
        row["downloads"] = int(row["downloads"]) + gained
        row["last_seen"] = today
        if gained and not baseline:
            day = by_day.get((today, tag))
            if day is None:
                day = by_day[today, tag] = {"date": today, "tag": tag, "new": 0}
                downloads.append(day)
            day["new"] = int(day["new"]) + gained


def count_activity(repo, items):
    days = collections.defaultdict(lambda: dict.fromkeys(ACTIVITY[2:], 0))
    for item in items:
        kind = "prs" if "pull_request" in item else "issues"
        day = days[item["created_at"][:10]]
        day[kind] += 1
        if (item.get("user") or {}).get("type") == "Bot":
            day[kind + "_bot"] += 1
    return [{"date": d, "repo": repo, **days[d]} for d in sorted(days)]


def check_not_short(repo, old, new):
    """A listing cut off by a failed page must not overwrite good history."""
    def total(rows):
        return sum(int(r["issues"]) + int(r["prs"]) for r in rows if r["repo"] == repo)
    if total(new) < total(old) - SHRINK_LIMIT:
        raise RuntimeError(f"{repo}: listing has {total(new)} items, {total(old)} on record")


def read(path):
    if not path.exists():
        return []
    with path.open(newline="") as f:
        return list(csv.DictReader(f))


def write(path, fields, rows):
    with path.open("w", newline="") as f:
        w = csv.DictWriter(f, fields, lineterminator="\n")
        w.writeheader()
        w.writerows(rows)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--data", required=True, type=pathlib.Path)
    ap.add_argument("--releases", required=True)
    ap.add_argument("--activity", required=True, nargs="+")
    a = ap.parse_args()
    a.data.mkdir(parents=True, exist_ok=True)
    today = datetime.datetime.now(datetime.timezone.utc).date().isoformat()

    state_file = a.data / "state.json"
    state = json.loads(state_file.read_text()) if state_file.exists() else {}
    releases, downloads = read(a.data / "releases.csv"), read(a.data / "downloads.csv")
    merge_downloads(state, releases, downloads, paged(f"/repos/{a.releases}/releases"), today)

    old, activity = read(a.data / "activity.csv"), []
    for repo in a.activity:
        rows = count_activity(repo, paged(f"/repos/{repo}/issues?state=all&sort=created&direction=asc"))
        check_not_short(repo, old, rows)
        activity += rows

    # Everything is fetched and checked before anything is written.
    state_file.write_text(json.dumps(state, indent=0, sort_keys=True) + "\n")
    write(a.data / "releases.csv", RELEASES, sorted(releases, key=lambda r: (r["published"], r["tag"])))
    write(a.data / "downloads.csv", DOWNLOADS, sorted(downloads, key=lambda r: (r["date"], r["tag"])))
    write(a.data / "activity.csv", ACTIVITY, activity)
    print(f"{today}: {len(releases)} releases, {sum(int(r['downloads']) for r in releases)} downloads, "
          f"{len(activity)} repo-days of activity", file=sys.stderr)


if __name__ == "__main__":
    main()
