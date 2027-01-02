package localmods

import (
	"math"
	"strconv"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/helix-bedrock/helix-data/statename"
	"github.com/helix-bedrock/helix/actor/player"
	"github.com/helix-bedrock/helix/game/item"
	"github.com/helix-bedrock/helix/server/registry"
	"github.com/helix-bedrock/helix/world"
	"github.com/helix-bedrock/world/cube"
)

// Leaf cleanup wave sizes and reach, from Vein Miner + Tree Capitator main.js.
const (
	leavesPerTick    = 16
	leafLogsPerTick  = 8
	leafAttachRadius = 5
	leafAttachSq     = leafAttachRadius * leafAttachRadius
)

// Sound names the chain plays.
const (
	soundBreak     = "random.break"
	soundDigStone  = "dig.stone"
	soundDigWood   = "dig.wood"
	soundDigGrass  = "dig.grass"
	soundDigSand   = "dig.sand"
	soundDigGravel = "dig.gravel"
)

// lowerOnlyCrop checks the two-block pitcher crop. The group name is "pitcher".
const pitcherGroup = "pitcher"

// connectedBlock is a block of a chain, with its block name at the time it was
// found.
type connectedBlock struct {
	pos cube.Pos
	id  string
}

// findConnected returns the chain of blocks connected to origin through any of
// the 26 neighbours, nearest first, excluding origin, with at most limit-1
// blocks. truncated says a matching block past the limit was found. accept,
// when set, must also hold for a block to be part of the chain.
func findConnected(origin cube.Pos, originID string, getBlock func(cube.Pos) (id string, states map[string]any, ok bool), limit int, accept func(id string, states map[string]any) bool) (blocks []connectedBlock, truncated bool) {
	cls, ok := classify(originID)
	if !ok {
		return nil, false
	}
	maxExtra := max(limit-1, 0)
	visited := map[cube.Pos]struct{}{origin: {}}
	queue := []connectedBlock{{pos: origin, id: originID}}
	for head := 0; head < len(queue); head++ {
		cur := queue[head].pos
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				for dz := -1; dz <= 1; dz++ {
					if dx == 0 && dy == 0 && dz == 0 {
						continue
					}
					pos := cube.Pos{cur[0] + dx, cur[1] + dy, cur[2] + dz}
					if _, seen := visited[pos]; seen {
						continue
					}
					visited[pos] = struct{}{}
					id, states, found := getBlock(pos)
					if !found || id == "" {
						continue
					}
					c, ok := classify(id)
					if !ok || c.kind != cls.kind || c.group != cls.group {
						continue
					}
					if accept != nil && !accept(id, states) {
						continue
					}
					if len(blocks) >= maxExtra {
						truncated = true
						continue
					}
					entry := connectedBlock{pos: pos, id: id}
					blocks = append(blocks, entry)
					queue = append(queue, entry)
				}
			}
		}
		if truncated && len(blocks) >= maxExtra {
			break
		}
	}
	return blocks, truncated
}

// enchantLevel is the level of an enchantment on a stack, 0 without it.
func enchantLevel(s player.ItemStack, id int16) int {
	level, ok := s.EnchantLevel(id)
	if !ok || level <= 0 {
		return 0
	}
	return int(level)
}

// each chunk of cluster drops is spawned as its own item, as the script's
// ItemStack(item, amount) loop does.
const dropStackSize = 64

// origin center, where all chain drops appear.
func blockCenter(pos cube.Pos) mgl32.Vec3 {
	return mgl32.Vec3{float32(pos[0]) + 0.5, float32(pos[1]) + 0.5, float32(pos[2]) + 0.5}
}

