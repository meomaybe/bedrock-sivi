package localmods

import (
	"math"
	"strings"
	"sync"
	"testing"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/enchantname"
	"github.com/helix-bedrock/helix-data/itemname"
	"github.com/helix-bedrock/helix/actor/player"
	"github.com/helix-bedrock/helix/internal/playertest"
	"github.com/helix-bedrock/helix/world"
	"github.com/helix-bedrock/protocol/packet"
	"github.com/helix-bedrock/world/cube"
	"github.com/helix-bedrock/world/nbtkey"
)

type coreWorld struct {
	*playertest.World
	v *VeinMiner

	mu       sync.Mutex
	titles   []string
	sounds   []*packet.PlaySound
	schedule []func(*world.Region) bool
}

func newVeinWorld(t *testing.T) *coreWorld {
	t.Helper()
	v := &VeinMiner{}
	w := playertest.OpenFloorWith(t, func(s *player.Setup) {
		if err := v.setupPlayer(s); err != nil {
			t.Fatalf("register block drops: %v", err)
		}
	})
	cw := &coreWorld{World: w, v: v}
	w.Freeze()
	*w.In.Flush = func() {}
	*w.In.Unsent = func(pk packet.Packet) {
		cw.mu.Lock()
		defer cw.mu.Unlock()
		switch p := pk.(type) {
		case *packet.SetTitle:
			if p.ActionType == packet.TitleActionSetActionBar {
				cw.titles = append(cw.titles, p.Text)
			}
		case *packet.PlaySound:
			cw.sounds = append(cw.sounds, p)
		}
	}
	v.regionEvery = func(_ *world.Dimension, _ cube.Pos, fn func(*world.Region) bool) {
		cw.mu.Lock()
		cw.schedule = append(cw.schedule, fn)
		cw.mu.Unlock()
	}
	return cw
}

func (w *coreWorld) sneak(t *testing.T) {
	t.Helper()
	w.Run(func(*world.Region) { w.Player.SetMoving(player.MoveSneaking, true) })
}

func (w *coreWorld) hold(t *testing.T, st player.ItemStack) {
	t.Helper()
	w.Run(func(*world.Region) { w.Player.Inventory().SetItem(w.Player.HeldSlot(), st) })
}

func (w *coreWorld) taken() (titles []string, sounds []*packet.PlaySound) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.titles...), append([]*packet.PlaySound(nil), w.sounds...)
}

func (w *coreWorld) resetPackets() {
	w.mu.Lock()
	w.titles, w.sounds = nil, nil
	w.mu.Unlock()
}

func (w *coreWorld) scheduled() []func(*world.Region) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]func(*world.Region) bool(nil), w.schedule...)
}

type gotItem struct {
	name  string
	count int
	pos   mgl32.Vec3
}

func (w *coreWorld) items(t *testing.T) []gotItem {
	t.Helper()
	var out []gotItem
	w.Run(func(r *world.Region) {
		for _, e := range r.AppendEntities(nil) {
			it, ok := e.Owner().(*player.ItemActor)
			if !ok || e.Removed() {
				continue
			}
			out = append(out, gotItem{name: it.Stack().Name, count: int(it.Stack().Count), pos: e.Position()})
		}
	})
	return out
}

func itemCount(items []gotItem, name string) int {
	n := 0
	for _, it := range items {
		if it.name == name {
			n += it.count
		}
	}
	return n
}

func (w *coreWorld) lastTitle(t *testing.T) string {
	t.Helper()
	titles, _ := w.taken()
	if len(titles) == 0 {
		return ""
	}
	return titles[len(titles)-1]
}

func nearVec(a, b mgl32.Vec3) bool {
	const eps = 0.001
	return math.Abs(float64(a[0]-b[0])) < eps && math.Abs(float64(a[1]-b[1])) < eps && math.Abs(float64(a[2]-b[2])) < eps
}

func blockAt(t *testing.T, w *coreWorld, pos cube.Pos) string {
	t.Helper()
	var name string
	w.Run(func(r *world.Region) {
		b, ok := r.Block(pos, 0)
		if ok {
			name = w.Blocks.Name(b)
		}
	})
	return name
}

// dropAt runs the player's block-drops step for the block at pos and returns
// what vanilla would throw out for it.
func (w *coreWorld) dropAt(t *testing.T, pos cube.Pos) []player.BlockDrop {
	t.Helper()
	var drops []player.BlockDrop
	w.Run(func(r *world.Region) {
		b, ok := r.Block(pos, 0)
		if !ok {
			t.Fatalf("no block at %v", pos)
		}
		drops = w.In.BlockDrops(r, pos, b)
	})
	return drops
}

