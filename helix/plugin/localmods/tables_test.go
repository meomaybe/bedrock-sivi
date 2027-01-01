package localmods

import (
	"slices"
	"testing"

	"github.com/helix-bedrock/world/cube"
)

// scriptedRng returns the scripted values in order, repeating the last one.
type scriptedRng struct {
	vals []float64
	i    int
}

func (r *scriptedRng) Float64() float64 {
	v := r.vals[min(r.i, len(r.vals)-1)]
	r.i++
	return v
}

func rng(vals ...float64) *scriptedRng { return &scriptedRng{vals: vals} }

func TestClassifyTables(t *testing.T) {
	t.Parallel()
	cases := []struct {
		id    string
		ok    bool
		kind  blockKind
		group string
	}{
		{"minecraft:iron_ore", true, kindOre, "iron"},
		{"minecraft:deepslate_iron_ore", true, kindOre, "iron"},
		{"minecraft:lit_deepslate_redstone_ore", true, kindOre, "redstone"},
		{"minecraft:nether_gold_ore", true, kindOre, "nether_gold"},
		{"minecraft:quartz_ore", true, kindOre, "quartz"},
		{"minecraft:ancient_debris", true, kindOre, "ancient_debris"},
		{"minecraft:oak_log", true, kindTree, "oak"},
		{"minecraft:oak_wood", true, kindTree, "oak"},
		{"minecraft:poplar_log", true, kindTree, "poplar"},
		{"minecraft:crimson_stem", true, kindTree, "crimson"},
		{"minecraft:warped_hyphae", true, kindTree, "warped"},
		{"minecraft:bamboo_block", true, kindTree, "bamboo"},
		{"minecraft:stripped_oak_log", false, 0, ""},
		{"minecraft:sand", true, kindSoil, "sand"},
		{"minecraft:red_sand", true, kindSoil, "sand"},
		{"minecraft:gravel", true, kindSoil, "gravel"},
		{"minecraft:clay", true, kindSoil, "clay"},
		{"minecraft:wheat", true, kindCrop, "wheat"},
		{"minecraft:pitcher_crop", true, kindCrop, "pitcher"},
		{"minecraft:torchflower_crop", true, kindCrop, "torchflower"},
		{"minecraft:stone", false, 0, ""},
		{"", false, 0, ""},
	}
	for _, c := range cases {
		cls, ok := classify(c.id)
		if ok != c.ok || (ok && (cls.kind != c.kind || cls.group != c.group)) {
			t.Errorf("classify(%q) = %+v, %v; want kind %v group %q, %v", c.id, cls, ok, c.kind, c.group, c.ok)
		}
	}
	if len(ores) != 21 {
		t.Errorf("ores table has %d blocks, want 21", len(ores))
	}
	if len(logs) != 10*2+2*2+1 {
		t.Errorf("logs table has %d blocks, want 25", len(logs))
	}
	if len(leafDrops) != 15 {
		t.Errorf("leaf drops table has %d entries, want 15", len(leafDrops))
	}
	if len(soils) != 4 || len(crops) != 7 {
		t.Errorf("soils %d crops %d, want 4 and 7", len(soils), len(crops))
	}
}

func TestCanChain(t *testing.T) {
	t.Parallel()
	cases := []struct {
		tool, block string
		want        bool
	}{
		{"minecraft:wooden_pickaxe", "minecraft:iron_ore", false},
		{"minecraft:stone_pickaxe", "minecraft:iron_ore", true},
		{"minecraft:iron_pickaxe", "minecraft:iron_ore", true},
		{"minecraft:golden_pickaxe", "minecraft:copper_ore", false},
		{"minecraft:stone_pickaxe", "minecraft:copper_ore", true},
		{"minecraft:iron_pickaxe", "minecraft:gold_ore", true},
		{"minecraft:iron_pickaxe", "minecraft:diamond_ore", true},
		{"minecraft:iron_pickaxe", "minecraft:ancient_debris", false},
		{"minecraft:diamond_pickaxe", "minecraft:diamond_ore", true},
		{"minecraft:diamond_pickaxe", "minecraft:ancient_debris", true},
		{"minecraft:netherite_pickaxe", "minecraft:ancient_debris", true},
		{"minecraft:addon_ruby_pickaxe", "minecraft:diamond_ore", true},
		{"minecraft:addon_ruby_pickaxe", "minecraft:ancient_debris", true},
		{"minecraft:addon_ruby_pickaxe", "minecraft:netherite_ingot", false},
		{"minecraft:diamond_axe", "minecraft:oak_log", true},
		{"minecraft:diamond_pickaxe", "minecraft:oak_log", false},
		{"minecraft:iron_shovel", "minecraft:sand", true},
		{"minecraft:iron_axe", "minecraft:sand", false},
		{"minecraft:iron_hoe", "minecraft:wheat", true},
		{"minecraft:iron_shovel", "minecraft:wheat", false},
		{"minecraft:diamond_sword", "minecraft:oak_log", false},
		{"", "minecraft:oak_log", false},
		{"minecraft:diamond_pickaxe", "minecraft:stone", false},
	}
	for _, c := range cases {
		if got := canChain(c.tool, c.block); got != c.want {
			t.Errorf("canChain(%q, %q) = %v, want %v", c.tool, c.block, got, c.want)
		}
	}
}

