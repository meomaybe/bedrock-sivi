package localmods

import (
	"math"
	"strconv"
	"strings"
)

// Chain limits, including the block the player broke first. Ported from
// Vein Miner + Tree Capitator logic.js LIMITS.
const (
	limitOre    = 128
	limitSoil   = 128
	limitTree   = 640
	limitCrop   = 96
	limitLeaves = 768
)

// blockKind is the class of a chainable block.
type blockKind uint8

const (
	kindOre blockKind = iota + 1
	kindTree
	kindSoil
	kindCrop
)

// blockClass is what a block name classifies as.
type blockClass struct {
	kind  blockKind
	group string
}

// oreDef describes one ore's drops and requirements.
type oreDef struct {
	group           string
	tier            int
	item            string
	min, max        int
	fortune         bool
	silkItem        string
	xpMin, xpMax    int
	discreteFortune bool
}

// oreGroupDef lists the blocks of one ore group.
type oreGroupDef struct {
	group           string
	blocks          []string
	tier            int
	item            string
	min, max        int
	fortune         bool
	xpMin, xpMax    int
	discreteFortune bool
}

var oreGroupDefs = []oreGroupDef{
	{"coal", []string{"minecraft:coal_ore", "minecraft:deepslate_coal_ore"}, 0, "minecraft:coal", 1, 1, true, 0, 2, false},
	{"iron", []string{"minecraft:iron_ore", "minecraft:deepslate_iron_ore"}, 1, "minecraft:raw_iron", 1, 1, true, 0, 0, false},
	{"copper", []string{"minecraft:copper_ore", "minecraft:deepslate_copper_ore"}, 1, "minecraft:raw_copper", 2, 5, true, 0, 0, false},
	{"gold", []string{"minecraft:gold_ore", "minecraft:deepslate_gold_ore"}, 2, "minecraft:raw_gold", 1, 1, true, 0, 0, false},
	{"redstone", []string{"minecraft:redstone_ore", "minecraft:deepslate_redstone_ore", "minecraft:lit_redstone_ore", "minecraft:lit_deepslate_redstone_ore"}, 2, "minecraft:redstone", 4, 5, true, 1, 5, true},
	{"lapis", []string{"minecraft:lapis_ore", "minecraft:deepslate_lapis_ore"}, 1, "minecraft:lapis_lazuli", 4, 9, true, 2, 5, false},
	{"diamond", []string{"minecraft:diamond_ore", "minecraft:deepslate_diamond_ore"}, 2, "minecraft:diamond", 1, 1, true, 3, 7, false},
	{"emerald", []string{"minecraft:emerald_ore", "minecraft:deepslate_emerald_ore"}, 2, "minecraft:emerald", 1, 1, true, 3, 7, false},
	{"nether_gold", []string{"minecraft:nether_gold_ore"}, 0, "minecraft:gold_nugget", 2, 6, true, 0, 1, false},
	{"quartz", []string{"minecraft:quartz_ore"}, 0, "minecraft:quartz", 1, 1, true, 2, 5, false},
	{"ancient_debris", []string{"minecraft:ancient_debris"}, 3, "minecraft:ancient_debris", 1, 1, false, 0, 0, false},
}

var ores = buildOres()

func buildOres() map[string]oreDef {
	out := make(map[string]oreDef)
	for _, g := range oreGroupDefs {
		for _, id := range g.blocks {
			out[id] = oreDef{
				group:           g.group,
				tier:            g.tier,
				item:            g.item,
				min:             g.min,
				max:             g.max,
				fortune:         g.fortune,
				silkItem:        strings.Replace(id, "minecraft:lit_", "minecraft:", 1),
				xpMin:           g.xpMin,
				xpMax:           g.xpMax,
				discreteFortune: g.discreteFortune,
			}
		}
	}
	return out
}

// logDef is a log, wood, stem, hyphae or bamboo block's tree group.
type logDef struct {
	group string
}

var logs = buildLogs()

