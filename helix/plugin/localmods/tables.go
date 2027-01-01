package localmods

import (
	"math"
	"strconv"
	"strings"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/itemname"
	"github.com/helix-bedrock/helix-data/statename"
)

// Block name fragments and string state values the tables use.
const (
	blockNamespace = "minecraft:"
	litOrePrefix   = "minecraft:lit_"
	poplarLeaves   = "minecraft:poplar_leaves"
	stateTrue      = "true"
)

// Group names shared by the chain tables and the sounds of their blocks.
const (
	groupCoal          = "coal"
	groupIron          = "iron"
	groupCopper        = "copper"
	groupGold          = "gold"
	groupRedstone      = "redstone"
	groupLapis         = "lapis"
	groupDiamond       = "diamond"
	groupEmerald       = "emerald"
	groupNetherGold    = "nether_gold"
	groupQuartz        = "quartz"
	groupAncientDebris = "ancient_debris"
	groupSand          = "sand"
	groupGravel        = "gravel"
	groupClay          = "clay"
	groupWheat         = "wheat"
	groupCarrots       = "carrots"
	groupPotatoes      = "potatoes"
	groupBeetroot      = "beetroot"
	groupNetherWart    = "nether_wart"
	groupTorchflower   = "torchflower"
	groupBamboo        = "bamboo"
)

// Tree species groups of logs, wood, stems and leaves.
const (
	speciesOak      = "oak"
	speciesSpruce   = "spruce"
	speciesBirch    = "birch"
	speciesJungle   = "jungle"
	speciesAcacia   = "acacia"
	speciesDarkOak  = "dark_oak"
	speciesMangrove = "mangrove"
	speciesCherry   = "cherry"
	speciesPaleOak  = "pale_oak"
	speciesPoplar   = "poplar"
	speciesCrimson  = "crimson"
	speciesWarped   = "warped"
)

// Log suffix names and tool names in item IDs.
const (
	logSuffix    = "log"
	woodSuffix   = "wood"
	stemSuffix   = "stem"
	hyphaeSuffix = "hyphae"
)

const (
	tierWooden    = "wooden"
	tierGolden    = "golden"
	tierStone     = "stone"
	tierIron      = "iron"
	tierDiamond   = "diamond"
	tierNetherite = "netherite"
)

const (
	suffixPickaxe = "_pickaxe"
	suffixAxe     = "_axe"
	suffixShovel  = "_shovel"
	suffixHoe     = "_hoe"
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
	{groupCoal, []string{blockname.CoalOre, blockname.DeepslateCoalOre}, 0, itemname.Coal, 1, 1, true, 0, 2, false},
	{groupIron, []string{blockname.IronOre, blockname.DeepslateIronOre}, 1, itemname.RawIron, 1, 1, true, 0, 0, false},
	{groupCopper, []string{blockname.CopperOre, blockname.DeepslateCopperOre}, 1, itemname.RawCopper, 2, 5, true, 0, 0, false},
	{groupGold, []string{blockname.GoldOre, blockname.DeepslateGoldOre}, 2, itemname.RawGold, 1, 1, true, 0, 0, false},
	{groupRedstone, []string{blockname.RedstoneOre, blockname.DeepslateRedstoneOre, blockname.LitRedstoneOre, blockname.LitDeepslateRedstoneOre}, 2, itemname.Redstone, 4, 5, true, 1, 5, true},
	{groupLapis, []string{blockname.LapisOre, blockname.DeepslateLapisOre}, 1, itemname.LapisLazuli, 4, 9, true, 2, 5, false},
	{groupDiamond, []string{blockname.DiamondOre, blockname.DeepslateDiamondOre}, 2, itemname.Diamond, 1, 1, true, 3, 7, false},
	{groupEmerald, []string{blockname.EmeraldOre, blockname.DeepslateEmeraldOre}, 2, itemname.Emerald, 1, 1, true, 3, 7, false},
	{groupNetherGold, []string{blockname.NetherGoldOre}, 0, itemname.GoldNugget, 2, 6, true, 0, 1, false},
	{groupQuartz, []string{blockname.QuartzOre}, 0, itemname.Quartz, 1, 1, true, 2, 5, false},
	{groupAncientDebris, []string{blockname.AncientDebris}, 3, blockname.AncientDebris, 1, 1, false, 0, 0, false},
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
				silkItem:        strings.Replace(id, litOrePrefix, blockNamespace, 1),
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
	for _, species := range []string{speciesOak, speciesSpruce, speciesBirch, speciesJungle, speciesAcacia, speciesDarkOak, speciesMangrove, speciesCherry, speciesPaleOak, speciesPoplar} {
		for _, suffix := range []string{logSuffix, woodSuffix} {
			out[blockNamespace+species+"_"+suffix] = logDef{group: species}
		}
	}
	for _, species := range []string{speciesCrimson, speciesWarped} {
		for _, suffix := range []string{stemSuffix, hyphaeSuffix} {
			out[blockNamespace+species+"_"+suffix] = logDef{group: species}
		}
	}
	out[blockname.BambooBlock] = logDef{group: groupBamboo}
	return out
}

