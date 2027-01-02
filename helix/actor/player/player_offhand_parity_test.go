package player

import (
	"testing"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/helix-bedrock/helix-data/itemname"
	"github.com/helix-bedrock/helix/world"
	"github.com/helix-bedrock/protocol"
	"github.com/helix-bedrock/protocol/packet"
)

// TestActingHand checks that inventory actions read and write the off-hand while an off-hand
// transaction runs, and the selected hotbar slot otherwise.
func TestActingHand(t *testing.T) {
	t.Parallel()
	inv := playerItems{}
	inv.held = 2
	inv.main[2] = ItemStack{Name: "minecraft:stone", Count: 3, NetID: 1}
	inv.offhand[0] = ItemStack{Name: "minecraft:dirt", Count: 2, NetID: 2}
	if got := inv.Held(); got.Name != "minecraft:stone" || inv.heldSlot() != &inv.main[2] {
		t.Fatalf("main hand acted with %+v", got)
	}
	inv.actingOffhand = true
	if inv.heldSlot() != &inv.offhand[0] || inv.Held().Name != "minecraft:dirt" {
		t.Fatalf("off-hand transaction acted with %+v", inv.Held())
	}
	inv.heldSlot().Count--
	if inv.offhand[0].Count != 1 || inv.main[2].Count != 3 {
		t.Fatalf("counts offhand %d main %d, want 1 and 3", inv.offhand[0].Count, inv.main[2].Count)
	}
	inv.actingOffhand = false
	if got := inv.Held(); got.Name != "minecraft:stone" {
		t.Fatalf("after the transaction main hand is %+v", got)
	}
}

// TestUsingStackOffhand checks that an off-hand use follows the off-hand item whatever the
// selected hotbar slot is, while a main-hand use ends when another slot is selected.
func TestUsingStackOffhand(t *testing.T) {
	t.Parallel()
	p := &Player{}
	p.inventory.held = 1
	p.inventory.offhand[0] = ItemStack{Name: "minecraft:apple", Count: 4}
	u := usingState{active: true, slot: 1, offhand: true, item: p.inventory.offhand[0]}
	p.inventory.held = 5
	held, ok := p.usingStack(&u)
	if !ok || held.Name != "minecraft:apple" {
		t.Fatalf("off-hand use after slot change: %+v %v", held, ok)
	}
	p.inventory.main[5] = ItemStack{Name: "minecraft:bow"}
	u = usingState{active: true, slot: 5, item: p.inventory.main[5]}
	if held, ok := p.usingStack(&u); !ok || held.Name != "minecraft:bow" {
		t.Fatalf("main-hand use: %+v %v", held, ok)
	}
	p.inventory.held = 6
	if _, ok := p.usingStack(&u); ok {
		t.Fatal("main-hand use went on after another slot was selected")
	}
}

// TestSwapOffhand checks that swapOffhand conserves items, syncs the offhand with
// InventoryContent (never InventorySlot for WindowIDOffHand), debounces duplicate signals
// from one press, and respects the offhand_parity experiment gate.
func TestSwapOffhand(t *testing.T) {
	t.Parallel()
	p, d := machineWorld(t)
	var sent []packet.Packet
	p.flush = func() {}
	p.unsent = func(pk packet.Packet) { sent = append(sent, pk) }
	p.entity = d.NewEntity(world.EntityConfig{UniqueID: 3, RuntimeID: p.s.runtimeIDs.Add(1), Pos: mgl32.Vec3{4, 0, 5}, Owner: p})
	d.Add(p.entity)
	waitPlayer(t, d, p)

	onRegion(d, func(r *world.Region) {
		sword := ItemStack{Name: itemname.DiamondSword, Count: 1, NetID: 42}
		p.inventory.held = 0
		p.inventory.main[0] = sword
		p.inventory.offhand[0] = ItemStack{}

		// Without offhand_parity, a non-offhand item (sword) does not swap.
		p.s.level.Experiments = nil
		p.swapOffhand()
		if p.inventory.main[0].Name != itemname.DiamondSword || !p.inventory.offhand[0].Empty() {
			t.Fatalf("swapped sword without offhand_parity: main=%+v offhand=%+v", p.inventory.main[0], p.inventory.offhand[0])
		}

		// Without offhand_parity, a vanilla offhand item (shield) still swaps on F.
		p.swapOffhandAt = 0
		p.inventory.main[0] = ItemStack{Name: itemname.Shield, Count: 1, NetID: 43}
		sent = nil
		p.swapOffhand()
		if !p.inventory.main[0].Empty() || p.inventory.offhand[0].Name != itemname.Shield {
			t.Fatalf("shield swap without experiment failed: main=%+v offhand=%+v", p.inventory.main[0], p.inventory.offhand[0])
		}

		// With offhand_parity enabled, swapping a diamond sword moves it to offhand and sends
		// InventorySlot for main hand plus InventoryContent for WindowIDOffHand.
		p.s.level.Experiments = []protocol.ExperimentData{{Name: ExperimentOffhandParity, Enabled: true}}
		p.swapOffhandAt = 0
		p.inventory.main[0] = sword
		p.inventory.offhand[0] = ItemStack{}
		sent = nil
		p.swapOffhand()
		if !p.inventory.main[0].Empty() || p.inventory.offhand[0].Name != itemname.DiamondSword || p.inventory.offhand[0].NetID != 42 {
			t.Fatalf("swap with offhand_parity failed: main=%+v offhand=%+v", p.inventory.main[0], p.inventory.offhand[0])
		}

		// Duplicate signal on the same tick is debounced so it does not immediately swap back.
		p.swapOffhand()
		if !p.inventory.main[0].Empty() || p.inventory.offhand[0].Name != itemname.DiamondSword {
			t.Fatalf("duplicate signal swapped back: main=%+v offhand=%+v", p.inventory.main[0], p.inventory.offhand[0])
		}

		var gotMainSlot, gotOffhandContent bool
		for _, pk := range sent {
			switch pk := pk.(type) {
			case *packet.InventorySlot:
				if pk.WindowID == protocol.WindowIDOffHand {
					t.Fatalf("sent InventorySlot for WindowIDOffHand (Bedrock clients ignore it): %+v", pk)
				}
				if pk.WindowID == protocol.WindowIDInventory && pk.Slot == 0 && pk.NewItem.Stack.Count == 0 {
					gotMainSlot = true
				}
			case *packet.InventoryContent:
				if pk.WindowID == protocol.WindowIDOffHand && len(pk.Content) == 1 && pk.Content[0].StackNetworkID == 42 && pk.Content[0].Stack.Count == 1 {
					gotOffhandContent = true
				}
			}
		}
		if !gotMainSlot || !gotOffhandContent {
			t.Fatalf("missing sync packets: mainSlot=%v offhandContent=%v sent=%#v", gotMainSlot, gotOffhandContent, sent)
		}
		_ = r
	})
}