func buildLogs() map[string]logDef {
	out := make(map[string]logDef)
	for _, species := range []string{"oak", "spruce", "birch", "jungle", "acacia", "dark_oak", "mangrove", "cherry", "pale_oak", "poplar"} {
		for _, suffix := range []string{"log", "wood"} {
			out["minecraft:"+species+"_"+suffix] = logDef{group: species}
		}
	}
	for _, species := range []string{"crimson", "warped"} {
		for _, suffix := range []string{"stem", "hyphae"} {
			out["minecraft:"+species+"_"+suffix] = logDef{group: species}
		}
	}
	out["minecraft:bamboo_block"] = logDef{group: "bamboo"}
	return out
}

// treeLeaves are the leaf blocks cleared for each tree group.
var treeLeaves = map[string][]string{
	"oak":      {"minecraft:oak_leaves", "minecraft:azalea_leaves", "minecraft:azalea_leaves_flowered"},
	"spruce":   {"minecraft:spruce_leaves"},
	"birch":    {"minecraft:birch_leaves"},
	"jungle":   {"minecraft:jungle_leaves"},
	"acacia":   {"minecraft:acacia_leaves"},
	"dark_oak": {"minecraft:dark_oak_leaves"},
	"mangrove": {"minecraft:mangrove_leaves"},
	"cherry":   {"minecraft:cherry_leaves"},
	"pale_oak": {"minecraft:pale_oak_leaves"},
	"poplar":   {"minecraft:poplar_leaves", "minecraft:red_poplar_leaves", "minecraft:orange_poplar_leaves", "minecraft:yellow_poplar_leaves"},
}

// allowedLeaves is treeLeaves as sets, built once.
var allowedLeaves = func() map[string]map[string]struct{} {
	out := make(map[string]map[string]struct{}, len(treeLeaves))
	for group, leaves := range treeLeaves {
		set := make(map[string]struct{}, len(leaves))
		for _, name := range leaves {
			set[name] = struct{}{}
		}
		out[group] = set
	}
	return out
}()

// darkOakSaplingChance is the sapling drop chance of dark oak leaves. Vanilla uses 0.05 like
// the other trees; it is doubled here because dark oak saplings were too scarce in play.
const darkOakSaplingChance = 0.1

// leafDef is one leaf block's decay drops.
type leafDef struct {
	sapling       string
	saplingChance float64
	apple         bool
}

var leafDrops = map[string]leafDef{
	"minecraft:oak_leaves":             {sapling: "minecraft:oak_sapling", saplingChance: 0.05, apple: true},
	"minecraft:spruce_leaves":          {sapling: "minecraft:spruce_sapling", saplingChance: 0.05},
	"minecraft:birch_leaves":           {sapling: "minecraft:birch_sapling", saplingChance: 0.05},
	"minecraft:jungle_leaves":          {sapling: "minecraft:jungle_sapling", saplingChance: 0.025},
	"minecraft:acacia_leaves":          {sapling: "minecraft:acacia_sapling", saplingChance: 0.05},
	"minecraft:dark_oak_leaves":        {sapling: "minecraft:dark_oak_sapling", saplingChance: darkOakSaplingChance, apple: true},
	"minecraft:mangrove_leaves":        {sapling: "minecraft:mangrove_propagule", saplingChance: 0.05},
	"minecraft:cherry_leaves":          {sapling: "minecraft:cherry_sapling", saplingChance: 0.05},
	"minecraft:pale_oak_leaves":        {sapling: "minecraft:pale_oak_sapling", saplingChance: 0.05},
	"minecraft:azalea_leaves":          {sapling: "minecraft:azalea", saplingChance: 0.05},
	"minecraft:azalea_leaves_flowered": {sapling: "minecraft:flowering_azalea", saplingChance: 0.05},
	"minecraft:poplar_leaves":          {sapling: "minecraft:poplar_sapling", saplingChance: 0.05},
	"minecraft:red_poplar_leaves":      {sapling: "minecraft:poplar_sapling", saplingChance: 0.05},
	"minecraft:orange_poplar_leaves":   {sapling: "minecraft:poplar_sapling", saplingChance: 0.05},
	"minecraft:yellow_poplar_leaves":   {sapling: "minecraft:poplar_sapling", saplingChance: 0.05},
}