func TestVeinMinerOreChain(t *testing.T) {
	t.Parallel()
	w := newVeinWorld(t)
	w.sneak(t)
	w.hold(t, player.ItemStack{Name: itemname.DiamondPickaxe, Count: 1})
	origin := cube.Pos{8, 0, 8}
	extras := []cube.Pos{{9, 0, 8}, {9, 1, 8}, {10, 1, 9}, {9, 0, 9}}
	noise := []cube.Pos{{8, 2, 8}, {7, 0, 8}}
	w.Run(func(r *world.Region) {
		w.Set(t, r, origin, blockname.IronOre, nil)
		for _, p := range extras[:3] {
			w.Set(t, r, p, blockname.IronOre, nil)
		}
		w.Set(t, r, extras[3], blockname.DeepslateIronOre, nil)
		w.Set(t, r, noise[0], blockname.Stone, nil)
		w.Set(t, r, noise[1], blockname.GoldOre, nil)
	})
	drops := w.dropAt(t, origin)
	if len(drops) != 1 || drops[0].Stack.Name != itemname.RawIron || drops[0].Stack.Count != 1 {
		t.Errorf("vanilla origin drops = %+v, want one raw iron", drops)
	}
	if got := blockAt(t, w, origin); got != blockname.IronOre {
		t.Errorf("origin block is %q, want it untouched by the listener", got)
	}
	for _, p := range extras {
		if got := blockAt(t, w, p); got != blockname.Air {
			t.Errorf("chained block at %v is %q, want air", p, got)
		}
	}
	for _, p := range noise {
		if got := blockAt(t, w, p); got == blockname.Air {
			t.Errorf("unrelated block at %v was chained", p)
		}
	}
	items := w.items(t)
	if len(items) != 1 || items[0].name != itemname.RawIron || items[0].count != 4 {
		t.Errorf("spawned items = %+v, want one stack of 4 raw iron", items)
	}
	wantPos := mgl32.Vec3{8.5, 0.5, 8.5}
	for _, it := range items {
		if !nearVec(it.pos, wantPos) {
			t.Errorf("drop at %v, want %v", it.pos, wantPos)
		}
	}
	titles, sounds := w.taken()
	if len(titles) != 1 || titles[0] != "\u00a7aVein Miner: 5 blok" {
		t.Errorf("action bar = %q, want [Ã‚Â§aVein Miner: 5 blok]", titles)
	}
	if len(sounds) != 1 || sounds[0].SoundName != "dig.stone" || sounds[0].Volume != 1 || sounds[0].Pitch != 1 {
		t.Errorf("sounds = %+v, want one dig.stone at volume 1 pitch 1", sounds)
	}
	w.Run(func(*world.Region) {
		// Four blocks were chained beyond the origin, each with its Unbreaking
		// roll; the origin's own wear is vanilla's and not part of this event.
		if d := w.Player.Held().Damage(); d != 4 {
			t.Errorf("held damage %d, want 4", d)
		}
		if lvl, prog := w.Player.Level(), w.Player.ExperienceProgress(); lvl != 0 || prog != 0 {
			t.Errorf("iron ore gave experience: level %d progress %v", lvl, prog)
		}
	})
}

func TestVeinMinerRefusals(t *testing.T) {
	t.Parallel()
	type setup struct {
		name     string
		sneaking bool
		mode     int32
		tool     player.ItemStack
	}
	modes := []setup{
		{"not sneaking", false, player.GameModeSurvival, player.ItemStack{Name: itemname.DiamondPickaxe, Count: 1}},
		{"adventure", true, player.GameModeAdventure, player.ItemStack{Name: itemname.DiamondPickaxe, Count: 1}},
		{"spectator", true, player.GameModeSpectator, player.ItemStack{Name: itemname.DiamondPickaxe, Count: 1}},
		{"wooden pickaxe on iron", true, player.GameModeSurvival, player.ItemStack{Name: itemname.WoodenPickaxe, Count: 1}},
		{"axe on ore", true, player.GameModeSurvival, player.ItemStack{Name: itemname.DiamondAxe, Count: 1}},
		{"empty hand", true, player.GameModeSurvival, player.ItemStack{}},
	}
	for _, c := range modes {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := newVeinWorld(t)
			if c.sneaking {
				w.sneak(t)
			}
			*w.In.GameMode = c.mode
			w.hold(t, c.tool)
			origin := cube.Pos{8, 0, 8}
			near := cube.Pos{9, 0, 8}
			w.Run(func(r *world.Region) {
				w.Set(t, r, origin, blockname.IronOre, nil)
				w.Set(t, r, near, blockname.IronOre, nil)
			})
			w.dropAt(t, origin)
			if got := blockAt(t, w, near); got != blockname.IronOre {
				t.Errorf("neighbour is %q, want untouched iron ore", got)
			}
			if titles, sounds := w.taken(); len(titles) != 0 || len(sounds) != 0 {
				t.Errorf("titles %q sounds %+v, want none", titles, sounds)
			}
			if items := w.items(t); len(items) != 0 {
				t.Errorf("items %+v, want none", items)
			}
		})
	}
}

