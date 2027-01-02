package player

import (
	"testing"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/helix-bedrock/helix-data/itemname"
	"github.com/helix-bedrock/helix/world"
	"github.com/helix-bedrock/protocol/packet"
)

// TestActorEventFeedEcho checks that the Feed event the client sends while it eats
// or drinks is passed back to it for the item the server has it using: only its own
// event, only for the item in use, at most once per eating interval shared with
// showEating, and never for another event.
func TestActorEventFeedEcho(t *testing.T) {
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

	runIn(t, d, func(r *world.Region) {
		p.inventory.held = 0
		food := ItemStack{Name: itemname.Bread, Count: 5, NetID: 1}
		p.inventory.main[0] = food
		p.using = usingState{active: true, slot: 0, item: food, left: 1000}
		it, ok := p.s.reg.Items.ByName(itemname.Bread)
		if !ok {
			t.Fatal("bread is not an item")
		}
		data := int32(it.ID)<<16 | int32(uint16(food.Meta))
		feed := func(runtimeID uint64, event byte, eventData int32) {
			p.Feed(&packet.ActorEvent{EntityRuntimeID: runtimeID, EventType: event, EventData: eventData})
			p.handleInput(p.entity)
		}
		echoed := func() []*packet.ActorEvent {
			var out []*packet.ActorEvent
			for _, pk := range sent {
				if ev, ok := pk.(*packet.ActorEvent); ok && ev.EventType == packet.ActorEventFeed {
					out = append(out, ev)
				}
			}
			return out
		}

		feed(p.runtimeID+1, packet.ActorEventFeed, data) // another entity's event
		feed(p.runtimeID, packet.ActorEventHurt, data)   // another event
		feed(p.runtimeID, packet.ActorEventFeed, data+1) // another item than the one in use
		p.using.active = false
		feed(p.runtimeID, packet.ActorEventFeed, data) // not using anything
		p.using.active = true
		if n := len(echoed()); n != 0 {
			t.Fatalf("%d feed events echoed when none should be", n)
		}

		sent = nil
		feed(p.runtimeID, packet.ActorEventFeed, data)
		evs := echoed()
		if len(evs) != 1 {
			t.Fatalf("%d feed events echoed, want 1", len(evs))
		}
		if evs[0].EntityRuntimeID != p.runtimeID || evs[0].EventData != data {
			t.Fatalf("echoed %+v, want runtime ID %d data %d", evs[0], p.runtimeID, data)
		}
		p.showEating(food) // the server eating timer in the same interval must not double-send
		if n := len(echoed()); n != 1 {
			t.Fatalf("%d feed events after showEating in the same interval, want 1", n)
		}
		feed(p.runtimeID, packet.ActorEventFeed, data) // same interval again
		if n := len(echoed()); n != 1 {
			t.Fatalf("%d feed events echoed in one eating interval, want 1", n)
		}
		p.using.left = p.using.feedLeft - eatEffectEvery // next eating interval
		feed(p.runtimeID, packet.ActorEventFeed, data)
		if n := len(echoed()); n != 2 {
			t.Fatalf("%d feed events echoed over two intervals, want 2", n)
		}
		p.using.left = p.using.feedLeft - eatEffectEvery // no client event this interval: showEating still sends to the eater
		p.showEating(food)
		if n := len(echoed()); n != 3 {
			t.Fatalf("%d feed events after showEating without client Feed, want 3", n)
		}
		feed(p.runtimeID, packet.ActorEventFeed, data) // inbound echo right after must not duplicate
		if n := len(echoed()); n != 3 {
			t.Fatalf("%d feed events after client Feed following showEating, want 3", n)
		}

		sent = nil
		milk := ItemStack{Name: itemname.MilkBucket, Count: 1, NetID: 2}
		p.inventory.main[0] = milk
		p.using = usingState{active: true, slot: 0, item: milk, left: 1000, milk: true}
		mi, ok := p.s.reg.Items.ByName(itemname.MilkBucket)
		if !ok {
			t.Fatal("milk bucket is not an item")
		}
		feed(p.runtimeID, packet.ActorEventFeed, int32(mi.ID)<<16)
		if n := len(echoed()); n != 1 {
			t.Fatalf("%d milk feed events echoed, want 1", n)
		}
		feed(p.runtimeID, packet.ActorEventFeed, data) // the bread's data for milk in hand
		if n := len(echoed()); n != 1 {
			t.Fatalf("%d feed events echoed with another item's data, want 1", n)
		}
	})
}
