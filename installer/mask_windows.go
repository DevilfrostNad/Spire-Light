package main

func (h *hub) openMaskEditor() {
	path, err := prepareMaskEditor(h.root)
	if err != nil {
		h.fail(err)
		return
	}
	browse(h.hwnd, path)
	h.message("Редактор масок открыт в браузере")
}
