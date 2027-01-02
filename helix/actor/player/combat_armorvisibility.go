package player

import (
	"github.com/helix-bedrock/helix/internal/nbtnum"
	"github.com/helix-bedrock/protocol"
	"github.com/helix-bedrock/protocol/packet"
)

// Hidden armour, matching BDS 1.26.70: with the invisiblearmor game rule on, a player
// may ask (PlayerToggleArmorVisibilityRequest) to have its armour hidden. The server
// sets an actor flag the clients draw from; it changes at most once a second.
const (
	// actorFlagUsingOffhand is BDS 1.26.70's actor flag 131 (USING_OFFHAND_ITEM).
	actorFlagUsingOffhand = 131
	// actorFlagArmorHidden is BDS's actor flag for hidden armour. Flags from 128 on
	// go in the third flag set, entity data key 139.
	actorFlagArmorHidden = 132
	flagsThreeFirst      = 128
	// actorDataKeyFlags3 is entity data key 139 (BDS's RESERVED_139 / FLAGS_3);
	// protocol.EntityDataKeyReserved139 is shifted to 142 in the protocol library
	// (see actorDataKeyNameplateDistance in entity_data.go).
	actorDataKeyFlags3 = 139
	// armorToggleTicks is how long after a change the flag may change again.
	armorToggleTicks = 20
	// armorRevealTicks is how long hidden armour shows after its wearer takes damage:
	// five seconds, as BDS 1.26.70.
	armorRevealTicks = 100
	// hideArmorTag is where BDS saves the flag on the player.
	hideArmorTag = "HideArmor"
)

// armorVisibility is a player's hidden armour state.
type armorVisibility struct {
	// asked says a request is pending: hide is what was asked for, and the flag may
	// change again from tick until.
	asked bool
	hide  bool
	until uint64
	// hidden is the actor flag: whether the player asked for armour to be hidden.
	hidden bool
	// revealUntil is the entity tick until which hidden armour shows after a hurt.
	revealUntil uint64
}

// handleToggleArmorVisibility is BDS's handler: it only records what was asked; the
// tick decides.
func handleToggleArmorVisibility(p *Player, pk *packet.PlayerToggleArmorVisibilityRequest) {
	p.armor.asked, p.armor.hide = true, pk.HideArmor
}

// tickArmorVisibility is BDS's tick for hidden armour. With the rule off a request
// is dropped and the flag cleared at once; with it on the flag follows the request,
// no more than once in armorToggleTicks. A hurt shows hidden armour for
// armorRevealTicks before the flag returns. A request to show armour is done with once
// the flag is clear and the wait is over. Runs: the player's region, once a tick.
func (p *Player) tickArmorVisibility() {
	a := &p.armor
	if p.entity == nil || (!a.asked && a.revealUntil == 0) {
		return
	}
	now := p.entity.Tick()
	if !p.s.rules().InvisibleArmor {
		a.hide = false
		a.revealUntil = 0
		if a.hidden {
			a.hidden = false
			p.sendArmorFlag()
		}
	} else {
		if a.asked && a.hide != a.hidden && now >= a.until {
			a.hidden = a.hide
			a.until = now + armorToggleTicks
			if !a.hidden {
				a.revealUntil = 0
			}
			p.sendArmorFlag()
		}
		if a.revealUntil != 0 && now >= a.revealUntil {
			a.revealUntil = 0
			if a.hidden {
				p.sendArmorFlag()
			}
		}
	}
	if a.asked && !a.hide && !a.hidden && now >= a.until {
		a.asked = false
	}
}

// armorHurt shows hidden armour for armorRevealTicks, as BDS 1.26.70 shows it for
// five seconds after its wearer takes damage. Runs: the player's region.
func (p *Player) armorHurt() {
	a := &p.armor
	if !a.hidden || p.entity == nil || !p.s.rules().InvisibleArmor {
		return
	}
	now := p.entity.Tick()
	wasRevealed := now < a.revealUntil
	a.revealUntil = now + armorRevealTicks
	if !wasRevealed {
		p.sendArmorFlag()
	}
}

// armorHidden reports whether the actor flag hides the player's armour now: a player
// may have asked for hidden armour and still be showing it after a hurt.
func (p *Player) armorHidden() bool {
	a := &p.armor
	return a.hidden && (p.entity == nil || p.entity.Tick() >= a.revealUntil)
}

// actorFlagsThree is the third actor flag set.
func (p *Player) actorFlagsThree() int64 {
	var f int64
	if p.using.active && p.using.offhand {
		f |= 1 << (actorFlagUsingOffhand - flagsThreeFirst)
	}
	if p.armorHidden() {
		f |= 1 << (actorFlagArmorHidden - flagsThreeFirst)
	}
	return f
}

// sendArmorFlag shows the flag to those who see the player and to the player.
func (p *Player) sendArmorFlag() {
	pk := actorDataAt(p.runtimeID, protocol.EntityMetadata{actorDataKeyFlags3: p.actorFlagsThree()}, p.entity.Tick())
	p.send(pk)
	if p.flush != nil {
		p.flush()
	}
	p.entity.Send(pk)
}

// loadArmorVisibility reads the saved flag as BDS does: as a request to hide, which
// the tick applies when the rule is on.
func (p *Player) loadArmorVisibility(data map[string]any) {
	if b, ok := data[hideArmorTag].(uint8); ok && b != 0 {
		p.armor.asked, p.armor.hide = true, true
	}
}

// saveArmorVisibility saves the flag, as BDS does.
func (p *Player) saveArmorVisibility(data map[string]any) {
	data[hideArmorTag] = nbtnum.Bool(p.armor.hidden)
}