// soilDef is a soil block's group.
type soilDef struct {
	group string
}

var soils = map[string]soilDef{
	"minecraft:sand":     {group: "sand"},
	"minecraft:red_sand": {group: "sand"},
	"minecraft:gravel":   {group: "gravel"},
	"minecraft:clay":     {group: "clay"},
}

// cropDef is a hoe-harvestable crop: the state that holds growth and the ripe value.
type cropDef struct {
	group     string
	state     string
	ripe      float64
	lowerOnly bool
}

var crops = map[string]cropDef{
	"minecraft:wheat":            {group: "wheat", state: "growth", ripe: 7},
	"minecraft:carrots":          {group: "carrots", state: "growth", ripe: 7},
	"minecraft:potatoes":         {group: "potatoes", state: "growth", ripe: 7},
	"minecraft:beetroot":         {group: "beetroot", state: "growth", ripe: 7},
	"minecraft:nether_wart":      {group: "nether_wart", state: "age", ripe: 3},
	"minecraft:torchflower_crop": {group: "torchflower", state: "growth", ripe: 1},
	"minecraft:pitcher_crop":     {group: "pitcher", state: "growth", ripe: 4, lowerOnly: true},
}

// classify maps a block name to its chain class.
func classify(blockID string) (blockClass, bool) {
	if o, ok := ores[blockID]; ok {
		return blockClass{kind: kindOre, group: o.group}, true
	}
	if l, ok := logs[blockID]; ok {
		return blockClass{kind: kindTree, group: l.group}, true
	}
	if s, ok := soils[blockID]; ok {
		return blockClass{kind: kindSoil, group: s.group}, true
	}
	if c, ok := crops[blockID]; ok {
		return blockClass{kind: kindCrop, group: c.group}, true
	}
	return blockClass{}, false
}

// truthyState is the script's truthyState: exactly true, 1 or "true". Helix
// holds boolean-like block states as 0/1 numbers, so every integer type counts.
func truthyState(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case uint8:
		return x == 1
	case uint16:
		return x == 1
	case uint32:
		return x == 1
	case uint64:
		return x == 1
	case int8:
		return x == 1
	case int16:
		return x == 1
	case int32:
		return x == 1
	case int64:
		return x == 1
	case int:
		return x == 1
	case string:
		return x == "true"
	}
	return false
}

// stateNumber reads a block state as a number, as JavaScript's Number() does
// for the values block states hold.
func stateNumber(v any) (float64, bool) {
	switch x := v.(type) {
	case int32:
		return float64(x), true
	case uint8:
		return float64(x), true
	case int16:
		return float64(x), true
	case uint16:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint32:
		return float64(x), true
	case uint64:
		return float64(x), true
	case float32:
		return float64(x), true
	case float64:
		return x, true
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	}
	return 0, false
}

// isMatureCrop reports whether a crop block is fully grown. A pitcher crop
// only counts on its lower half.
func isMatureCrop(blockID string, states map[string]any) bool {
	crop, ok := crops[blockID]
	if !ok {
		return false
	}
	if crop.lowerOnly && truthyState(states["upper_block_bit"]) {
		return false
	}
	value, ok := stateNumber(states[crop.state])
	return ok && value >= crop.ripe
}

// toolKind is what a hold item does for chaining.
type toolKind uint8

const (
	toolPickaxe toolKind = iota + 1
	toolAxe
	toolShovel
	toolHoe
)

// toolInfo describes a chaining tool.
type toolInfo struct {
	kind toolKind
	tier int
}

var pickaxeTiers = map[string]int{
	"wooden":    0,
	"golden":    0,
	"stone":     1,
	"iron":      2,
	"diamond":   3,
	"netherite": 4,
}

