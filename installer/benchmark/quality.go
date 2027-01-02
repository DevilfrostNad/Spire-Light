package benchmark

import (
	"errors"
	"fmt"
	"math"
)

// Recommend60 compares Lite, Balanced and High, in that order. It returns
// the highest qualifying index, or -1 if no preset meets the frame budgets.
// The caller must keep the same AA tier: Result records FSR activation only.
func Recommend60(results [3]Result) (int, error) {
	first := results[0]
	if first.Scene == Smoke || first.Scene.Name() == "" {
		return -1, errors.New("Для подбора графики выберите сцену теста FPS.")
	}
	var width, height int
	if _, err := fmt.Sscanf(first.Size, "%dx%d", &width, &height); err != nil ||
		width < 16 || width > 8192 || height < 16 || height > 8192 ||
		first.Size != fmt.Sprintf("%dx%d", width, height) {
		return -1, errors.New("Не удалось определить разрешение теста FPS.")
	}
	best := -1
	for i, r := range results {
		switch {
		case r.Scene != first.Scene:
			return -1, errors.New("Сравните все три пресета в одной сцене.")
		case r.Size != first.Size:
			return -1, errors.New("Для сравнения нужно одинаковое разрешение во всех трёх замерах.")
		case r.measuredSize != r.Size:
			return -1, errors.New("KJK не подтвердил разрешение, готовность отрисовки или отключение генерации кадров.")
		case r.FSRRequested && !r.FSRReady:
			return -1, errors.New("KJK не подтвердил работу выбранного FSR.")
		case r.FSRRequested != first.FSRRequested || r.FSRReady != first.FSRReady:
			return -1, errors.New("Режим FSR должен совпадать во всех трёх замерах.")
		}
		if err := r.checkTimings(); err != nil {
			return -1, fmt.Errorf("Замер %d из 3. %w", i+1, err)
		}
		if r.FPS >= 60 && r.P95MS <= 1000.0/60 && r.P99MS <= 1000.0/30 {
			best = i
		}
	}
	return best, nil
}

func (r Result) checkTimings() error {
	// readResult derives both averages from the full integer millisecond
	// interval. KJK retains only the last 4000 individual frame times.
	ms := math.Round(r.Seconds * 1000)
	if r.Frames < 2 || !(ms >= measure*1000 && ms <= float64(timeout.Milliseconds())) || r.Seconds != ms/1000 {
		return errors.New("Неполный интервал измерения или неверное число кадров.")
	}
	frames := float64(r.Frames)
	if r.FPS != 1000*frames/ms || r.MeanMS != ms/frames {
		return errors.New("Базовый FPS и среднее время кадра не соответствуют длительности замера.")
	}
	if r.Samples != min(r.Frames, 4000) || !(0 < r.P50MS && r.P50MS <= r.P95MS &&
		r.P95MS <= r.P99MS && r.P99MS <= r.MaxMS && r.MaxMS <= ms+1) {
		return errors.New("Неполные или противоречивые данные о времени кадров.")
	}
	if r.Hitches < 0 || r.Hitches > r.Samples {
		return errors.New("Неверное число кадров длительностью от 33,4 мс.")
	}
	// KJK console/vitals.rs sorts the retained timings and rounds the
	// zero-based percentile index in f32. Only the final Hitches qualify.
	for _, p := range [...]struct {
		q  float32
		ms float64
	}{{0.50, r.P50MS}, {0.95, r.P95MS}, {0.99, r.P99MS}, {1, r.MaxMS}} {
		index := int(math.Round(float64(float32(r.Samples-1) * p.q)))
		if (index >= r.Samples-r.Hitches) != (p.ms >= 33.4) {
			return errors.New("Число кадров от 33,4 мс расходится со временем кадров.")
		}
	}
	return nil
}
