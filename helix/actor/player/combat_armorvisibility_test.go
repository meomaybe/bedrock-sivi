package player

import (
	"reflect"
	"testing"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/helix-bedrock/helix/world"
	"github.com/helix-bedrock/protocol"
	"github.com/helix-bedrock/protocol/packet"
)

// setInvisibleArmorRule swaps in the game rules with invisible armor on or off.
func setInvisibleArmorRule(p *Player, on bool) {
	r := *p.s.ruleSet.Load()
	r.InvisibleArmor = on
	p.s.ruleSet.Store(&r)
}

// armorFlagValues is the value of entity data key 139 in every SetActorData of pks.
func armorFlagValues(pks []packet.Packet) []int64 {
	var out []int64
	for _, pk := range pks {
		ad, ok := pk.(*packet.SetActorData)
		if !ok {
			continue
		}
		if v, ok := ad.EntityMetadata[actorDataKeyFlags3]; ok {
			f, _ := v.(int64)
			out = append(out, f)
		}
	}
	return out
}

// With the rule on the flag follows the request at most once a second; with it off a
// request is dropped and the flag cleared.
func TestArmorVisibility(t *testing.T) {
	t.Parallel()
	p, d := machineWorld(t)
	var sent []packet.Packet
	p.flush = func() {}
	p.unsent = func(pk packet.Packet) { sent = append(sent, pk) }
	p.entity = d.NewEntity(world.EntityConfig{UniqueID: 2, RuntimeID: p.s.runtimeIDs.Add(1), Pos: mgl32.Vec3{4, 0, 5}, Owner: p})
	d.Add(p.entity)
	waitPlayer(t, d, p)
	onRegion(d, func(*world.Region) {
		handleToggleArmorVisibility(p, &packet.PlayerToggleArmorVisibilityRequest{HideArmor: true})
		p.tickArmorVisibility()
		if p.armor.hidden {
			t.Fatal("hidden with the rule off")
		}
		if p.armor.asked {
			t.Fatal("request kept with the rule off")
		}
		p.s.ruleSet.Load().InvisibleArmor = true
		sent = nil
		handleToggleArmorVisibility(p, &packet.PlayerToggleArmorVisibilityRequest{HideArmor: true})
		p.tickArmorVisibility()
		if !p.armor.hidden || p.actorFlagsThree() != 1<<4 {
			t.Fatalf("not hidden: %+v", p.armor)
		}
		if len(sent) != 1 {
			t.Fatalf("expected 1 SetActorData sent to self, got %d", len(sent))
		}
		ad, ok := sent[0].(*packet.SetActorData)
		if !ok || ad.EntityMetadata[139] != int64(1<<4) {
			t.Fatalf("expected SetActorData key 139 = %d, got %+v", int64(1<<4), sent[0])
		}
		handleToggleArmorVisibility(p, &packet.PlayerToggleArmorVisibilityRequest{HideArmor: false})
		p.tickArmorVisibility()
		if !p.armor.hidden {
			t.Fatal("changed back within a second")
		}
		p.armor.until = 0
		sent = nil
		p.tickArmorVisibility()
		if p.armor.hidden {
			t.Fatal("not shown after the wait")
		}
		if len(sent) != 1 {
			t.Fatalf("expected 1 SetActorData sent to self on show, got %d", len(sent))
		}
		ad, ok = sent[0].(*packet.SetActorData)
		if !ok || ad.EntityMetadata[139] != int64(0) {
			t.Fatalf("expected SetActorData key 139 = 0, got %+v", sent[0])
		}
		data := map[string]any{}
		p.saveArmorVisibility(data)
		if data[hideArmorTag] != uint8(0) {
			t.Fatalf("saved %v", data[hideArmorTag])
		}
	})
}

// The hidden armor flag shares the third actor flag set with the off-hand use flag.
func TestArmorVisibilityFlagsWithOffhand(t *testing.T) {
	t.Parallel()
	p, d := machineWorld(t)
	p.entity = d.NewEntity(world.EntityConfig{UniqueID: 2, RuntimeID: p.s.runtimeIDs.Add(1), Pos: mgl32.Vec3{4, 0, 5}, Owner: p})
	d.Add(p.entity)
	waitPlayer(t, d, p)
	runIn(t, d, func(*world.Region) {
		setInvisibleArmorRule(p, true)
		handleToggleArmorVisibility(p, &packet.PlayerToggleArmorVisibilityRequest{HideArmor: true})
		p.tickArmorVisibility()
		p.using.active, p.using.offhand = true, true
		want := int64(1<<(actorFlagUsingOffhand-flagsThreeFirst) | 1<<(actorFlagArmorHidden-flagsThreeFirst))
		if got := p.actorFlagsThree(); got != want {
			t.Fatalf("flags with off-hand use = %d, want %d", got, want)
		}
		p.using.active, p.using.offhand = false, false
		if got := p.actorFlagsThree(); got != int64(1<<(actorFlagArmorHidden-flagsThreeFirst)) {
			t.Fatalf("flags without off-hand use = %d", got)
		}
	})
}

