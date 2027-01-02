"""Compare two KJK windowed runs. Read only the captured files in each directory."""

import argparse
import json
import math
import re
from pathlib import Path


TARGETS = (30, 40, 60, 90, 120)
MODES = {"classic": ("advanced", "kjk.kotor.classic_rtwp"), "ja": ("ja", None)}
AA = {"taa", "fsr_native", "fsr_quality", "fsr_balanced", "fsr_performance", "fsr_ultra_performance"}


def require(condition, message):
    if not condition:
        raise ValueError(message)


def integer(n):
    require(type(n) is int and n >= 0, "Ожидался неотрицательный целый счётчик.")
    return n


def positive(n):
    require(type(n) in (float, int) and math.isfinite(n) and n > 0, "Недопустимое измерение.")
    return n


def delta(a, b, key):
    return integer(integer(b[key]) - integer(a[key]))


def read(folder, name):
    path = folder / name
    require(path.is_file() and not path.is_symlink() and path.stat().st_size <= 16 << 20,
            f"Нет обычного файла {name} допустимого размера.")
    return path.read_text(encoding="utf-8-sig")


def load(folder, name):
    try:
        obj = json.loads(read(folder, name + ".json"))
    except (OSError, UnicodeError, json.JSONDecodeError):
        raise ValueError(f"Ошибка чтения {name}.json.") from None
    require(isinstance(obj, dict), f"Неверный формат {name}.json.")
    return obj


def capture(root):
    # Never follow a path supplied by a manifest. Either a flat export or
    # exactly one KJK log directory is allowed, without mixing their dumps.
    logs = root / "home" / "logs"
    folder = root
    if logs.is_dir():
        runs = [p for p in logs.iterdir() if p.is_dir()]
        require(len(runs) == 1 and not runs[0].is_symlink(), "Нужен один сеанс KJK.")
        folder = runs[0]
    names = ("manifest", "start", "end")
    source = root if all((root / (name + ".json")).is_file() for name in names) else folder
    data = {name: load(source, name) for name in names}
    if folder != root:
        require(data["manifest"]["run"] == folder.name, "Перепутаны каталоги журналов.")
        other = folder if source == root else root
        for name, obj in data.items():
            if (other / (name + ".json")).exists():
                require(load(other, name) == obj, "Экспорт расходится с журналом KJK.")
    log = read(folder, "kjk.log" if folder != root else "console.txt")
    return data["manifest"], data["start"], data["end"], log


def option(args, name):
    require(args.count(name) == 1, f"Нужен один аргумент {name}.")
    return args[args.index(name) + 1]


def interval(script):
    commands = [c.strip() for c in script.split(";") if c.strip()]
    require(commands.count("dump start") == commands.count("dump end") == 1,
            "Нужны границы start и end.")
    first, last = commands.index("dump start"), commands.index("dump end")
    require("wait world" in commands[:first] and last == first + 2,
            "Требуется непрерывный замер после загрузки мира.")
    wait = re.fullmatch(r"wait (\d+)(ms|s)", commands[first + 1])
    require(wait, "Неизвестный интервал измерения.")
    ms = int(wait[1]) * (1000 if wait[2] == "s" else 1)
    require(ms >= 8000, "Нужен интервал от восьми секунд.")
    return ms


def check_boundary(facts, enabled, stage, mode, size, aa, adapter):
    display = facts["display"]
    require(display["mode"] == "Windowed" and display["physical"] == size
            and display["frame_limit"] is None and display["present"] == "AutoNoVsync"
            and display["antialias"] == aa, "Окно, ограничение FPS, VSync или сглаживание отличаются.")
    require(facts["render_adapter"] == adapter, "Сменился графический адаптер.")
    require((facts["duel"]["rules"], facts["rtwp"]["mode"]) == MODES[mode],
            "Изменился режим боя.")
    sim = facts["sim"]
    require(sim["module"] == stage and sim["source"] == "live" and sim["script_faults"] == []
            and facts["photo"]["on"] is False and facts["ui"]["screens"] == [],
            "Другая сцена, меню, фоторежим или ошибка сценария.")
    pip = facts["pipelines"]
    require(integer(pip["total"]) > 0 and integer(pip["failed"]) == integer(pip["waiting"]) == 0,
            "Графические конвейеры не готовы.")
    ext = facts["external_upscalers"]
    require(all(ext[k] is False for k in ("optiscaler", "dlss_fg", "dlss_nr")),
            "Обнаружен внешний графический модуль.")
    fsr = facts["fsr"]
    require(integer(fsr["failures"]) == 0 and fsr["fallback"] is None and fsr["state"] != "failed"
            and fsr["holds_context"] is aa.startswith("fsr_")
            and (aa == "taa" or fsr["state"] == "ready"), "Режим FSR не подтверждён.")
    fg = facts["frame_gen"]
    state, action = ("ready", "generate") if enabled else ("disabled", "disabled")
    require(fg["state"] == state and fg["action"] == action and fg["wanted"] is enabled
            and fg["supported"] is True and fg["presenter_attached"] is enabled
            and integer(fg["failures"]) == 0 and fg["reason"] is None
            and facts["latency"]["frame_gen"] is enabled, "Не подтверждено состояние генерации кадров.")
    if enabled:
        positive(fg["presented_fps"])
        positive(fg["present_p95_ms"])
    else:
        require(integer(fg["generated_frames"]) == 0, "Есть дополнительные кадры при выключенной FG.")