// treeLeaves are the leaf blocks cleared for each tree group.
var treeLeaves = map[string][]string{
	speciesOak:      {blockname.OakLeaves, blockname.AzaleaLeaves, blockname.AzaleaLeavesFlowered},
	speciesSpruce:   {blockname.SpruceLeaves},
	speciesBirch:    {blockname.BirchLeaves},
	speciesJungle:   {blockname.JungleLeaves},
	speciesAcacia:   {blockname.AcaciaLeaves},
	speciesDarkOak:  {blockname.DarkOakLeaves},
	speciesMangrove: {blockname.MangroveLeaves},
	speciesCherry:   {blockname.CherryLeaves},
	speciesPaleOak:  {blockname.PaleOakLeaves},
	speciesPoplar:   {poplarLeaves, blockname.RedPoplarLeaves, blockname.OrangePoplarLeaves, blockname.YellowPoplarLeaves},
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
	blockname.OakLeaves:            {sapling: blockname.OakSapling, saplingChance: 0.05, apple: true},
	blockname.SpruceLeaves:         {sapling: blockname.SpruceSapling, saplingChance: 0.05},
	blockname.BirchLeaves:          {sapling: blockname.BirchSapling, saplingChance: 0.05},
	blockname.JungleLeaves:         {sapling: blockname.JungleSapling, saplingChance: 0.025},
	blockname.AcaciaLeaves:         {sapling: blockname.AcaciaSapling, saplingChance: 0.05},
	blockname.DarkOakLeaves:        {sapling: blockname.DarkOakSapling, saplingChance: darkOakSaplingChance, apple: true},
	blockname.MangroveLeaves:       {sapling: blockname.MangrovePropagule, saplingChance: 0.05},
	blockname.CherryLeaves:         {sapling: blockname.CherrySapling, saplingChance: 0.05},
	blockname.PaleOakLeaves:        {sapling: blockname.PaleOakSapling, saplingChance: 0.05},
	blockname.AzaleaLeaves:         {sapling: blockname.Azalea, saplingChance: 0.05},
	blockname.AzaleaLeavesFlowered: {sapling: blockname.FloweringAzalea, saplingChance: 0.05},
	poplarLeaves:                   {sapling: blockname.PoplarSapling, saplingChance: 0.05},
	blockname.RedPoplarLeaves:      {sapling: blockname.PoplarSapling, saplingChance: 0.05},
	blockname.OrangePoplarLeaves:   {sapling: blockname.PoplarSapling, saplingChance: 0.05},
	blockname.YellowPoplarLeaves:   {sapling: blockname.PoplarSapling, saplingChance: 0.05},
}

// soilDef is a soil block's group.
type soilDef struct {
	group string
}

var soils = map[string]soilDef{
	blockname.Sand:    {group: groupSand},
	blockname.RedSand: {group: groupSand},
	blockname.Gravel:  {group: groupGravel},
	blockname.Clay:    {group: groupClay},
}

