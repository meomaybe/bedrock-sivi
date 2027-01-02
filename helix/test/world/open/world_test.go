package open_test

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/helix-bedrock/helix/actor/player"
	"github.com/helix-bedrock/helix/block/circuit"
	"github.com/helix-bedrock/helix/game/gamerule"
	"github.com/helix-bedrock/helix/game/scoreboard"
	"github.com/helix-bedrock/helix/internal/inside"
	"github.com/helix-bedrock/helix/internal/regtest"
	"github.com/helix-bedrock/helix/world"
	"github.com/helix-bedrock/helix/world/level"
	"github.com/helix-bedrock/helix/world/open"
	"github.com/helix-bedrock/world/dbkey"
	"github.com/helix-bedrock/world/hx"
	"github.com/helix-bedrock/world/mcdb"
	"github.com/helix-bedrock/world/mcdb/leveldat"
)

// opened makes a world in dir named name, with vanilla's blocks and no players, and opens it.
func opened(t *testing.T, dir, name string, achievements bool) *open.World {
	t.Helper()
	w := open.New(open.Config{
		Log: slog.New(slog.DiscardHandler), Registry: regtest.Vanilla(t), Host: func() *player.Host { return nil },
		OnPanic:  func(v any, stack []byte) { t.Errorf("panic: %v\n%s", v, stack) },
		Redstone: circuit.NewSettings(circuit.DefaultConfig()), WorldsDir: dir, LevelName: name,
		TickDistance: world.DefaultConfig().SimulationDistance, EntityViewRadius2: world.DefaultConfig().EntityViewRadius2,
		Achievements: achievements, AllowCheats: true,
	})
	if err := w.Open(); err != nil {
		t.Fatal(err)
	}
	return w
}