func TestMatureCrops(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		id     string
		states map[string]any
		want   bool
	}{
		{"wheat ripe", "minecraft:wheat", map[string]any{"growth": int32(7)}, true},
		{"wheat young", "minecraft:wheat", map[string]any{"growth": int32(6)}, false},
		{"wheat numeric string", "minecraft:wheat", map[string]any{"growth": "7"}, true},
		{"wheat bool state", "minecraft:wheat", map[string]any{"growth": true}, false},
		{"missing growth", "minecraft:wheat", nil, false},
		{"wart ripe", "minecraft:nether_wart", map[string]any{"age": int32(3)}, true},
		{"wart young", "minecraft:nether_wart", map[string]any{"age": uint8(2)}, false},
		{"torchflower", "minecraft:torchflower_crop", map[string]any{"growth": int32(1)}, true},
		{"pitcher lower", "minecraft:pitcher_crop", map[string]any{"growth": int32(4), "upper_block_bit": uint8(0)}, true},
		{"pitcher upper", "minecraft:pitcher_crop", map[string]any{"growth": int32(4), "upper_block_bit": uint8(1)}, false},
		{"pitcher upper true", "minecraft:pitcher_crop", map[string]any{"growth": int32(4), "upper_block_bit": "true"}, false},
		{"pitcher young", "minecraft:pitcher_crop", map[string]any{"growth": int32(3), "upper_block_bit": uint8(0)}, false},
		{"not a crop", "minecraft:stone", map[string]any{"growth": int32(7)}, false},
	}
	for _, c := range cases {
		if got := isMatureCrop(c.id, c.states); got != c.want {
			t.Errorf("%s: isMatureCrop(%q, %v) = %v, want %v", c.name, c.id, c.states, got, c.want)
		}
	}
	if !truthyState(true) || !truthyState(uint8(1)) || !truthyState(int32(1)) || !truthyState("true") {
		t.Error("truthyState refused a truthy value")
	}
	if truthyState(uint8(0)) || truthyState(false) || truthyState("false") || truthyState(nil) || truthyState(int32(2)) {
		t.Error("truthyState accepted a falsy value")
	}
}

