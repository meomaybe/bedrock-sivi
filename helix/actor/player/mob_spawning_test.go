package player

import "testing"

// TestMobSpawningLive checks that a world's mob-spawning setting gives the starting value and
// that SetMobSpawning overrides it until the server stops.
func TestMobSpawningLive(t *testing.T) {
	t.Parallel()
	h := &Host{level: Level{NoMobSpawning: true}}
	if h.MobSpawning() {
		t.Fatal("a world with mob spawning off reports it on")
	}
	h.SetMobSpawning(true)
	if !h.MobSpawning() {
		t.Fatal("SetMobSpawning(true) left mob spawning off")
	}
	on := &Host{}
	if !on.MobSpawning() {
		t.Fatal("a world with mob spawning on reports it off")
	}
	on.SetMobSpawning(false)
	if on.MobSpawning() {
		t.Fatal("SetMobSpawning(false) left mob spawning on")
	}
}
