package benchmark

import (
	"context"
	"errors"
	"fmt"
)

// QualityRun records a completed scene. Tier uses the same ascending indices
// as RecommendFPS. A miss is a valid measurement below the requested budget.
type QualityRun struct {
	Tier   int
	Result Result
	Pass   bool
}

// Route60 keeps the original 60 FPS target.
func Route60(ctx context.Context, measure func(int, Scene, func(int)) (Result, error), progress func(int)) ([]QualityRun, int, error) {
	return RouteFPS(ctx, 60, measure, progress)
}

// RouteFPS tries High, Balanced and Lite. Reject a tier on the first missed
// budget, but never downgrade on a broken measurement. Measure must keep the
// same AA level and settings other than the quality preset throughout.
func RouteFPS(ctx context.Context, fps int, measure func(int, Scene, func(int)) (Result, error), progress func(int)) ([]QualityRun, int, error) {
	if err := checkTargetFPS(fps); err != nil {
		return nil, -1, err
	}
	scenes := [...]Scene{Cantina, Dantooine, Manaan}
	const tiers = 3
	var runs []QualityRun
	for tier := tiers - 1; tier >= 0; tier-- {
		passed := true
		for i, scene := range scenes {
			if err := ctx.Err(); err != nil {
				return nil, -1, err
			}
			slot := (tiers-1-tier)*len(scenes) + i
			r, err := measure(tier, scene, func(p int) {
				progress((slot*100 + min(100, max(0, p))) / (tiers * len(scenes)))
			})
			if ctx.Err() != nil {
				return nil, -1, ctx.Err()
			}
			if err != nil {
				return nil, -1, err
			}
			ok, err := r.MeetsFPS(fps)
			if err != nil {
				return nil, -1, fmt.Errorf("%s. %w", scene.Name(), err)
			}
			if r.Scene != scene {
				return nil, -1, errors.New("KJK вернул замер другой сцены.")
			}
			if len(runs) > 0 {
				first := runs[0].Result
				if r.Size != first.Size || r.FSRRequested != first.FSRRequested || r.BakedFallback != first.BakedFallback {
					return nil, -1, errors.New("Во время подбора изменились разрешение, режим FSR или освещение.")
				}
			}
			runs = append(runs, QualityRun{tier, r, ok})
			if !ok {
				passed = false
				break
			}
		}
		if passed {
			progress(100)
			return runs, tier, nil
		}
	}
	progress(100)
	return runs, -1, nil
}