// toolOf returns the tool class of an item name, if any. Unknown pickaxes
// (add-on names) count as diamond tier.
func toolOf(itemID string) (toolInfo, bool) {
	if itemID == "" {
		return toolInfo{}, false
	}
	name := itemID
	if i := strings.LastIndexByte(name, ':'); i >= 0 {
		name = name[i+1:]
	}
	switch {
	case strings.HasSuffix(name, "_pickaxe"):
		prefix := strings.TrimSuffix(name, "_pickaxe")
		if tier, ok := pickaxeTiers[prefix]; ok {
			return toolInfo{kind: toolPickaxe, tier: tier}, true
		}
		return toolInfo{kind: toolPickaxe, tier: 3}, true
	case strings.HasSuffix(name, "_axe"):
		return toolInfo{kind: toolAxe}, true
	case strings.HasSuffix(name, "_shovel"):
		return toolInfo{kind: toolShovel}, true
	case strings.HasSuffix(name, "_hoe"):
		return toolInfo{kind: toolHoe}, true
	}
	return toolInfo{}, false
}

// canChain reports whether the tool may chain-mine the block. Crops also
// need the origin block itself to be mature.
func canChain(itemID, blockID string) bool {
	tool, ok := toolOf(itemID)
	if !ok {
		return false
	}
	cls, ok := classify(blockID)
	if !ok {
		return false
	}
	switch cls.kind {
	case kindOre:
		return tool.kind == toolPickaxe && tool.tier >= ores[blockID].tier
	case kindTree:
		return tool.kind == toolAxe
	case kindSoil:
		return tool.kind == toolShovel
	case kindCrop:
		return tool.kind == toolHoe
	}
	return false
}

// floatSource is the random source the drop rolls draw from, such as the
// world region's generator.
type floatSource interface {
	Float64() float64
}

// randInt returns min..max inclusive like the script's randInt, drawing one
// value when max > min.
func randInt(rng floatSource, min, max int) int {
	if max <= min {
		return min
	}
	return min + int(math.Floor(rng.Float64()*float64(max-min+1)))
}

// binomial counts successes in trials rolls with probability p.
func binomial(rng floatSource, trials int, p float64) int {
	successes := 0
	for i := 0; i < trials; i++ {
		if rng.Float64() < p {
			successes++
		}
	}
	return successes
}

// fortuneMultiplier is Bedrock's Fortune ore multiplier: 1 + max(0, floor(rng*(level+2))-1).
func fortuneMultiplier(rng floatSource, level int) int {
	if level <= 0 {
		return 1
	}
	bonus := int(math.Floor(rng.Float64()*float64(level+2))) - 1
	if bonus < 0 {
		bonus = 0
	}
	return 1 + bonus
}

// flintChance is gravel's flint chance by Fortune level, clamped to 0..3.
var flintChance = [...]float64{0.10, 1.0 / 7.0, 0.25, 1}

// cleanFortune is max(0, floor(fortune)).
func cleanFortune(fortune int) int {
	if fortune < 0 {
		return 0
	}
	return fortune
}

// itemDrop is one rolled drop.
type itemDrop struct {
	item  string
	count int
}

// rollDrops rolls what one chain-mined block drops besides the first block.
func rollDrops(blockID string, silkTouch bool, fortune int, rng floatSource) []itemDrop {
	if ore, ok := ores[blockID]; ok {
		if silkTouch {
			return []itemDrop{{item: ore.silkItem, count: 1}}
		}
		lvl := cleanFortune(fortune)
		var count int
		if ore.fortune && ore.discreteFortune {
			count = randInt(rng, ore.min, ore.max+lvl)
		} else {
			count = randInt(rng, ore.min, ore.max)
			if ore.fortune {
				count *= fortuneMultiplier(rng, lvl)
			}
		}
		return []itemDrop{{item: ore.item, count: count}}
	}
	if _, ok := logs[blockID]; ok {
		return []itemDrop{{item: blockID, count: 1}}
	}
	if _, ok := soils[blockID]; ok {
		switch blockID {
		case "minecraft:clay":
			if silkTouch {
				return []itemDrop{{item: "minecraft:clay", count: 1}}
			}
			return []itemDrop{{item: "minecraft:clay_ball", count: 4}}
		case "minecraft:gravel":
			if !silkTouch && rng.Float64() < flintChance[min(max(cleanFortune(fortune), 0), 3)] {
				return []itemDrop{{item: "minecraft:flint", count: 1}}
			}
			return []itemDrop{{item: "minecraft:gravel", count: 1}}
		}
		return []itemDrop{{item: blockID, count: 1}}
	}
	if _, ok := crops[blockID]; ok {
		return rollCropDrops(blockID, fortune, rng)
	}
	return nil
}

