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

// Requests to show or hide armor are throttled to one change per 20 ticks, including
// the exact boundary: a request at tick T may be applied again at T+20 but not at T+19.
func TestArmorVisibilityToggleThrottleBoundary(t *testing.T) {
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
		now := p.entity.Tick()
		if !p.armor.hidden || p.armor.until != now+armorToggleTicks {
			t.Fatalf("hide at %d: state %+v", now, p.armor)
		}
		pos, rot := p.entity.Position(), p.entity.Rotation()
		move := func(at uint64) {
			p.entity.Apply(world.Movement{Pos: pos, Rot: rot, OnGround: p.entity.OnGround(), Tick: at})
		}

		// Ask to show one tick later: throttled until T+20.
		move(now + 1)
		handleToggleArmorVisibility(p, &packet.PlayerToggleArmorVisibilityRequest{HideArmor: false})
		sent = nil
		p.tickArmorVisibility()
		if !p.armor.hidden || len(sent) != 0 {
			t.Fatalf("changed within throttle at T+1: state %+v sent %d", p.armor, len(sent))
		}
		move(now + armorToggleTicks - 1)
		p.tickArmorVisibility()
		if !p.armor.hidden || len(sent) != 0 {
			t.Fatalf("changed at T+19: state %+v sent %d", p.armor, len(sent))
		}
		move(now + armorToggleTicks)
		p.tickArmorVisibility()
		if p.armor.hidden {
			t.Fatalf("did not change at T+20: state %+v", p.armor)
		}
		if flags := armorFlagValues(sent); len(flags) != 1 || flags[0] != 0 {
			t.Fatalf("show at T+20 sent flags %v, want [0]", flags)
		}
		// The show request stays pending until its own throttle point (T+40).
		move(now + armorToggleTicks + 1)
		sent = nil
		p.tickArmorVisibility()
		if p.armor.hidden || !p.armor.asked || p.armor.hide || len(sent) != 0 {
			t.Fatalf("show request cleared too early: state %+v sent %d", p.armor, len(sent))
		}
		move(now + 2*armorToggleTicks)
		sent = nil
		p.tickArmorVisibility()
		if p.armor.hidden || p.armor.asked || len(sent) != 0 {
			t.Fatalf("show request not cleared at T+40: state %+v sent %d", p.armor, len(sent))
		}
		// A new request after that hides again.
		handleToggleArmorVisibility(p, &packet.PlayerToggleArmorVisibilityRequest{HideArmor: true})
		move(now + 2*armorToggleTicks + 1)
		sent = nil
		p.tickArmorVisibility()
		want := int64(1 << (actorFlagArmorHidden - flagsThreeFirst))
		if !p.armor.hidden {
			t.Fatalf("new request after show did not hide: %+v", p.armor)
		}
		if flags := armorFlagValues(sent); len(flags) != 1 || flags[0] != want {
			t.Fatalf("hide after show sent flags %v, want [%d]", flags, want)
		}
	})
}

