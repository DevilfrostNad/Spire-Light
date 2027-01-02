package benchmark

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestComparisonStoreLifetime(t *testing.T) {
	for _, stop := range []error{nil, context.Canceled, errors.New("bad trial")} {
		var saved string
		err := WithCache(func(c Cache) error {
			saved = c.dir
			if !plainDir(saved) {
				t.Fatal(saved)
			}
			for range 3 {
				work := t.TempDir()
				env := Config{Cache: c}.environment(work)
				for _, v := range []string{"KJK_STORE=" + saved, "KJK_HOME=" + filepath.Join(work, "home"), "KJK_SAVES=" + filepath.Join(work, "saves"), "KJK_SETTINGS=" + filepath.Join(work, "settings.json")} {
					if !slices.Contains(env, v) {
						t.Fatal(v)
					}
				}
				if !slices.Contains((Config{}).environment(work), "KJK_STORE="+filepath.Join(work, "store")) {
					t.Fatal("unrelated test shared the cache")
				}
			}
			return stop
		})
		if saved == "" || !errors.Is(err, stop) {
			t.Fatal(err)
		}
		if _, err := os.Lstat(saved); !os.IsNotExist(err) {
			t.Fatal("cache retained", err)
		}
	}
}
