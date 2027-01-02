package localmods

import (
	"math"
	"strconv"
	"sync/atomic"

	"github.com/google/uuid"
	"github.com/helix-bedrock/helix"
	"github.com/helix-bedrock/helix/actor/player"
	"github.com/helix-bedrock/helix/game/gamerule"
	"github.com/helix-bedrock/helix/world"
)

// ZenXveda Java Regeneration Pro's numbers, from its index.js.
const (
	// regenCooldownTicks is COOLDOWN_TICKS: healing is attempted every this many
	// healing ticks.
	regenCooldownTicks = 12
	// regenFlashTicks is how many ticks the heart flash stays on the action bar.
	regenFlashTicks = 6
	// regenHeartbeatTicks is how often a standing saturation readout is resent so
	// the client does not fade the action bar out.
	regenHeartbeatTicks = 20
)

// flashCodes are FLASH_CODES[1..20] of the script: the action bar text shown
// for a heal to that heart, coloured by heart row. Index 0 is "".
var flashCodes = buildFlashCodes()

func buildFlashCodes() [21]string {
	var out [21]string
	colors := [...]string{"a", "b", "c", "d"}
	for i := 1; i <= 20; i++ {
		color := colors[(i-1)/5]
		digit := (i - 1) % 5
		out[i] = "\u00a7" + color + "\u00a7" + string(rune('0'+digit))
	}
	return out
}

// ZenRegeneration is the ZenXveda Java Regeneration Pro plugin: saturation and
// hunger based healing with the pack's action-bar display, replacing vanilla
// natural regeneration. It runs on the server tick and does each player's work
// on that player's region tick.
type ZenRegeneration struct {
	helix.Plugin
	// now counts server ticks since Enable, like the script's currentTick.
	now atomic.Int64
	// scheduled holds one live run per online player. It is touched only on
	// the server tick goroutine.
	scheduled map[uuid.UUID]*scheduledRegen
}

// scheduledRegen is the state of one player's regeneration loop.
type scheduledRegen struct {
	pl  *player.Player
	st  regenState
	run func(*player.Player)
}

// regenState is the per-player state the script keeps in its maps.
type regenState struct {
	pScore     int
	flashTicks int
	lastText   string
	hasLast    bool
	lastTick   int64
}

// pluginNameZenRegeneration is the plugin name the ZenRegeneration behavior pack reports.
const pluginNameZenRegeneration = "ZenRegeneration"

// Info names the plugin.
func (*ZenRegeneration) Info() helix.Info {
	return helix.Info{
		Name:        pluginNameZenRegeneration,
		Description: "Saturation and hunger based health regeneration with the ZenXveda action-bar readout (Java Regeneration Pro port).",
		Version:     "2.0.7",
	}
}

// Enable turns off vanilla natural regeneration and starts the regeneration
// tick.
func (z *ZenRegeneration) Enable() error {
	z.now.Store(0)
	z.scheduled = make(map[uuid.UUID]*scheduledRegen)
	z.disableNaturalRegen()
	z.Tasks().Every(world.TickDuration, z.serverTick)
	z.Log().Info("regeneration active", "cooldown_ticks", regenCooldownTicks, "natural_regeneration", false)
	return nil
}

// disableNaturalRegen keeps naturalRegeneration false, as the script does on
// load and on every tick.
func (z *ZenRegeneration) disableNaturalRegen() {
	srv := z.Server()
	if srv == nil {
		return
	}
	host := srv.Host()
	if host == nil {
		return
	}
	if host.GameRules().NaturalRegeneration {
		host.SetGameRules(func(r *gamerule.Rules) { r.NaturalRegeneration = false })
	}
}

// serverTick runs on every server tick. It hands each online player's work to
// that player's region, where their attributes may be read and changed.
func (z *ZenRegeneration) serverTick() {
	z.now.Add(1)
	z.disableNaturalRegen()
	srv := z.Server()
	if srv == nil {
		return
	}
	players := srv.Players()
	for _, pl := range players {
		if pl == nil || pl.Left() {
			continue
		}
		id := pl.UUID()
		entry := z.scheduled[id]
		if entry == nil || entry.pl != pl {
			entry = &scheduledRegen{pl: pl}
			entry.run = func(p *player.Player) {
				if p == nil || p.Left() || p != entry.pl {
					return
				}
				entry.st.process(p, z.now.Load())
			}
			z.scheduled[id] = entry
		}
		pl.Run(entry.run)
	}
	// Drop the entries of players who left; a player who reconnects gets a new
	// player object and with it a new entry.
	if len(z.scheduled) > len(players) {
		for id, entry := range z.scheduled {
			if entry.pl.Left() || !onlinePlayer(players, entry.pl) {
				delete(z.scheduled, id)
			}
		}
	}
}