// onBlockDrops is the Vein Miner + Tree Capitator playerBreakBlock handler.
// It runs after vanilla wore the held item and before the engine replaces the
// broken block with air, so origin is still in the world here.
func (v *VeinMiner) onBlockDrops(e *player.BlockDropsEvent) {
	pl, r := e.Player, e.Region
	if pl == nil || r == nil {
		return
	}
	if !pl.Sneaking() {
		return
	}
	host := pl.Host()
	if host == nil {
		return
	}
	blocks := host.Registry().Blocks
	originID := blocks.Name(e.Block)
	cls, ok := classify(originID)
	if !ok {
		return
	}
	isCrop := cls.kind == kindCrop
	if isCrop && !isMatureCrop(originID, blocks.States(e.Block)) {
		return
	}

	mode := pl.GameMode()
	if mode == player.GameModeSpectator || mode == player.GameModeAdventure {
		return
	}
	creative := mode == player.GameModeCreative

	// e.Item is the held item after vanilla wore it: empty when it broke on the
	// first block. The script then refuses to chain for free.
	tool := e.Item
	if tool.Empty() || !canChain(tool.Name, originID) {
		return
	}

	origin := e.Pos
	limit := limitForKind(cls.kind)
	getBlock := func(pos cube.Pos) (string, map[string]any, bool) {
		id, ok := r.Block(pos, 0)
		if !ok {
			return "", nil, false
		}
		name := blocks.Name(id)
		if name == "" {
			return "", nil, false
		}
		if isCrop {
			return name, blocks.States(id), true
		}
		return name, nil, true
	}
	var accept func(string, map[string]any) bool
	if isCrop {
		accept = isMatureCrop
	}
	cells, truncated := findConnected(origin, originID, getBlock, limit, accept)
	if len(cells) == 0 {
		// A single-log tree has nothing to chain, but its leaves still go.
		if cls.kind == kindTree {
			v.startLeafCleanup(r, host, []cube.Pos{origin}, cls.group, !creative, origin)
		}
		return
	}

	silkTouch := enchantLevel(tool, item.EnchantSilkTouch) > 0
	fortune := enchantLevel(tool, item.EnchantFortune)
	unbreaking := enchantLevel(tool, item.EnchantUnbreaking)

	// Crops have zero hardness, so hoes do not lose durability on them. An item
	// with no durability, or marked Unbreakable, is left alone.
	var durabilityMax int32
	hasDurability := false
	if !creative && !isCrop {
		durabilityMax = pl.MaxDamage(tool.Name)
		hasDurability = tool.Damageable(durabilityMax)
	}
	remaining := math.MaxInt
	if hasDurability {
		remaining = int(durabilityMax) - int(tool.Damage())
	}
	damageTaken := 0
	toolBroke := false

	rng := r.Rand()
	var dropTotals totalOrdered
	removedPositions := make([]cube.Pos, 0, len(cells))
	mined := 0
	totalXP := 0
	air := blocks.Air()

	for _, cell := range cells {
		if hasDurability && remaining <= 0 {
			toolBroke = true
			break
		}
		pos := cell.pos

		// Re-check the block before removing it; a block that changed since the
		// search, or a crop that is no longer mature, is skipped.
		state, ok := r.Block(pos, 0)
		if !ok {
			continue
		}
		currentID := blocks.Name(state)
		c, ok := classify(currentID)
		if !ok || c.kind != cls.kind || c.group != cls.group {
			continue
		}
		if isCrop && !isMatureCrop(currentID, blocks.States(state)) {
			continue
		}

		// Pitcher crop: remove the upper half first, without drops, so it cannot
		// pop off on its own when the lower half goes.
		if isCrop && c.group == pitcherGroup {
			above := pos.Add(cube.Pos{0, 1, 0})
			if aboveState, ok := r.Block(above, 0); ok && blocks.Name(aboveState) == currentID {
				if r.Overwrite(above, 0, air) {
					r.UpdateNeighbours(above)
				}
			}
		}

		if !r.Overwrite(pos, 0, air) {
			continue
		}
		r.UpdateNeighbours(pos)
		removedPositions = append(removedPositions, pos)
		mined++

		// Creative players get no items or XP, as in vanilla.
		if !creative {
			for _, d := range rollDrops(currentID, silkTouch, fortune, rng) {
				dropTotals.add(d.item, d.count)
			}
			totalXP += rollExperience(currentID, silkTouch, rng)
		}

		// One durability per extra block, with the Unbreaking roll.
		if hasDurability && rng.Float64() < 1/float64(unbreaking+1) {
			damageTaken++
			remaining--
			if remaining <= 0 {
				toolBroke = true
				break
			}
		}
	}

	if mined == 0 {
		if cls.kind == kindTree {
			positions := make([]cube.Pos, 0, 1+len(removedPositions))
			positions = append(positions, origin)
			positions = append(positions, removedPositions...)
			v.startLeafCleanup(r, host, positions, cls.group, !creative, origin)
		}
		return
	}

	// Gather all drops at the first block, in stacks of up to 64.
	dropPos := blockCenter(origin)
	dim := r.Dimension()
	spawnDrops(host, dim, dropTotals, dropPos)

	if totalXP > 0 && !creative {
		pl.AddExperience(int32(totalXP)) //nolint:gosec // a chain is bounded by the ore limit
	}

	// Apply durability or break the tool.
	if hasDurability && damageTaken > 0 {
		if toolBroke {
			pl.Inventory().SetItem(pl.HeldSlot(), player.ItemStack{})
			pl.PlaySound(soundBreak, pl.Position(), 1, 1)
		} else {
			pl.SetHeldDamage(tool.Damage() + int32(damageTaken)) //nolint:gosec // bounded by the item's durability
		}
	}

	pl.SendActionBar(actionBarMessage(cls.kind, mined, totalXP, creative, truncated, limit, toolBroke))
	pl.PlaySound(soundFor(cls), pl.Position(), 1, 1)

	if cls.kind == kindTree {
		positions := make([]cube.Pos, 0, 1+len(removedPositions))
		positions = append(positions, origin)
		positions = append(positions, removedPositions...)
		v.startLeafCleanup(r, host, positions, cls.group, !creative, origin)
	}
}

