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

func (q qualityResults) summary() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s · %s · без генерации кадров\n", q[0].Scene.Name(), strings.ReplaceAll(q[0].Size, "x", "×"))
	for j, r := range q {
		line := fmt.Sprintf("\n%s · %.1f FPS · %.2f / %.2f мс", qualityTiers[j].label, r.FPS, r.P95MS, r.P99MS)
		b.WriteString(strings.ReplaceAll(line, ".", ","))
	}
	b.WriteString("\n\nПосле FPS указано время для 95 % и 99 % кадров. Цель для этой сцены — от 60 FPS, до 16,67 и 33,33 мс соответственно. В других локациях нагрузка меняется.")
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
	scene := h.benchScene
	h.clearMeasurement()
	h.work("Сравниваем три профиля…", true, func(ctx context.Context, s session, report func(int, string)) (func(), error) {
		q, err := s.measureQuality(ctx, scene, report)
		if err != nil {
			return nil, err
		}
		best, err := benchmark.Recommend60(q)
		if err != nil {
			return nil, err
		}
		return func() {
			h.message("Сравнение завершено")
			h.put("rate", "Подбор для 60 FPS · "+scene.Name())
			h.put("frame", strings.ReplaceAll(fmt.Sprintf("Лёгкая %.1f FPS    ·    Сбалансированная %.1f FPS    ·    Высокая %.1f FPS", q[0].FPS, q[1].FPS, q[2].FPS), ".", ","))
			if best < 0 {
				h.put("samples", "Цель 60 FPS не достигнута. Настройки не изменились.")
				alert(h.hwnd, q.summary()+"\n\nНи один профиль не прошёл все условия. Можно уменьшить разрешение или выбрать другой масштаб в разделе «Эффекты».", 0x40)
				return
			}
			t := qualityTiers[best]
			h.put("samples", "Рекомендация для этой сцены — «"+t.label+"».")
			msg := q.summary() + "\n\nПрименить профиль «" + t.label + "»? Изменятся тени, затенение, отражения, объёмный свет, эффекты, частицы, фильтрация текстур и ткань. Профиль также выбирает вариант травы и пакета корабля. Тени «Ультра» и трассировка будут отключены.\n\nРазрешение, сглаживание, лимит FPS и генерация кадров останутся прежними."
			if alert(h.hwnd, msg, 0x124) {
				h.change(func(s *session) { s.applyQuality(t.key) })
			}
		}, nil
	})
}
