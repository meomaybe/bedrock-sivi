package mob

import (
	"io"
	"log/slog"
	"testing"

	"github.com/helix-bedrock/entity/behavior"
	"github.com/helix-bedrock/entity/component"
	"github.com/helix-bedrock/entity/componentname"
	"github.com/helix-bedrock/entity/definition"
	"github.com/helix-bedrock/entity/goal"
	"github.com/helix-bedrock/entity/path"
	"github.com/helix-bedrock/helix-data/data"
	"github.com/helix-bedrock/helix-data/entityname"
)

// countingWorld answers the goal's block reads and counts them; unwrapped methods panic,
// so a call the test does not expect fails loudly.
type countingWorld struct {
	behavior.World
	maxHeight int32
	waterTop  int32
	blocks    int
}

func (w *countingWorld) MaxHeight() int32 { return w.maxHeight }

func (w *countingWorld) Block(p behavior.Pos) behavior.Block {
	w.blocks++
	m := path.MaterialAir
	if p.Y <= w.waterTop {
		m = path.MaterialWater
	}
	return behavior.Block{Material: m}
}

// dolphinMob builds a dolphin whose components are read. Its region is nil: the wrapper
// must decide CanUse before the goal's column scan needs the world.
func dolphinMob(t *testing.T) (*Runtime, *Mob) {
	t.Helper()
	rt := NewRuntime(nil, refreshEnv{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	entities, err := data.Entities()
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.Parse(entityname.Dolphin, entities[entityname.Dolphin]); err != nil {
		t.Fatal(err)
	}
	m, err := rt.New(entityname.Dolphin, 1, 1, behavior.Vec3{}, 0, nil, definition.InitSpawned)
	if err != nil {
		t.Fatal(err)
	}
	m.refresh()
	return rt, m
}

// dolphinBreathGoal builds the goal the runtime's registry makes for
// minecraft:behavior.swim_up_for_breath.
func dolphinBreathGoal(t *testing.T, rt *Runtime, m *Mob, w behavior.World) goal.Goal {
	t.Helper()
	f, ok := rt.Goals.Factory(componentname.BehaviorSwimUpForBreath)
	if !ok {
		t.Fatal("no swim_up_for_breath factory")
	}
	g, err := f(&component.Context{World: w, Mob: m, Parser: rt.parser}, component.Object{})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// TestBreathHooks checks Breathable and AirSupply report the mob's breathable component
// and its air data, not fixed placeholders.
func TestBreathHooks(t *testing.T) {
	zero := &Mob{}
	if zero.Breathable() {
		t.Error("a mob without components is Breathable")
	}
	if got := zero.AirSupply(); got != defaultAir {
		t.Errorf("air supply without a breathable component = %d, want %d", got, defaultAir)
	}
	_, m := dolphinMob(t)
	if !m.Breathable() {
		t.Fatal("a dolphin is not Breathable")
	}
	m.air, m.maxAir = 1234, 4800
	if got := m.AirSupply(); got != 1234 {
		t.Errorf("AirSupply = %d, want 1234", got)
	}
}

// TestSwimUpForBreathSkipsColumnScan checks swim_up_for_breath does not scan the column
// from the mob to the build height when the scan cannot start the goal: full air, or a
// mob out of the water. The entity goal reads tens of thousands of blocks per tick in
// these cases, which is the mob AI lag being fixed.
func TestSwimUpForBreathSkipsColumnScan(t *testing.T) {
	t.Run("full air in water", func(t *testing.T) {
		rt, m := dolphinMob(t)
		m.body.WasInWater = true
		m.air, m.maxAir = 4800, 4800 // dolphin total_supply 240 s
		w := &countingWorld{maxHeight: 320, waterTop: 70}
		g := dolphinBreathGoal(t, rt, m, w)
		if g.CanUse() {
			t.Fatal("goal started with full air")
		}
		if w.blocks != 0 {
			t.Fatalf("CanUse read %d blocks, want 0", w.blocks)
		}
	})
	t.Run("stranded out of water", func(t *testing.T) {
		rt, m := dolphinMob(t)
		m.body.WasInWater = false
		m.air, m.maxAir = 10, 4800
		m.body.Pos = behavior.Vec3{X: 0.5, Y: -60, Z: 0.5}
		w := &countingWorld{maxHeight: 320, waterTop: 320}
		g := dolphinBreathGoal(t, rt, m, w)
		if g.CanUse() {
			t.Fatal("goal started out of the water")
		}
		if w.blocks != 0 {
			t.Fatalf("CanUse read %d blocks, want 0", w.blocks)
		}
	})
}

// TestSwimUpForBreathStillStartsLowAir checks the fast paths leave the goal working when
// the mob is in water with too little air.
func TestSwimUpForBreathStillStartsLowAir(t *testing.T) {
	rt, m := dolphinMob(t)
	m.body.WasInWater = true
	m.air, m.maxAir = 10, 4800
	m.body.Pos = behavior.Vec3{X: 0.5, Y: 60, Z: 0.5}
	w := &countingWorld{maxHeight: 320, waterTop: 59}
	g := dolphinBreathGoal(t, rt, m, w)
	if !g.CanUse() {
		t.Fatal("goal did not start with low air in water")
	}
	// The surface is in the mob's own layer, so the goal's own one-layer scan reads
	// only the cells it must.
	if w.blocks == 0 {
		t.Fatal("goal started without searching for a surface")
	}
}