def measure(root, enabled, target):
    run, settings = load(root, "run"), load(root, "settings")
    manifest, first, last, log = capture(root)
    args, mode = run["args"], run["mode"]
    require(isinstance(args, list) and all(isinstance(arg, str) for arg in args)
            and "play" in args and "--headless" not in args and manifest["headless"] is False,
            "Требуется оконный запуск play.")
    require(mode in MODES and settings["game.combat_mode"] == (MODES[mode][1] or "ja")
            and settings["game.saber_rules"] == MODES[mode][0], "Неизвестный режим боя.")
    stage = option(args, "--stage")
    require(re.fullmatch(r"[a-z0-9_]{1,32}", stage), "Некорректное имя модуля.")
    require(option(args, "--profile") == manifest["mods"]["file"] and manifest["mods"]["file"]
            and option(args, "--cmds") == manifest["script"], "Профиль или команды не совпадают.")
    require(manifest["render_adapter"] and manifest["git"] and manifest["profile"]
            and any(g["game"] == "k1" for g in manifest["games"]), "Не подтверждена конфигурация K1.")
    if "sha256" in run:
        require(re.fullmatch(r"[0-9A-Fa-f]{64}", run["sha256"]), "Неверный SHA-256 движка.")
    duration = interval(manifest["script"])
    size_text = option(args, "--size")
    require(size_text == settings["display.size"] and re.fullmatch(r"[1-9]\d*x[1-9]\d*", size_text),
            "Размер окна не совпадает с настройками.")
    size = list(map(int, size_text.split("x")))
    aa = settings["display.msaa"]
    require(aa in AA and settings["display.frame_limit"] == "0" and settings["display.vsync"] == "false"
            and settings["display.frame_gen"] == ("fsr3" if enabled else "off"),
            "Нужны одинаковые условия без лимита и VSync, сначала FG выкл., затем FSR 3.")
    ms, frames = delta(first, last, "elapsed_ms"), delta(first, last, "frame")
    a, b = first["facts"], last["facts"]
    for facts in (a, b):
        check_boundary(facts, enabled, stage, mode, size, aa, manifest["render_adapter"])
    require(duration <= ms <= duration + 1000 and frames > 1 and integer(b["vitals"]["frames"]) == frames
            and delta(a["sim"], b["sim"], "tick") > 0, "Неполный интервал кадров или симуляции.")
    for key in ("display", "camera_frame", "reshade"):
        require(a[key] == b[key], "Условия изменились во время замера.")
    start_fg, end_fg = a["frame_gen"], b["frame_gen"]
    generated, bypass, reset = (delta(start_fg, end_fg, k)
                                for k in ("generated_frames", "bypass_frames", "reset_frames"))
    # The presenter runs on a separate thread. A boundary can be one frame
    # ahead of the other counter. An unfocused window bypasses generation.
    require(bypass == 0 and (not enabled or (generated > 0 and abs(generated + reset - frames) <= 1)),
            "Генерация прерывалась или счётчики не подтверждают замер.")
    # KJK reports rolling latency and presentation intervals, not a count
    # of frames seen on a monitor. Do not add generated + base for that.
    latency = b["latency"]["present_fg_on" if enabled else "present_fg_off"]
    require(latency and integer(latency["count"]) >= 4
            and a["latency"]["method"] == b["latency"]["method"], "Нет сопоставимой задержки.")
    p95_delay = positive(latency["p95"])
    timings = b["vitals"]["frame_ms"]
    p95, p99 = positive(timings["p95"]), positive(timings["p99"])
    require(positive(timings["p50"]) <= p95 <= p99 <= positive(timings["max"]) <= ms,
            "Некорректные процентили времени кадра.")
    fps = 1000 * frames / ms
    guard = "Spire Light layer guard active" in log
    # Never expose profile paths or host identifiers in a report.
    common = (run, {k: v for k, v in settings.items() if k not in ("display.frame_gen", "host.id")},
              manifest["git"], manifest["profile"], manifest["mods"], manifest["render_adapter"],
              [(g["game"], g["root"], g["fingerprint"]) for g in manifest["games"]],
              b["display"], b["camera_frame"], b["latency"]["method"], b["reshade"], guard)
    info = dict(stage=stage, mode=mode, size=size_text, aa=aa, guard_marker=guard,
                engine_sha_recorded="sha256" in run)
    result = dict(state=end_fg["state"], frames=frames, elapsed_ms=ms, base_fps=fps,
                  p95_ms=p95, p99_ms=p99, generated=generated, resets=reset, bypass=bypass,
                  dropped_ms=delta(a["sim"], b["sim"], "dropped_ms"), latency_p95_ms=p95_delay,
                  latency_samples=latency["count"],
                  presented_fps=end_fg["presented_fps"], present_p95_ms=end_fg["present_p95_ms"],
                  meets_target=fps >= target and p95 <= 1000 / target and p99 <= 2000 / target)
    return manifest["run"], common, info, result