func TestFindConnected(t *testing.T) {
	t.Parallel()
	mk := func(blocks map[cube.Pos]string, states map[cube.Pos]map[string]any, calls *int) func(cube.Pos) (string, map[string]any, bool) {
		return func(p cube.Pos) (string, map[string]any, bool) {
			if calls != nil {
				(*calls)++
			}
			id, ok := blocks[p]
			if !ok {
				return "", nil, false
			}
			return id, states[p], true
		}
	}
	origin := cube.Pos{0, 0, 0}

	t.Run("order and groups", func(t *testing.T) {
		blocks := map[cube.Pos]string{
			{-1, -1, -1}: "minecraft:iron_ore", // first of the 26 neighbours
			{1, 0, 0}:    "minecraft:iron_ore",
			{2, 0, 0}:    "minecraft:iron_ore",
			{3, 0, 0}:    "minecraft:gold_ore", // another group: not connected
			{1, 1, 0}:    "minecraft:stone",
			{0, 0, 1}:    "minecraft:deepslate_iron_ore",
		}
		got, truncated := findConnected(origin, "minecraft:iron_ore", mk(blocks, nil, nil), 128, nil)
		if truncated {
			t.Error("truncated with only four matching blocks")
		}
		want := []cube.Pos{{-1, -1, -1}, {0, 0, 1}, {1, 0, 0}, {2, 0, 0}}
		var gotPos []cube.Pos
		for _, b := range got {
			gotPos = append(gotPos, b.pos)
		}
		if !slices.Equal(gotPos, want) {
			t.Errorf("findConnected order = %v, want %v", gotPos, want)
		}
	})

	t.Run("accept filter", func(t *testing.T) {
		blocks := map[cube.Pos]string{
			{1, 0, 0}: "minecraft:wheat",
			{2, 0, 0}: "minecraft:wheat",
		}
		states := map[cube.Pos]map[string]any{
			{1, 0, 0}: {"growth": int32(7)},
			{2, 0, 0}: {"growth": int32(6)},
		}
		got, truncated := findConnected(origin, "minecraft:wheat", mk(blocks, states, nil), 96, isMatureCrop)
		if truncated || len(got) != 1 || got[0].pos != (cube.Pos{1, 0, 0}) {
			t.Errorf("findConnected with accept = %v truncated %v, want only (1,0,0)", got, truncated)
		}
	})

	t.Run("limit and truncation", func(t *testing.T) {
		blocks := map[cube.Pos]string{}
		for x := 1; x <= 10; x++ {
			blocks[cube.Pos{x, 0, 0}] = "minecraft:iron_ore"
		}
		got, truncated := findConnected(origin, "minecraft:iron_ore", mk(blocks, nil, nil), 4, nil)
		if len(got) != 3 || !truncated {
			t.Errorf("limit 4: %d blocks truncated %v, want 3 and true", len(got), truncated)
		}
		for i, b := range got {
			if b.pos != (cube.Pos{i + 1, 0, 0}) {
				t.Errorf("block %d at %v, want nearest first", i, b.pos)
			}
		}
		got, truncated = findConnected(origin, "minecraft:iron_ore", mk(blocks, nil, nil), 1, nil)
		if len(got) != 0 || !truncated {
			t.Errorf("limit 1: %d blocks truncated %v, want 0 and true", len(got), truncated)
		}
		got, truncated = findConnected(origin, "minecraft:iron_ore", mk(blocks, nil, nil), 0, nil)
		if len(got) != 0 || !truncated {
			t.Errorf("limit 0: %d blocks truncated %v, want 0 and true", len(got), truncated)
		}
	})

	t.Run("not chained", func(t *testing.T) {
		blocks := map[cube.Pos]string{{1, 0, 0}: "minecraft:iron_ore"}
		got, truncated := findConnected(origin, "minecraft:stone", mk(blocks, nil, nil), 128, nil)
		if len(got) != 0 || truncated {
			t.Errorf("unclassifiable origin found %v truncated %v", got, truncated)
		}
		got, truncated = findConnected(origin, "minecraft:iron_ore", mk(map[cube.Pos]string{}, nil, nil), 128, nil)
		if len(got) != 0 || truncated {
			t.Errorf("empty world found %v truncated %v", got, truncated)
		}
	})

	t.Run("origin is not returned", func(t *testing.T) {
		blocks := map[cube.Pos]string{
			origin:    "minecraft:iron_ore",
			{1, 0, 0}: "minecraft:iron_ore",
		}
		calls := 0
		got, _ := findConnected(origin, "minecraft:iron_ore", mk(blocks, nil, &calls), 128, nil)
		if len(got) != 1 || got[0].pos != (cube.Pos{1, 0, 0}) {
			t.Errorf("found %v, want only the neighbour", got)
		}
		// 26 neighbours of origin are asked about. Of the 26 neighbours of
		// (1,0,0), 17 were already visited around origin and 9 are new.
		if calls != 35 {
			t.Errorf("getBlock called %d times, want 35", calls)
		}
	})
}

