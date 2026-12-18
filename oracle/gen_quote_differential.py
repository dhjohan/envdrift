#!/usr/bin/env python3
"""Generate the focused quoted-value differential corpus for node-dotenv.

Covers backslash/quote backtracking boundaries that the random seeded corpus
rarely reaches. Records are the 40 hand-picked backtracking cases plus a
seeded, deterministic fuzz set drawn from the quote/backslash alphabet.
Expectations come from the pinned Node oracle runner, never from EnvDrift.
"""
import argparse
import base64
import json
import os
import random
import subprocess

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
RUNNER = os.path.join(ROOT, "oracle", "node", "runner.cjs")
BASE_ENV = os.path.join(ROOT, "fixtures", "base-env.json")
OUT = os.path.join(ROOT, "fixtures", "differential", "node-quote.jsonl")

FUZZ_ALPHABET = [
    "a", "B", "=", " ", "#", "\n", "\r",
    "\\", '"', "'", "`", "0",
]
FUZZ_KEYS = ["A", "B", "K", "KEY"]

CASES = [
    ('A="\\\\"',),
    ('A="\\r\\\\"',),
    ('A="\r\\\\"',),
    ('D="\\\\"\u2028b',),
    ('A="x\\\\"',),
    ('A="x\\"y"',),
    ('A="\\"x"',),
    ('A="\\\\\\""',),
    ('A="\\"\\""',),
    ("A='x\\\\'",),
    ("A='x\\'y'",),
    ("A='\\'x'",),
    ("A=`x\\\\`",),
    ("A=`x\\`y`",),
    ("A=`\\`x`",),
    ('A="a\\" # c" d\n',),
    ('A="a\\"b" c\n',),
    ('A="a\\"b" # c\n',),
    ("A='a\\'b' \u2029c\n",),
    ('A="line\\n\\"" D="a\\\\"b"\n',),
    ('export A="x\\\\"\n',),
    ('A = "x\\\\" \nB=2\n',),
    ('A="x\\\\" \r\nB=2\r\n',),
    ('A="x\\\\" \rB=2\r',),
    ('A="\\""\n',),
    ('A="\\\\"\n',),
    ('A="\\\\\\" "\n',),
    ('A="a\\"b\\"c" # trailing\n',),
    ('A="a\\"b" j\nC="x\\\\"\n',),
    ('A="abc"\u2029"def"',),
    ('A="\u2028"\\"',),
    ('A=\'a\\\'b\\\'#c\'\n',),
    ("A='end\\'\n",),
    ("A=`back\\`tick`\n",),
    ('A="unterminated\\"\n',),
    ('A="\\\\" # comment\nB=x\n',),
    ('A="\\"\n',),
    ('A="\\"\\"\n',),
    ('A="x\\\\"y"z\n',),
    ('A=\\"\\"z\n',),
]


def fuzz_cases(seed, count):
    rng = random.Random(seed)
    cases = []
    for i in range(count):
        key = rng.choice(FUZZ_KEYS)
        value = "".join(rng.choice(FUZZ_ALPHABET) for _ in range(rng.randint(1, 12)))
        line = "%s=%s" % (key, value)
        if rng.random() < 0.15:
            line = "export " + line
        if rng.random() < 0.3:
            line += rng.choice(["\n", "\r\n", ""])
        if rng.random() < 0.2:
            line += " # trailing\n"
        if rng.random() < 0.15:
            line += "%s=x\n" % rng.choice(FUZZ_KEYS)
        cases.append(("fuzz-%03d" % i, line))
    return cases


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--fuzz", type=int, default=120,
                    help="number of seeded fuzz cases to append (default: 120)")
    ap.add_argument("--seed", type=int, default=42,
                    help="seed for the fuzz cases (default: 42)")
    args = ap.parse_args()

    cases = [("quote-%03d" % i, content) for i, (content,) in enumerate(CASES)]
    cases += fuzz_cases(args.seed, args.fuzz)

    os.makedirs(os.path.dirname(OUT), exist_ok=True)
    tmp = os.path.join(ROOT, "oracle", "bin", "quote-case.env")
    os.makedirs(os.path.dirname(tmp), exist_ok=True)
    records = []
    for name, content in cases:
        with open(tmp, "wb") as fh:
            fh.write(content.encode("utf-8"))
        proc = subprocess.run(
            ["node", RUNNER, tmp, BASE_ENV], capture_output=True, check=True
        )
        outcome = json.loads(proc.stdout.decode("utf-8"))
        records.append({
            "name": name,
            "content_b64": base64.b64encode(content.encode("utf-8")).decode("ascii"),
            "accepted": outcome["accepted"],
            "values": outcome["values"],
        })
    os.remove(tmp)
    with open(OUT, "w", encoding="utf-8", newline="") as fh:
        for rec in records:
            fh.write(json.dumps(rec, ensure_ascii=False) + "\n")
    print("wrote %d quote cases to %s" % (len(records), OUT))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
