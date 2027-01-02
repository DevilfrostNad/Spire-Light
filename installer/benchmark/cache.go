package benchmark

import (
	"errors"
	"fmt"
	"os"
)

// Cache shares KJK's imported data only within one sequential comparison.
// Settings, per-run logs, saves and mod profiles always remain separate.
type Cache struct{ dir string }

func WithCache(run func(Cache) error) (err error) {
	dir, e := os.MkdirTemp("", "Spire-Comparison-")
	if e != nil {
		return fmt.Errorf("Не удалось создать кэш для сравнения. %w", e)
	}
	defer func() {
		if e := os.RemoveAll(dir); e != nil {
			err = errors.Join(err, fmt.Errorf("Не удалось удалить временный кэш сравнения. %w", e))
		}
	}()
	return run(Cache{dir})
}
