"""Russian desktop front end for Spire Light's local KOTOR I character pack."""
from pathlib import Path
from queue import Empty, Queue
from threading import Thread
import tkinter as tk
from tkinter import filedialog, font, messagebox, ttk
import webbrowser

import integrate


BG = "#091725"
PANEL = "#102638"
INSET = "#0b1e2d"
EDGE = "#304b5e"
TEXT = "#eef5fb"
MUTED = "#a3bdcc"
TEAL = "#78ead5"
GOLD = "#ffca7c"
ERROR = "#ff9d93"
PACK = "Spire-Light-Characters"


def _worker(events, action, sources, out, selected):
    """No Tk calls from this thread, even for progress notifications."""
    def progress(*args, **_):
        events.put(("line", " ".join(map(str, args))))

    try:
        if action == "install":
            summary = integrate.install(selected, out, progress=progress)
        elif action == "compare":
            summary = integrate.compare(selected, out, progress=progress)
        else:
            summary = integrate.build(sources, out, dry_run=action == "check", progress=progress)
    except Exception as exc:
        events.put(("error", str(exc) or type(exc).__name__))
    else:
        events.put(("ok", str(summary or "Готово")))


class Window:
    def __init__(self, root):
        self.root = root
        root.title(f"Spire Light {integrate.KIT_VERSION}   /   Модели персонажей")
        root.configure(bg=BG)
        root.protocol("WM_DELETE_WINDOW", self.close)
        self.active = False
        self.events = Queue()
        self.controls = []
        self.sources = {}
        self.paths = {}
        self.clear = {}
        self.out = tk.StringVar(root, str(Path.home() / PACK))
        self.count = tk.StringVar(root)
        family = font.nametofont("TkDefaultFont").actual("family")
        self.regular = (family, 10)
        self.bold = (family, 10, "bold")
        self.small = (family, 9)
        self.title = (family, 18, "bold")
        self.accent = (family, 9, "bold")
        root.option_add("*Font", self.regular)
        self.body = tk.Frame(root, bg=BG, padx=21, pady=14)
        self.body.pack(fill="both", expand=True)
        self.body.columnconfigure(0, weight=1)
        self.body.rowconfigure(8, weight=1)
        self.layout()
        self.refresh()
        root.update_idletasks()
        # Keep the action bar visible on small screens, scaling with the UI font.
        width = min(root.winfo_screenwidth() - 24, max(940, root.winfo_reqwidth() + 40))
        height = min(root.winfo_screenheight() - 86, max(660, root.winfo_reqheight() + 25))
        root.minsize(min(width, root.winfo_reqwidth() - 60), min(height, root.winfo_reqheight()))
        root.geometry(f"{width}x{height}")

    def label(self, parent, text="", color=TEXT, face=None, **kwargs):
        return tk.Label(parent, text=text, fg=color, bg=parent["bg"], anchor="w",
                        font=face or self.regular, **kwargs)

    def button(self, parent, title, command, style="secondary"):
        bg, fg, hover = {
            "primary": (TEAL, BG, "#aff5e6"),
            "secondary": ("#233f54", TEXT, "#30556c"),
            "link": (PANEL, TEAL, "#1a394b"),
            "clear": (PANEL, MUTED, EDGE),
        }[style]
        button = tk.Button(parent, text=title, command=command, bg=bg, fg=fg,
                           activebackground=hover, activeforeground=fg,
                           disabledforeground="#7593a5" if style != "primary" else "#406f6b",
                           font=self.small if style in ("link", "clear") else self.bold,
                           cursor="hand2", relief="flat", borderwidth=0, padx=9, pady=5,
                           highlightthickness=1, highlightbackground=parent["bg"], highlightcolor=GOLD)
        self.controls.append(button)
        return button

    def layout(self):
        top = tk.Frame(self.body, bg=BG)
        top.grid(row=0, sticky="ew")
        self.label(top, f"SPIRE LIGHT   /   {integrate.KIT_VERSION}", GOLD, self.accent).pack(side="left")
        self.label(top, "KOTOR I     ·     KJK 0.26.1", MUTED, self.small).pack(side="right")
        heading = tk.Frame(self.body, bg=BG)
        heading.grid(row=1, sticky="ew", pady=(2, 0))
        self.label(heading, "Модели персонажей", face=self.title).pack(side="left")
        self.label(heading, color=TEAL, face=self.bold, textvariable=self.count).pack(side="right")
        self.label(self.body, "Откройте страницу автора и укажите скачанную папку или ZIP. "
                   "Архивы 7z и RAR сначала распакуйте.", MUTED, self.small).grid(
                       row=2, sticky="ew", pady=(2, 10))

        table = tk.Frame(self.body, bg=PANEL, padx=9, pady=6)
        table.grid(row=3, sticky="ew")
        table.columnconfigure(2, weight=1)
        for col, title in enumerate(("КОМПОНЕНТ", "СТРАНИЦА АВТОРА", "ЛОКАЛЬНЫЕ ФАЙЛЫ")):
            self.label(table, title, MUTED, self.accent).grid(row=0, column=col, padx=7,
                                                               pady=(3, 5), sticky="w")
        for i, (key, item) in enumerate(integrate.SOURCES.items(), 1):
            self.label(table, item["label"], TEXT, self.bold).grid(row=i, column=0, sticky="w", padx=7)
            self.button(table, item["author"] + " ↗", lambda k=key: self.visit(k), "link").grid(
                row=i, column=1, sticky="w", padx=(0, 5))
            path = tk.Entry(table, width=19, readonlybackground=INSET, fg=MUTED, relief="flat",
                            font=self.small, highlightthickness=0, selectbackground=EDGE)
            path.insert(0, "Не выбран")
            path.config(state="readonly")
            path.grid(row=i, column=2, sticky="ew", padx=(6, 8), pady=4, ipady=5)
            self.paths[key] = path
            self.button(table, "Папка", lambda k=key: self.choose(k, False)).grid(
                row=i, column=3, padx=1, pady=3)
            self.button(table, "ZIP", lambda k=key: self.choose(k, True)).grid(
                row=i, column=4, padx=1)
            btn = self.button(table, "Убрать", lambda k=key: self.assign(k, None), "clear")
            btn.grid(row=i, column=5)
            self.clear[key] = btn

        self.label(self.body, "ПАПКА КОМПЛЕКТА", MUTED, self.accent).grid(
            row=4, sticky="w", pady=(12, 4))
        dest = tk.Frame(self.body, bg=BG)
        dest.grid(row=5, sticky="ew")
        dest.columnconfigure(0, weight=1)
        self.field = tk.Entry(dest, bg=PANEL, fg=TEXT, insertbackground=TEAL, relief="flat",
                              disabledbackground=PANEL, disabledforeground=MUTED,
                              textvariable=self.out, highlightthickness=1, highlightcolor=TEAL,
                              highlightbackground=EDGE)
        self.controls.append(self.field)
        self.field.grid(row=0, column=0, sticky="ew", ipady=5, padx=(0, 6))
        self.button(dest, "Куда собрать…", lambda: self.destination(False)).grid(row=0, column=1)
        self.button(dest, "Открыть готовый…", lambda: self.destination(True)).grid(row=0, column=2)
        bar = tk.Frame(self.body, bg=BG)
        bar.grid(row=6, sticky="ew", pady=(10, 4))
        self.check = self.button(bar, "1   Проверить", lambda: self.start("check"))
        self.check.pack(side="left", padx=(0, 6))
        self.build = self.button(bar, "2   Собрать", lambda: self.start("build"), "primary")
        self.build.pack(side="left")
        self.button(bar, "Сравнить с Override…", lambda: self.start("compare")).pack(side="left", padx=6)
        self.button(bar, "3   Добавить в KJK…", lambda: self.start("install")).pack(side="right")
        self.status = self.label(self.body, color=MUTED, face=self.small)
        self.status.grid(row=7, sticky="ew", pady=(4, 6))
        pane = tk.Frame(self.body, bg=INSET)
        pane.grid(row=8, sticky="nsew")
        self.log = tk.Text(pane, width=20, height=3, bg=INSET, fg=TEXT, relief="flat",
                           font=self.small, wrap="word", padx=10, pady=7, state="disabled")
        scroll = ttk.Scrollbar(pane, command=self.log.yview)
        scroll.pack(side="right", fill="y")
        self.log.configure(yscrollcommand=scroll.set)
        self.log.pack(side="left", fill="both", expand=True)
        self.write("Проверка и сборка не меняют профиль KJK. Для установки потребуется подтверждение.")

    def visit(self, key):
        url = integrate.SOURCES[key]["url"]
        if not webbrowser.open(url):
            self.write(url)

    def choose(self, key, archive):
        title = integrate.SOURCES[key]["name"]
        if archive:
            selected = filedialog.askopenfilename(parent=self.root, title=title,
                                                  filetypes=[("Архив ZIP", "*.zip")])
        else:
            selected = filedialog.askdirectory(parent=self.root, title=title, mustexist=True)
        if selected:
            self.assign(key, Path(selected))

    def assign(self, key, selected):
        if selected:
            self.sources[key] = selected
        else:
            self.sources.pop(key, None)
        line = self.paths[key]
        line.configure(state="normal", fg=TEAL if selected else MUTED)
        line.delete(0, "end")
        line.insert(0, str(selected) if selected else "Не выбран")
        line.configure(state="readonly")
        line.xview_moveto(1)
        self.refresh()

    def destination(self, existing):
        title = "Выберите папку с spire-manifest.json" if existing else "В какой папке создать комплект?"
        result = filedialog.askdirectory(parent=self.root, title=title, mustexist=True)
        if result:
            folder = Path(result)
            self.out.set(str(folder if existing else folder / PACK))
            self.field.xview_moveto(1)
            self.refresh()

    def refresh(self):
        self.count.set(f"Выбрано   {len(self.sources)} / {len(integrate.SOURCES)}")
        for key, btn in self.clear.items():
            btn.config(state="normal" if key in self.sources else "disabled")
        for btn in (self.build, self.check):
            btn.config(state="normal" if self.sources else "disabled")
        self.status.config(text="Укажите новую папку для сборки или откройте готовый комплект.",
                           fg=MUTED)

    def write(self, text):
        self.log.config(state="normal")
        self.log.insert("end", text + "\n")
        if int(self.log.index("end-1c").split(".")[0]) > 300:
            self.log.delete("1.0", "51.0")
        self.log.see("end")
        self.log.config(state="disabled")

    def start(self, action):
        if self.active:
            return
        if not self.out.get().strip():
            self.status.config(text="Укажите папку комплекта.", fg=ERROR)
            return
        out = Path(self.out.get()).expanduser().absolute()
        selected = None
        if action in ("install", "compare") and not (out / "spire-manifest.json").is_file():
            self.status.config(text="Сначала соберите комплект или откройте папку с spire-manifest.json.",
                               fg=ERROR)
            return
        if action == "compare":
            path = filedialog.askdirectory(parent=self.root, title="Папка Override игры или другого мода",
                                           mustexist=True)
            if not path:
                return
            selected = Path(path)
        if action == "install":
            path = filedialog.askopenfilename(parent=self.root,
                                              title="Выберите доверенный клиент kjk.exe или kjk")
            if not path:
                return
            selected = Path(path)
            if not messagebox.askyesno("Добавить в KJK?",
                    f"В активный профиль KJK будет добавлен готовый комплект из папки\n{out}\n\n"
                    f"Будет запущен файл\n{selected}\n\n"
                    "KJK может заменить предыдущий комплект Spire Light - Characters.\n"
                    "Выбор исходников в таблице не изменяет готовый комплект. Продолжить?",
                    parent=self.root, default="no"):
                return
        self.active = True
        for control in self.controls:
            control.configure(state="disabled")
        title = {"check": "Проверка", "build": "Сборка", "install": "Добавление в KJK",
                 "compare": "Сравнение папок"}[action]
        self.status.config(text=title + "…", fg=GOLD)
        self.write(f"— {title}   ·   {out}")
        Thread(target=_worker, args=(self.events, action, dict(self.sources), out, selected)).start()
        self.root.after(70, self.poll)

    def poll(self):
        for _ in range(60):
            try:
                kind, text = self.events.get_nowait()
            except Empty:
                break
            self.write(text)
            if kind == "line":
                continue
            self.active = False
            for control in self.controls:
                control.configure(state="normal")
            self.refresh()
            if kind == "error":
                self.status.config(text="Операция остановлена. Подробности в журнале.", fg=ERROR)
            else:
                self.status.config(text="Готово. Результат в журнале.", fg=TEAL)
            return
        self.root.after(70, self.poll)

    def close(self):
        if self.active:
            self.status.config(text="Дождитесь завершения операции перед выходом.", fg=GOLD)
        else:
            self.root.destroy()


if __name__ == "__main__":
    root = tk.Tk()
    Window(root)
    root.mainloop()
