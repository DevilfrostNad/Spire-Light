package main

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"spirelight/benchmark"
	"spirelight/discover"
)

var qualityTiers = [...]struct{ key, label string }{
	{"lite", "Лёгкая"}, {"balanced", "Сбалансированная"}, {"high", "Высокая"},
}

// Change only the costs that distinguish these three profiles. In particular
// keep MSAA or the exact FSR level, the transparency fix, colour and K1 light.
// The preset also selects the matching grass and ship layers for the run.
func (s *session) applyQuality(key string) {
	if !validPreset(key) {
		return
	}
	values := discover.Settings(key)
	for _, k := range []string{"shadows", "contact_shadows", "ambient_occlusion", "effects", "soft_particles", "anisotropy", "cloth", "ssr", "volumetrics"} {
		name := "display." + k
		s.settings[name] = values[name]
	}
	s.settings["display.preset"] = "custom"
	s.p.Preset = key
}

type qualityResults [3]benchmark.Result
type sceneRunner func(session, context.Context, benchmark.Scene, func(int, string)) (benchmark.Result, error)

// Run one player at a time on copies of the initial session. A failed or
// cancelled trial invalidates the batch and can never apply a partial result.
func (s session) compareQuality(ctx context.Context, scene benchmark.Scene, report func(int, string), run sceneRunner) (qualityResults, error) {
	var results qualityResults
	for j, tier := range qualityTiers {
		if err := ctx.Err(); err != nil {
			return qualityResults{}, err
		}
		candidate := s
		candidate.settings = maps.Clone(s.settings)
		candidate.applyQuality(tier.key)
		result, err := run(candidate, ctx, scene, func(p int, status string) {
			report((100*j+min(100, max(0, p)))/len(qualityTiers), fmt.Sprintf("%d/3 · %s · %s", j+1, tier.label, status))
		})
		if ctx.Err() != nil {
			return qualityResults{}, ctx.Err()
		}
		if err != nil {
			return qualityResults{}, fmt.Errorf("%s. %w", tier.label, err)
		}
		results[j] = result
	}
	return results, nil
}

func frameBudget(fps int) string {
	ms := func(n int) string {
		return strings.ReplaceAll(fmt.Sprintf("%.2f", float64(n)/float64(fps)), ".", ",")
	}
	return fmt.Sprintf("Цель — от %d FPS, до %s мс для 95 %% кадров и до %s мс для 99 %%.", fps, ms(1000), ms(2000))
}

func (q qualityResults) summary(fps int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s · %s · без генерации кадров\n", q[0].Scene.Name(), strings.ReplaceAll(q[0].Size, "x", "×"))
	for j, r := range q {
		line := fmt.Sprintf("\n%s · %.1f FPS · %.2f / %.2f мс", qualityTiers[j].label, r.FPS, r.P95MS, r.P99MS)
		b.WriteString(strings.ReplaceAll(line, ".", ","))
	}
	b.WriteString("\n\nПосле FPS указано время для 95 % и 99 % кадров. " + frameBudget(fps) + " В других локациях нагрузка меняется.")
	if q[0].BakedFallback {
		b.WriteString("\nВ тесте использовано улучшенное освещение без дополнительных карт света.")
	}
	return b.String()
}

func (s session) measureQuality(ctx context.Context, scene benchmark.Scene, report func(int, string)) (qualityResults, error) {
	var results qualityResults
	err := benchmark.WithCache(func(cache benchmark.Cache) error {
		var err error
		results, err = s.compareQuality(ctx, scene, report, func(trial session, ctx context.Context, scene benchmark.Scene, f func(int, string)) (benchmark.Result, error) {
			return trial.measureWithCache(ctx, scene, f, cache)
		})
		return err
	})
	if err != nil {
		return qualityResults{}, err
	}
	return results, nil
}

func (h *hub) tuneQuality() {
	scene, fps := h.benchScene, h.benchFPS
	h.clearMeasurement()
	h.work("Сравниваем три профиля…", true, func(ctx context.Context, s session, report func(int, string)) (func(), error) {
		q, err := s.measureQuality(ctx, scene, report)
		if err != nil {
			return nil, err
		}
		best, err := benchmark.RecommendFPS(q, fps)
		if err != nil {
			return nil, err
		}
		return func() {
			h.message("Сравнение завершено")
			h.put("rate", fmt.Sprintf("Подбор для %d FPS · %s", fps, scene.Name()))
			h.put("frame", strings.ReplaceAll(fmt.Sprintf("Лёгкая %.1f FPS    ·    Сбалансированная %.1f FPS    ·    Высокая %.1f FPS", q[0].FPS, q[1].FPS, q[2].FPS), ".", ","))
			h.offerQuality(q.summary(fps), "для этой сцены", best, fps)
		}, nil
	})
}

