package localmods

import (
	"testing"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/itemname"
	"github.com/helix-bedrock/helix/actor/player"
	"github.com/helix-bedrock/helix/world"
	"github.com/helix-bedrock/world/cube"
)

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