func TestRollDropsOres(t *testing.T) {
	t.Parallel()
	type dr struct {
		item  string
		count int
	}
	check := func(name string, got []itemDrop, want ...itemDrop) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
	check("iron plain", rollDrops("minecraft:iron_ore", false, 0, rng(0.99)), itemDrop{"minecraft:raw_iron", 1})
	check("iron silk", rollDrops("minecraft:deepslate_iron_ore", true, 3, rng(0.99)), itemDrop{"minecraft:deepslate_iron_ore", 1})
	check("iron fortune low", rollDrops("minecraft:iron_ore", false, 3, rng(0.0)), itemDrop{"minecraft:raw_iron", 1})
	check("iron fortune high", rollDrops("minecraft:iron_ore", false, 3, rng(0.99)), itemDrop{"minecraft:raw_iron", 4})
	check("iron fortune II", rollDrops("minecraft:deepslate_iron_ore", false, 2, rng(0.5)), itemDrop{"minecraft:raw_iron", 2}) // floor(0.5*4)-1 = 1
	check("copper plain", rollDrops("minecraft:copper_ore", false, 0, rng(0.0)), itemDrop{"minecraft:raw_copper", 2})
	check("copper fortune I", rollDrops("minecraft:copper_ore", false, 1, rng(0.99, 0.99)), itemDrop{"minecraft:raw_copper", 10})
	check("coal fortune I", rollDrops("minecraft:coal_ore", false, 1, rng(0.99)), itemDrop{"minecraft:coal", 2})
	check("diamond plain", rollDrops("minecraft:diamond_ore", false, 0, rng(0.3)), itemDrop{"minecraft:diamond", 1})
	check("redstone discrete", rollDrops("minecraft:redstone_ore", false, 2, rng(0.99)), itemDrop{"minecraft:redstone", 7})
	check("redstone discrete low", rollDrops("minecraft:redstone_ore", false, 2, rng(0.0)), itemDrop{"minecraft:redstone", 4})
	check("lit redstone silk", rollDrops("minecraft:lit_redstone_ore", true, 0, rng(0.0)), itemDrop{"minecraft:redstone_ore", 1})
	check("lit deepslate redstone silk", rollDrops("minecraft:lit_deepslate_redstone_ore", true, 0, rng(0.0)), itemDrop{"minecraft:deepslate_redstone_ore", 1})
	check("lapis plain", rollDrops("minecraft:lapis_ore", false, 0, rng(0.5)), itemDrop{"minecraft:lapis_lazuli", 7})
	check("nether gold plain", rollDrops("minecraft:nether_gold_ore", false, 0, rng(0.5)), itemDrop{"minecraft:gold_nugget", 4})
	check("quartz plain", rollDrops("minecraft:quartz_ore", false, 0, rng(0.0)), itemDrop{"minecraft:quartz", 1})
	check("debris fortune", rollDrops("minecraft:ancient_debris", false, 3, rng(0.99)), itemDrop{"minecraft:ancient_debris", 1})
	check("debris silk", rollDrops("minecraft:ancient_debris", true, 0, rng(0.99)), itemDrop{"minecraft:ancient_debris", 1})
}

func TestRollDropsOther(t *testing.T) {
	t.Parallel()
	check := func(name string, got []itemDrop, want ...itemDrop) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
	check("oak log", rollDrops("minecraft:oak_log", true, 3, rng(0.0)), itemDrop{"minecraft:oak_log", 1})
	check("clay plain", rollDrops("minecraft:clay", false, 0, rng(0.0)), itemDrop{"minecraft:clay_ball", 4})
	check("clay silk", rollDrops("minecraft:clay", true, 0, rng(0.0)), itemDrop{"minecraft:clay", 1})
	check("sand", rollDrops("minecraft:sand", false, 0, rng(0.0)), itemDrop{"minecraft:sand", 1})
	check("red sand", rollDrops("minecraft:red_sand", true, 0, rng(0.0)), itemDrop{"minecraft:red_sand", 1})
	check("gravel plain flint", rollDrops("minecraft:gravel", false, 0, rng(0.05)), itemDrop{"minecraft:flint", 1})
	check("gravel plain no flint", rollDrops("minecraft:gravel", false, 0, rng(0.10)), itemDrop{"minecraft:gravel", 1})
	check("gravel fortune I", rollDrops("minecraft:gravel", false, 1, rng(0.14)), itemDrop{"minecraft:flint", 1})
	check("gravel fortune III", rollDrops("minecraft:gravel", false, 3, rng(0.999)), itemDrop{"minecraft:flint", 1})
	check("gravel silk fortune III", rollDrops("minecraft:gravel", true, 3, rng(0.999)), itemDrop{"minecraft:gravel", 1})

	check("wheat plain all seeds", rollDrops("minecraft:wheat", false, 0, rng(0.0)),
		itemDrop{"minecraft:wheat", 1}, itemDrop{"minecraft:wheat_seeds", 3})
	check("wheat plain no seeds", rollDrops("minecraft:wheat", false, 0, rng(0.9)),
		itemDrop{"minecraft:wheat", 1})
	check("wheat fortune I", rollDrops("minecraft:wheat", false, 1, rng(0.0, 0.9, 0.0, 0.9)),
		itemDrop{"minecraft:wheat", 1}, itemDrop{"minecraft:wheat_seeds", 2})
	check("beetroot", rollDrops("minecraft:beetroot", false, 0, rng(0.0)),
		itemDrop{"minecraft:beetroot", 1}, itemDrop{"minecraft:beetroot_seeds", 3})
	check("carrots fortune I", rollDrops("minecraft:carrots", false, 1, rng(0.0, 0.0, 0.0, 0.9, 0.9)),
		itemDrop{"minecraft:carrot", 3})
	check("potatoes poison", rollDrops("minecraft:potatoes", false, 0, rng(0.9, 0.9, 0.9, 0.01)),
		itemDrop{"minecraft:potato", 1}, itemDrop{"minecraft:poisonous_potato", 1})
	check("nether wart", rollDrops("minecraft:nether_wart", false, 0, rng(0.0)), itemDrop{"minecraft:nether_wart", 2})
	check("nether wart fortune II", rollDrops("minecraft:nether_wart", false, 2, rng(0.99)), itemDrop{"minecraft:nether_wart", 6})
	check("torchflower fortune", rollDrops("minecraft:torchflower_crop", false, 3, rng(0.0)), itemDrop{"minecraft:torchflower", 1})
	check("pitcher fortune", rollDrops("minecraft:pitcher_crop", false, 3, rng(0.0)), itemDrop{"minecraft:pitcher_plant", 1})
	check("unknown", rollDrops("minecraft:stone", false, 0, rng(0.0)))
}