func (h *hub) offerQuality(summary, scope string, best, fps int) {
	if best < 0 {
		h.put("samples", fmt.Sprintf("Цель %d FPS не достигнута. Настройки не изменились.", fps))
		alert(h.hwnd, summary+"\n\nНи один профиль не прошёл все условия. Можно выбрать другую цель, уменьшить разрешение или изменить масштаб в разделе «Эффекты».", 0x40)
		return
	}
	t := qualityTiers[best]
	h.put("samples", "Рекомендация "+scope+" — «"+t.label+"».")
	msg := summary + "\n\nПрименить профиль «" + t.label + "»? Изменятся тени, затенение, отражения, объёмный свет, эффекты, частицы, фильтрация текстур и ткань. Профиль также выбирает вариант травы и пакета корабля. Тени «Ультра» и трассировка будут отключены.\n\nРазрешение, сглаживание, лимит FPS и генерация кадров останутся прежними."
	if alert(h.hwnd, msg, 0x124) {
		h.change(func(s *session) { s.applyQuality(t.key) })
	}
}

func (s session) measureRoute(ctx context.Context, fps int, report func(int, string)) ([]benchmark.QualityRun, int, error) {
	var runs []benchmark.QualityRun
	best := -1
	err := benchmark.WithCache(func(cache benchmark.Cache) error {
		var err error
		var step string
		var current int
		runs, best, err = benchmark.RouteFPS(ctx, fps, func(tier int, scene benchmark.Scene, advance func(int)) (benchmark.Result, error) {
			current = tier
			trial := s
			trial.settings = maps.Clone(s.settings)
			trial.applyQuality(qualityTiers[tier].key)
			return trial.measureWithCache(ctx, scene, func(p int, status string) {
				step = qualityTiers[tier].label + " · " + scene.Name() + " · " + strings.TrimPrefix(status, scene.Name()+" · ")
				advance(p)
			}, cache)
		}, func(p int) { report(p, step) })
		if err != nil && ctx.Err() == nil {
			return fmt.Errorf("%s. %w", qualityTiers[current].label, err)
		}
		return err
	})
	if err != nil {
		return nil, -1, err
	}
	if err = ctx.Err(); err != nil {
		return nil, -1, err
	}
	return runs, best, nil
}

func routeSummary(runs []benchmark.QualityRun, fps int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Три сцены · %s · без генерации кадров\n", strings.ReplaceAll(runs[0].Result.Size, "x", "×"))
	for _, run := range runs {
		r := run.Result
		line := fmt.Sprintf("\n%s · %s · %.1f FPS · %.2f / %.2f мс", qualityTiers[run.Tier].label, r.Scene.Name(), r.FPS, r.P95MS, r.P99MS)
		b.WriteString(strings.ReplaceAll(line, ".", ","))
		if !run.Pass {
			b.WriteString(" · ниже цели")
		}
	}
	b.WriteString("\n\n" + frameBudget(fps) + " Требования действуют для каждой сцены. В других местах нагрузка меняется.")
	if runs[0].Result.BakedFallback {
		b.WriteString("\nТест проведён без дополнительных карт света.")
	}
	return b.String()
}

func (h *hub) tuneRoute() {
	fps := h.benchFPS
	if !alert(h.hwnd, fmt.Sprintf("Проверить %d FPS в кантине Тариса, на равнине Дантуина и у воды на Манаане?", fps)+"\n\nТест начнётся с высокого качества. Если профиль не выдержит нагрузку, попробуем следующий с первой сцены. Подбор займёт от трёх до девяти замеров. Его можно отменить. Настройки изменятся только после подтверждения.", 0x124) {
		return
	}
	h.clearMeasurement()
	h.work("Подбираем профиль для трёх сцен…", true, func(ctx context.Context, s session, report func(int, string)) (func(), error) {
		runs, best, err := s.measureRoute(ctx, fps, report)
		if err != nil {
			return nil, err
		}
		return func() {
			h.message("Подбор завершён")
			h.put("rate", fmt.Sprintf("%d FPS · Кантина, Дантуин и Манаан", fps))
			line := "Ни один профиль не прошёл все три сцены."
			if best >= 0 {
				n := len(runs)
				line = strings.ReplaceAll(fmt.Sprintf("Кантина %.1f FPS    ·    Дантуин %.1f FPS    ·    Манаан %.1f FPS", runs[n-3].Result.FPS, runs[n-2].Result.FPS, runs[n-1].Result.FPS), ".", ",")
			}
			h.put("frame", line)
			h.offerQuality(routeSummary(runs, fps), "для трёх сцен", best, fps)
		}, nil
	})
}
