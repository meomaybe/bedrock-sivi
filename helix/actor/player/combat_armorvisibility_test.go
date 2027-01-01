package player

import (
	"testing"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/helix-bedrock/helix/world"
	"github.com/helix-bedrock/protocol/packet"
)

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
