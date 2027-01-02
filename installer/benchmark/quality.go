package benchmark

import (
	"errors"
	"fmt"
	"math"
)

func checkTargetFPS(fps int) error {
	switch fps {
	case 30, 40, 60, 90, 120:
		return nil
	default:
		return errors.New("Выберите цель 30, 40, 60, 90 или 120 FPS.")
	}
}

// Recommend60 keeps the original 60 FPS target.
func Recommend60(results [3]Result) (int, error) {
	return RecommendFPS(results, 60)
}

// RecommendFPS compares Lite, Balanced and High, in that order. It returns
// the highest qualifying index, or -1 if no preset meets the frame budgets.
// The caller must keep the same AA tier: Result records FSR activation only.
func RecommendFPS(results [3]Result, fps int) (int, error) {
	if err := checkTargetFPS(fps); err != nil {
		return -1, err
	}
	first := results[0]
	best := -1
	for i, r := range results {
		pass, err := r.MeetsFPS(fps)
		if err == nil {
			switch {
			case r.Scene != first.Scene:
				err = errors.New("Сравните все три пресета в одной сцене.")
			case r.Size != first.Size:
				err = errors.New("Для сравнения нужно одинаковое разрешение во всех трёх замерах.")
			case r.FSRRequested != first.FSRRequested || r.FSRReady != first.FSRReady:
				err = errors.New("Режим FSR должен совпадать во всех трёх замерах.")
			}
		}
		if err != nil {
			return -1, fmt.Errorf("Замер %d из 3. %w", i+1, err)
		}
		if pass {
			best = i
		}
	}
	return best, nil
}

func validSize(size string) bool {
	var width, height int
	_, err := fmt.Sscanf(size, "%dx%d", &width, &height)
	return err == nil && width >= 16 && width <= 8192 && height >= 16 && height <= 8192 &&
		size == fmt.Sprintf("%dx%d", width, height)
}

// Meets60 keeps the original 60 FPS target.
func (r Result) Meets60() (bool, error) {
	return r.MeetsFPS(60)
}

// MeetsFPS checks one measurement. A valid but slow run returns false, nil.
func (r Result) MeetsFPS(fps int) (bool, error) {
	if err := checkTargetFPS(fps); err != nil {
		return false, err
	}
	switch {
	case r.Scene == Smoke || r.Scene.Name() == "":
		return false, errors.New("Для подбора графики выберите сцену теста FPS.")
	case !validSize(r.Size):
		return false, errors.New("Не удалось определить разрешение теста FPS.")
	case r.measurementIssue != "":
		return false, errors.New(r.measurementIssue)
	case !validSize(r.measuredSize):
		return false, errors.New("KJK не подтвердил размер кадра в начале и конце замера.")
	case r.measuredSize != r.Size:
		return false, fmt.Errorf("В начале и конце замера размер кадра %s. Задано %s.", r.measuredSize, r.Size)
	case r.FSRRequested != r.FSRReady:
		return false, errors.New("Режим FSR в отчёте KJK не соответствует выбранному.")
	}
	if err := r.checkTimings(); err != nil {
		return false, err
	}
	target := float64(fps)
	return r.FPS >= target && r.P95MS <= 1000/target && r.P99MS <= 2000/target, nil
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
