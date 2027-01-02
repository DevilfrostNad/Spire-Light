// Package mods owns the launcher's optional K1 data packs. Their content,
// order and on/off state live outside the installer's protected files.
package mods

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type Entry struct {
	ID, Name, Version string
	Enabled           bool
}

type installed struct {
	Entry
	Digest  string
	Managed bool `json:",omitempty"`
}

type catalog struct {
	Schema int
	Items  []installed
}

const indexName = ".spire-addons.json"
const maxMods = 256

// The launcher already excludes concurrent processes. Protect overlapping UI
// read/worker operations as well, including temporary directories and rollback.
var mu sync.Mutex

func library(root string, create bool) (string, error) {
	if !filepath.IsAbs(root) {
		return "", errors.New("Укажите полный путь к установке Spire Light.")
	}
	dir := filepath.Clean(root)
	for _, child := range []string{"", "User", "Addons"} {
		dir = filepath.Join(dir, child)
		st, err := os.Lstat(dir)
		if os.IsNotExist(err) && child != "" {
			if !create {
				return "", nil
			}
			if err = os.Mkdir(dir, 0755); err != nil {
				return "", err
			}
			st, err = os.Lstat(dir)
		}
		if err != nil {
			return "", err
		}
		if !st.IsDir() || linked(st) {
			return "", fmt.Errorf("Для модов нужна обычная папка без ссылок. %s", dir)
		}
	}
	return dir, nil
}

func load(dir string) (catalog, error) {
	state := catalog{Schema: 1}
	if dir == "" {
		return state, nil
	}
	path := filepath.Join(dir, indexName)
	st, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	invalid := fmt.Errorf("Повреждён список модов %s. Файлы оставлены без изменений.", path)
	if !st.Mode().IsRegular() || linked(st) || st.Size() > 2<<20 {
		return state, invalid
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return state, err
	}
	state = catalog{}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if !json.Valid(raw) || decoder.Decode(&state) != nil || state.Schema != 1 || len(state.Items) > maxMods {
		return state, invalid
	}
	seen := map[string]bool{}
	for _, item := range state.Items {
		if _, err := hex.DecodeString(item.Digest); err != nil || len(item.Digest) != 64 || !validEntry(item.Entry) || seen[item.ID] {
			return state, invalid
		}
		seen[item.ID] = true
	}
	return state, nil
}

func (c catalog) save(dir string) error {
	return writeList(dir, indexName, c)
}