func onlinePlayer(players []*player.Player, p *player.Player) bool {
	for _, pl := range players {
		if pl == p {
			return true
		}
	}
	return false
}

// process is one player's turn of the script's processRegeneration(tick).
func (s *regenState) process(pl *player.Player, tick int64) {
	if pl == nil || pl.Left() {
		return
	}
	if pl.GameMode() != player.GameModeSurvival {
		s.updateActionBar(pl, "\u00a7e", tick)
		return
	}
	host := pl.Host()
	if host == nil {
		return
	}
	peaceful := host.Difficulty() == player.DifficultyPeaceful

	// Peaceful keeps saturation topped up at 5, before the health check as in
	// the script.
	food := pl.Food()
	if peaceful {
		food.Saturation = 5
		pl.SetFood(food)
	}
	if pl.Health() <= 0 {
		s.updateActionBar(pl, "\u00a7e", tick)
		return
	}

	food = pl.Food()
	currentSat, currentHun := food.Saturation, food.Hunger
	currentHp := pl.Health()
	maxHp := pl.MaxHealth()
	if maxHp <= 0 {
		maxHp = 20
	}

	isSatHealing := currentHp < maxHp && currentSat >= 3
	isHungerHealing := currentHp < maxHp && currentHun > 18
	healedThisTick := false

	if isSatHealing || isHungerHealing {
		s.pScore++
		if s.pScore >= regenCooldownTicks {
			if isSatHealing && currentHp < maxHp && currentHun >= 18 {
				if !peaceful {
					f := pl.Food()
					f.Saturation = max(0, currentSat-1.2)
					pl.SetFood(f)
					currentSat = pl.Food().Saturation
				}
				newHealth := min(currentHp+1, maxHp)
				pl.SetHealth(newHealth)
				if idx := int(math.Round(float64(newHealth))); idx >= 1 && idx <= 20 {
					s.updateActionBar(pl, flashCodes[idx], tick)
				}
				s.flashTicks = regenFlashTicks
				healedThisTick = true
			} else if isHungerHealing {
				if !peaceful {
					f := pl.Food()
					f.Hunger = max(0, currentHun-1)
					pl.SetFood(f)
				}
				newHealth := min(currentHp+1, maxHp)
				pl.SetHealth(newHealth)
				if idx := int(math.Round(float64(newHealth))); idx >= 1 && idx <= 20 {
					s.updateActionBar(pl, flashCodes[idx], tick)
				}
				s.flashTicks = regenFlashTicks
				healedThisTick = true
			}
			s.pScore = 0
		}
	} else {
		s.pScore = 0
	}

	// The readout hides saturation unless the player is nearly full and has no
	// stored saturation below half a point.
	displaySat := currentSat
	if currentHun < 19.5 || currentSat < 0.5 {
		displaySat = 0
	}
	if !healedThisTick {
		if s.flashTicks > 0 {
			s.flashTicks--
		} else {
			s.updateActionBar(pl, "!zxsat."+formatSaturation(displaySat), tick)
		}
	}
}

// updateActionBar sends text when it changed, or every heartbeat while a
// saturation readout stays on screen, as the script's updateActionBar does.
func (s *regenState) updateActionBar(pl *player.Player, text string, tick int64) {
	isSatText := len(text) >= len("!zxsat.") && text[:len("!zxsat.")] == "!zxsat." && text != "!zxsat.0"
	textChanged := !s.hasLast || s.lastText != text
	needsHeartbeat := isSatText && tick-s.lastTick >= regenHeartbeatTicks
	if !textChanged && !needsHeartbeat {
		return
	}
	pl.SendActionBar(text)
	s.lastText, s.hasLast, s.lastTick = text, true, tick
}

// formatSaturation is the script's string concatenation of the JS number: the
// shortest decimal that names the float32 the attribute holds.
func formatSaturation(v float32) string {
	return strconv.FormatFloat(float64(v), 'f', -1, 32)
}