// actionBarMessage is the script's onScreenDisplay.setActionBar text. mined
// is how many extra blocks the chain removed; the first block makes total
// mined+1. The maximum-limit note appears only when the cap cut the chain.
func actionBarMessage(kind blockKind, mined, totalXP int, creative, truncated bool, limit int, toolBroke bool) string {
	label := kindLabel(kind)
	total := mined + 1
	msg := "\u00a7a" + label + ": " + strconv.Itoa(total) + " blok"
	if totalXP > 0 && !creative {
		msg += " \u00a7b+" + strconv.Itoa(totalXP) + " XP"
	}
	if truncated && mined >= limit-1 {
		msg += " \u00a7e(batas maks " + strconv.Itoa(limit) + ")"
	}
	if toolBroke {
		msg += " \u00a7c\u2014 alat rusak!"
	}
	return msg
}

func limitForKind(kind blockKind) int {
	switch kind {
	case kindTree:
		return limitTree
	case kindSoil:
		return limitSoil
	case kindCrop:
		return limitCrop
	default:
		return limitOre
	}
}

func kindLabel(kind blockKind) string {
	switch kind {
	case kindTree:
		return "Tree Capitator"
	case kindCrop:
		return "Crop Harvester"
	default:
		return "Vein Miner"
	}
}

func soundFor(cls blockClass) string {
	switch cls.kind {
	case kindOre:
		return soundDigStone
	case kindTree:
		return soundDigWood
	case kindCrop:
		return soundDigGrass
	case kindSoil:
		switch cls.group {
		case groupSand:
			return soundDigSand
		case groupClay:
			return soundDigStone
		default:
			return soundDigGravel
		}
	default:
		return soundDigStone
	}
}

// spawnDrops throws out totals at pos in stacks of at most 64. An item the
// registry does not know is skipped, like the script's caught ItemStack throw.
func spawnDrops(host *player.Host, dim *world.Dimension, totals totalOrdered, pos mgl32.Vec3) {
	if host == nil || dim == nil {
		return
	}
	for _, name := range totals.keys {
		left := totals.counts[name]
		for left > 0 {
			n := min(dropStackSize, left)
			if stack, ok := host.NewItem(name, n, 0); ok {
				host.SpawnItem(dim, stack, pos, mgl32.Vec3{})
			}
			left -= n
		}
	}
}

// leafCleanup clears the canopy of a felled tree in waves, one wave per tick.
// It is the script's startLeafCleanup: trunk blocks are scanned for leaves
// within reach, leaves are broken in random order unless persistent, and their
// vanilla decay drops are gathered and thrown out at the first log.
type leafCleanup struct {
	host    *player.Host
	blocks  *registry.Blocks
	allowed map[string]struct{}
	// allowDrops is false for creative players.
	allowDrops bool

	dropPos    mgl32.Vec3
	hasDropPos bool

	visited map[cube.Pos]struct{}
	seeds   []cube.Pos
	queue   []cube.Pos
	drops   totalOrdered

	removed int
	capped  bool

	// rng overrides the region's generator when set, for tests.
	rng floatSource
}

// newLeafCleanup makes the cleanup for a tree group, or nil when the group has
// no leaves to clear. positions are trunk blocks, the first being the log the
// player broke; leaves within reach of any of them are cleared.
func newLeafCleanup(host *player.Host, group string, positions []cube.Pos, allowDrops bool, dropOrigin cube.Pos, hasDropOrigin bool) *leafCleanup {
	allowed := allowedLeaves[group]
	if allowed == nil || host == nil {
		return nil
	}
	l := &leafCleanup{
		host:       host,
		blocks:     host.Registry().Blocks,
		allowed:    allowed,
		allowDrops: allowDrops,
		visited:    make(map[cube.Pos]struct{}, len(positions)),
	}
	for _, pos := range positions {
		if _, seen := l.visited[pos]; seen {
			continue
		}
		l.visited[pos] = struct{}{}
		l.seeds = append(l.seeds, pos)
	}
	if hasDropOrigin {
		l.dropPos, l.hasDropPos = blockCenter(dropOrigin), true
	} else if len(positions) > 0 {
		l.dropPos, l.hasDropPos = blockCenter(positions[0]), true
	}
	return l
}

