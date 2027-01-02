// Package localmods holds Helix plugins that port the behaviour of two Bedrock
// behaviour packs which rely on the Script API Helix does not have yet:
//
//   - VeinMiner: Vein Miner + Tree Capitator, a sneak + break chain miner for
//     ores, trees, soil patches and mature crops with leaf cleanup.
//   - ZenRegeneration: ZenXveda Java Regeneration Pro, saturation based health
//     regeneration with an action-bar HUD.
//
// They run natively as compiled plugins inside the server binary.
//
// API: internal (built-in plugins of this repo).
package localmods

import (
	"sync"

	"github.com/helix-bedrock/helix"
	"github.com/helix-bedrock/helix/actor/player"
	"github.com/helix-bedrock/helix/server/task"
	"github.com/helix-bedrock/helix/world"
	"github.com/helix-bedrock/world/cube"
)

// VeinMiner chains connected blocks when a player sneaks while breaking one
// with the right tool: ores with a pickaxe, logs and stems with an axe, sand,
// gravel and clay with a shovel, and mature crops with a hoe. Drops and XP
// gather at the first block, tool durability is charged per extra block, and
// the leaves of a felled tree are cleared in waves. Origin drops stay vanilla.
type VeinMiner struct {
	helix.Plugin
	// regionEvery runs fn on the tick of the region with pos until fn says
	// to stop. Nil until Enable (or a test) sets it.
	regionEvery func(d *world.Dimension, pos cube.Pos, fn func(*world.Region) bool)
}

// pluginNameVeinMiner is the plugin name the VeinMiner behavior pack reports.
const pluginNameVeinMiner = "VeinMiner"

// Info names the plugin.
func (*VeinMiner) Info() helix.Info {
	return helix.Info{
		Name:        pluginNameVeinMiner,
		Description: "Sneak-mine connected ores, trees, soil and crops, and clear felled leaves (Vein Miner + Tree Capitator port).",
		Version:     "1.1.0",
	}
}

// Setup listens to block drops.
func (v *VeinMiner) Setup(s *helix.Setup) error {
	return v.setupPlayer(s.Player)
}

// setupPlayer registers the block-drops listener on a player setup.
func (v *VeinMiner) setupPlayer(s *player.Setup) error {
	return player.OnBlockDrops(s, v.onBlockDrops, player.Normal, player.IgnoreCancelled())
}

// Enable starts the plugin's region ticker for leaf cleanup.
func (v *VeinMiner) Enable() error {
	v.regionEvery = v.scheduleRegion
	v.Log().Info("chain mining active", "features", "vein miner, tree capitator, leaf cleanup")
	return nil
}

// regionProgress hands region tick work to a task until fn reports it is done.
type regionProgress struct {
	mu   sync.Mutex
	t    *task.Task
	done bool
}

// finish stops the region task; if the task is not attached yet, attach will stop it.
func (p *regionProgress) finish() {
	p.mu.Lock()
	p.done = true
	t := p.t
	p.t = nil
	p.mu.Unlock()
	if t != nil {
		t.Cancel()
	}
}

// attach gives the progress its task, cancelling the task if it already finished.
func (p *regionProgress) attach(t *task.Task) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.done {
		t.Cancel()
		return
	}
	p.t = t
}

// scheduleRegion runs fn every tick on the region at pos until fn returns false.
func (v *VeinMiner) scheduleRegion(d *world.Dimension, pos cube.Pos, fn func(*world.Region) bool) {
	prog := &regionProgress{}
	t := v.ForRegion(d, pos).Every(world.TickDuration, func(r *world.Region) {
		if !fn(r) {
			prog.finish()
		}
	})
	prog.attach(t)
}
