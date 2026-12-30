// Package lighting installs KOTOR I's optional lightmaps in KJK's own store.
// The caller selects the game directories, working directory and environment
// through Command and separately controls display.lighting in its settings.
package lighting

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync/atomic"
	"time"
)

// Command builds a new, unstarted KJK command in the same environment as Play.
type Command func(context.Context, ...string) *exec.Cmd

// State describes KOTOR I only. Areas counts areas in the package. Matching
// (fully usable) and Partial are available only after Install or Import.
type State struct {
	Installed, Broken        bool
	Archive, Path            string
	Areas, Matching, Partial int
}

var (
	ErrNoMatch = errors.New("Ни одна локация KOTOR I не совпала с пакетом освещения. Проверьте файлы игры и замены моделей локаций.")
	errFormat  = errors.New("KJK вернул неожиданный ответ о пакете освещения.")
	errBusy    = errors.New("Дождитесь завершения операции с освещением.")
	busy       atomic.Bool
)

type game struct {
	Game, Status, Archive, Path, Kind string
	Areas                             int
}

type check struct {
	Game, Status, Kind string
	Areas, Matching    int
	Partial            []json.RawMessage
}

type reply struct {
	Games    []game
	Check    *check
	Progress *struct {
		Step        string
		Done, Total int
	}
}

func (r reply) k1() (game, error) {
	for _, g := range r.Games {
		if g.Game == "k1" {
			return g, nil
		}
	}
	return game{}, errFormat
}

func failure(kind string) error {
	switch kind {
	case "files_differ":
		return ErrNoMatch
	case "game_not_found", "game_unreadable":
		return errors.New("Не удалось прочитать KOTOR I. Проверьте путь и целостность игры.")
	case "disk_full":
		return errors.New("Освободите место на диске с кэшем KJK.")
	case "in_use":
		return errors.New("Закройте KJK и повторите попытку.")
	case "no_store", "store_not_writable":
		return errors.New("Проверьте доступ на запись в кэш KJK.")
	case "bake_format":
		return errors.New("Пакет освещения несовместим с этой версией KJK.")
	case "list_invalid", "wrong_game", "list_unreadable", "zip_mismatch", "zip_unreadable", "zip_damaged":
		return errors.New("KJK отклонил файлы пакета освещения. Скачайте пакет заново.")
	}
	return errors.New("KJK не смог обработать пакет освещения.")
}

// KJK prints one JSON object per line, ending with one result. Preserve the
// structured refusal even when the process exits unsuccessfully.
func run(ctx context.Context, command Command, report func(int, string), args ...string) (reply, error) {
	var result reply
	if err := ctx.Err(); err != nil {
		return result, err
	}
	cmd := command(ctx, append(append([]string{"lighting"}, args...), "--json")...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return result, err
	}
	if err = cmd.Start(); err != nil {
		return result, fmt.Errorf("Не удалось запустить KJK. %w", err)
	}
	lines := bufio.NewScanner(out)
	lines.Buffer(make([]byte, 64<<10), 8<<20)
	last := -1
	for lines.Scan() {
		var r reply
		if json.Unmarshal(lines.Bytes(), &r) != nil {
			continue
		}
		if p := r.Progress; p != nil {
			if p.Total <= 0 || p.Done < 0 || p.Done > p.Total || p.Total > 1_000_000 {
				continue
			}
			var pct int
			var label string
			switch {
			case p.Step == "check" && args[0] == "check":
				pct, label = 5+19*p.Done/p.Total, "Проверка локаций"
			case p.Step == "unpack" && args[0] == "install":
				pct, label = 86+13*p.Done/p.Total, "Распаковка освещения"
			default:
				continue
			}
			if report != nil && pct > last {
				last = pct
				report(pct, fmt.Sprintf("%s · %d из %d", label, p.Done, p.Total))
			}
		} else if r.Games != nil || r.Check != nil {
			result = r
		}
	}
	if lines.Err() != nil {
		_, _ = io.Copy(io.Discard, out)
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if lines.Err() != nil {
		return result, errFormat
	}
	for _, g := range result.Games {
		if (g.Game == "k1" || g.Game == "") && (g.Status == "failed" || g.Status == "refused") {
			return result, failure(g.Kind)
		}
	}
	if c := result.Check; c != nil && c.Status == "refused" {
		return result, failure(c.Kind)
	}
	if err != nil {
		return result, fmt.Errorf("Не удалось выполнить kjk lighting %s. %w", args[0], err)
	}
	return result, nil
}

// Status reads only the installed manifests. No network or game scan.
func Status(ctx context.Context, command Command) (State, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	r, err := run(ctx, command, nil, "status")
	if err != nil {
		return State{}, err
	}
	g, err := r.k1()
	if err != nil {
		return State{}, err
	}
	switch g.Status {
	case "missing":
		return State{}, nil
	case "broken":
		return State{Broken: true, Path: g.Path}, nil
	case "installed":
		if g.Archive != "" && g.Areas > 0 {
			return State{Installed: true, Archive: g.Archive, Path: g.Path, Areas: g.Areas}, nil
		}
	}
	return State{}, errFormat
}

// Remove affects all users of the same KJK store. Never call it to disable
// lightmaps in one profile or when uninstalling Spire Light itself.
func Remove(ctx context.Context, command Command) error {
	if !busy.CompareAndSwap(false, true) {
		return errBusy
	}
	defer busy.Store(false)
	if err := ctx.Err(); err != nil {
		return err
	}
	r, err := run(context.WithoutCancel(ctx), command, nil, "remove", "k1")
	if err != nil {
		return err
	}
	g, err := r.k1()
	if err != nil || (g.Status != "removed" && g.Status != "missing") {
		return errFormat
	}
	return nil
}

func (r reply) coverage() (State, error) {
	c := r.Check
	if c == nil || c.Game != "k1" || c.Status != "allowed" || c.Areas <= 0 || c.Matching < 0 || c.Matching > c.Areas || len(c.Partial) > c.Areas-c.Matching {
		return State{}, errFormat
	}
	if c.Matching == 0 && len(c.Partial) == 0 {
		return State{}, ErrNoMatch
	}
	return State{Areas: c.Areas, Matching: c.Matching, Partial: len(c.Partial)}, nil
}