func TestVeinMinerCreative(t *testing.T) {
	t.Parallel()
	w := newVeinWorld(t)
	w.sneak(t)
	*w.In.GameMode = player.GameModeCreative
	w.hold(t, player.ItemStack{Name: itemname.DiamondPickaxe, Count: 1}.WithDamage(10))
	origin := cube.Pos{8, 0, 8}
	extras := []cube.Pos{{9, 0, 8}, {9, 1, 8}, {10, 0, 8}}
	w.Run(func(r *world.Region) {
		w.Set(t, r, origin, blockname.DiamondOre, nil)
		for _, p := range extras {
			w.Set(t, r, p, blockname.DiamondOre, nil)
		}
	})
	w.dropAt(t, origin)
	for _, p := range extras {
		if got := blockAt(t, w, p); got != blockname.Air {
			t.Errorf("creative chain left %q at %v", got, p)
		}
	}
	if items := w.items(t); len(items) != 0 {
		t.Errorf("creative spawned items %+v, want none", items)
	}
	if title := w.lastTitle(t); title != "\u00a7aVein Miner: 4 blok" {
		t.Errorf("action bar = %q, want creative text without XP", title)
	}
	_, sounds := w.taken()
	if len(sounds) != 1 || sounds[0].SoundName != "dig.stone" {
		t.Errorf("sounds = %+v, want dig.stone", sounds)
	}
	w.Run(func(*world.Region) {
		if held := w.Player.Held(); held.Name != itemname.DiamondPickaxe || held.Damage() != 10 {
			t.Errorf("creative held = %s damage %d, want unchanged diamond pickaxe at 10", held.Name, held.Damage())
		}
		if lvl, prog := w.Player.Level(), w.Player.ExperienceProgress(); lvl != 0 || prog != 0 {
			t.Errorf("creative got experience: level %d progress %v", lvl, prog)
		}
	})
}

func TestVeinMinerCrops(t *testing.T) {
	t.Parallel()
	t.Run("wheat", func(t *testing.T) {
		t.Parallel()
		w := newVeinWorld(t)
		w.sneak(t)
		w.hold(t, player.ItemStack{Name: itemname.DiamondHoe, Count: 1}.WithDamage(5))
		origin := cube.Pos{8, 0, 8}
		mature := []cube.Pos{{9, 0, 8}, {8, 1, 8}, {10, 0, 8}}
		young := cube.Pos{9, 0, 9}
		ripe := map[string]any{"growth": int32(7)}
		w.Run(func(r *world.Region) {
			w.Set(t, r, origin, blockname.Wheat, ripe)
			for _, p := range mature {
				w.Set(t, r, p, blockname.Wheat, ripe)
			}
			w.Set(t, r, young, blockname.Wheat, map[string]any{"growth": int32(6)})
		})
		w.dropAt(t, origin)
		for _, p := range mature {
			if got := blockAt(t, w, p); got != blockname.Air {
				t.Errorf("mature wheat at %v is %q, want air", p, got)
			}
		}
		if got := blockAt(t, w, young); got != blockname.Wheat {
			t.Errorf("immature wheat at %v is %q, want untouched", young, got)
		}
		if title := w.lastTitle(t); title != "\u00a7aCrop Harvester: 4 blok" {
			t.Errorf("action bar = %q, want crop harvester 4", title)
		}
		if _, sounds := w.taken(); len(sounds) != 1 || sounds[0].SoundName != "dig.grass" {
			t.Errorf("sounds = %+v, want one dig.grass", sounds)
		}
		items := w.items(t)
		if n := itemCount(items, "minecraft:wheat"); n != 3 {
			t.Errorf("spawned %d wheat, want 3; items %+v", n, items)
		}
		for _, it := range items {
			if it.name != "minecraft:wheat" && it.name != "minecraft:wheat_seeds" {
				t.Errorf("unexpected crop drop %+v", it)
			}
		}
		w.Run(func(*world.Region) {
			if d := w.Player.Held().Damage(); d != 5 {
				t.Errorf("hoe damage %d, want 5 (crops have no wear)", d)
			}
		})
	})

	t.Run("immature origin", func(t *testing.T) {
		t.Parallel()
		w := newVeinWorld(t)
		w.sneak(t)
		w.hold(t, player.ItemStack{Name: itemname.DiamondHoe, Count: 1})
		origin := cube.Pos{8, 0, 8}
		near := cube.Pos{9, 0, 8}
		ripe := map[string]any{"growth": int32(7)}
		w.Run(func(r *world.Region) {
			w.Set(t, r, origin, blockname.Wheat, map[string]any{"growth": int32(6)})
			w.Set(t, r, near, blockname.Wheat, ripe)
		})
		w.dropAt(t, origin)
		if got := blockAt(t, w, near); got != blockname.Wheat {
			t.Errorf("neighbour is %q, want untouched", got)
		}
		if titles, sounds := w.taken(); len(titles) != 0 || len(sounds) != 0 {
			t.Errorf("titles %q sounds %+v, want none", titles, sounds)
		}
	})

	t.Run("pitcher lower half", func(t *testing.T) {
		t.Parallel()
		w := newVeinWorld(t)
		w.sneak(t)
		w.hold(t, player.ItemStack{Name: itemname.DiamondHoe, Count: 1})
		origin := cube.Pos{4, 0, 4}
		lower := cube.Pos{5, 0, 4}
		originUpper := cube.Pos{4, 1, 4}
		lowerUpper := cube.Pos{5, 1, 4}
		low := map[string]any{"growth": int32(4), "upper_block_bit": uint8(0)}
		up := map[string]any{"growth": int32(4), "upper_block_bit": uint8(1)}
		w.Run(func(r *world.Region) {
			w.Set(t, r, origin, blockname.PitcherCrop, low)
			w.Set(t, r, originUpper, blockname.PitcherCrop, up)
			w.Set(t, r, lower, blockname.PitcherCrop, low)
			w.Set(t, r, lowerUpper, blockname.PitcherCrop, up)
		})
		w.dropAt(t, origin)
		if got := blockAt(t, w, lower); got != blockname.Air {
			t.Errorf("lower half is %q, want air", got)
		}
		if got := blockAt(t, w, lowerUpper); got != blockname.Air {
			t.Errorf("upper half of chained pitcher is %q, want air", got)
		}
		if got := blockAt(t, w, originUpper); got != blockname.PitcherCrop {
			t.Errorf("origin's upper half is %q, want untouched (vanilla owns the origin)", got)
		}
		if title := w.lastTitle(t); title != "\u00a7aCrop Harvester: 2 blok" {
			t.Errorf("action bar = %q, want pitcher counts only lower halves", title)
		}
		if _, sounds := w.taken(); len(sounds) != 1 || sounds[0].SoundName != "dig.grass" {
			t.Errorf("sounds = %+v, want dig.grass", sounds)
		}
		items := w.items(t)
		if n := itemCount(items, "minecraft:pitcher_plant"); n != 1 {
			t.Errorf("spawned pitcher plants = %d, want 1; items %+v", n, items)
		}
	})
}