// TestSwapOffhandRefusedResync checks that a swap the server refuses (a non-offhand item without
// the Off-hand Parity experiment) conserves both stacks and sends both slots back, since the
// client may already have predicted the swap.
func TestSwapOffhandRefusedResync(t *testing.T) {
	t.Parallel()
	p, d := machineWorld(t)
	var sent []packet.Packet
	p.flush = func() {}
	p.unsent = func(pk packet.Packet) { sent = append(sent, pk) }
	p.entity = d.NewEntity(world.EntityConfig{UniqueID: 4, RuntimeID: p.s.runtimeIDs.Add(1), Pos: mgl32.Vec3{4, 0, 5}, Owner: p})
	d.Add(p.entity)
	waitPlayer(t, d, p)

	onRegion(d, func(r *world.Region) {
		p.s.level.Experiments = nil
		p.inventory.held = 0
		p.inventory.main[0] = ItemStack{Name: itemname.DiamondSword, Count: 1, NetID: 51}
		p.inventory.offhand[0] = ItemStack{Name: itemname.Shield, Count: 1, NetID: 52}
		sent = nil
		p.swapOffhand()
		if p.inventory.main[0].Name != itemname.DiamondSword || p.inventory.main[0].NetID != 51 ||
			p.inventory.offhand[0].Name != itemname.Shield || p.inventory.offhand[0].NetID != 52 {
			t.Fatalf("refused swap changed items: main=%+v offhand=%+v", p.inventory.main[0], p.inventory.offhand[0])
		}
		var gotMain, gotOffhand bool
		for _, pk := range sent {
			switch pk := pk.(type) {
			case *packet.InventorySlot:
				if pk.WindowID == protocol.WindowIDInventory && pk.Slot == 0 && pk.NewItem.StackNetworkID == 51 {
					gotMain = true
				}
			case *packet.InventoryContent:
				if pk.WindowID == protocol.WindowIDOffHand && len(pk.Content) == 1 && pk.Content[0].StackNetworkID == 52 {
					gotOffhand = true
				}
			}
		}
		if !gotMain || !gotOffhand {
			t.Fatalf("refused swap did not resync both slots: main=%v offhand=%v sent=%#v", gotMain, gotOffhand, sent)
		}
		_ = r
	})
}

// TestSwapOffhandNoOp checks that swapping equal or empty hands keeps both stacks and the
// selected slot unchanged.
func TestSwapOffhandNoOp(t *testing.T) {
	t.Parallel()
	p, d := machineWorld(t)
	p.flush = func() {}
	p.unsent = func(packet.Packet) {}
	p.entity = d.NewEntity(world.EntityConfig{UniqueID: 5, RuntimeID: p.s.runtimeIDs.Add(1), Pos: mgl32.Vec3{4, 0, 5}, Owner: p})
	d.Add(p.entity)
	waitPlayer(t, d, p)

	onRegion(d, func(r *world.Region) {
		p.s.level.Experiments = nil
		p.inventory.held = 3
		p.inventory.main[3] = ItemStack{}
		p.inventory.offhand[0] = ItemStack{}
		p.swapOffhandAt = 0
		p.swapOffhand()
		if !p.inventory.main[3].Empty() || !p.inventory.offhand[0].Empty() {
			t.Fatalf("empty swap made items: main=%+v offhand=%+v", p.inventory.main[3], p.inventory.offhand[0])
		}
		p.swapOffhandAt = 0
		p.inventory.main[3] = ItemStack{Name: itemname.Shield, Count: 1, NetID: 61}
		p.inventory.offhand[0] = ItemStack{Name: itemname.Shield, Count: 1, NetID: 62}
		p.swapOffhand()
		if p.inventory.main[3].NetID != 62 || p.inventory.offhand[0].NetID != 61 || p.inventory.held != 3 {
			t.Fatalf("same-item swap: main=%+v offhand=%+v held=%d", p.inventory.main[3], p.inventory.offhand[0], p.inventory.held)
		}
		_ = r
	})
}