func TestRollExperience(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		id   string
		silk bool
		r    *scriptedRng
		want int
	}{
		{"iron none", "minecraft:iron_ore", false, rng(0.99), 0},
		{"coal min", "minecraft:coal_ore", false, rng(0.0), 0},
		{"coal max", "minecraft:coal_ore", false, rng(0.99), 2},
		{"diamond min", "minecraft:diamond_ore", false, rng(0.0), 3},
		{"diamond max", "minecraft:diamond_ore", false, rng(0.99), 7},
		{"diamond silk", "minecraft:diamond_ore", true, rng(0.99), 0},
		{"lapis middle", "minecraft:lapis_ore", false, rng(0.5), 4},
		{"redstone", "minecraft:redstone_ore", false, rng(0.0), 1},
		{"quartz", "minecraft:quartz_ore", false, rng(0.0), 2},
		{"stone", "minecraft:stone", false, rng(0.99), 0},
	}
	for _, c := range cases {
		if got := rollExperience(c.id, c.silk, c.r); got != c.want {
			t.Errorf("%s: rollExperience = %d, want %d", c.name, got, c.want)
		}
	}
}

func TestRollLeafDrops(t *testing.T) {
	t.Parallel()
	check := func(name string, got []itemDrop, want ...itemDrop) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
	check("oak all", rollLeafDrops("minecraft:oak_leaves", rng(0.0, 0.0, 0.0)),
		itemDrop{"minecraft:oak_sapling", 1}, itemDrop{"minecraft:stick", 1}, itemDrop{"minecraft:apple", 1})
	check("oak two sticks", rollLeafDrops("minecraft:oak_leaves", rng(0.0, 0.01, 0.5, 0.99)),
		itemDrop{"minecraft:oak_sapling", 1}, itemDrop{"minecraft:stick", 2})
	check("spruce sapling and stick", rollLeafDrops("minecraft:spruce_leaves", rng(0.01, 0.01, 0.0)),
		itemDrop{"minecraft:spruce_sapling", 1}, itemDrop{"minecraft:stick", 1})
	check("jungle near miss", rollLeafDrops("minecraft:jungle_leaves", rng(0.03, 0.5)))
	check("jungle hit", rollLeafDrops("minecraft:jungle_leaves", rng(0.02, 0.5)), itemDrop{"minecraft:jungle_sapling", 1})
	check("dark oak near miss", rollLeafDrops("minecraft:dark_oak_leaves", rng(0.1, 0.5)))
	check("dark oak hit", rollLeafDrops("minecraft:dark_oak_leaves", rng(0.09, 0.5)), itemDrop{"minecraft:dark_oak_sapling", 1})
	check("dark oak hit apple stick", rollLeafDrops("minecraft:dark_oak_leaves", rng(0.05, 0.01, 0.5, 0.004)),
		itemDrop{"minecraft:dark_oak_sapling", 1}, itemDrop{"minecraft:stick", 2}, itemDrop{"minecraft:apple", 1})
	check("poplar", rollLeafDrops("minecraft:red_poplar_leaves", rng(0.0, 0.0, 0.0)),
		itemDrop{"minecraft:poplar_sapling", 1}, itemDrop{"minecraft:stick", 1})
	check("unknown leaf", rollLeafDrops("minecraft:stone", rng(0.0)))
}