func TestVeinMinerSoils(t *testing.T) {
	t.Parallel()
	t.Run("sand and red sand", func(t *testing.T) {
		t.Parallel()
		w := newVeinWorld(t)
		w.sneak(t)
		w.hold(t, player.ItemStack{Name: itemname.IronShovel, Count: 1})
		origin := cube.Pos{8, 0, 8}
		red := cube.Pos{9, 0, 8}
		sand := cube.Pos{8, 1, 8}
		w.Run(func(r *world.Region) {
			w.Set(t, r, origin, blockname.Sand, nil)
			w.Set(t, r, red, blockname.RedSand, nil)
			w.Set(t, r, sand, blockname.Sand, nil)
		})
		w.dropAt(t, origin)
		if blockAt(t, w, red) != blockname.Air || blockAt(t, w, sand) != blockname.Air {
			t.Error("sand patch was not chained")
		}
		if title := w.lastTitle(t); title != "\u00a7aVein Miner: 3 blok" {
			t.Errorf("action bar = %q, want 3 blok", title)
		}
		if _, sounds := w.taken(); len(sounds) != 1 || sounds[0].SoundName != "dig.sand" {
			t.Errorf("sounds = %+v, want dig.sand", sounds)
		}
		items := w.items(t)
		if itemCount(items, blockname.Sand) != 1 || itemCount(items, blockname.RedSand) != 1 {
			t.Errorf("items %+v, want one sand and one red sand", items)
		}
	})

	t.Run("clay and gravel", func(t *testing.T) {
		t.Parallel()
		w := newVeinWorld(t)
		w.sneak(t)
		w.hold(t, player.ItemStack{Name: itemname.IronShovel, Count: 1})
		clay := cube.Pos{8, 0, 8}
		clay2 := cube.Pos{9, 0, 8}
		gravel := cube.Pos{4, 0, 4}
		gravel2 := cube.Pos{5, 0, 4}
		w.Run(func(r *world.Region) {
			w.Set(t, r, clay, blockname.Clay, nil)
			w.Set(t, r, clay2, blockname.Clay, nil)
			w.Set(t, r, gravel, blockname.Gravel, nil)
			w.Set(t, r, gravel2, blockname.Gravel, nil)
		})
		w.dropAt(t, clay)
		if blockAt(t, w, clay2) != blockname.Air {
			t.Error("clay was not chained")
		}
		if title := w.lastTitle(t); title != "\u00a7aVein Miner: 2 blok" {
			t.Errorf("clay action bar = %q", title)
		}
		if _, sounds := w.taken(); len(sounds) != 1 || sounds[0].SoundName != "dig.stone" {
			t.Errorf("clay sounds = %+v, want dig.stone", sounds)
		}
		if n := itemCount(w.items(t), itemname.ClayBall); n != 4 {
			t.Errorf("clay drops %d clay balls, want 4", n)
		}

		w.resetPackets()
		// The clay drops are still lying around; count gravel only by name.
		w.dropAt(t, gravel)
		if blockAt(t, w, gravel2) != blockname.Air {
			t.Error("gravel was not chained")
		}
		if _, sounds := w.taken(); len(sounds) != 1 || sounds[0].SoundName != "dig.gravel" {
			t.Errorf("gravel sounds = %+v, want dig.gravel", sounds)
		}
		if title := w.lastTitle(t); title != "\u00a7aVein Miner: 2 blok" {
			t.Errorf("gravel action bar = %q", title)
		}
	})
}