// TestNewWorld checks that a new world is made in WorldsDir/LevelName with
// LevelName as its name, and saved when the server closes it.
func TestNewWorld(t *testing.T) {
	dir := t.TempDir()
	w := opened(t, dir, "Test level", false)
	if w.Level.Name != "Test level" {
		t.Fatalf("name %q, want %q", w.Level.Name, "Test level")
	}
	if !w.Level.Rules.InvisibleArmor {
		t.Error("new world starts with invisible armor off")
	}
	if _, ok, err := w.PlayerSaves.LoadPlayer(mcdb.PlayerIDs{MsaID: "a", SelfSignedID: "b"}); ok || err != nil {
		t.Fatalf("LoadPlayer of an unknown player: %v %v", ok, err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"level.dat", "levelname.txt", "world.hx"} {
		if _, err := os.Stat(filepath.Join(dir, "Test level", f)); err != nil {
			t.Error(err)
		}
	}
	// The rule new worlds start with is saved, not only set on the first open.
	w = opened(t, dir, "Test level", false)
	if !w.Level.Rules.InvisibleArmor {
		t.Error("reopened world lost invisible armor rule")
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
}

// TestWorldAchievements checks which worlds give achievements: one that never had cheats on and is
// not creative. A world last saved with cheats loses them for good, and with the setting off
// nothing in the world changes.
func TestWorldAchievements(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		// name says what the start checks.
		name string
		// level is the world's folder; one named again was opened before.
		level string
		// setting is the achievements setting.
		setting bool
		// change edits the opened level.dat before it is saved.
		change func(*leveldat.Data)
		// want is whether the world gives achievements, lost whether level.dat says it never will.
		want, lost bool
	}{
		{name: "new", level: "a", setting: true, want: true},
		{name: "again, then cheats on", level: "a", setting: true, want: true, change: func(d *leveldat.Data) { d.CommandsEnabled = true }},
		{name: "after cheats", level: "a", setting: true, lost: true, change: func(d *leveldat.Data) { d.CommandsEnabled = false }},
		{name: "cheats off again", level: "a", setting: true, lost: true},
		{name: "setting off", level: "b", lost: true},
		{name: "turned on later", level: "b", setting: true, lost: true},
	} {
		w := opened(t, dir, c.level, c.setting)
		d := w.Inside(inside.Open()).LevelDat()
		if w.Level.Achievements != c.want || d.HasBeenLoadedInCreative != c.lost || w.Level.NoCheats != c.want {
			t.Errorf("%s: achievements %v, lost %v, no cheats %v", c.name, w.Level.Achievements, d.HasBeenLoadedInCreative, w.Level.NoCheats)
		}
		// The run plays in the game mode level.dat keeps; a world that gives achievements is never
		// creative, a new one not even on its first start.
		if w.Level.GameMode != d.GameType || c.want && d.GameType == level.GameTypeCreative {
			t.Errorf("%s: game mode %d, level.dat %d", c.name, w.Level.GameMode, d.GameType)
		}
		if c.change != nil {
			c.change(d)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// fullStore is a world store whose disk takes no level keys while full is set.
type fullStore struct {
	mcdb.WorldStore
	full bool
	keys map[string][]byte
}

// StoreLevel keeps a key, or fails while the disk is full.
func (f *fullStore) StoreLevel(key string, value []byte) error {
	if f.full {
		return errors.New("disk full")
	}
	f.keys[key] = value
	return nil
}

// TestLevelKeysSavedAfterFullDisk checks scores and mob event switches the disk refused are
// written by the next save, with nothing changed in between.
func TestLevelKeysSavedAfterFullDisk(t *testing.T) {
	st := &fullStore{full: true, keys: map[string][]byte{}}
	board, err := scoreboard.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	events, err := gamerule.LoadMobEvents(nil)
	if err != nil {
		t.Fatal(err)
	}
	w := &open.World{Store: st, Scoreboard: board, MobEvents: events}
	if err := board.AddObjective("kills", "", "dummy"); err != nil {
		t.Fatal(err)
	}
	events.SetEnabled(false)
	err = w.SaveLevel()
	if err == nil || !strings.Contains(err.Error(), "save scoreboard") || !strings.Contains(err.Error(), "save mob events") {
		t.Fatalf("a full disk was not reported for both keys: %v", err)
	}
	st.full = false
	if err := w.SaveLevel(); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{dbkey.Scoreboard, dbkey.MobEvents} {
		if st.keys[key] == nil {
			t.Errorf("%s was not saved once the disk had room again", key)
		}
	}
}

// experimentIn reports whether lv carries the named experiment, and if so, whether it is
// enabled.
func experimentIn(lv player.Level, name string) (enabled, found bool) {
	for _, e := range lv.Experiments {
		if e.Name == name {
			return e.Enabled, true
		}
	}
	return false, false
}

// savedExperiments reads the experiments compound of the world's level.dat file.
func savedExperiments(t *testing.T, dir string) map[string]any {
	t.Helper()
	ld, err := leveldat.ReadFile(filepath.Join(dir, "level.dat"))
	if err != nil {
		t.Fatal(err)
	}
	var d leveldat.Data
	if err := ld.Unmarshal(&d); err != nil {
		t.Fatal(err)
	}
	return d.Experiments
}

// setWorldExperiments replaces the experiments compound stored in an existing world, as a
// world saved before Helix enabled Off-hand Parity automatically would hold it. It writes a
// fresh level.dat record, because a save merges into the stored compound and would keep
// keys left out of experiments.
func setWorldExperiments(t *testing.T, dir string, experiments map[string]any) {
	t.Helper()
	w, err := hx.Open(dir, hx.Config{Blocks: regtest.Vanilla(t).Blocks})
	if err != nil {
		t.Fatal(err)
	}
	ld, err := w.LevelDat()
	if err != nil {
		t.Fatal(err)
	}
	var d leveldat.Data
	if err := ld.Unmarshal(&d); err != nil {
		t.Fatal(err)
	}
	d.Experiments = experiments
	fresh := &leveldat.LevelDat{}
	if err := fresh.Marshal(d); err != nil {
		t.Fatal(err)
	}
	r := w.NewRound()
	if err := r.PutLevelDat(fresh); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Commit(r); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
}

// checkOffhandExperiments checks the live level, the session fields StartGame and
// ResourcePackStack read, and the level.dat file all have Off-hand Parity on, with the
// sentinel keys BDS writes for a world with a toggled experiment.
func checkOffhandExperiments(t *testing.T, lv player.Level, dir string) {
	t.Helper()
	if enabled, found := experimentIn(lv, player.ExperimentOffhandParity); !found || !enabled {
		t.Errorf("Off-hand Parity is %v (found %v) in the level, want enabled", enabled, found)
	}
	if !lv.ExperimentsPreviouslyToggled {
		t.Error("the level does not report experiments previously toggled")
	}
	saved := savedExperiments(t, dir)
	for _, name := range []string{
		player.ExperimentOffhandParity,
		"experiments_ever_used",
		"saved_with_toggled_experiments",
	} {
		if v, ok := saved[name].(uint8); !ok || v != 1 {
			t.Errorf("level.dat experiments[%q] = %#v, want uint8(1)", name, saved[name])
		}
	}
}

// TestOffhandParityNewWorld checks that a new world gets Off-hand Parity on, both in the
// live level and persisted in level.dat, and keeps it when opened again.
func TestOffhandParityNewWorld(t *testing.T) {
	dir := t.TempDir()
	w := opened(t, dir, "NewWorld", false)
	worldDir := filepath.Join(dir, "NewWorld")
	checkOffhandExperiments(t, w.Level, worldDir)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	w = opened(t, dir, "NewWorld", false)
	checkOffhandExperiments(t, w.Level, worldDir)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
}

// TestOffhandParityExistingWorld checks that an existing world without the experiment gets
// it on open, along with the sentinel keys, that an experiment explicitly saved off is
// turned on, and that every other experiment is kept exactly as it was. Opening and
// closing again changes nothing.
func TestOffhandParityExistingWorld(t *testing.T) {
	dir := t.TempDir()
	const name = "Existing"
	worldDir := filepath.Join(dir, name)
	w := opened(t, dir, name, false)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	original := map[string]any{
		"gametest":                uint8(1),
		"nether_spawning_balance": uint8(1),
		"some_disabled":           uint8(0),
		"offhand_parity":          uint8(0),
	}
	setWorldExperiments(t, worldDir, original)
	if got := savedExperiments(t, worldDir); !reflect.DeepEqual(got, original) {
		t.Fatalf("world set up with experiments %#v, want %#v", got, original)
	}

	w = opened(t, dir, name, false)
	checkOffhandExperiments(t, w.Level, worldDir)
	for _, c := range []struct {
		name    string
		enabled bool
	}{
		{"gametest", true},
		{"nether_spawning_balance", true},
		{"some_disabled", false},
	} {
		if enabled, found := experimentIn(w.Level, c.name); !found || enabled != c.enabled {
			t.Errorf("experiment %q: enabled %v, found %v; want enabled %v, found true", c.name, enabled, found, c.enabled)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"gametest":                       uint8(1),
		"nether_spawning_balance":        uint8(1),
		"some_disabled":                  uint8(0),
		"offhand_parity":                 uint8(1),
		"experiments_ever_used":          uint8(1),
		"saved_with_toggled_experiments": uint8(1),
	}
	if got := savedExperiments(t, worldDir); !reflect.DeepEqual(got, want) {
		t.Errorf("experiments after open on disk: %#v, want %#v", got, want)
	}
	// Reopening an already-enabled world keeps the same experiments and does not duplicate
	// or drop any key.
	w = opened(t, dir, name, false)
	checkOffhandExperiments(t, w.Level, worldDir)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if got := savedExperiments(t, worldDir); !reflect.DeepEqual(got, want) {
		t.Errorf("experiments after reopening on disk: %#v, want %#v", got, want)
	}
}

// TestPausedClockStaysPaused checks that a world keeps whether its clock is paused.
func TestPausedClockStaysPaused(t *testing.T) {
	dir := t.TempDir()
	for _, paused := range []bool{true, false} {
		w := opened(t, dir, "Clock", false)
		w.Clock.Set(3000)
		w.Clock.SetPaused(paused)
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		w = opened(t, dir, "Clock", false)
		if w.Clock.Paused() != paused || w.Clock.Time() < 3000 || paused && w.Clock.Time() != 3000 {
			t.Errorf("opened again: paused %v at %d, want paused %v from 3000", w.Clock.Paused(), w.Clock.Time(), paused)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
