package generator

import (
	"github.com/helix-bedrock/helix/world"
	"github.com/helix-bedrock/world/cube"
	"github.com/helix-bedrock/worldgen/overworld"
	"github.com/helix-bedrock/worldgen/structure"
)

// LivePlace is how /place structure and /place jigsaw put a structure into a running world.
type LivePlace struct {
	KeepJigsaws     bool
	IncludeEntities bool
	IgnoreWater     bool
	OwnHeight       bool
}

// PlaceResult is why a live structure was or was not placed.
type PlaceResult int

const (
	// PlaceOK means the structure was placed.
	PlaceOK PlaceResult = iota
	// PlaceUnknown means the structure or pool is not one worldgen knows.
	PlaceUnknown
	// PlaceNotLoaded means a chunk the structure covers is not loaded.
	PlaceNotLoaded
	// PlaceOutOfBounds means no piece lies inside the dimension's height.
	PlaceOutOfBounds
	// PlaceFailed means the structure could not start there.
	PlaceFailed
	// PlaceBadDepth means maxDepth is not a depth /place jigsaw accepts.
	PlaceBadDepth
)

// PlaceStructure assembles a jigsaw structure at pos and places it, as BDS's /place structure
// does. Runs: the region's owner.
func (v *Vanilla) PlaceStructure(r *world.Region, id string, pos cube.Pos, opts LivePlace, entity func(pos cube.Pos, data map[string]any), mob func(world.GeneratedMob)) PlaceResult {
	if v.gen == nil || !v.gen.HasStructure(id) {
		return PlaceUnknown
	}
	s, ok := v.gen.AssembleStructure(id, [3]int32{int32(pos[0]), int32(pos[1]), int32(pos[2])}, opts.OwnHeight, liveRegion{r}.Height) //nolint:gosec // block positions fit int32
	if !ok {
		return PlaceFailed
	}
	return v.placeLive(r, s, opts, entity, mob)
}

// PlaceJigsaw assembles a structure from a template pool, as BDS's /place jigsaw does. Runs:
// the region's owner.
func (v *Vanilla) PlaceJigsaw(r *world.Region, pool, target string, depth int, pos cube.Pos, opts LivePlace, entity func(pos cube.Pos, data map[string]any), mob func(world.GeneratedMob)) PlaceResult {
	if depth < 1 {
		return PlaceBadDepth
	}
	if v.gen == nil {
		return PlaceUnknown
	}
	s, ok := v.gen.AssembleJigsaw(pool, target, depth, [3]int32{int32(pos[0]), int32(pos[1]), int32(pos[2])}) //nolint:gosec // block positions fit int32
	if !ok {
		return PlaceUnknown
	}
	return v.placeLive(r, s, opts, entity, mob)
}

// placeLive writes an assembled structure into the loaded chunks it covers.
func (v *Vanilla) placeLive(r *world.Region, s *overworld.LiveStructure, opts LivePlace, entity func(pos cube.Pos, data map[string]any), mob func(world.GeneratedMob)) PlaceResult {
	yr := r.Dimension().Range()
	if !s.Within(int32(yr[0]), int32(yr[1])+1) { //nolint:gosec // world heights fit int32
		return PlaceOutOfBounds
	}
	box := s.Bounds()
	if !chunksLoaded(r, box, yr[0]) {
		return PlaceNotLoaded
	}
	live := overworld.LiveStructureOptions{
		KeepJigsaws:      opts.KeepJigsaws,
		LeaveOutEntities: !opts.IncludeEntities,
		IgnoreWater:      opts.IgnoreWater,
	}
	for cx := box.X0 >> 4; cx <= box.X1>>4; cx++ {
		for cz := box.Z0 >> 4; cz <= box.Z1>>4; cz++ {
			placed := s.PlaceChunk(cx, cz, liveRegion{r}, live)
			v.apply(r, placed, entity)
			if mob != nil {
				for _, e := range placed.Mobs {
					mob(generatedMob(e))
				}
			}
		}
	}
	return PlaceOK
}

// chunksLoaded reports whether every chunk the box covers is loaded in r.
func chunksLoaded(r *world.Region, box structure.Box, y int) bool {
	for cx := box.X0 >> 4; cx <= box.X1>>4; cx++ {
		for cz := box.Z0 >> 4; cz <= box.Z1>>4; cz++ {
			if _, ok := r.Block(cube.Pos{int(cx) << 4, y, int(cz) << 4}, 0); !ok {
				return false
			}
		}
	}
	return true
}

// generatedMob is a structure spawn as the world keeps one.
func generatedMob(e structure.EntitySpawn) world.GeneratedMob {
	return world.GeneratedMob{
		Identifier: e.Identifier, Event: e.Event,
		X: float32(e.X), Y: float32(e.Y), Z: float32(e.Z), Yaw: e.Yaw,
		Persistent: e.Persistent, Source: e.Source,
		OneIn: e.OneIn, LootTable: e.LootTable, Variant: e.Variant, Saved: e.NBT,
	}
}

// PlaceStructure is [Vanilla.PlaceStructure] once the overworld is built.
func (b *BackgroundTrees) PlaceStructure(r *world.Region, id string, pos cube.Pos, opts LivePlace, entity func(pos cube.Pos, data map[string]any), mob func(world.GeneratedMob)) PlaceResult {
	v := b.v.Load()
	if v == nil {
		return PlaceFailed
	}
	return v.PlaceStructure(r, id, pos, opts, entity, mob)
}

// PlaceJigsaw is [Vanilla.PlaceJigsaw] once the overworld is built.
func (b *BackgroundTrees) PlaceJigsaw(r *world.Region, pool, target string, depth int, pos cube.Pos, opts LivePlace, entity func(pos cube.Pos, data map[string]any), mob func(world.GeneratedMob)) PlaceResult {
	v := b.v.Load()
	if v == nil {
		return PlaceFailed
	}
	return v.PlaceJigsaw(r, pool, target, depth, pos, opts, entity, mob)
}