func TestVeinMinerDurability(t *testing.T) {
	t.Parallel()
	t.Run("breaks on the third extra block", func(t *testing.T) {
		t.Parallel()
		w := newVeinWorld(t)
		w.sneak(t)
		var max int32
		w.Run(func(*world.Region) { max = w.Player.MaxDamage(itemname.DiamondPickaxe) })
		if max <= 3 {
			t.Fatalf("diamond pickaxe max damage %d", max)
		}
		w.hold(t, player.ItemStack{Name: itemname.DiamondPickaxe, Count: 1}.WithDamage(max-3))
		origin := cube.Pos{8, 0, 8}
		line := []cube.Pos{{9, 0, 8}, {10, 0, 8}, {11, 0, 8}, {12, 0, 8}, {13, 0, 8}}
		w.Run(func(r *world.Region) {
			w.Set(t, r, origin, blockname.IronOre, nil)
			for _, p := range line {
				w.Set(t, r, p, blockname.IronOre, nil)
			}
		})
		w.dropAt(t, origin)
		for i, p := range line {
			want := blockname.Air
			if i >= 3 {
				want = blockname.IronOre
			}
			if got := blockAt(t, w, p); got != want {
				t.Errorf("line block %d at %v = %q, want %q", i, p, got, want)
			}
		}
		if title := w.lastTitle(t); title != "\u00a7aVein Miner: 4 blok \u00a7c\u2014 alat rusak!" {
			t.Errorf("action bar = %q", title)
		}
		_, sounds := w.taken()
		var names []string
		for _, s := range sounds {
			names = append(names, s.SoundName)
		}
		if strings.Join(names, ",") != "random.break,dig.stone" {
			t.Errorf("sounds = %v, want random.break then dig.stone", names)
		}
		if n := itemCount(w.items(t), itemname.RawIron); n != 3 {
			t.Errorf("raw iron dropped = %d, want 3", n)
		}
		w.Run(func(*world.Region) {
			if held := w.Player.Held(); !held.Empty() {
				t.Errorf("held = %+v, want empty after the tool broke", held)
			}
		})
	})

	t.Run("wear without breaking", func(t *testing.T) {
		t.Parallel()
		w := newVeinWorld(t)
		w.sneak(t)
		w.hold(t, player.ItemStack{Name: itemname.DiamondPickaxe, Count: 1}.WithDamage(1540))
		origin := cube.Pos{8, 0, 8}
		extras := []cube.Pos{{9, 0, 8}, {10, 0, 8}, {11, 0, 8}}
		w.Run(func(r *world.Region) {
			w.Set(t, r, origin, blockname.IronOre, nil)
			for _, p := range extras {
				w.Set(t, r, p, blockname.IronOre, nil)
			}
		})
		w.dropAt(t, origin)
		if title := w.lastTitle(t); title != "\u00a7aVein Miner: 4 blok" {
			t.Errorf("action bar = %q", title)
		}
		w.Run(func(*world.Region) {
			if held := w.Player.Held(); held.Name != itemname.DiamondPickaxe || held.Damage() != 1543 {
				t.Errorf("held = %s damage %d, want diamond pickaxe at 1543", held.Name, held.Damage())
			}
		})
	})

	t.Run("unbreakable tool", func(t *testing.T) {
		t.Parallel()
		w := newVeinWorld(t)
		w.sneak(t)
		tool := player.ItemStack{Name: itemname.DiamondPickaxe, Count: 1}.WithDamage(1540).WithTag(nbtkey.Unbreakable, uint8(1))
		// WithTag may drop enchantments but keeps damage; check what we built.
		if tool.Damage() != 1540 || tool.Tag[nbtkey.Unbreakable] != uint8(1) {
			t.Fatalf("test tool = %+v, want damage 1540 and unbreakable", tool)
		}
		w.hold(t, tool)
		origin := cube.Pos{8, 0, 8}
		line := []cube.Pos{{9, 0, 8}, {10, 0, 8}, {11, 0, 8}}
		w.Run(func(r *world.Region) {
			w.Set(t, r, origin, blockname.IronOre, nil)
			for _, p := range line {
				w.Set(t, r, p, blockname.IronOre, nil)
			}
		})
		w.dropAt(t, origin)
		for _, p := range line {
			if got := blockAt(t, w, p); got != blockname.Air {
				t.Errorf("unbreakable chain stopped at %v (%q)", p, got)
			}
		}
		w.Run(func(*world.Region) {
			if held := w.Player.Held(); held.Name != itemname.DiamondPickaxe || held.Damage() != 1540 {
				t.Errorf("unbreakable tool changed: %s damage %d", held.Name, held.Damage())
			}
		})
	})
}

