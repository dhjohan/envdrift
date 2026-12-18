#!/usr/bin/env python3
"""Compare the certified upstream pins in profiles/manifest.json with the latest
release of each upstream registry. Exit 0 when every pin is current, exit 1 when
at least one pin lags; with --out FILE the exit-1 case also writes a markdown
issue body. Exit 2 when the check could not be performed (network/API/manifest
failure) or the issue body could not be written. Informational only: bumping a
pin is a human decision (see docs/upstream-refresh.md)."""
import argparse
import json
import os
import re
import sys
import urllib.parse
import urllib.request

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

ECOSYSTEM = {
    "docker-cli": "gomod",
    "compose": "gomod",
    "node-dotenv": "npm",
    "python-dotenv": "pypi",
}

SEMVER_TAG = re.compile(r"^v\d+(\.\d+)*$")


def fetch(url):
    headers = {
        "Accept": "application/json",
        "User-Agent": "envdrift-pin-watch",
    }
    token = os.environ.get("GITHUB_TOKEN")
    req = urllib.request.Request(url, headers=headers)
    if token and urllib.parse.urlparse(url).hostname == "api.github.com":
        req.add_unredirected_header("Authorization", "Bearer " + token)
    with urllib.request.urlopen(req, timeout=30) as resp:
        return json.load(resp)


def version_key(v):
    return [int(x) for x in re.split(r"[^\d]+", v) if x]


def latest_gomod(module, repo):
    try:
        data = fetch("https://proxy.golang.org/%s/@latest" % module)
        return str(data["Version"]).lstrip("v").replace("+incompatible", "")
    except Exception:
        tags = fetch("https://api.github.com/repos/%s/tags?per_page=100" % repo)
        versions = [t["name"] for t in tags if SEMVER_TAG.match(t["name"])]
        if not versions:
            raise RuntimeError("no semver tags found for %s" % repo)
        return max(versions, key=version_key).lstrip("v")


def latest(ecosystem, module, repo, npm_name, pypi_name):
    if ecosystem == "gomod":
        return latest_gomod(module, repo)
    if ecosystem == "npm":
        return fetch("https://registry.npmjs.org/%s/latest" % npm_name)["version"]
    if ecosystem == "pypi":
        return fetch("https://pypi.org/pypi/%s/json" % pypi_name)["info"]["version"]
    raise ValueError("unknown ecosystem %r" % ecosystem)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--manifest", default=os.path.join(ROOT, "profiles", "manifest.json"))
    ap.add_argument("--out", help="write a markdown issue body here when drift is found")
    args = ap.parse_args()

    try:
        with open(args.manifest, encoding="utf-8") as fh:
            manifest = json.load(fh)

        npm_names = {"node-dotenv": "dotenv"}
        pypi_names = {"python-dotenv": "python-dotenv"}

        rows = []
        drift = False
        for profile in manifest["profiles"]:
            pid = profile["id"]
            up = profile["upstream"]
            repo = up["repository"].replace("https://github.com/", "")
            pinned = str(up["release"]).lstrip("v")
            new = latest(
                ECOSYSTEM[pid],
                up.get("module", ""),
                repo,
                npm_names.get(pid, ""),
                pypi_names.get(pid, ""),
            )
            behind = new != pinned
            drift = drift or behind
            rows.append((pid, pinned, new, up["repository"]))
    except Exception as exc:
        print(
            "pin-freshness: unable to check upstream releases: %s" % exc,
            file=sys.stderr,
        )
        return 2

    lines = [
        "| Profile | Pinned | Latest upstream | Status | Upstream |",
        "|---|---|---|---|---|",
    ]
    for pid, pinned, new, repo_url in rows:
        status = "behind" if new != pinned else "current"
        lines.append("| `%s` | `%s` | `%s` | %s | %s |" % (pid, pinned, new, status, repo_url))
    table = "\n".join(lines)
    print(table)

    if not drift:
        print("pin-freshness: all certified pins match the latest upstream releases")
        return 0

    body = (
        "## Upstream pin drift detected\n\n"
        "The certified profiles in `profiles/manifest.json` are behind the latest "
        "upstream releases:\n\n"
        + table
        + "\n\nInformational only. Never bump a pin automatically or without the "
        "recertification runbook in `docs/upstream-refresh.md`.\n\n"
        + "Run: " + os.environ.get("RUN_URL", "manual dispatch") + "\n"
    )
    if args.out:
        try:
            with open(args.out, "w", encoding="utf-8") as fh:
                fh.write(body)
        except OSError as exc:
            print(
                "pin-freshness: unable to write issue body to %s: %s" % (args.out, exc),
                file=sys.stderr,
            )
            return 2
    print("pin-freshness: drift found" + ("; issue body written to " + args.out if args.out else ""))
    return 1


if __name__ == "__main__":
    sys.exit(main())