// A request sent by the client reaches the handler on the region tick; with the rule
// off it is dropped instead of hiding armor.
func TestArmorVisibilityRequestDispatch(t *testing.T) {
	t.Parallel()
	p, d := machineWorld(t)
	var sent []packet.Packet
	p.flush = func() {}
	p.unsent = func(pk packet.Packet) { sent = append(sent, pk) }
	p.entity = d.NewEntity(world.EntityConfig{UniqueID: 2, RuntimeID: p.s.runtimeIDs.Add(1), Pos: mgl32.Vec3{4, 0, 5}, Owner: p})
	d.Add(p.entity)
	waitPlayer(t, d, p)
	setup, err := NewSetup(p.s.log)
	if err != nil {
		t.Fatal(err)
	}
	p.s.handlers = setup.freeze()
	runIn(t, d, func(*world.Region) {
		setInvisibleArmorRule(p, false)
		p.Feed(&packet.PlayerToggleArmorVisibilityRequest{HideArmor: true})
		p.handleInput(p.entity)
		p.handleInput(p.entity)
		if p.armor.hidden || p.armor.asked {
			t.Fatalf("rule off kept request or hid armor: %+v", p.armor)
		}
		setInvisibleArmorRule(p, true)
		sent = nil
		p.Feed(&packet.PlayerToggleArmorVisibilityRequest{HideArmor: true})
		p.handleInput(p.entity)
		p.handleInput(p.entity)
		want := int64(1 << (actorFlagArmorHidden - flagsThreeFirst))
		if p.actorFlagsThree() != want || !p.armor.asked || !p.armor.hide {
			t.Fatalf("request did not hide armor: flags %d, state %+v", p.actorFlagsThree(), p.armor)
		}
		flags := armorFlagValues(sent)
		if len(flags) != 1 || flags[0] != want {
			t.Fatalf("sent armor flags %v, want [%d]", flags, want)
		}
	})
}

// Hidden armor is shown for five seconds after its wearer takes damage and then hides again.
func TestArmorVisibilityHurtReveal(t *testing.T) {
	t.Parallel()
	p, d := machineWorld(t)
	var sent []packet.Packet
	p.flush = func() {}
	p.unsent = func(pk packet.Packet) { sent = append(sent, pk) }
	p.entity = d.NewEntity(world.EntityConfig{UniqueID: 2, RuntimeID: p.s.runtimeIDs.Add(1), Pos: mgl32.Vec3{4, 0, 5}, Owner: p})
	d.Add(p.entity)
	waitPlayer(t, d, p)
	runIn(t, d, func(*world.Region) {
		setInvisibleArmorRule(p, true)
		handleToggleArmorVisibility(p, &packet.PlayerToggleArmorVisibilityRequest{HideArmor: true})
		p.tickArmorVisibility()
		if !p.armorHidden() {
			t.Fatal("not hidden before the hurt")
		}
		now := p.entity.Tick()
		sent = nil
		if !p.TakeDamage(2, DamageSource{Cause: DamageEntityAttack}) {
			t.Fatal("hurt did not land")
		}
		if !p.armor.hidden || p.armorHidden() {
			t.Fatalf("hidden armor did not show on hurt: %+v", p.armor)
		}
		if want := now + armorRevealTicks; p.armor.revealUntil != want {
			t.Fatalf("reveal ends at %d, want %d", p.armor.revealUntil, want)
		}
		flags := armorFlagValues(sent)
		if len(flags) == 0 || flags[len(flags)-1] != 0 {
			t.Fatalf("armor flag sent on hurt = %v, want last 0", flags)
		}
		data := map[string]any{}
		p.saveArmorVisibility(data)
		if data[hideArmorTag] != uint8(1) {
			t.Fatalf("saved %v while shown after hurt", data[hideArmorTag])
		}
		pos, rot := p.entity.Position(), p.entity.Rotation()
		p.entity.Apply(world.Movement{Pos: pos, Rot: rot, OnGround: p.entity.OnGround(), Tick: now + armorRevealTicks - 1})
		p.tickArmorVisibility()
		if p.armorHidden() {
			t.Fatal("armor hid again before the five seconds ended")
		}
		p.entity.Apply(world.Movement{Pos: pos, Rot: rot, OnGround: p.entity.OnGround(), Tick: now + armorRevealTicks})
		sent = nil
		p.tickArmorVisibility()
		want := int64(1 << (actorFlagArmorHidden - flagsThreeFirst))
		if !p.armorHidden() || p.actorFlagsThree() != want {
			t.Fatalf("armor did not hide again after the five seconds: %+v, flags %d", p.armor, p.actorFlagsThree())
		}
		flags = armorFlagValues(sent)
		if len(flags) != 1 || flags[0] != want {
			t.Fatalf("armor flag sent after reveal = %v, want [%d]", flags, want)
		}
	})
}

// StartGame tells a joining client the game rules, including invisible armor.
func TestArmorVisibilityRuleInStartGame(t *testing.T) {
	t.Parallel()
	p, d := machineWorld(t)
	p.dim = d
	runIn(t, d, func(*world.Region) {
		setInvisibleArmorRule(p, true)
		pk := p.startGame(mgl32.Vec3{}, protocol.BlockPos{}, world.Rotation{})
		if !reflect.DeepEqual(pk.GameRules, p.s.rules().Packet()) {
			t.Fatalf("StartGame rules = %+v, want %+v", pk.GameRules, p.s.rules().Packet())
		}
	})
}