func TestVeinMinerEnchantments(t *testing.T) {
	t.Parallel()
	t.Run("silk touch", func(t *testing.T) {
		t.Parallel()
		w := newVeinWorld(t)
		w.sneak(t)
		w.hold(t, player.ItemStack{Name: itemname.DiamondPickaxe, Count: 1}.WithEnchant(w.EnchantID(t, enchantname.SilkTouch), 1))
		origin := cube.Pos{8, 0, 8}
		extras := []cube.Pos{{9, 0, 8}, {10, 0, 8}}
		w.Run(func(r *world.Region) {
			w.Set(t, r, origin, blockname.IronOre, nil)
			for _, p := range extras {
				w.Set(t, r, p, blockname.IronOre, nil)
			}
		})
		drops := w.dropAt(t, origin)
		if len(drops) != 1 || drops[0].Stack.Name != blockname.IronOre {
			t.Errorf("origin drops with silk touch = %+v, want iron ore block", drops)
		}
		if n := itemCount(w.items(t), blockname.IronOre); n != 2 {
			t.Errorf("spawned iron ore blocks = %d, want 2; items %+v", n, w.items(t))
		}
		if title := w.lastTitle(t); title != "\u00a7aVein Miner: 3 blok" {
			t.Errorf("action bar = %q, want no XP with silk touch", title)
		}
	})

	t.Run("fortune and experience", func(t *testing.T) {
		t.Parallel()
		w := newVeinWorld(t)
		w.sneak(t)
		w.hold(t, player.ItemStack{Name: itemname.DiamondPickaxe, Count: 1}.WithEnchant(w.EnchantID(t, enchantname.Fortune), 3))
		origin := cube.Pos{2, 0, 2}
		var extras []cube.Pos
		for x := 3; x <= 6; x++ {
			for z := 2; z <= 6; z++ {
				extras = append(extras, cube.Pos{x, 0, z})
			}
		}
		w.Run(func(r *world.Region) {
			w.Set(t, r, origin, blockname.DiamondOre, nil)
			for _, p := range extras {
				w.Set(t, r, p, blockname.DiamondOre, nil)
			}
		})
		w.dropAt(t, origin)
		for _, p := range extras {
			if got := blockAt(t, w, p); got != blockname.Air {
				t.Fatalf("diamond ore at %v not chained (%q)", p, got)
			}
		}
		items := w.items(t)
		if n := itemCount(items, itemname.Diamond); n <= 20 || n > 84 {
			t.Errorf("fortune III diamonds = %d, want more than the 20 plain drops and at most 84; items %+v", n, items)
		}
		titles, _ := w.taken()
		if len(titles) != 1 {
			t.Fatalf("action bars = %q, want one", titles)
		}
		const prefix, suffix = "\u00a7aVein Miner: 21 blok \u00a7b+", " XP"
		if !strings.HasPrefix(titles[0], prefix) || !strings.HasSuffix(titles[0], suffix) || len(titles[0]) <= len(prefix)+len(suffix) {
			t.Fatalf("action bar = %q, want 21 blok and XP", titles[0])
		}
		w.Run(func(*world.Region) {
			if lvl, prog := w.Player.Level(), w.Player.ExperienceProgress(); lvl == 0 && prog == 0 {
				t.Errorf("chain XP was not added to the player (action bar text %q)", titles[0])
			}
		})
	})
}

func TestVeinMinerTree(t *testing.T) {
	t.Parallel()
	w := newVeinWorld(t)
	w.sneak(t)
	w.hold(t, player.ItemStack{Name: itemname.DiamondAxe, Count: 1})
	origin := cube.Pos{8, 0, 8}
	logs := []cube.Pos{{8, 1, 8}, {8, 2, 8}, {9, 2, 8}}
	natural := map[string]any{"persistent_bit": uint8(0)}
	persistent := map[string]any{"persistent_bit": uint8(1)}
	leaves := []cube.Pos{{7, 0, 8}, {8, 3, 8}, {9, 3, 8}, {10, 2, 8}, {7, 2, 8}, {9, 1, 8}}
	persistentLeaf := cube.Pos{7, 1, 8}
	spruceLeaf := cube.Pos{6, 2, 8}
	farLeaf := cube.Pos{8, 0, 14}
	w.Run(func(r *world.Region) {
		w.Set(t, r, origin, blockname.OakLog, nil)
		for _, p := range logs {
			w.Set(t, r, p, blockname.OakLog, nil)
		}
		for _, p := range leaves {
			w.Set(t, r, p, blockname.OakLeaves, natural)
		}
		w.Set(t, r, persistentLeaf, blockname.OakLeaves, persistent)
		w.Set(t, r, spruceLeaf, blockname.SpruceLeaves, natural)
		w.Set(t, r, farLeaf, blockname.OakLeaves, natural)
	})
	w.dropAt(t, origin)
	for _, p := range logs {
		if got := blockAt(t, w, p); got != blockname.Air {
			t.Errorf("log at %v is %q, want air", p, got)
		}
	}
	titles, sounds := w.taken()
	if len(titles) != 1 || titles[0] != "\u00a7aTree Capitator: 4 blok" {
		t.Errorf("action bar = %q, want Tree Capitator 4", titles)
	}
	if len(sounds) != 1 || sounds[0].SoundName != "dig.wood" {
		t.Errorf("sounds = %+v, want dig.wood", sounds)
	}
	sched := w.scheduled()
	if len(sched) != 1 {
		t.Fatalf("leaf cleanup scheduled %d times, want 1", len(sched))
	}
	// Before the cleanup wave, leaves are still there.
	if got := blockAt(t, w, leaves[0]); got != blockname.OakLeaves {
		t.Errorf("leaf at %v is %q before cleanup ticks", leaves[0], got)
	}
	w.Wait(t, func(r *world.Region) bool { return !sched[0](r) })
	for _, p := range leaves {
		if got := blockAt(t, w, p); got != blockname.Air {
			t.Errorf("leaf at %v is %q after cleanup, want air", p, got)
		}
	}
	for _, p := range []cube.Pos{persistentLeaf, spruceLeaf, farLeaf} {
		if got := blockAt(t, w, p); got == blockname.Air {
			t.Errorf("leaf at %v was cleared, want it kept", p)
		}
	}
	// The three chained logs drop oak logs; any dropped leaves land at the
	// chopped log, in stacks of at most 64, and only allowed leaf items appear.
	dropPos := mgl32.Vec3{8.5, 0.5, 8.5}
	allowed := map[string]bool{
		"minecraft:oak_sapling": true, itemname.Stick: true, itemname.Apple: true,
		"minecraft:oak_log": true,
	}
	wood := 0
	for _, it := range w.items(t) {
		if !allowed[it.name] || it.count > 64 || !nearVec(it.pos, dropPos) {
			t.Errorf("unexpected drop %+v, want only tree and leaf items at %v", it, dropPos)
		}
		if it.name == "minecraft:oak_log" {
			wood += it.count
		}
	}
	if wood != 3 {
		t.Errorf("chained logs dropped %d oak logs, want 3", wood)
	}
}

