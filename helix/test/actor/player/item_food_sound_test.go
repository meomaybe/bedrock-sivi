package player_test

import (
	"testing"

	"github.com/helix-bedrock/helix-data/itemname"
	"github.com/helix-bedrock/helix/actor/player"
	"github.com/helix-bedrock/helix/internal/playertest"
	"github.com/helix-bedrock/helix/internal/regiontest"
	"github.com/helix-bedrock/helix/world"
	"github.com/helix-bedrock/protocol/packet"
	"github.com/helix-bedrock/world/mcdb"
)

// TestEatingShowsFeedToEater has a player eat and drink: the player and a player
// who sees it are both sent the FEED actor event for each bite, with the item, so
// the eater's own client plays its eating and drinking sound.
func TestEatingShowsFeedToEater(t *testing.T) {
	t.Parallel()
	w := playertest.Open(t, player.Start{})
	p := w.Player
	self := &regiontest.PacketLog{}
	w.Run(func(*world.Region) {
		*w.In.Flush = func() {}
		*w.In.Unsent = self.Add
	})
	seen := &regiontest.PacketLog{}
	v := w.Dim.AddViewer(seen.Add, func() {})
	t.Cleanup(v.Close)
	v.Move(mcdb.ChunkPos{}, 2)
	regiontest.WaitZone(t, v)
	const observerID = 901
	observer := w.Dim.AddEntity(world.EntityConfig{
		UniqueID: observerID, RuntimeID: observerID, Pos: p.Entity().Position(), Viewer: v,
	})
	w.Wait(t, func(*world.Region) bool { return observer.Sees(p.Entity()) })

	feedEvents := func(log *regiontest.PacketLog) []*packet.ActorEvent {
		var out []*packet.ActorEvent
		for _, e := range regiontest.Sent[*packet.ActorEvent](log) {
			if e.EventType == packet.ActorEventFeed {
				out = append(out, e)
			}
		}
		return out
	}

	for _, c := range []struct {
		name  string
		ticks int
		// bites is the number of FEED events for the item: every four ticks once fewer than 26 are left.
		bites int
	}{
		{itemname.Apple, 32, 6},
		{itemname.DriedKelp, 16, 3},
		{itemname.MilkBucket, 32, 6},
		{itemname.Potion, 32, 6},
	} {
		t.Run(c.name, func(t *testing.T) {
			st := player.ItemStack{Name: c.name, Count: 1}
			itemID, ok := w.HostIn.ItemID(st)
			if !ok {
				t.Fatalf("no item %q", c.name)
			}
			self.Reset()
			seen.Reset()
			var ticks int
			var done bool
			w.Run(func(*world.Region) {
				p.Inventory().Clear()
				p.ClearEffects()
				p.SetFood(player.Food{Hunger: 8})
				p.Inventory().SetItem(p.HeldSlot(), st)
				w.UseHeld(t, false)
				for ticks < c.ticks+1 && w.In.Using() {
					ticks++
					w.In.TickUsing()
				}
				done = !w.In.Using()
			})
			if !done || ticks != c.ticks {
				t.Fatalf("used for %d ticks (done %v), want %d", ticks, done, c.ticks)
			}
			wantData := itemID<<16 | int32(uint16(st.Meta))
			for _, who := range []struct {
				name string
				log  *regiontest.PacketLog
			}{{"eater", self}, {"viewer", seen}} {
				evs := feedEvents(who.log)
				if len(evs) != c.bites {
					t.Errorf("%s: got %d FEED events, want %d", who.name, len(evs), c.bites)
					continue
				}
				for _, e := range evs {
					if e.EventData != wantData {
						t.Errorf("%s: FEED data %#x, want %#x", who.name, e.EventData, wantData)
					}
				}
			}
		})
	}
}
