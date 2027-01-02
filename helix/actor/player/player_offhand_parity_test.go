package player

import (
	"reflect"
	"testing"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/helix-bedrock/helix-data/itemname"
	gameitem "github.com/helix-bedrock/helix/game/item"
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

// TestSwapOffhandPreservesStackData checks a successful swap moves whole stacks with
// counts, network IDs, custom names, enchantments and tags intact, in both directions, and
// checks locked stacks are refused with both slots resynced and unchanged.
func TestSwapOffhandPreservesStackData(t *testing.T) {
	t.Parallel()
	p, d := machineWorld(t)
	var sent []packet.Packet
	p.flush = func() {}
	p.unsent = func(pk packet.Packet) { sent = append(sent, pk) }
	p.entity = d.NewEntity(world.EntityConfig{UniqueID: 6, RuntimeID: p.s.runtimeIDs.Add(1), Pos: mgl32.Vec3{4, 0, 5}, Owner: p})
	d.Add(p.entity)
	waitPlayer(t, d, p)

	onRegion(d, func(*world.Region) {
		p.s.level.Experiments = []protocol.ExperimentData{{Name: ExperimentOffhandParity, Enabled: true}}
		p.inventory.held = 4
		sword := ItemStack{Name: itemname.DiamondSword, Count: 1, Meta: 7, NetID: 71}.
			WithName("Thunder").WithEnchant(9, 5).WithTag("custom_tag", int32(1234))
		shield := ItemStack{Name: itemname.Shield, Count: 1, Meta: 3, NetID: 72}.
			WithName("Bulwark").WithTag("custom_tag", int32(5678))
		if sword.CustomName() != "Thunder" || shield.CustomName() != "Bulwark" || !sword.HasEnchant(9) {
			t.Fatalf("test setup lost item data: sword=%+v shield=%+v", sword, shield)
		}
		p.inventory.main[4] = sword
		p.inventory.offhand[0] = shield

		p.swapOffhandAt = 0
		p.swapOffhand()
		gotMain, gotOff := p.inventory.main[4], p.inventory.offhand[0]
		if gotMain.Name != shield.Name || gotMain.Count != shield.Count || gotMain.Meta != shield.Meta ||
			gotMain.NetID != shield.NetID || gotMain.CustomName() != shield.CustomName() ||
			!reflect.DeepEqual(gotMain.Tag, shield.Tag) {
			t.Fatalf("offhand did not move whole to main: got %+v, want %+v", gotMain, shield)
		}
		if gotOff.Name != sword.Name || gotOff.Count != sword.Count || gotOff.Meta != sword.Meta ||
			gotOff.NetID != sword.NetID || gotOff.CustomName() != sword.CustomName() ||
			!gotOff.HasEnchant(9) || !reflect.DeepEqual(gotOff.Tag, sword.Tag) {
			t.Fatalf("main did not move whole to offhand: got %+v, want %+v", gotOff, sword)
		}

		// Swap back after the debounce: both stacks return exactly as they started.
		p.swapOffhandAt = 0
		p.swapOffhand()
		if !reflect.DeepEqual(p.inventory.main[4], sword) || !reflect.DeepEqual(p.inventory.offhand[0], shield) {
			t.Fatalf("swap back changed stacks: main=%+v offhand=%+v", p.inventory.main[4], p.inventory.offhand[0])
		}

		// A stack locked in its slot stays put, whether it is in the main hand or offhand,
		// and both slots are sent back unchanged.
		lockedSword := sword.WithLock(gameitem.LockedInSlot)
		for _, c := range []struct {
			name      string
			main, off ItemStack
		}{
			{"locked main", lockedSword, shield},
			{"locked offhand", sword, shield.WithLock(gameitem.LockedInSlot)},
		} {
			p.inventory.main[4], p.inventory.offhand[0] = c.main, c.off
			p.swapOffhandAt = 0
			sent = nil
			p.swapOffhand()
			if !reflect.DeepEqual(p.inventory.main[4], c.main) || !reflect.DeepEqual(p.inventory.offhand[0], c.off) {
				t.Fatalf("%s changed items: main=%+v offhand=%+v", c.name, p.inventory.main[4], p.inventory.offhand[0])
			}
			var gotMain, gotOff bool
			for _, pk := range sent {
				switch pk := pk.(type) {
				case *packet.InventorySlot:
					if pk.WindowID == protocol.WindowIDInventory && pk.Slot == 4 && pk.NewItem.StackNetworkID == c.main.NetID &&
						pk.NewItem.Stack.Count == uint16(c.main.Count) {
						gotMain = true
					}
				case *packet.InventoryContent:
					if pk.WindowID == protocol.WindowIDOffHand && len(pk.Content) == 1 &&
						pk.Content[0].StackNetworkID == c.off.NetID && pk.Content[0].Stack.Count == uint16(c.off.Count) {
						gotOff = true
					}
				}
			}
			if !gotMain || !gotOff {
				t.Fatalf("%s did not resync both slots: main=%v offhand=%v sent=%#v", c.name, gotMain, gotOff, sent)
			}
		}
	})
}

// TestSwapOffhandExperimentStates checks a non-offhand item is refused and resynced in
// every off state (no list, experiment disabled, another experiment) and accepted only
// with OffhandParity enabled; a vanilla-offhand item swaps in every state.
func TestSwapOffhandExperimentStates(t *testing.T) {
	t.Parallel()
	p, d := machineWorld(t)
	var sent []packet.Packet
	p.flush = func() {}
	p.unsent = func(pk packet.Packet) { sent = append(sent, pk) }
	p.entity = d.NewEntity(world.EntityConfig{UniqueID: 7, RuntimeID: p.s.runtimeIDs.Add(1), Pos: mgl32.Vec3{4, 0, 5}, Owner: p})
	d.Add(p.entity)
	waitPlayer(t, d, p)

	onRegion(d, func(*world.Region) {
		states := []struct {
			name string
			exps []protocol.ExperimentData
			want bool
		}{
			{"no list", nil, false},
			{"disabled", []protocol.ExperimentData{{Name: ExperimentOffhandParity, Enabled: false}}, false},
			{"other experiment", []protocol.ExperimentData{{Name: "other_experiment", Enabled: true}}, false},
			{"enabled", []protocol.ExperimentData{{Name: ExperimentOffhandParity, Enabled: true}}, true},
			{"enabled among others", []protocol.ExperimentData{{Name: "aaa", Enabled: true}, {Name: ExperimentOffhandParity, Enabled: true}}, true},
		}
		p.inventory.held = 1
		for _, st := range states {
			p.s.level.Experiments = st.exps
			sword := ItemStack{Name: itemname.DiamondSword, Count: 1, NetID: 81}.WithName("Sword")
			shield := ItemStack{Name: itemname.Shield, Count: 1, NetID: 82}.WithName("Shield")
			p.inventory.main[1], p.inventory.offhand[0] = sword, shield
			p.swapOffhandAt = 0
			sent = nil
			p.swapOffhand()
			if st.want {
				if p.inventory.main[1].Name != shield.Name || p.inventory.offhand[0].Name != sword.Name {
					t.Fatalf("%s: eligible sword did not swap: main=%+v offhand=%+v", st.name, p.inventory.main[1], p.inventory.offhand[0])
				}
				continue
			}
			if !reflect.DeepEqual(p.inventory.main[1], sword) || !reflect.DeepEqual(p.inventory.offhand[0], shield) {
				t.Fatalf("%s: ineligible sword moved: main=%+v offhand=%+v", st.name, p.inventory.main[1], p.inventory.offhand[0])
			}
			var gotMain, gotOff bool
			for _, pk := range sent {
				switch pk := pk.(type) {
				case *packet.InventorySlot:
					if pk.WindowID == protocol.WindowIDInventory && pk.Slot == 1 && pk.NewItem.StackNetworkID == 81 {
						gotMain = true
					}
				case *packet.InventoryContent:
					if pk.WindowID == protocol.WindowIDOffHand && len(pk.Content) == 1 && pk.Content[0].StackNetworkID == 82 {
						gotOff = true
					}
				}
			}
			if !gotMain || !gotOff {
				t.Fatalf("%s: refused swap did not resync both slots: main=%v offhand=%v sent=%#v", st.name, gotMain, gotOff, sent)
			}
		}

		// A vanilla-offhand item (shield) swaps even without the experiment, and a second
		// signal for the same press does not swap it back or resend the refused slots.
		p.s.level.Experiments = nil
		p.inventory.main[1] = ItemStack{Name: itemname.Shield, Count: 1, NetID: 91}
		p.inventory.offhand[0] = ItemStack{Name: itemname.Shield, Count: 1, NetID: 92}
		p.swapOffhandAt = 0
		p.swapOffhand()
		if p.inventory.main[1].NetID != 92 || p.inventory.offhand[0].NetID != 91 {
			t.Fatalf("vanilla offhand item did not swap: main=%+v offhand=%+v", p.inventory.main[1], p.inventory.offhand[0])
		}
		p.swapOffhand()
		if p.inventory.main[1].NetID != 92 || p.inventory.offhand[0].NetID != 91 {
			t.Fatalf("duplicate signal swapped back: main=%+v offhand=%+v", p.inventory.main[1], p.inventory.offhand[0])
		}
		// A refused swap also debounces the duplicate signal, so the resync is sent once.
		p.s.level.Experiments = nil
		p.inventory.main[1] = ItemStack{Name: itemname.DiamondSword, Count: 1, NetID: 93}
		p.inventory.offhand[0] = ItemStack{Name: itemname.Shield, Count: 1, NetID: 94}
		p.swapOffhandAt = 0
		sent = nil
		p.swapOffhand()
		first := len(sent)
		p.swapOffhand()
		if first == 0 || len(sent) != first {
			t.Fatalf("duplicate refused signal sent extra packets: first %d, after %d", first, len(sent))
		}
		if p.inventory.main[1].NetID != 93 || p.inventory.offhand[0].NetID != 94 {
			t.Fatalf("refused duplicate changed items: main=%+v offhand=%+v", p.inventory.main[1], p.inventory.offhand[0])
		}
	})
}

// TestSwapOffhandDebounceTicks checks the two-tick debounce boundary: a swap recorded one
// tick ago is ignored, one recorded two ticks ago is allowed.
func TestSwapOffhandDebounceTicks(t *testing.T) {
	t.Parallel()
	p, d := machineWorld(t)
	p.flush = func() {}
	p.unsent = func(packet.Packet) {}
	p.entity = d.NewEntity(world.EntityConfig{UniqueID: 8, RuntimeID: p.s.runtimeIDs.Add(1), Pos: mgl32.Vec3{4, 0, 5}, Owner: p})
	d.Add(p.entity)
	waitPlayer(t, d, p)

	onRegion(d, func(r *world.Region) {
		p.s.level.Experiments = []protocol.ExperimentData{{Name: ExperimentOffhandParity, Enabled: true}}
		p.inventory.held = 2
		now := r.CurrentTick()
		p.inventory.main[2] = ItemStack{Name: itemname.DiamondSword, Count: 1, NetID: 101}
		p.inventory.offhand[0] = ItemStack{Name: itemname.Diamond, Count: 3, NetID: 102}
		// swapOffhandAt stores the world tick plus one: one tick later the elapsed
		// difference is one and the signal is ignored.
		p.swapOffhandAt = now
		p.swapOffhand()
		if p.inventory.main[2].NetID != 101 || p.inventory.offhand[0].NetID != 102 {
			t.Fatalf("swap one tick after a swap was not debounced: main=%+v offhand=%+v", p.inventory.main[2], p.inventory.offhand[0])
		}
		// Two ticks after (stored tick +1, now+1 gives elapsed 2) it is allowed.
		p.swapOffhandAt = now - 1
		p.swapOffhand()
		if p.inventory.main[2].NetID != 102 || p.inventory.offhand[0].NetID != 101 {
			t.Fatalf("swap two ticks after a swap was debounced: main=%+v offhand=%+v", p.inventory.main[2], p.inventory.offhand[0])
		}
	})
}

// TestSwapOffhandStopsUsing checks swapping while using an item ends the use and swaps
// the stack; the item in use is not consumed or duplicated.
func TestSwapOffhandStopsUsing(t *testing.T) {
	t.Parallel()
	p, d := machineWorld(t)
	p.flush = func() {}
	p.unsent = func(packet.Packet) {}
	p.entity = d.NewEntity(world.EntityConfig{UniqueID: 9, RuntimeID: p.s.runtimeIDs.Add(1), Pos: mgl32.Vec3{4, 0, 5}, Owner: p})
	d.Add(p.entity)
	waitPlayer(t, d, p)

	onRegion(d, func(*world.Region) {
		p.s.level.Experiments = []protocol.ExperimentData{{Name: ExperimentOffhandParity, Enabled: true}}
		p.inventory.held = 0
		food := ItemStack{Name: itemname.Bread, Count: 5, NetID: 111}
		off := ItemStack{Name: itemname.DiamondSword, Count: 1, NetID: 112}
		p.inventory.main[0], p.inventory.offhand[0] = food, off
		p.using = usingState{active: true, slot: 0, item: food, left: 10}
		p.swapOffhandAt = 0
		p.swapOffhand()
		if p.using.active {
			t.Fatalf("swap left using active: %+v", p.using)
		}
		if p.inventory.main[0].NetID != 112 || p.inventory.offhand[0].NetID != 111 ||
			p.inventory.main[0].Count != 1 || p.inventory.offhand[0].Count != 5 {
			t.Fatalf("swap while using changed stacks: main=%+v offhand=%+v", p.inventory.main[0], p.inventory.offhand[0])
		}
	})
}

// TestSwapOffhandWithInventoryRequest checks a swap and an inventory stack request in the
// same tick conserve items whichever runs first, and the swapped stack keeps the network
// ID the client names it by.
func TestSwapOffhandWithInventoryRequest(t *testing.T) {
	t.Parallel()
	p, d := machineWorld(t)
	p.flush = func() {}
	p.unsent = func(packet.Packet) {}
	p.entity = d.NewEntity(world.EntityConfig{UniqueID: 10, RuntimeID: p.s.runtimeIDs.Add(1), Pos: mgl32.Vec3{4, 0, 5}, Owner: p})
	d.Add(p.entity)
	waitPlayer(t, d, p)

	onRegion(d, func(*world.Region) {
		p.s.level.Experiments = []protocol.ExperimentData{{Name: ExperimentOffhandParity, Enabled: true}}
		p.inventory.held = 0
		take := func(requestID int32, src protocol.StackRequestSlotInfo, count byte) protocol.ItemStackResponse {
			a := &protocol.TakeStackRequestAction{}
			a.Count, a.Source, a.Destination = count, src, slotInfo(containerCursor, 0, 0)
			handleItemStackRequest(p, &packet.ItemStackRequest{Requests: []protocol.ItemStackRequest{{
				RequestID: requestID, Actions: []protocol.StackRequestAction{a},
			}}})
			return protocol.ItemStackResponse{}
		}

		// Request first: take 4 of 10 diamonds out of the main hand to the cursor, then
		// swap the remaining diamonds with the offhand shield.
		p.inventory.main[0] = ItemStack{Name: itemname.Diamond, Count: 10, NetID: 121}
		p.inventory.offhand[0] = ItemStack{Name: itemname.Shield, Count: 1, NetID: 122}
		p.inventory.ui[cursorSlot] = ItemStack{}
		take(1, slotInfo(containerHotbar, 0, 121), 4)
		if p.inventory.main[0].Count != 6 || p.inventory.ui[cursorSlot].Count != 4 {
			t.Fatalf("request before swap: main=%+v cursor=%+v", p.inventory.main[0], p.inventory.ui[cursorSlot])
		}
		p.swapOffhandAt = 0
		p.swapOffhand()
		if p.inventory.main[0].Name != itemname.Shield || p.inventory.main[0].NetID != 122 ||
			p.inventory.offhand[0].Name != itemname.Diamond || p.inventory.offhand[0].Count != 6 ||
			p.inventory.offhand[0].NetID != 121 || p.inventory.ui[cursorSlot].Count != 4 {
			t.Fatalf("swap after request: main=%+v offhand=%+v cursor=%+v",
				p.inventory.main[0], p.inventory.offhand[0], p.inventory.ui[cursorSlot])
		}

		// Swap first, then a request naming the stack by the same network ID in its new
		// offhand slot takes 2 more; nothing is lost or duplicated.
		p.inventory.main[0] = ItemStack{Name: itemname.Diamond, Count: 10, NetID: 123}
		p.inventory.offhand[0] = ItemStack{Name: itemname.Shield, Count: 1, NetID: 124}
		p.inventory.ui[cursorSlot] = ItemStack{}
		p.swapOffhandAt = 0
		p.swapOffhand()
		take(2, slotInfo(containerOffhand, offhandSlot, 123), 2)
		if p.inventory.offhand[0].Name != itemname.Diamond || p.inventory.offhand[0].Count != 8 ||
			p.inventory.offhand[0].NetID != 123 || p.inventory.ui[cursorSlot].Count != 2 ||
			p.inventory.main[0].Name != itemname.Shield || p.inventory.main[0].NetID != 124 {
			t.Fatalf("request after swap: main=%+v offhand=%+v cursor=%+v",
				p.inventory.main[0], p.inventory.offhand[0], p.inventory.ui[cursorSlot])
		}
	})
}

// TestOffhandParityInStartGame checks that an enabled offhand_parity experiment reaches
// StartGame intact and that the session sees the offhand gate as on.
func TestOffhandParityInStartGame(t *testing.T) {
	t.Parallel()
	p, d := machineWorld(t)
	p.dim = d
	runIn(t, d, func(*world.Region) {
		p.s.level.Experiments = []protocol.ExperimentData{{Name: ExperimentOffhandParity, Enabled: true}}
		p.s.level.ExperimentsPreviouslyToggled = true
		pk := p.startGame(mgl32.Vec3{}, protocol.BlockPos{}, world.Rotation{})
		if !p.offhandParity() {
			t.Fatal("session does not see offhand_parity as enabled")
		}
		found := false
		for _, e := range pk.Experiments {
			if e.Name == ExperimentOffhandParity && e.Enabled {
				found = true
			}
		}
		if !found {
			t.Fatalf("StartGame experiments = %+v, want enabled %s", pk.Experiments, ExperimentOffhandParity)
		}
		if !pk.ExperimentsPreviouslyToggled {
			t.Fatal("StartGame does not report experiments previously toggled")
		}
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