// cropDef is a hoe-harvestable crop: the state that holds growth and the ripe value.
type cropDef struct {
	group     string
	state     string
	ripe      float64
	lowerOnly bool
}

var crops = map[string]cropDef{
	blockname.Wheat:           {group: groupWheat, state: statename.Growth, ripe: 7},
	blockname.Carrots:         {group: groupCarrots, state: statename.Growth, ripe: 7},
	blockname.Potatoes:        {group: groupPotatoes, state: statename.Growth, ripe: 7},
	blockname.Beetroot:        {group: groupBeetroot, state: statename.Growth, ripe: 7},
	blockname.NetherWart:      {group: groupNetherWart, state: statename.Age, ripe: 3},
	blockname.TorchflowerCrop: {group: groupTorchflower, state: statename.Growth, ripe: 1},
	blockname.PitcherCrop:     {group: pitcherGroup, state: statename.Growth, ripe: 4, lowerOnly: true},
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

// truthyState is the script's truthyState: exactly true, 1 or stateTrue. Helix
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
		return x == stateTrue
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
	if crop.lowerOnly && truthyState(states[statename.UpperBlockBit]) {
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
	tierWooden:    0,
	tierGolden:    0,
	tierStone:     1,
	tierIron:      2,
	tierDiamond:   3,
	tierNetherite: 4,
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
	case strings.HasSuffix(name, suffixPickaxe):
		prefix := strings.TrimSuffix(name, suffixPickaxe)
		if tier, ok := pickaxeTiers[prefix]; ok {
			return toolInfo{kind: toolPickaxe, tier: tier}, true
		}
		return toolInfo{kind: toolPickaxe, tier: 3}, true
	case strings.HasSuffix(name, suffixAxe):
		return toolInfo{kind: toolAxe}, true
	case strings.HasSuffix(name, suffixShovel):
		return toolInfo{kind: toolShovel}, true
	case strings.HasSuffix(name, suffixHoe):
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
		case blockname.Clay:
			if silkTouch {
				return []itemDrop{{item: blockname.Clay, count: 1}}
			}
			return []itemDrop{{item: itemname.ClayBall, count: 4}}
		case blockname.Gravel:
			if !silkTouch && rng.Float64() < flintChance[min(max(cleanFortune(fortune), 0), 3)] {
				return []itemDrop{{item: itemname.Flint, count: 1}}
			}
			return []itemDrop{{item: blockname.Gravel, count: 1}}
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
	case blockname.Wheat:
		drops = []itemDrop{
			{item: blockname.Wheat, count: 1},
			{item: itemname.WheatSeeds, count: binomial(rng, 3+lvl, seedChance)},
		}
	case blockname.Beetroot:
		drops = []itemDrop{
			{item: blockname.Beetroot, count: 1},
			{item: itemname.BeetrootSeeds, count: binomial(rng, 3+lvl, seedChance)},
		}
	case blockname.Carrots:
		drops = []itemDrop{{
			item:  itemname.Carrot,
			count: randInt(rng, 1, 1+lvl) + binomial(rng, 3+lvl, seedChance),
		}}
	case blockname.Potatoes:
		drops = []itemDrop{{
			item:  itemname.Potato,
			count: randInt(rng, 1, 1+lvl) + binomial(rng, 3+lvl, seedChance),
		}}
		if rng.Float64() < 0.02 {
			drops = append(drops, itemDrop{item: itemname.PoisonousPotato, count: 1})
		}
	case blockname.NetherWart:
		drops = []itemDrop{{item: blockname.NetherWart, count: randInt(rng, 2, 4+lvl)}}
	case blockname.TorchflowerCrop:
		drops = []itemDrop{{item: blockname.Torchflower, count: 1}}
	case blockname.PitcherCrop:
		drops = []itemDrop{{item: blockname.PitcherPlant, count: 1}}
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
		drops = append(drops, itemDrop{item: itemname.Stick, count: randInt(rng, 1, 2)})
	}
	if def.apple && rng.Float64() < 0.005 {
		drops = append(drops, itemDrop{item: itemname.Apple, count: 1})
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