func TestTotalOrdered(t *testing.T) {
	t.Parallel()
	var tot totalOrdered
	tot.add("b", 1)
	tot.add("a", 2)
	tot.add("b", 0)
	tot.add("c", -1)
	tot.add("b", 3)
	tot.add("d", 1)
	if !slices.Equal(tot.keys, []string{"b", "a", "d"}) {
		t.Errorf("keys %v, want [b a d]", tot.keys)
	}
	if tot.counts["b"] != 4 || tot.counts["a"] != 2 || tot.counts["d"] != 1 {
		t.Errorf("counts %v", tot.counts)
	}
}

func TestActionBarMessage(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name                   string
		kind                   blockKind
		mined, xp              int
		creative, trunc, broke bool
		limit                  int
		want                   string
	}{
		{"ore", kindOre, 3, 0, false, false, false, limitOre, "\u00a7aVein Miner: 4 blok"},
		{"soil label", kindSoil, 0, 0, false, false, false, limitSoil, "\u00a7aVein Miner: 1 blok"},
		{"tree", kindTree, 5, 0, false, false, false, limitTree, "\u00a7aTree Capitator: 6 blok"},
		{"crop", kindCrop, 1, 0, false, false, false, limitCrop, "\u00a7aCrop Harvester: 2 blok"},
		{"xp", kindOre, 2, 12, false, false, false, limitOre, "\u00a7aVein Miner: 3 blok \u00a7b+12 XP"},
		{"creative no xp", kindOre, 2, 12, true, false, false, limitOre, "\u00a7aVein Miner: 3 blok"},
		{"cap", kindOre, limitOre - 1, 0, false, true, false, limitOre, "\u00a7aVein Miner: 128 blok \u00a7e(batas maks 128)"},
		{"truncated but not at cap", kindOre, 5, 0, false, true, false, limitOre, "\u00a7aVein Miner: 6 blok"},
		{"broke", kindTree, 2, 0, false, false, true, limitTree, "\u00a7aTree Capitator: 3 blok \u00a7c\u2014 alat rusak!"},
		{"all suffixes", kindOre, limitOre - 1, 4, false, true, true, limitOre, "\u00a7aVein Miner: 128 blok \u00a7b+4 XP \u00a7e(batas maks 128) \u00a7c\u2014 alat rusak!"},
	}
	for _, c := range cases {
		if got := actionBarMessage(c.kind, c.mined, c.xp, c.creative, c.trunc, c.limit, c.broke); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

func TestFlashCodesAndFormat(t *testing.T) {
	t.Parallel()
	want := map[int]string{
		0: "", 1: "\u00a7a\u00a70", 5: "\u00a7a\u00a74", 6: "\u00a7b\u00a70", 10: "\u00a7b\u00a74",
		11: "\u00a7c\u00a70", 15: "\u00a7c\u00a74", 16: "\u00a7d\u00a70", 20: "\u00a7d\u00a74",
	}
	for i, w := range want {
		if flashCodes[i] != w {
			t.Errorf("flashCodes[%d] = %q, want %q", i, flashCodes[i], w)
		}
	}
	if len(flashCodes) != 21 {
		t.Errorf("len(flashCodes) = %d, want 21", len(flashCodes))
	}
	for _, c := range []struct {
		v    float32
		want string
	}{{5, "5"}, {0, "0"}, {3.8, "3.8"}, {0.5, "0.5"}, {4.2, "4.2"}, {20, "20"}, {1.2, "1.2"}} {
		if got := formatSaturation(c.v); got != c.want {
			t.Errorf("formatSaturation(%v) = %q, want %q", c.v, got, c.want)
		}
	}
}