// startLeafCleanup schedules a leaf cleanup on the ticks of the region at the
// drop origin, one wave per tick until done.
func (v *VeinMiner) startLeafCleanup(r *world.Region, host *player.Host, positions []cube.Pos, group string, allowDrops bool, dropOrigin cube.Pos) {
	if _, ok := allowedLeaves[group]; !ok || r == nil || v.regionEvery == nil {
		return
	}
	cleanup := newLeafCleanup(host, group, positions, allowDrops, dropOrigin, true)
	if cleanup == nil {
		return
	}
	dim := r.Dimension()
	if dim == nil {
		return
	}
	v.regionEvery(dim, dropOrigin, func(r *world.Region) bool {
		return cleanup.tick(r)
	})
}

// tick runs one wave on r. It returns true while another wave is needed; the
// last wave throws out the gathered drops and returns false.
func (l *leafCleanup) tick(r *world.Region) bool {
	if l == nil || r == nil {
		return false
	}
	rng := l.rng
	if rng == nil {
		rng = r.Rand()
	}

	// Part 1: collect the leaves around a batch of trunk blocks.
	for budget := leafLogsPerTick; budget > 0 && len(l.seeds) > 0; budget-- {
		last := len(l.seeds) - 1
		log := l.seeds[last]
		l.seeds = l.seeds[:last]
		l.scanLog(r, log)
	}

	// Part 2: break a random batch of leaves, scattered like decay.
	broken := 0
	var sx, sy, sz int
	for budget := leavesPerTick; budget > 0 && len(l.queue) > 0; budget-- {
		if l.removed >= limitLeaves {
			l.capped = true
			break
		}
		pick := int(math.Floor(rng.Float64() * float64(len(l.queue))))
		pick = min(max(pick, 0), len(l.queue)-1)
		pos := l.queue[pick]
		l.queue[pick] = l.queue[len(l.queue)-1]
		l.queue = l.queue[:len(l.queue)-1]
		if !l.breakLeaf(r, rng, pos) {
			continue
		}
		l.removed++
		broken++
		sx += pos[0]
		sy += pos[1]
		sz += pos[2]
	}
	if broken > 0 {
		n := float32(broken)
		r.PlaySound(soundDigGrass, mgl32.Vec3{
			float32(sx)/n + 0.5, float32(sy)/n + 0.5, float32(sz)/n + 0.5,
		}, 0.5, 1.15)
	}

	if !l.capped && (len(l.seeds) > 0 || len(l.queue) > 0) {
		return true
	}
	if l.allowDrops && l.hasDropPos {
		spawnDrops(l.host, r.Dimension(), l.drops, l.dropPos)
	}
	return false
}

// scanLog queues every allowed leaf within leafAttachRadius of a trunk block.
func (l *leafCleanup) scanLog(r *world.Region, log cube.Pos) {
	const reach = leafAttachRadius
	for dx := -reach; dx <= reach; dx++ {
		for dy := -reach; dy <= reach; dy++ {
			for dz := -reach; dz <= reach; dz++ {
				if dx*dx+dy*dy+dz*dz > leafAttachSq {
					continue
				}
				pos := cube.Pos{log[0] + dx, log[1] + dy, log[2] + dz}
				if _, seen := l.visited[pos]; seen {
					continue
				}
				l.visited[pos] = struct{}{}
				state, ok := r.Block(pos, 0)
				if !ok {
					continue
				}
				if _, ok := l.allowed[l.blocks.Name(state)]; !ok {
					continue
				}
				l.queue = append(l.queue, pos)
			}
		}
	}
}

// breakLeaf breaks one leaf block like a player would: persistent leaves stay,
// and other leaves are replaced by air with their decay drops gathered in l.
func (l *leafCleanup) breakLeaf(r *world.Region, rng floatSource, pos cube.Pos) bool {
	state, ok := r.Block(pos, 0)
	if !ok {
		return false
	}
	name := l.blocks.Name(state)
	if _, ok := l.allowed[name]; !ok {
		return false
	}
	if truthyState(l.blocks.States(state)[statename.PersistentBit]) {
		return false
	}
	if !r.Overwrite(pos, 0, l.blocks.Air()) {
		return false
	}
	r.UpdateNeighbours(pos)
	// Creative removes the block without loot; survival gathers vanilla decay drops.
	if !l.allowDrops {
		return true
	}
	for _, d := range rollLeafDrops(name, rng) {
		l.drops.add(d.item, d.count)
	}
	return true
}