func writeList(dir, name string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".spire-list-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}

func (c catalog) find(id string) int {
	for n, item := range c.Items {
		if item.ID == id {
			return n
		}
	}
	return -1
}

// List returns display metadata in load order, without hashing large assets.
func List(root string) ([]Entry, error) {
	mu.Lock()
	defer mu.Unlock()
	dir, err := library(root, false)
	if err != nil {
		return nil, err
	}
	c, err := load(dir)
	if err != nil {
		return nil, err
	}
	rows := make([]Entry, len(c.Items))
	for n, row := range c.Items {
		rows[n] = row.Entry
	}
	return rows, nil
}

// Import accepts one folder or ZIP. The selected original is never changed.
func Import(root, source string) (Entry, error) {
	return importPack(root, source, nil)
}

func importPack(root, source string, nx *nexusImport) (Entry, error) {
	mu.Lock()
	defer mu.Unlock()
	dir, err := library(root, true)
	if err != nil {
		return Entry{}, err
	}
	c, err := load(dir)
	if err != nil {
		return Entry{}, err
	}
	if len(c.Items) >= maxMods {
		return Entry{}, fmt.Errorf("Достигнут предел в %d модов.", maxMods)
	}
	if nx != nil && c.find(nx.ID()) >= 0 {
		return Entry{}, fmt.Errorf("Мод %s уже в списке. Перед заменой удалите его через лаунчер.", nx.Name)
	}
	staging, err := os.MkdirTemp(dir, ".spire-import-")
	if err != nil {
		return Entry{}, err
	}
	defer os.RemoveAll(staging)
	item, err := packWith(source, staging, nx)
	if err != nil {
		return Entry{}, err
	}
	target := filepath.Join(dir, item.ID)
	if c.find(item.ID) >= 0 {
		return Entry{}, fmt.Errorf("Мод %s уже в списке. Перед заменой удалите его через лаунчер.", item.ID)
	}
	if _, err = os.Lstat(target); err == nil {
		return Entry{}, fmt.Errorf("Папка %s уже существует. Она сохранена.", target)
	} else if !os.IsNotExist(err) {
		return Entry{}, err
	}
	if err = checkNexusConflicts(dir, staging, c, item.ID); err != nil {
		return Entry{}, err
	}
	if nx != nil && nx.ctx.Err() != nil {
		return Entry{}, nx.ctx.Err()
	}
	if err = os.Rename(staging, target); err != nil {
		return Entry{}, err
	}
	c.Items = append(c.Items, item)
	if err = c.save(dir); err != nil {
		return Entry{}, errors.Join(err, os.Rename(target, staging))
	}
	return item.Entry, nil
}

func lookup(root, id string) (string, catalog, int, error) {
	dir, err := library(root, false)
	if err != nil {
		return "", catalog{}, -1, err
	}
	c, err := load(dir)
	if err != nil {
		return "", catalog{}, -1, err
	}
	n := c.find(id)
	if n < 0 {
		return "", catalog{}, -1, errors.New("Выберите мод из списка.")
	}
	return dir, c, n, nil
}

func verify(dir string, item installed) error {
	path := filepath.Join(dir, item.ID)
	current, err := pack(path, "")
	if err != nil {
		return fmt.Errorf("Проверьте или отключите %s. %w", item.ID, err)
	}
	current.Enabled = item.Enabled
	current.Managed = item.Managed
	if current != item {
		return fmt.Errorf("Файлы мода %s изменились. Отключите мод и проверьте его папку.", item.ID)
	}
	return nil
}

func SetEnabled(root, id string, enabled bool) error {
	mu.Lock()
	defer mu.Unlock()
	dir, c, n, err := lookup(root, id)
	if err != nil {
		return err
	}
	if enabled {
		if err = verify(dir, c.Items[n]); err != nil {
			return err
		}
		if err = checkNexusConflicts(dir, filepath.Join(dir, id), c, id); err != nil {
			return err
		}
	}
	c.Items[n].Enabled = enabled
	return c.save(dir)
}

// Move exchanges neighbouring layers. Later layers have priority in KJK.
func Move(root, id string, delta int) error {
	mu.Lock()
	defer mu.Unlock()
	dir, c, n, err := lookup(root, id)
	if err != nil {
		return err
	}
	if (delta != -1 && delta != 1) || n+delta < 0 || n+delta >= len(c.Items) {
		return errors.New("Мод уже находится на границе списка.")
	}
	c.Items[n], c.Items[n+delta] = c.Items[n+delta], c.Items[n]
	return c.save(dir)
}

// Remove deletes only an unchanged local copy. Missing folders can be
// forgotten. Unexpected content, including links, must not be deleted.
func Remove(root, id string) error {
	mu.Lock()
	defer mu.Unlock()
	dir, c, n, err := lookup(root, id)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, id)
	item := c.Items[n]
	c.Items = append(c.Items[:n], c.Items[n+1:]...)
	if _, err = os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return c.save(dir)
	} else if err != nil {
		return err
	}
	if err = verify(dir, item); err != nil {
		return err
	}
	hold, err := os.MkdirTemp(dir, ".spire-remove-")
	if err != nil {
		return err
	}
	defer os.Remove(hold)
	saved := filepath.Join(hold, id)
	if err = os.Rename(path, saved); err != nil {
		return err
	}
	if err = c.save(dir); err != nil {
		return errors.Join(err, os.Rename(saved, path))
	}
	return os.RemoveAll(saved)
}

