package main

import "testing"

func TestModelResultWeaponInventory(t *testing.T) {
	files := map[string]string{
		"Override/W_BlstrRfl_001.MDL":    "m",
		"Override/w_blstrrfl_001.mdx":    "x",
		"Override/w_blstrrfl_001.tga":    "t",
		"Override/w_blstrrfl_001_rm.tga": "r",
		"Override/w_vbroswrd_006.mdl":    "m",
		"Override/w_vbroswrd_006.mdx":    "x",
	}
	if got := modelResult(false, false, files); got != "Оружие · модели 2" {
		t.Fatal(got)
	}

	files["Override/w_blstrrfl_002.TPC"] = "t"
	files["Override/w_blstrrfl_002.txi"] = "i"
	files["Override/w_blstrrfl_002_e.tga"] = "e"
	files["Override/w_blstrpstl_003.tga"] = "t"
	files["Override/n_traskh_slp.tga"] = "s"
	files["models/n_traskh.toml"] = "p"
	if got := modelResult(false, true, files); got != "Оружие · модели 2, ещё текстур 2 · маски 1 · мимика 1" {
		t.Fatal(got)
	}
	if got := modelResult(true, true, files); got != "Локальный набор удалён" {
		t.Fatal(got)
	}
}

func TestModelResultUnpairedWeapons(t *testing.T) {
	files := map[string]string{
		"Override/w_blstrrfl_001.mdl":     "m",
		"Override/w_blstrrfl_002.mdx":     "x",
		"Other/w_blstrrfl_001.mdx":        "x",
		"Override/sub/w_blstrrfl_002.mdl": "m",
		"Override/w_blstrrfl_003_n.tga":   "n",
		"Override/w_blstrrfl_004.txi":     "i",
		"Override/w_lghtsbr_001.tga":      "t",
		"Override/c_drdwar04.tga":         "t",
	}
	if got := modelResult(false, true, files); got != "Набор подключён. Масок — 0. Профилей мимики — 0." {
		t.Fatal(got)
	}
	files["Override/w_blstrrfl_001.tga"] = "t"
	if got := modelResult(false, false, files); got != "Оружие · только текстуры 1" {
		t.Fatal(got)
	}
}
