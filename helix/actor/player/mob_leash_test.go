package player

import (
	"testing"

	"github.com/helix-bedrock/entity/behavior"
	"github.com/helix-bedrock/helix-data/entityname"
	"github.com/helix-bedrock/helix-data/itemname"
	"github.com/helix-bedrock/helix/world"
	"github.com/helix-bedrock/protocol"
)

// TestLeashMobItemInteract ties a cow with a lead sent as Item Interact (action 2), which
// the 1.26 client uses when a held item is used on an actor, then takes the lead off.
func TestLeashMobItemInteract(t *testing.T) {
	t.Parallel()
	p, d := meleeScene(t)
	p.gameMode = GameModeSurvival
	cow := spawnSettled(t, p, d, entityname.Cow)
	lead, ok := p.s.reg.Items.ByName(itemname.Lead)
	if !ok {
		t.Fatal("no lead item")
	}
	use := func(action int32) {
		t.Helper()
		tx := &protocol.UseItemOnEntityTransactionData{
			TargetEntityRuntimeID: cow.entity.RuntimeID(),
			ActionType:            action,
			HotBarSlot:            int32(p.inventory.held),
		}
		tx.HeldItem.Stack.NetworkID = int32(lead.ID)
		if p.inventory.Held().Empty() {
			tx.HeldItem.Stack.NetworkID = 0
		}
		runIn(t, d, func(*world.Region) { p.handleUseOnEntity(tx) })
		waitTicks(t, d, 1)
	}

	runIn(t, d, func(*world.Region) {
		p.inventory.main[p.inventory.held] = ItemStack{Name: itemname.Lead, Count: 1}
	})
	use(useItemOnEntityItemInteract)
	var holder behavior.ID
	runIn(t, d, func(*world.Region) { holder = cow.m.LeashHolder() })
	if holder != behavior.ID(p.entity.UniqueID()) {
		t.Fatalf("item interact: holder %v, want player", holder)
	}
	runIn(t, d, func(*world.Region) {
		if !p.inventory.Held().Empty() {
			t.Fatalf("lead still held: %+v", p.inventory.Held())
		}
		p.inventory.main[p.inventory.held] = ItemStack{}
	})
	use(protocol.UseItemOnEntityActionInteract)
	runIn(t, d, func(*world.Region) { holder = cow.m.LeashHolder() })
	if holder != behavior.NoID {
		t.Fatalf("unleash: holder %v", holder)
	}
}
