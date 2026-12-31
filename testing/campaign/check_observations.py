"""Summarize Anchorhead entries or consumables in one local .observe. K1 QA run."""
import argparse
from collections import Counter
import json
from pathlib import Path
import re

import round_check as rounds

# mod_abi::sim_v7::consumable_kind in the pinned KJK revision.
KINDS = ("any", "medpac", "stim", "shield", "grenade", "repair", "antidote", "mine")
# combat_rtwp_types::rows::slot_flags, distinct from the flags on a use command.
SLOT_SCRIPT = 1 << 1
SLOT_FREE = 1 << 2
PREFIX = r"ms=(?P<ms>\d+) actor=(?P<actor>\d+) "
PATTERNS = {
    "anchor": re.compile(PREFIX + r"party=(true|false) driven=(true|false)"),
    "queue": re.compile(PREFIX + r"row=(?P<kind>\d+) target=(?P<target>\d+) item=\d+ flags=(?P<flags>\d+)"),
    "cancel": re.compile(PREFIX + r"kind=(?P<kind>\d+) target=\d+ item=\d+ cc=\d+"),
    "dispatch": re.compile(PREFIX + r"kind=(?P<kind>\d+) target=\d+ item=\d+ status=(?P<status>-?\d+)"),
}


def observations(lines):
    last, finished = -1, False
    for line in lines:
        if line.startswith("playthrough: ") and " goals," in line:
            done = rounds.FINISH.fullmatch(line)
            if finished or not done or done[1] != done[2] or int(done[1]) < 1:
                raise ValueError("Expected one completed route.")
            finished = True
        if not line.startswith("spire-observe "):
            continue
        _, event, data = line.split(" ", 2)
        row = PATTERNS[event].fullmatch(data) if event in PATTERNS else None
        if not row or finished:
            raise ValueError("Malformed observation or multiple runs.")
        now = int(row["ms"])
        if now < last or now % 8:
            raise ValueError("Invalid observation clock.")
        last = now
        yield now, event, row
    if not finished:
        raise ValueError("Incomplete playthrough.")


def anchor(lines):
    actors, roles = set(), Counter()
    for _, event, row in observations(lines):
        if event != "anchor":
            continue
        actors.add(row["actor"])
        roles["driven" if row[4] == "true" else "party" if row[3] == "true" else "outside"] += 1
    if not actors:
        raise ValueError("No Anchorhead observations. Verify the QA build and inspect the local trace.")
    return dict(entries=roles.total(), distinct=len(actors), by_role=dict(roles))


def items(lines):
    result = rounds.summarize(lines)
    stops = [rounds.EVENTS["stuck"].fullmatch(line.split(" ", 2)[2])
             for line in lines if line.startswith("spire-qa stuck ")]
    rows = list(observations(lines))
    if not stops or not any(event == "queue" for _, event, _ in rows):
        raise ValueError("Expected a timeout and item observations from an .observe. run.")
    for stop, stats in zip(stops, result["timeouts"], strict=True):
        end = int(stop["ms"])
        start = end - int(stop["elapsed"])
        expected = {}
        for line in lines:
            if line.startswith("spire-qa step "):
                step = rounds.EVENTS["step"].fullmatch(line.split(" ", 2)[2])
                if start <= int(step["ms"]) < end and step["kind"] == str(rounds.ITEM):
                    expected[int(step["ms"])] = step["dest"]
        counts = {key: Counter() for key in ("queue", "cancel", "dispatch", "rejected")}
        flagged = Counter()
        for ms, event, row in rows:
            if not start <= ms < end or event == "anchor":
                continue
            if row["actor"] != "0" or int(row["kind"]) >= len(KINDS):
                raise ValueError("Unexpected actor or item kind.")
            if event == "queue":
                if expected.pop(ms, None) != row["target"]:
                    raise ValueError("Item and queue front do not match.")
                flags = int(row["flags"])
                if flags > 255:
                    raise ValueError("Invalid item slot flags.")
                if flags & SLOT_SCRIPT:
                    flagged["script"] += 1
                if flags & SLOT_FREE:
                    flagged["inventory"] += 1
            if event == "dispatch" and int(row["status"]) != 0:
                event = "rejected"
            counts[event][KINDS[int(row["kind"])]] += 1
        if expected or counts["queue"].total() != stats["item_front"]:
            raise ValueError("Missing item samples.")
        stats["items"] = {k: dict(v) for k, v in counts.items()}
        stats["queue_flags"] = {key: flagged[key] for key in ("script", "inventory")}
    return result["timeouts"]


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("case", choices=("anchor", "items"))
    parser.add_argument("log", type=Path)
    args = parser.parse_args()
    try:
        lines = args.log.read_text(encoding="utf-8-sig", errors="replace").splitlines()
        result = anchor(lines) if args.case == "anchor" else items(lines)
        print(json.dumps(result, indent=2))
    except (OSError, ValueError) as exc:
        parser.error(str(exc))


if __name__ == "__main__":
    main()
