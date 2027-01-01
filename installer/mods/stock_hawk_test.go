package mods

import (
	"strings"
	"testing"
)

func TestReplacesHawkPanel(t *testing.T) {
	for room := 'a'; room <= 'q'; room++ {
		for _, ext := range []string{".MDL", ".mdx"} {
			name := "M12aa_01" + string(room) + ext
			if ReplacesHawkPanel(name) == strings.ContainsRune("aelq", room) {
				t.Errorf("unexpected panel model result for %s", name)
			}
		}
	}
	for _, name := range []string{"LEH_scre01.tga", "leh_scre02.TPC", "leh_scre03.TXI", "LEH_panel01_e.tga",
		"leh_scre01_rm.tpc", "LEH_SCRE02_N.txi", "LEH_SCRE03_slp.tga", "leh_panel01.tga"} {
		if !ReplacesHawkPanel(name) {
			t.Errorf("missing panel resource %s", name)
		}
	}
	for _, name := range []string{"leh_scre04.tga", "leh_scre04_rm.tpc", "LEH_panel02.txi", "leh_scre01_backup.tga",
		"leh_scre01.mdl", "m12aa_01bc.mdx", "m12aa_01.mdl", "m12aa_01p.txi", "Override/M12aa_01b.mdl"} {
		if ReplacesHawkPanel(name) {
			t.Errorf("unrelated resource %s", name)
		}
	}
}

func TestStockHawkAndDroid(t *testing.T) {
	root := t.TempDir()
	addHeadFixture(t, root, "sky", "M12aa_01Q.mdl")
	addHeadFixture(t, root, "screens", "leh_scre04.tga")
	both := StockOptions{Hawk: true, WarDroid: true}
	hawk, droid := StockOptions{Hawk: true}, StockOptions{WarDroid: true}
	assert := func(want StockOptions) {
		t.Helper()
		got, err := StockAvailable(root, true, both)
		check(t, err)
		ok, err := StockHawkAvailable(root, true)
		check(t, err)
		layers, err := LayersFor(root, true)
		check(t, err)
		if got != want || ok != want.Hawk || strings.Contains(layers, HawkID) != want.Hawk ||
			strings.Contains(layers, WarDroidID) != want.WarDroid || !strings.Contains(layers, "../Addons/sky") {
			t.Fatalf("want %+v, got %+v, hawk=%v, layers %s", want, got, ok, layers)
		}
	}
	addHeadFixture(t, root, HawkID, "LEH_scre01_e.tga")
	addHeadFixture(t, root, WarDroidID, "c_drdwar04_rm.tga")
	assert(both)
	layers, err := LayersWithStock(root, true, droid)
	check(t, err)
	if strings.Contains(layers, HawkID) || !strings.Contains(layers, WarDroidID) {
		t.Fatal(layers)
	}
	addHeadFixture(t, root, "monitor", "LEH_panel01.TXI")
	assert(droid)
	addHeadFixture(t, root, "replacement", "c_drdwar04.tpc")
	assert(StockOptions{})
	check(t, SetEnabled(root, "monitor", false))
	assert(hawk)
	check(t, SetEnabled(root, "replacement", false))
	assert(both)
}
