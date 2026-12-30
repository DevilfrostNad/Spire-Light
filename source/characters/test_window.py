"""Exercise the Tk controller with synthetic assets and no display or KJK process."""
from pathlib import Path
from tempfile import TemporaryDirectory
import time
import unittest
from unittest.mock import MagicMock, patch

import fixture
import integrate

try:
    import tkinter
except ImportError:
    window = None
else:
    import window


def widget(parent, **options):
    control = MagicMock()
    control.__getitem__.side_effect = options.__getitem__
    control.configure.side_effect = options.update
    control.config.side_effect = options.update
    control.index.return_value = "1.0"
    return control


def variable(parent, value=""):
    var = MagicMock(get=MagicMock(return_value=value))
    var.set.side_effect = lambda text: setattr(var.get, "return_value", text)
    return var


@unittest.skipIf(window is None, "Tkinter is unavailable")
class WindowTest(unittest.TestCase):
    def setUp(self):
        self.enterContext(patch.multiple(window.tk, Label=widget, Button=widget, Frame=widget,
                                         Entry=widget, Text=widget, StringVar=variable))
        self.enterContext(patch.object(window.ttk, "Scrollbar", widget))
        font = self.enterContext(patch.object(window.font, "nametofont"))
        font.return_value.actual.return_value = "Arial"
        root = MagicMock()
        root.winfo_reqwidth.return_value = 900
        root.winfo_reqheight.return_value = 620
        root.winfo_screenwidth.return_value = 1366
        root.winfo_screenheight.return_value = 768
        self.ui = window.Window(root)
        base = Path(self.enterContext(TemporaryDirectory())).resolve()
        source = base / "Локальные материалы"
        source.mkdir()
        for name, blob in fixture.resources().items():
            (source / name).write_bytes(blob)
        self.out = base / window.PACK
        self.assertEqual(self.ui.build["state"], "disabled")
        with patch.object(window.filedialog, "askdirectory", side_effect=[str(source), str(base)]):
            self.ui.choose("jc", False)
            self.ui.destination(False)
        self.assertEqual(self.ui.sources, {"jc": source})
        self.assertEqual(self.ui.out.get(), str(self.out))

    def perform(self, action, success=True):
        self.ui.start(action)
        self.assertTrue(self.ui.active)
        self.assertEqual(self.ui.build["state"], "disabled")
        deadline = time.monotonic() + 5
        while self.ui.active and time.monotonic() < deadline:
            self.ui.poll()
            time.sleep(0.005)
        self.assertFalse(self.ui.active, "Worker failed to return")
        self.assertEqual(self.ui.status["fg"], window.TEAL if success else window.ERROR)

    def test_check_build_and_refuse_overwrite(self):
        self.perform("check")
        self.assertFalse(self.out.exists())
        self.perform("build")
        integrate.verify(self.out)
        manifest = (self.out / "spire-manifest.json").read_bytes()
        self.perform("build", success=False)
        self.assertEqual((self.out / "spire-manifest.json").read_bytes(), manifest)
        integrate.verify(self.out)

    def test_existing_pack_needs_confirmation(self):
        self.perform("build")
        self.ui.assign("jc", None)
        self.assertEqual(self.ui.build["state"], "disabled")
        self.ui.out.set("")
        with patch.object(window.filedialog, "askdirectory", return_value=str(self.out)):
            self.ui.destination(True)
        self.enterContext(patch.object(window.filedialog, "askopenfilename", return_value="kjk"))
        confirm = self.enterContext(patch.object(window.messagebox, "askyesno", return_value=False))
        install = self.enterContext(patch.object(integrate, "install", return_value="ok"))
        self.ui.start("install")
        confirm.assert_called_once()
        install.assert_not_called()
        self.assertFalse(self.ui.active)
        confirm.return_value = True
        self.perform("install")
        install.assert_called_once()
        self.assertEqual(install.call_args.args, (Path("kjk"), self.out))


if __name__ == "__main__":
    unittest.main()