// Layers appends to a runtime profile under User/profiles. Use only a
// validated ASCII identifier for both TOML strings. Titles are display-only.
func Layers(root string) (string, error) { return LayersFor(root, true) }
func (item installed) active(full bool) bool {
	return item.Enabled && (full || !item.Managed || item.ID != "sl-panels")
}

func LayersFor(root string, full bool) (string, error) {
	return LayersWithStockHead(root, full, true)
}

func LayersWithStockHead(root string, full, allowStock bool) (string, error) {
	return LayersWithStockMaterials(root, full, allowStock, true)
}

func LayersWithStockMaterials(root string, full, allowHead, allowUniform bool) (string, error) {
	return LayersWithStockArmor(root, full, allowHead, allowUniform, true)
}

func LayersWithStockArmor(root string, full, allowHead, allowUniform, allowArmor bool) (string, error) {
	allowed := allStockOptions()
	allowed.Head, allowed.Uniform, allowed.Armor = allowHead, allowUniform, allowArmor
	return LayersWithStock(root, full, allowed)
}

func allStockOptions() StockOptions {
	return StockOptions{
		Head: true, Trask: true, Uniform: true, Armor: true,
		WarDroid: true, Hawk: true, Suit: true, Rifle: true, Forge: true,
		PFHC01: true, PMHB05: true, PFHA01: true,
	}
}

// LayersWithStock leaves the stored order and enabled flags untouched.
// Check replacements only for stock layers that would actually load.
func LayersWithStock(root string, full bool, allowed StockOptions) (string, error) {
	return LayersWithPacks(root, full, allowed, nil)
}

// LayersWithPacks also checks active launcher packs in the same order as
// OverlapReportWithStock. The caller checks their paths for reparse points.
func LayersWithPacks(root string, full bool, allowed StockOptions, builtins []Pack) (string, error) {
	mu.Lock()
	defer mu.Unlock()
	dir, err := library(root, false)
	if err != nil {
		return "", err
	}
	c, err := load(dir)
	if err != nil {
		return "", err
	}
	if c, _, err = c.resolveQuanon(dir, full); err != nil {
		return "", err
	}
	pauseProtocol, _, err := c.protocolOverlap(root, dir, full, builtins)
	if err != nil {
		return "", err
	}
	stock, err := c.stockAvailable(dir, full, c.selectedStock(full, allowed))
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, item := range c.Items {
		if !item.active(full) || !stock.allows(item.ID) || (pauseProtocol && item.ID == protocolID) {
			continue
		}
		if err = verify(dir, item); err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "\n[[layers]]\nkind = \"mod_folder\"\nname = \"%s\"\npath = \"../Addons/%s\"\nenabled = true\n", item.ID, item.ID)
	}
	return b.String(), nil
}

// The report and the runtime start with the same eligible, installed packs.
func (c catalog) selectedStock(full bool, allowed StockOptions) StockOptions {
	active := func(id string) bool {
		n := c.find(id)
		return n >= 0 && c.Items[n].active(full)
	}
	return StockOptions{
		Head:     allowed.Head && active(CarthHairID),
		Trask:    allowed.Trask && active(TraskHairID),
		Uniform:  allowed.Uniform && active(RepublicTrimID),
		Armor:    allowed.Armor && active(SithPlateID),
		WarDroid: allowed.WarDroid && active(WarDroidID),
		Hawk:     allowed.Hawk && active(HawkID),
		Suit:     allowed.Suit && active(BastilaSuitID),
		Rifle:    allowed.Rifle && active(BlasterRifleID),
		PFHC01:   allowed.PFHC01 && active(PFHC01ID),
		PMHB05:   allowed.PMHB05 && active(PMHB05ID),
		PFHA01:   allowed.PFHA01 && active(PFHA01ID),
		Forge:    allowed.Forge && active(ForgeID),
	}
}
