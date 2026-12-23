#!/usr/bin/env python3
"""python3 scripts/repo-stats/test_collect.py"""
import unittest

import collect


def release(tag, assets, **kw):
    return {"tag_name": tag, "draft": False, "prerelease": False, "created_at": "2026-01-01T00:00:00Z",
            "published_at": "2026-01-02T00:00:00Z",
            "assets": [{"id": i, "download_count": n} for i, n in assets.items()], **kw}


class Downloads(unittest.TestCase):
    def setUp(self):
        self.state, self.releases, self.downloads = {}, [], []

    def run_on(self, day, *listing):
        collect.merge_downloads(self.state, self.releases, self.downloads, list(listing), day)

    def gains(self):
        return [(d["date"], d["tag"], d["new"]) for d in self.downloads]

    def total(self, tag):
        return next(r["downloads"] for r in self.releases if r["tag"] == tag)

    def test_first_run_is_a_baseline(self):
        self.run_on("d1", release("v1", {1: 100, 2: 5}))
        self.assertEqual(self.gains(), [])
        self.assertEqual(self.total("v1"), 105)

    def test_gains_and_new_releases(self):
        self.run_on("d1", release("v1", {1: 100}))
        self.run_on("d2", release("v1", {1: 103}), release("v2", {2: 7}))
        self.assertEqual(self.gains(), [("d2", "v1", 3), ("d2", "v2", 7)])

    def test_second_run_on_a_day_adds_to_the_row(self):
        self.run_on("d1", release("v1", {1: 1}))
        self.run_on("d2", release("v1", {1: 3}))
        self.run_on("d2", release("v1", {1: 4}))
        self.assertEqual(self.gains(), [("d2", "v1", 3)])

    def test_recreated_release_keeps_its_total(self):
        self.run_on("d1", release("nightly", {1: 50}))
        self.run_on("d2", release("nightly", {9: 2}))
        self.assertEqual(self.gains(), [("d2", "nightly", 2)])
        self.assertEqual(self.total("nightly"), 52)

    def test_release_missing_for_a_day_is_not_counted_twice(self):
        self.run_on("d1", release("v1", {1: 50}), release("v2", {2: 1}))
        self.run_on("d2", release("v2", {2: 1}))
        self.run_on("d3", release("v1", {1: 51}), release("v2", {2: 1}))
        self.assertEqual(self.gains(), [("d3", "v1", 1)])

    def test_empty_listing_is_refused(self):
        self.run_on("d1", release("v1", {1: 1}))
        with self.assertRaises(RuntimeError):
            self.run_on("d2")

    def test_drafts_are_ignored(self):
        self.run_on("d1", release("v1", {1: 1}, draft=True))
        self.assertEqual(self.releases, [])


class Activity(unittest.TestCase):
    def test_counts_by_day_kind_and_author(self):
        rows = collect.count_activity("o/r", [
            {"created_at": "2026-01-02T23:59:59Z", "user": {"type": "User"}},
            {"created_at": "2026-01-02T00:00:00Z", "user": {"type": "Bot"}},
            {"created_at": "2026-01-01T00:00:00Z", "user": None, "pull_request": {}},
        ])
        self.assertEqual(rows, [
            {"date": "2026-01-01", "repo": "o/r", "issues": 0, "issues_bot": 0, "prs": 1, "prs_bot": 0},
            {"date": "2026-01-02", "repo": "o/r", "issues": 2, "issues_bot": 1, "prs": 0, "prs_bot": 0},
        ])

    def test_short_listing_is_refused_per_repo(self):
        def rows(repo, n):
            return [{"repo": repo, "issues": str(n), "prs": "0"}]
        collect.check_not_short("a", rows("a", 100), rows("a", 96))
        collect.check_not_short("a", rows("b", 100), rows("a", 1))
        with self.assertRaises(RuntimeError):
            collect.check_not_short("a", rows("a", 200), rows("a", 100))


if __name__ == "__main__":
    unittest.main()