func TestVeinMinerSingleLogTree(t *testing.T) {
	t.Parallel()
	w := newVeinWorld(t)
	w.sneak(t)
	w.hold(t, player.ItemStack{Name: itemname.DiamondAxe, Count: 1})
	origin := cube.Pos{8, 0, 8}
	leaf := cube.Pos{9, 0, 8}
	w.Run(func(r *world.Region) {
		w.Set(t, r, origin, blockname.OakLog, nil)
		w.Set(t, r, leaf, blockname.OakLeaves, map[string]any{"persistent_bit": uint8(0)})
	})
	w.dropAt(t, origin)
	if titles, sounds := w.taken(); len(titles) != 0 || len(sounds) != 0 {
		t.Errorf("single log produced titles %q sounds %+v, want none (script returns early)", titles, sounds)
	}
	sched := w.scheduled()
	if len(sched) != 1 {
		t.Fatalf("leaf cleanup scheduled %d times, want 1", len(sched))
	}
	w.Wait(t, func(r *world.Region) bool { return !sched[0](r) })
	if got := blockAt(t, w, leaf); got != blockname.Air {
		t.Errorf("leaf at %v is %q after cleanup, want air", leaf, got)
	}
	dropPos := mgl32.Vec3{8.5, 0.5, 8.5}
	for _, it := range w.items(t) {
		if !nearVec(it.pos, dropPos) {
			t.Errorf("leaf drop at %v, want %v", it.pos, dropPos)
		}
	}
}

func TestVeinMinerNoLeavesGroup(t *testing.T) {
	t.Parallel()
	w := newVeinWorld(t)
	w.sneak(t)
	w.hold(t, player.ItemStack{Name: itemname.DiamondAxe, Count: 1})
	origin := cube.Pos{8, 0, 8}
	extra := cube.Pos{8, 1, 8}
	w.Run(func(r *world.Region) {
		w.Set(t, r, origin, blockname.CrimsonStem, nil)
		w.Set(t, r, extra, blockname.CrimsonStem, nil)
	})
	w.dropAt(t, origin)
	if got := blockAt(t, w, extra); got != blockname.Air {
		t.Errorf("stem at %v is %q, want air", extra, got)
	}
	if title := w.lastTitle(t); title != "\u00a7aTree Capitator: 2 blok" {
		t.Errorf("action bar = %q", title)
	}
	if sched := w.scheduled(); len(sched) != 0 {
		t.Errorf("nether stems scheduled %d leaf cleanups, want 0", len(sched))
	}
}

