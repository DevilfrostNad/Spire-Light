"""Run KJK's pinned K1 story checks with a separate QA player and fresh saves."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import zipfile

from build_qa import ROOT, rules


ROUTES_SHA = "298bc7fa73295ef0db5ff01504b1cef58d73374c71cb24b1e1e57157ece1a657"
ROUTE_NAME = re.compile(r"data/routes/k1/(?:[a-z_]+\.route|chain\.flags|saves\.list)")
SLOTS = {f"k1-{i:02}" for i in range(1, 20)}


def require(ok, message):
    if not ok:
        raise ValueError(message)


def verify_binary(exe, expected, *, trace=False, next_candidate=False, angled=False, preraid=False):
    build = rules()
    require(exe.name.lower() == "kjk.exe" and not exe.is_symlink() and exe.is_file() and
            build.sha(exe) == expected.lower(), "Check the trusted QA player SHA-256.")
    build.check_exe(exe)
    manifest = json.loads(exe.with_name("SPIRE-ENGINE.json").read_bytes())
    # Keep the original QA build usable for baseline runs. An explicit
    # diagnostic request must never silently run a player without tracing.
    allowed = {rules(next_candidate=True).SPIRE, rules(rounds=True).SPIRE, rules(steer=True).SPIRE}
    allowed.update((rules(approach=True).SPIRE, rules(observe=True).SPIRE, rules(pace=True).SPIRE))
    # The first steering probe records input and nearby bodies only.
    allowed.add(rules(rounds=True).SPIRE + ".steer.e5071987eb5c")
    if not next_candidate:
        allowed.add(rules(trace=True).SPIRE)
        if not trace:
            allowed.add(build.SPIRE)
    if angled:
        allowed = {rules(approach=True).SPIRE, rules(observe=True).SPIRE, rules(pace=True).SPIRE}
    allowed.add(rules(horde=True).SPIRE)
    if preraid:
        require(trace and not (next_candidate or angled), "Expected an isolated preraid trace.")
        allowed.clear()
    allowed.add(rules(preraid=True).SPIRE)
    spire = manifest.get("spire") if isinstance(manifest, dict) else None
    require(isinstance(spire, str) and spire in allowed, "Expected a matching campaign QA manifest.")
    require(manifest == dict(engine=build.ENGINE, spire=spire, commit=build.COMMIT,
                             sha256=expected.lower(), patch_sha256=build.PATCH_SHA,
                             portraits_sha256=build.PORTRAIT_SHA, detail_sha256=build.DETAIL_SHA,
                             edges_sha256=build.EDGES_SHA), "Expected a matching campaign QA manifest.")


def routes(archive):
    with zipfile.ZipFile(archive) as source:
        files = [entry for entry in source.infolist() if not entry.is_dir()]
        require(len(files) == 31 and all(ROUTE_NAME.fullmatch(f.filename)
                and 0 < f.file_size <= 128 * 1024 for f in files), "Unexpected route list.")
        data = {f.filename: source.read(f).replace(b"\r\n", b"\n") for f in files}
    digest = hashlib.sha256()
    for name in sorted(data):
        digest.update(name.encode() + b"\0" + hashlib.sha256(data[name]).digest())
    require(len(data) == 31 and digest.hexdigest() == ROUTES_SHA, "Use the pinned KJK routes.")
    return data


def prepare(out, game, ja, data):
    out = out.expanduser()
    require(not out.is_symlink(), "Use a new output directory.")
    out = out.resolve()
    game, ja = game.resolve(strict=True), ja.resolve(strict=True)
    require((game / "chitin.key").is_file() and (game / "dialog.tlk").is_file()
            and (ja / "GameData/base/assets0.pk3").is_file(), "Check the K1 and Jedi Academy paths.")
    require(not any(out.is_relative_to(folder) for folder in (ROOT, game, ja))
            and out.parent.is_dir() and not out.exists(), "Use a new folder outside the repo and games.")
    out.mkdir()
    for name in ("home", "store", "saves", "data/routes/k1"):
        (out / name).mkdir(parents=True)
    for name, blob in data.items():
        require(ROUTE_NAME.fullmatch(name), "Unsafe route name.")
        with (out / name).open("xb") as stream:
            stream.write(blob)
    settings = out / "home/settings.json"
    settings.write_text(json.dumps({"game.autosave": "false"}), encoding="utf-8")
    env = {k: v for k, v in os.environ.items() if not k.upper().startswith("KJK_")}
    env.update(KJK_KOTOR1=str(game), KJK_JA=str(ja), KJK_HOME=str(out / "home"),
               KJK_SETTINGS=str(settings), KJK_STORE=str(out / "store"), KJK_SAVES=str(out / "saves"),
               KJK_MOVIES="0", KJK_MUTE="1")
    return out, env


HYBRID_COUNTS = (
    "fights", "fights_action", "fights_classic", "mode_switches", "mid_fight_switches",
    "classic_clicks", "classic_clicks_given_up", "classic_resumes", "classic_steps", "action_steps",
    "classic_presses_passed", "classic_presses_idle",
)


def combat_counts(row):
    """Check one route or the chain total. A single route can have no fights."""
    require(isinstance(row, dict) and all(type(row.get(k)) is int and row[k] >= 0
                                         for k in HYBRID_COUNTS), "Incomplete hybrid counters.")
    require(row["fights"] == row["fights_classic"] + row["fights_action"]
            and row["mid_fight_switches"] <= row["fights"]
            and row["classic_clicks_given_up"] <= row["classic_clicks"],
            "Inconsistent combat counts.")
    return {k: row[k] for k in HYBRID_COUNTS}


def validate(facts, names, saves, hybrid):
    require(facts.get("verb") == "chain" and facts.get("game") == "k1", "Expected a K1 chain.")
    rows = facts.get("routes")
    require(isinstance(rows, list) and len(rows) == len(names) == 29 and
            all(isinstance(row, dict) and row.get("ended") == "met" and row.get("cached") is False
                and isinstance(row.get("route"), str) for row in rows) and
            {row["route"] for row in rows} == names, "Some routes were missing, blocked or cached.")
    summary = {"routes_met": len(rows), "hybrid": hybrid, "slots": 0}
    if hybrid:
        totals = combat_counts(facts.get("hybrid"))
        require(all(totals[key] > 0 for key in ("fights_classic", "fights_action", "classic_steps",
                                               "action_steps", "mid_fight_switches", "mode_switches")),
                "Expected both combat modes and mid-fight switching.")
        summary.update(totals)
    else:
        require("hybrid" not in facts, "Expected the base chain.")
        require({p.name for p in saves.iterdir() if p.name.startswith("k1-")} == SLOTS,
                "Expected 19 test saves.")
        for slot in SLOTS:
            folder = saves / slot
            require(folder.is_dir() and not folder.is_symlink(), "Missing save directory.")
            for name in ("save.kjkv", "meta.json"):
                file = folder / name
                require(file.is_file() and not file.is_symlink() and file.stat().st_size,
                        "Incomplete test save.")
        summary["slots"] = len(SLOTS)
    return summary


def counts(facts):
    """Report story completion separately from failures inside scripts."""
    require(isinstance(facts, dict) and facts.get("verb") == "playthrough" and facts.get("game") == "k1",
            "Wrong route report.")
    goals = facts.get("goals")
    require(isinstance(goals, list) and goals and type(facts.get("blocked")) is int
            and facts["blocked"] == 0 and all(isinstance(g, dict) and g.get("met") is True for g in goals),
            "Missing or blocked story goal.")
    row = {"goals": len(goals)}
    for key in ("faults", "runaways", "aborted"):
        require(isinstance(facts.get(key), list), "Missing script counters.")
        row[key] = len(facts[key])
    for key in ("gaps", "missing"):
        values = facts.get(key)
        require(isinstance(values, dict) and all(type(n) is int and n >= 0 for n in values.values()),
                "Bad script counts.")
        row[key] = sum(values.values())
    return row


def read_reports(runs):
    # Only examine facts in the fresh, isolated working directory. Do not
    # resolve arbitrary paths printed by the player or collect script text.
    rows, reports, combats = [], [], []
    for path in runs.glob("*/facts.json"):
        require(path.resolve(strict=True).is_relative_to(runs)
                and path.is_file() and path.stat().st_size <= 64 << 20, "Unsafe report path.")
        doc = json.loads(path.read_bytes())
        if isinstance(doc, dict) and doc.get("verb") == "chain":
            reports.append(doc)
            continue
        rows.append(counts(doc))
        if "hybrid" in doc:
            combats.append(combat_counts(doc["hybrid"]))
    require(len(rows) == 29, "Expected 29 per-route reports.")
    require(len(reports) == 1, "Expected one chain report.")
    if combats or "hybrid" in reports[0]:
        require(len(combats) == len(rows), "Expected hybrid counters on every route.")
        require(combat_counts(reports[0].get("hybrid")) ==
                {k: sum(row[k] for row in combats) for k in HYBRID_COUNTS},
                "Hybrid totals differ from the per-route reports.")
    return reports[0], {k: sum(row[k] for row in rows) for k in rows[0]}


def count_experiments(runs):
    """Count library loads, never infer a branch execution from a load."""
    count = 0
    for log in runs.glob("*/*.log"):
        require(log.resolve(strict=True).is_relative_to(runs) and log.is_file()
                and log.stat().st_size <= 64 << 20, "Unsafe campaign log path.")
        with log.open("rb") as stream:
            count += sum(line.rstrip().endswith(b"spire-qa k1-next applied") for line in stream)
    return count


PRERAID = re.compile(rb"spire-qa k1-preraid selected owner=(\d{1,10}) at=(\d{1,16})ms")


def preraid_counts(runs, names):
    """Distinguish a prepared level from selection at one end-dialogue event."""
    seen, owners = set(), set()
    ready, time = 0, None
    for log in runs.glob("*/*.log"):
        require(log.resolve(strict=True).is_relative_to(runs) and log.is_file()
                and log.stat().st_size <= 64 << 20, "Unsafe campaign log path.")
        if log.stem not in names:
            continue
        require(log.stem not in seen, "Duplicate route log.")
        seen.add(log.stem)
        with log.open("rb") as stream:
            for line in stream:
                require(b"spire-qa k1-next applied" not in line, "Unexpected global AI experiment.")
                if b"spire-qa k1-preraid" not in line:
                    continue
                line = line.rstrip(b"\r\n")
                if line == b"spire-qa k1-preraid ready":
                    if log.stem == "taris_upper_city":
                        ready += 1
                    continue
                event = PRERAID.fullmatch(line)
                require(log.stem == "taris_upper_city" and ready and event,
                        "Unexpected preraid selection or missing library marker.")
                owner, ms = map(int, event.groups())
                require(owner < 2**32 and owner not in owners and ms > 0 and ms % 8 == 0
                        and time in (None, ms), "Inconsistent preraid event.")
                owners.add(owner)
                time = ms
    require(seen == names and owners, "Expected every route log and a Taris preraid selection.")
    return {"loads": ready, "selected": len(owners), "at_ms": time}


APPROACH = re.compile(rb"spire-qa approach ms=(\d+) actor=(\d+) foe=(\d+) angle=(0|-?8|-?16)")


def approach_counts(runs, names):
    """Count chosen waypoints. This alone does not demonstrate arrival or a hit."""
    seen, used = set(), {}
    for log in runs.glob("*/*.log"):
        require(log.resolve(strict=True).is_relative_to(runs) and log.is_file()
                and log.stat().st_size <= 64 << 20, "Unsafe campaign log path.")
        if log.stem not in names:
            continue
        require(log.stem not in seen, "Duplicate route log.")
        seen.add(log.stem)
        with log.open("rb") as stream:
            for line in stream:
                if b"spire-qa approach " not in line:
                    continue
                match = APPROACH.fullmatch(line.rstrip())
                require(match and int(match[1]) % 8 == 0, "Invalid approach event.")
                angles = used.setdefault(log.stem, {})
                key = match[4].decode("ascii")
                angles[key] = angles.get(key, 0) + 1
    require(seen == names and used, "Expected every route log and at least one approach.")
    return used


def main(args=None):
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    for arg in ("kjk", "routes", "game", "ja", "out"):
        cli.add_argument("--" + arg, type=Path, required=True)
    cli.add_argument("--sha256", required=True, help="trusted SHA-256 of the QA executable")
    cli.add_argument("--hybrid", action="store_true", help="alternate combat modes, no loadable saves")
    cli.add_argument("--trace-events", action="store_true", help="log QA script and combat events locally")
    experiment = cli.add_mutually_exclusive_group()
    experiment.add_argument("--next-candidate", action="store_true", help="test one K1 AI branch in hybrid QA only")
    experiment.add_argument("--angled", action="store_true", help="test short walkable approaches in hybrid QA only")
    experiment.add_argument("--preraid", action="store_true", help="test only the Taris raid end-dialogue event")
    cli.add_argument("--plan-only", action="store_true", help="run the engine dry run only")
    a = cli.parse_args(args)
    if (a.angled or a.next_candidate or a.preraid) and not (a.hybrid and a.trace_events):
        cli.error("campaign experiments require --hybrid and --trace-events")
    checks = dict(trace=a.trace_events, next_candidate=a.next_candidate, angled=a.angled, preraid=a.preraid)
    verify_binary(a.kjk, a.sha256, **checks)
    data = routes(a.routes)
    names = {Path(key).stem for key in data if key.endswith(".route")}
    out, env = prepare(a.out, a.game, a.ja, data)
    if a.trace_events:
        env["KJK_SPIRE_ROUTE_TRACE"] = "1"
    if a.next_candidate:
        env["KJK_SPIRE_K1_NEXT"] = "1"
    if a.preraid:
        env["KJK_SPIRE_K1_PRERAID"] = "1"
    if a.angled:
        env.update(KJK_SPIRE_K1_APPROACH="1", KJK_SPIRE_K1_EDGE="1")
    cmd = [str(a.kjk.resolve()), "chain", "k1", "--no-cache", "--jobs", "2",
           "--hybrid" if a.hybrid else "--saves"]
    plan = subprocess.run([*cmd, "--dry-run"], cwd=out, env=env, stdin=subprocess.DEVNULL,
                          capture_output=True, timeout=90, check=True)
    (out / "plan.txt").write_bytes(plan.stdout + plan.stderr)
    listed = [line.split()[0] for line in plan.stdout.decode().splitlines() if " kjk playthrough " in line]
    require(len(listed) == len(names) == 29 and set(listed) == names, "Review the route plan.")
    print("Validated the plan for 29 K1 routes.", flush=True)
    if a.plan_only:
        return
    verify_binary(a.kjk, a.sha256, **checks)
    saves = out / "saves"
    require(not saves.is_symlink() and saves.resolve() == saves and not any(saves.iterdir()),
            "Test saves folder must still be empty.")
    with (out / "chain.txt").open("xb") as log:
        proc = subprocess.run(cmd, cwd=out, env=env, stdin=subprocess.DEVNULL,
                              stdout=log, stderr=subprocess.STDOUT)
    require(proc.returncode == 0, "KJK reported a failure. Review the local chain.txt.")
    chain, diagnostics = read_reports(out / "kjk-artifacts/runs")
    summary = validate(chain, names, saves, a.hybrid)
    summary.update(diagnostics)
    if a.next_candidate:
        runs = out / "kjk-artifacts/runs"
        applications = count_experiments(runs)
        require(applications > 0, "K1 next-candidate experiment did not match this installation.")
        summary["next_candidate_loads"] = applications
    if a.angled:
        summary["approach_angles"] = approach_counts(out / "kjk-artifacts/runs", names)
    if a.preraid:
        summary["preraid"] = preraid_counts(out / "kjk-artifacts/runs", names)
    if any(diagnostics[k] for k in diagnostics if k != "goals"):
        print("Story goals met with script diagnostics. Check the local route reports.")
    (out / "summary.json").write_text(json.dumps(summary, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(summary))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, subprocess.SubprocessError, zipfile.BadZipFile) as exc:
        sys.exit(f"Campaign check stopped. {exc}")