def compare(off, on, target=60):
    require(type(target) is int and target in TARGETS, "Недопустимая цель FPS.")
    try:
        first, conditions, info, a = measure(Path(off), False, target)
        second, other, _, b = measure(Path(on), True, target)
    except (KeyError, IndexError, TypeError, OSError, UnicodeError, OverflowError):
        raise ValueError("Повреждены или неполны данные KJK.") from None
    require(first and second and first != second, "Нужны два разных запуска.")
    require(conditions == other, "Отличаются сцены, профили, настройки, защита или условия запуска.")
    return dict(**info, target=target, off=a, on=b, base_change_pct=100 * (b["base_fps"] / a["base_fps"] - 1),
                latency_change_ms=b["latency_p95_ms"] - a["latency_p95_ms"])


def report(pair):
    marker = "есть" if pair["guard_marker"] else "нет"
    print(f'{pair["stage"]} · {pair["mode"]} · {pair["size"]} · {pair["aa"]} · маркер защиты {marker}')
    for name in ("off", "on"):
        data = pair[name]
        passed = "достигнута" if data["meets_target"] else "не достигнута"
        print(f'FG {name} ({data["state"]}) · {data["frames"]} кадров за {data["elapsed_ms"]} мс · '
              f'база {data["base_fps"]:.2f} FPS · p95/p99 {data["p95_ms"]:.2f}/{data["p99_ms"]:.2f} мс · '
              f'цель {pair["target"]} FPS {passed}')
        print(f'  Дополнительных кадров {data["generated"]}, сбросов {data["resets"]}, '
              f'пропуск симуляции {data["dropped_ms"]} мс')
        print(f'  Задержка до вывода p95 к концу запуска {data["latency_p95_ms"]:.2f} мс '
              f'({data["latency_samples"]} отсчётов)')
    print(f'Изменение базы {pair["base_change_pct"]:+.2f} %, задержки p95 {pair["latency_change_ms"]:+.2f} мс')
    print(f'Вывод с FG по последним интервалам KJK (до 600) {pair["on"]["presented_fps"]:.2f} FPS, '
          f'p95 {pair["on"]["present_p95_ms"]:.2f} мс. Число показанных кадров за весь замер неизвестно.')
    if not pair["engine_sha_recorded"]:
        print("SHA-256 движка в этих журналах отсутствует.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("off", type=Path)
    parser.add_argument("on", type=Path)
    parser.add_argument("--target", type=int, choices=TARGETS, default=60)
    parser.add_argument("--json", action="store_true")
    args = parser.parse_args()
    try:
        pair = compare(args.off, args.on, args.target)
    except ValueError as error:
        parser.error(str(error))
    if args.json:
        print(json.dumps(pair, indent=2, allow_nan=False))
    else:
        report(pair)


if __name__ == "__main__":
    main()