// A second hurt during the reveal restarts the five-second window without resending the
// visible flag; turning the rule off during the reveal clears the hidden state at once and
// does not hide again when the rule returns.
func TestArmorVisibilityRevealRetriggerAndRuleOff(t *testing.T) {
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
		pos, rot := p.entity.Position(), p.entity.Rotation()
		move := func(at uint64) {
			p.entity.Apply(world.Movement{Pos: pos, Rot: rot, OnGround: p.entity.OnGround(), Tick: at})
		}

		now := p.entity.Tick()
		sent = nil
		if !p.TakeDamage(2, DamageSource{Cause: DamageEntityAttack}) {
			t.Fatal("first hurt did not land")
		}
		if p.armorHidden() || p.armor.revealUntil != now+armorRevealTicks {
			t.Fatalf("first hurt: state %+v", p.armor)
		}
		if flags := armorFlagValues(sent); len(flags) == 0 || flags[len(flags)-1] != 0 {
			t.Fatalf("first hurt sent flags %v, want last 0", flags)
		}

		move(now + 50)
		p.hurt = hurtState{}
		sent = nil
		if !p.TakeDamage(2, DamageSource{Cause: DamageEntityAttack}) {
			t.Fatal("second hurt did not land")
		}
		if p.armorHidden() || p.armor.revealUntil != now+50+armorRevealTicks {
			t.Fatalf("second hurt did not restart reveal: %+v", p.armor)
		}
		if flags := armorFlagValues(sent); len(flags) != 0 {
			t.Fatalf("second hurt during reveal resent flags %v", flags)
		}

		// The first window ending does not hide armor while the second is running.
		move(now + armorRevealTicks)
		sent = nil
		p.tickArmorVisibility()
		if p.armorHidden() || len(armorFlagValues(sent)) != 0 {
			t.Fatalf("hid at the old reveal end: state %+v sent %v", p.armor, armorFlagValues(sent))
		}

		// The second window ends 100 ticks after the second hurt.
		move(now + 50 + armorRevealTicks)
		sent = nil
		p.tickArmorVisibility()
		want := int64(1 << (actorFlagArmorHidden - flagsThreeFirst))
		if !p.armorHidden() || p.actorFlagsThree() != want {
			t.Fatalf("did not hide at the extended reveal end: state %+v flags %d", p.armor, p.actorFlagsThree())
		}
		if flags := armorFlagValues(sent); len(flags) != 1 || flags[0] != want {
			t.Fatalf("hide after reveal sent flags %v, want [%d]", flags, want)
		}

		// Hurt again, then turn the rule off in the middle of the reveal.
		hurtAt := p.entity.Tick()
		p.hurt = hurtState{}
		p.TakeDamage(2, DamageSource{Cause: DamageEntityAttack})
		if p.armorHidden() || p.armor.revealUntil != hurtAt+armorRevealTicks {
			t.Fatalf("third hurt: %+v", p.armor)
		}
		move(hurtAt + 10)
		setInvisibleArmorRule(p, false)
		sent = nil
		p.tickArmorVisibility()
		if p.armor.hidden || p.armor.asked || p.armor.hide || p.armor.revealUntil != 0 {
			t.Fatalf("rule off during reveal kept state: %+v", p.armor)
		}
		if flags := armorFlagValues(sent); len(flags) != 1 || flags[0] != 0 {
			t.Fatalf("rule off during reveal sent flags %v, want [0]", flags)
		}

		// No later restore packet arrives after the old reveal boundary.
		sent = nil
		move(hurtAt + armorRevealTicks + 1)
		p.tickArmorVisibility()
		if p.armorHidden() || len(armorFlagValues(sent)) != 0 {
			t.Fatalf("rule off re-hid later: state %+v flags %v", p.armor, armorFlagValues(sent))
		}

		// Turning the rule on does not hide armor by itself; a new request does.
		setInvisibleArmorRule(p, true)
		p.tickArmorVisibility()
		if p.armorHidden() {
			t.Fatal("rule on hid armor without a request")
		}
		handleToggleArmorVisibility(p, &packet.PlayerToggleArmorVisibilityRequest{HideArmor: true})
		sent = nil
		p.tickArmorVisibility()
		if !p.armorHidden() {
			t.Fatalf("request after rule on did not hide: %+v", p.armor)
		}
		if flags := armorFlagValues(sent); len(flags) != 1 || flags[0] != want {
			t.Fatalf("request after rule on sent flags %v, want [%d]", flags, want)
		}
	})
}

// The HideArmor preference is saved as 0/1 and loaded as a pending hide request: applied
// on the first tick with the rule on, dropped without hiding with it off.
func TestArmorVisibilityPersistenceRoundTrip(t *testing.T) {
	t.Parallel()
	for _, ruleOn := range []bool{true, false} {
		p, d := machineWorld(t)
		var sent []packet.Packet
		p.flush = func() {}
		p.unsent = func(pk packet.Packet) { sent = append(sent, pk) }
		p.entity = d.NewEntity(world.EntityConfig{UniqueID: 2, RuntimeID: p.s.runtimeIDs.Add(1), Pos: mgl32.Vec3{4, 0, 5}, Owner: p})
		d.Add(p.entity)
		waitPlayer(t, d, p)

		runIn(t, d, func(*world.Region) {
			setInvisibleArmorRule(p, ruleOn)
			p.loadArmorVisibility(map[string]any{hideArmorTag: uint8(1)})
			if !p.armor.asked || !p.armor.hide || p.armor.hidden {
				t.Fatalf("rule %v load: state %+v, want pending hide", ruleOn, p.armor)
			}
			p.tickArmorVisibility()
			if ruleOn {
				if !p.armorHidden() {
					t.Fatalf("rule on load did not hide: %+v", p.armor)
				}
				data := map[string]any{}
				p.saveArmorVisibility(data)
				if data[hideArmorTag] != uint8(1) {
					t.Fatalf("rule on saved %v, want 1", data[hideArmorTag])
				}
			} else {
				if p.armor.hidden || p.armor.asked {
					t.Fatalf("rule off load kept request: %+v", p.armor)
				}
				data := map[string]any{}
				p.saveArmorVisibility(data)
				if data[hideArmorTag] != uint8(0) {
					t.Fatalf("rule off saved %v, want 0", data[hideArmorTag])
				}
			}
			if flags := armorFlagValues(sent); ruleOn {
				want := int64(1 << (actorFlagArmorHidden - flagsThreeFirst))
				if len(flags) != 1 || flags[0] != want {
					t.Fatalf("rule on load sent flags %v, want [%d]", flags, want)
				}
			} else if len(flags) != 0 {
				t.Fatalf("rule off load sent flags %v, want none", flags)
			}
		})
	}
}