func TestLeafCleanupDirect(t *testing.T) {
	t.Parallel()
	newWorld := func(t *testing.T) *coreWorld {
		w := newVeinWorld(t)
		return w
	}
	logPos := cube.Pos{8, 0, 8}
	natural := map[string]any{"persistent_bit": uint8(0)}

	t.Run("waves, drops and exceptions", func(t *testing.T) {
		t.Parallel()
		w := newWorld(t)
		leafPos := []cube.Pos{{9, 0, 8}, {7, 0, 8}, {8, 1, 8}, {8, 0, 9}, {8, 0, 7}}
		persistent := cube.Pos{9, 1, 8}
		spruce := cube.Pos{7, 1, 8}
		outOfReach := cube.Pos{8, 0, 15}
		w.Run(func(r *world.Region) {
			for _, p := range leafPos {
				w.Set(t, r, p, blockname.OakLeaves, natural)
			}
			w.Set(t, r, persistent, blockname.OakLeaves, map[string]any{"persistent_bit": uint8(1)})
			w.Set(t, r, spruce, blockname.SpruceLeaves, natural)
			w.Set(t, r, outOfReach, blockname.OakLeaves, natural)
		})
		cleanup := newLeafCleanup(w.Host, "oak", []cube.Pos{logPos}, true, logPos, true)
		if cleanup == nil {
			t.Fatal("no cleanup for oak")
		}
		cleanup.rng = rng(0.0)
		w.Run(func(r *world.Region) {
			for range 10 {
				if !cleanup.tick(r) {
					return
				}
			}
			t.Error("cleanup did not finish in ten waves")
		})
		for _, p := range leafPos {
			if got := blockAt(t, w, p); got != blockname.Air {
				t.Errorf("leaf at %v is %q, want air", p, got)
			}
		}
		for _, p := range []cube.Pos{persistent, spruce, outOfReach} {
			if got := blockAt(t, w, p); got == blockname.Air {
				t.Errorf("block at %v was removed, want kept", p)
			}
		}
		items := w.items(t)
		n := len(leafPos)
		for _, name := range []string{"minecraft:oak_sapling", itemname.Stick, itemname.Apple} {
			if got := itemCount(items, name); got != n {
				t.Errorf("dropped %d %s, want %d; items %+v", got, name, n, items)
			}
		}
		dropPos := mgl32.Vec3{8.5, 0.5, 8.5}
		for _, it := range items {
			if !nearVec(it.pos, dropPos) {
				t.Errorf("item %+v at %v, want %v", it, it.pos, dropPos)
			}
		}
		if cleanup.removed != n || cleanup.capped {
			t.Errorf("removed %d capped %v, want %d and false", cleanup.removed, cleanup.capped, n)
		}
	})

	t.Run("creative has no drops", func(t *testing.T) {
		t.Parallel()
		w := newWorld(t)
		leaf := cube.Pos{9, 0, 8}
		w.Run(func(r *world.Region) { w.Set(t, r, leaf, blockname.OakLeaves, natural) })
		cleanup := newLeafCleanup(w.Host, "oak", []cube.Pos{logPos}, false, logPos, true)
		cleanup.rng = rng(0.0)
		w.Run(func(r *world.Region) {
			if cleanup.tick(r) {
				t.Error("cleanup wants another wave after its only leaf")
			}
		})
		if got := blockAt(t, w, leaf); got != blockname.Air {
			t.Errorf("leaf is %q, want air even without drops", got)
		}
		if items := w.items(t); len(items) != 0 {
			t.Errorf("creative cleanup spawned %+v, want nothing", items)
		}
	})

	t.Run("cap stops at 768 and still throws out drops", func(t *testing.T) {
		t.Parallel()
		w := newWorld(t)
		a, b := cube.Pos{9, 0, 8}, cube.Pos{7, 0, 8}
		w.Run(func(r *world.Region) {
			w.Set(t, r, a, blockname.OakLeaves, natural)
			w.Set(t, r, b, blockname.OakLeaves, natural)
		})
		cleanup := newLeafCleanup(w.Host, "oak", []cube.Pos{logPos}, true, logPos, true)
		cleanup.seeds = nil
		cleanup.queue = []cube.Pos{a, b}
		cleanup.removed = limitLeaves - 1
		cleanup.rng = rng(0.0)
		w.Run(func(r *world.Region) {
			if cleanup.tick(r) {
				t.Error("capped cleanup asked for another wave")
			}
		})
		if !cleanup.capped || cleanup.removed != limitLeaves {
			t.Errorf("capped %v removed %d, want true and %d", cleanup.capped, cleanup.removed, limitLeaves)
		}
		if got := blockAt(t, w, a); got != blockname.Air {
			t.Errorf("first leaf is %q, want air", got)
		}
		if got := blockAt(t, w, b); got != blockname.OakLeaves {
			t.Errorf("second leaf is %q, want left standing past the cap", got)
		}
		if n := itemCount(w.items(t), "minecraft:oak_sapling"); n != 1 {
			t.Errorf("sapling drops = %d, want 1 from the single removed leaf", n)
		}
	})

	t.Run("no leaves group", func(t *testing.T) {
		t.Parallel()
		w := newWorld(t)
		if got := newLeafCleanup(w.Host, "crimson", []cube.Pos{logPos}, true, logPos, true); got != nil {
			t.Errorf("crimson has a leaf cleanup: %+v", got)
		}
		cleanup := newLeafCleanup(w.Host, "oak", []cube.Pos{logPos, logPos, {9, 0, 8}}, false, logPos, false)
		if cleanup == nil || len(cleanup.seeds) != 2 || len(cleanup.visited) != 2 {
			t.Errorf("seeds not de-duplicated: %+v", cleanup)
		}
	})
}
