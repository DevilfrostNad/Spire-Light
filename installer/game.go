package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"spirelight/discover"
)

type options struct {
	K1, K2, Preset     string
	Geometry, Shortcut bool
	Inputs             map[string]string `json:"-"`
	RetainSettings     bool              `json:"-"`
	KeepModels         bool              `json:"-"`
}

type installation struct {
	options
	Product, Version, PlayerSHA, ShortcutSHA string
	Enhanced, Models                         bool
	Files                                    map[string]string
	mergeTransparency, guardTransparency     bool
	edges                                    discover.EdgeFilters
	motion                                   discover.Motion
	portraits                                bool // resolved for this run, never part of install.json
	detail                                   modelDetail
}

const profilePath = "User/profiles/spire-light.toml"
const configPath = "User/settings.json"
const recordPath = "App/install.json"
const playerPath = "App/Engine/kjk.exe"
const launcherPath = "App/Spire Light.exe"
const linkName = "Spire Light"

func (i installation) layers() []string {
	quality := "full"
	if i.Preset == "lite" {
		quality = "lite"
	}
	mods := []string{"spire-light-" + quality, "spire-light-dantooine-haze"}
	if i.Models {
		mods = append(mods, "spire-light-characters")
	}
	return mods
}

func (i installation) profile() string {
	var s strings.Builder
	s.WriteString(`schema_version = 1
name = "Spire Light"
game = "k1"
[[layers]]
kind = "install"
name = "install"
[[layers]]
kind = "override"
name = "override"
enabled = false
[[layers]]
kind = "workshop"
name = "workshop"
enabled = false
`)
	for _, name := range i.layers() {
		fmt.Fprintf(&s, `[[layers]]
kind = "mod_folder"
name = "%s"
path = "../../App/Mods/%s"
enabled = true
`, name, name)
	}
	return s.String()
}

func (i installation) settings(old []byte) ([]byte, error) {
	values := map[string]string{}
	if len(old) > 0 {
		if err := json.Unmarshal(old, &values); err != nil || values == nil {
			return nil, fmt.Errorf("Файл настроек Spire Light повреждён. Предыдущие настройки сохранены.")
		}
	}
	for k, v := range discover.Settings(i.Preset) {
		if _, exists := values[k]; !i.RetainSettings || !exists {
			values[k] = v
		}
	}
	if values["game.combat_mode"] == "" {
		values["game.combat_mode"] = classic
	}
	values["mods.profile.k1"] = "spire-light"
	values["install.k1"] = i.K1
	values["install.tsl"] = i.K2
	return json.MarshalIndent(values, "", "  ")
}

// Only the new process sees these variables. KJK_STORE stays at KJK's
// standard cache location so compatible lightmaps can be shared.
func (i installation) environment(root string) []string {
	var vars []string
	for _, s := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(s), "KJK_") {
			vars = append(vars, s)
		}
	}
	geometry, grass := "off", "full"
	materials := "off"
	if i.Enhanced && i.portraits {
		materials = "on"
	}
	detail := "off"
	if i.Enhanced {
		detail = i.detail.flag()
	}
	if i.Geometry && i.Enhanced && !i.detail.People {
		geometry = "on"
	}
	if i.Preset == "lite" {
		grass = "lite"
	}
	return append(i.edges.Environment(i.motion.Environment(vars)),
		"KJK_HOME="+filepath.Join(root, "User"),
		"KJK_SETTINGS="+filepath.Join(root, configPath),
		"KJK_SAVES="+filepath.Join(root, "User", "saves"),
		"KJK_KOTOR1="+i.K1, "KJK_KOTOR2="+i.K2,
		"KJK_SPIRE_MODELS="+geometry, "KJK_SPIRE_GRASS="+grass, "KJK_SPIRE_PORTRAITS="+materials,
		"KJK_SPIRE_DETAIL="+detail, discover.BlendEnv(i.mergeTransparency), discover.GuardEnv(i.mergeTransparency, i.guardTransparency))
}

func (i installation) command(ctx context.Context, root string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, filepath.Join(root, playerPath), args...)
	cmd.Dir = filepath.Join(root, "User")
	cmd.Env = i.environment(root)
	hideConsole(cmd)
	return cmd
}

var missingRuntime = errors.New("KJK не запустился. Windows не нашла VCRUNTIME140.dll. Установите пакет Microsoft Visual C++ для x64 и повторите установку.")

// Run on a worker. Windows may retain the image lock after Output has
// reaped our CLI process. A subsequent store still checks the live lock.
func playerOutput(cmd *exec.Cmd) ([]byte, error) {
	data, err := cmd.Output()
	if cmd.ProcessState != nil {
		waitForPlayerRelease(cmd.Path, running, time.Sleep)
	}
	return data, err
}

func (s session) afterPlayer() {
	waitForPlayerRelease(filepath.Join(s.root, playerPath), running, time.Sleep)
}

// This is only a grace period. A later launch still has to pass ready().
func waitForPlayerRelease(exe string, locked func(string) bool, sleep func(time.Duration)) {
	for _, ms := range [...]int{25, 50, 100, 200, 400, 600, 800, 1000} {
		if !locked(exe) {
			return
		}
		sleep(time.Duration(ms) * time.Millisecond)
	}
}

func validateProfile(root string, i installation) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	var reply struct {
		Status, Game string
		Layers       int
	}
	cmd := i.command(ctx, root, "profile", "check", filepath.Join(root, profilePath), "--json")
	// Do not touch the live cache while inspecting an uncommitted install.
	cmd.Env = append(cmd.Env, "KJK_STORE="+filepath.Join(root, "test-cache"))
	data, err := playerOutput(cmd)
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			if runtimeUnavailable(uint32(exit.ExitCode()), os.Getenv("SystemRoot")) {
				return missingRuntime
			}
			data = append(data, exit.Stderr...)
		}
		return fmt.Errorf("KJK не подтвердил профиль. %v. %.480s", err, bytes.TrimSpace(data))
	}
	if err = json.Unmarshal(data, &reply); err != nil || reply.Status != "ok" || reply.Game != "k1" || reply.Layers != len(i.layers())+3 {
		return fmt.Errorf("KJK вернул неожиданный состав профиля. %.360s", data)
	}
	// A paused layer may still count towards the parsed layer count. Check
	// the active profile as KJK will see it after restarting from first setup.
	cmd = i.command(ctx, root, "mod", "list", "--game", "k1", "--json")
	cmd.Env = append(cmd.Env, "KJK_STORE="+filepath.Join(root, "test-cache"))
	data, err = playerOutput(cmd)
	if err != nil {
		return fmt.Errorf("KJK не смог открыть активный профиль. %w", err)
	}
	var active struct {
		OK            bool
		Profile, Game string
		Mods          []struct {
			Name, Paused string
			Enabled      bool
		}
	}
	if json.Unmarshal(data, &active) != nil || !active.OK || active.Game != "k1" || active.Profile != "spire-light" {
		return fmt.Errorf("KJK не подтвердил активацию профиля. %.360s", data)
	}
	for _, want := range i.layers() {
		found := false
		for _, row := range active.Mods {
			if row.Name == want && row.Enabled && row.Paused == "" {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("KJK не подключил пакет %s.", want)
		}
	}
	return nil
}

func trusted(root string, i installation) error {
	if err := plain(root, playerPath); err != nil {
		return err
	}
	hash, err := fileDigest(filepath.Join(root, playerPath))
	if err != nil || hash != i.PlayerSHA {
		return fmt.Errorf("Файлы движка изменились. Запустите установщик заново.")
	}
	return nil
}
