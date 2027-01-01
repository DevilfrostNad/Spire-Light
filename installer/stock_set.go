package main

import (
	"context"
	"fmt"
	"strings"

	"spirelight/mods"
)

var materialTitles = map[string]string{
	mods.PFHC01ID:       "Героиня PFHC01",
	mods.PMHB05ID:       "Герой PMHB05",
	mods.PFHA01ID:       "Героиня PFHA01",
	mods.CarthHairID:    "Волосы Карта",
	mods.TraskHairID:    "Волосы Траска",
	mods.RepublicTrimID: "Форма Республики",
	mods.SithPlateID:    "Броня ситхов",
	mods.WarDroidID:     "Боевые дроиды",
	mods.BastilaSuitID:  "Костюм Бастилы",
	mods.BlasterRifleID: "Бластерная винтовка",
	mods.HawkID:         "Приборы «Эбенового ястреба»",
	mods.ForgeID:        "Консоль Звёздной кузницы",
}

// The preview and the apply step are separate jobs. Only offer materials
// that work now, then narrow the new check to exactly the player's list.
type stockPlan struct {
	ids  []string
	hint string
}

func (s session) planStock(ctx context.Context) (stockPlan, error) {
	if err := ctx.Err(); err != nil {
		return stockPlan{}, err
	}
	if s.p.K1R || s.p.Russian && s.p.UseOverride {
		return stockPlan{hint: "С K1R или внешним Override перевода материалы для исходных моделей приостановлены."}, nil
	}
	if !s.canUsePanelLighting() {
		return stockPlan{hint: "Для материалов K1 нужны движок Spire Light и улучшенное освещение. Проверьте раздел «Графика»."}, nil
	}
	items, err := mods.List(s.root)
	if err != nil {
		return stockPlan{}, err
	}
	missing := make(map[string]bool, len(materialTitles))
	for id := range materialTitles {
		missing[id] = true
	}
	for _, e := range items {
		delete(missing, e.ID)
	}
	if len(missing) == 0 {
		return stockPlan{hint: "Все материалы уже есть в списке. Включайте или отключайте их по отдельности."}, nil
	}
	stock, err := mods.StockAvailable(s.root, s.p.Ship && s.p.Preset != "lite", s.stockOptions(missing))
	if err != nil {
		return stockPlan{}, err
	}
	if err := ctx.Err(); err != nil {
		return stockPlan{}, err
	}
	plan := stockPlan{ids: mods.StockSet(stock)}
	if len(plan.ids) < len(missing) {
		switch {
		case !s.canUsePortraits():
			plan.hint = "Для одежды, оружия и персонажей требуется PBR. Для лиц также включите «Кожа, глаза и волосы»."
		case !s.effective().portraits && (missing[mods.PFHC01ID] || missing[mods.PMHB05ID] || missing[mods.PFHA01ID] ||
			missing[mods.CarthHairID] || missing[mods.TraskHairID]):
			plan.hint = "Для лиц включите «Кожа, глаза и волосы» в разделе «Графика»."
		default:
			plan.hint = "Пропущены материалы для моделей и текстур, которые уже заменены."
		}
	}
	return plan, nil
}

func (p stockPlan) message() string {
	if len(p.ids) == 0 {
		return "Нет новых совместимых материалов. " + p.hint
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Добавить и включить материалы для исходной KOTOR I (%d)?\n", len(p.ids))
	for _, id := range p.ids {
		b.WriteString("\n• " + materialTitles[id])
	}
	if p.hint != "" {
		b.WriteString("\n\n" + p.hint)
	}
	b.WriteString("\n\nБез загрузок. Уже установленные пакеты, их порядок и настройки графики сохранятся. Каждый новый пакет можно отключить отдельно.")
	return b.String()
}

func (s session) addStock(ctx context.Context, plan stockPlan) ([]mods.Entry, error) {
	selected := make(map[string]bool, len(plan.ids))
	for _, id := range plan.ids {
		selected[id] = true
	}
	return mods.AddStockSet(ctx, s.root, s.p.Ship && s.p.Preset != "lite", s.stockOptions(selected))
}