// rollCropDrops rolls a mature crop's drops with Bedrock's seed chances.
func rollCropDrops(blockID string, fortune int, rng floatSource) []itemDrop {
	lvl := cleanFortune(fortune)
	const seedChance = 8.0 / 15.0
	var drops []itemDrop
	switch blockID {
	case "minecraft:wheat":
		drops = []itemDrop{
			{item: "minecraft:wheat", count: 1},
			{item: "minecraft:wheat_seeds", count: binomial(rng, 3+lvl, seedChance)},
		}
	case "minecraft:beetroot":
		drops = []itemDrop{
			{item: "minecraft:beetroot", count: 1},
			{item: "minecraft:beetroot_seeds", count: binomial(rng, 3+lvl, seedChance)},
		}
	case "minecraft:carrots":
		drops = []itemDrop{{
			item:  "minecraft:carrot",
			count: randInt(rng, 1, 1+lvl) + binomial(rng, 3+lvl, seedChance),
		}}
	case "minecraft:potatoes":
		drops = []itemDrop{{
			item:  "minecraft:potato",
			count: randInt(rng, 1, 1+lvl) + binomial(rng, 3+lvl, seedChance),
		}}
		if rng.Float64() < 0.02 {
			drops = append(drops, itemDrop{item: "minecraft:poisonous_potato", count: 1})
		}
	case "minecraft:nether_wart":
		drops = []itemDrop{{item: "minecraft:nether_wart", count: randInt(rng, 2, 4+lvl)}}
	case "minecraft:torchflower_crop":
		drops = []itemDrop{{item: "minecraft:torchflower", count: 1}}
	case "minecraft:pitcher_crop":
		drops = []itemDrop{{item: "minecraft:pitcher_plant", count: 1}}
	default:
		return nil
	}
	out := drops[:0]
	for _, d := range drops {
		if d.count > 0 {
			out = append(out, d)
		}
	}
	return out
}

// rollExperience rolls the XP one chain-mined ore block gives. Silk Touch
// gives none, and the first block's XP is the game's own.
func rollExperience(blockID string, silkTouch bool, rng floatSource) int {
	ore, ok := ores[blockID]
	if !ok || silkTouch || ore.xpMax == 0 {
		return 0
	}
	return randInt(rng, ore.xpMin, ore.xpMax)
}

// rollLeafDrops rolls one decayed leaf block's drops.
func rollLeafDrops(blockID string, rng floatSource) []itemDrop {
	def, ok := leafDrops[blockID]
	if !ok {
		return nil
	}
	var drops []itemDrop
	if def.sapling != "" && rng.Float64() < def.saplingChance {
		drops = append(drops, itemDrop{item: def.sapling, count: 1})
	}
	if rng.Float64() < 0.02 {
		drops = append(drops, itemDrop{item: "minecraft:stick", count: randInt(rng, 1, 2)})
	}
	if def.apple && rng.Float64() < 0.005 {
		drops = append(drops, itemDrop{item: "minecraft:apple", count: 1})
	}
	return drops
}

// totalOrdered totals drops by item, keeping the order each item first came in.
type totalOrdered struct {
	keys   []string
	counts map[string]int
}

// add adds n of item.
func (t *totalOrdered) add(item string, n int) {
	if n <= 0 {
		return
	}
	if t.counts == nil {
		t.counts = make(map[string]int)
	}
	if _, ok := t.counts[item]; !ok {
		t.keys = append(t.keys, item)
	}
	t.counts[item] += n
}
