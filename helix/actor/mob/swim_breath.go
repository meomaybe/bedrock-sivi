package mob

import (
	"github.com/helix-bedrock/entity/behavior"
	"github.com/helix-bedrock/entity/component"
	"github.com/helix-bedrock/entity/goal"
	"github.com/helix-bedrock/entity/path"
)

// The swim_up_for_breath numbers the wrapper below mirrors from the entity library.
const (
	swimBreathMinAir     = 150
	swimBreathAirPerStep = 5
)

// swimUpForBreath wraps the entity library's swim_up_for_breath goal to keep its CanUse
// bounded. The library's CanUse computes layersUp() first, every call: it scans 9 columns
// of every layer from the mob to the build height for an air cell over the liquid, even
// when the mob is out of the liquid or its air supply is already too high for any surface
// under the build height to make the threshold exceed it. A stranded dolphin alone reads
// tens of thousands of blocks every tick, enough to dominate a mobile region tick.
type swimUpForBreath struct {
	*behavior.SwimUpForBreath
	mob      behavior.Mob
	world    behavior.World
	material path.Material
}

// inLiquid reports that the mob is in the liquid the goal searches for, so a mob out of
// the liquid never pays for the scan.
func (g *swimUpForBreath) inLiquid() bool {
	switch g.material {
	case path.MaterialWater:
		return g.mob.InWater()
	case path.MaterialLava:
		return g.mob.InLava()
	default:
		return g.mob.InWater() || g.mob.InLava()
	}
}

// CanUse mirrors behavior.SwimUpForBreath.CanUse, returning false before its column scan
// when the scan cannot make the goal start or the mob is not in the liquid.
func (g *swimUpForBreath) CanUse() bool {
	if g.mob.Nav() == nil || !g.mob.Breathable() || !g.inLiquid() {
		return false
	}
	air := int32(g.mob.AirSupply())
	// layersUp is at most the number of layers from the mob's floor to the build height.
	if maxLayers := int32(g.world.MaxHeight()) - int32(floorInt(g.mob.Pos().Y)); maxLayers > 0 {
		maxThreshold := max(int32(swimBreathMinAir), swimBreathAirPerStep*maxLayers)
		if air >= maxThreshold {
			return false
		}
	} else if air >= swimBreathMinAir {
		return false
	}
	return g.SwimUpForBreath.CanUse()
}

// newSwimUpForBreath builds the wrapper from the component JSON, as the entity library's
// factory for minecraft:behavior.swim_up_for_breath does.
func newSwimUpForBreath(c *component.Context, j component.Object) (goal.Goal, error) {
	cfg := behavior.DefaultSwimUpForBreath()
	c.Into(j, &cfg)
	cfg.Material = c.Material(j, "material_type", cfg.Material)
	return &swimUpForBreath{
		SwimUpForBreath: behavior.NewSwimUpForBreath(c.World, c.Mob, cfg),
		mob:             c.Mob,
		world:           c.World,
		material:        cfg.Material,
	}, nil
}