// Hidden armor is visible to other players on AddPlayer when they join and every change of
// the flag is broadcast to viewers as SetActorData key 139; a viewer joining during a
// reveal sees visible armor.
func TestArmorVisibilityOtherPlayersSeeFlag(t *testing.T) {
	t.Parallel()
	p, d := machineWorld(t)
	var selfSent []packet.Packet
	p.flush = func() {}
	p.unsent = func(pk packet.Packet) { selfSent = append(selfSent, pk) }
	var seen []packet.Packet
	v := d.AddViewer(func(pk packet.Packet) { seen = append(seen, pk) }, func() {})
	defer v.Close()
	v.Move(world.ChunkPos(0, 0), 2)
	waitZone(t, v)
	p.entity = d.NewEntity(world.EntityConfig{UniqueID: 2, RuntimeID: p.s.runtimeIDs.Add(1), Pos: mgl32.Vec3{4, 0, 5}, Owner: p})
	d.Add(p.entity)
	seer := d.NewEntity(world.EntityConfig{
		UniqueID: 9002, RuntimeID: p.s.runtimeIDs.Add(1), Pos: mgl32.Vec3{5, 0, 5}, Viewer: v,
	})
	d.Add(seer)
	waitRegion(t, d, func(r *world.Region) bool { return p.entity.Region() == r && seer.Sees(p.entity) })

	runIn(t, d, func(*world.Region) {
		setInvisibleArmorRule(p, true)
		handleToggleArmorVisibility(p, &packet.PlayerToggleArmorVisibilityRequest{HideArmor: true})
		seen = nil
		p.tickArmorVisibility()
		want := int64(1 << (actorFlagArmorHidden - flagsThreeFirst))
		if !p.armorHidden() {
			t.Fatal("not hidden")
		}
		// A player joining now gets the hidden flag in its own metadata (same flag set as
		// spawnPackets' AddPlayer metadata).
		if got := p.ownMetadata()[actorDataKeyFlags3]; got != want {
			t.Fatalf("own join metadata key 139 = %v, want %d", got, want)
		}
		if flags := armorFlagValues(seen); len(flags) == 0 || flags[len(flags)-1] != want {
			t.Fatalf("viewer saw flags %v, want last %d", flags, want)
		}
		// Hurt reveals to viewers too; expiry hides again.
		seen = nil
		now := p.entity.Tick()
		p.TakeDamage(2, DamageSource{Cause: DamageEntityAttack})
		if flags := armorFlagValues(seen); len(flags) == 0 || flags[len(flags)-1] != 0 {
			t.Fatalf("viewer saw hurt flags %v, want last 0", flags)
		}
		// During the reveal, joining metadata has no hide bit.
		if got := p.ownMetadata()[actorDataKeyFlags3]; got != int64(0) {
			t.Fatalf("own join metadata during reveal key 139 = %v, want 0", got)
		}
		pos, rot := p.entity.Position(), p.entity.Rotation()
		p.entity.Apply(world.Movement{Pos: pos, Rot: rot, OnGround: p.entity.OnGround(), Tick: now + armorRevealTicks})
		seen = nil
		p.tickArmorVisibility()
		if flags := armorFlagValues(seen); len(flags) != 1 || flags[0] != want {
			t.Fatalf("viewer saw hide-after-reveal flags %v, want [%d]", flags, want)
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
