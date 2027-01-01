package localmods

import (
	"slices"
	"sync"
	"testing"

	"github.com/helix-bedrock/helix/actor/player"
	"github.com/helix-bedrock/helix/internal/playertest"
	"github.com/helix-bedrock/helix/world"
	"github.com/helix-bedrock/protocol/packet"
)

// regenWorld is a floor world with one player and the action-bar packets the
// player was sent.
type regenWorld struct {
	*playertest.World
	st regenState

	mu     sync.Mutex
	titles []string
	maxHp  float32
}

func newRegenWorld(t *testing.T) *regenWorld {
	t.Helper()
	w := playertest.OpenFloor(t)
	rw := &regenWorld{World: w}
	w.Freeze()
	*w.In.GameMode = player.GameModeSurvival
	*w.In.Unsent = func(pk packet.Packet) {
		if p, ok := pk.(*packet.SetTitle); ok && p.ActionType == packet.TitleActionSetActionBar {
			rw.mu.Lock()
			rw.titles = append(rw.titles, p.Text)
			rw.mu.Unlock()
		}
	}
	rw.Run(func(*world.Region) { rw.maxHp = w.Player.MaxHealth() })
	return rw
}

func (w *regenWorld) setBody(t *testing.T, hp, hunger, sat float32) {
	t.Helper()
	w.Run(func(*world.Region) {
		w.Player.SetHealth(hp)
		w.Player.SetFood(player.Food{Hunger: hunger, Saturation: sat})
	})
}

func (w *regenWorld) process(t *testing.T, tick int64) {
	t.Helper()
	w.Run(func(*world.Region) { w.st.process(w.Player, tick) })
}

func (w *regenWorld) body(t *testing.T) (hp float32, food player.Food) {
	t.Helper()
	w.Run(func(*world.Region) {
		hp, food = w.Player.Health(), w.Player.Food()
	})
	return hp, food
}

func (w *regenWorld) takeTitles() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := append([]string(nil), w.titles...)
	w.titles = nil
	return out
}

func (w *regenWorld) checkTitles(t *testing.T, what string, want ...string) {
	t.Helper()
	if got := w.takeTitles(); !slices.Equal(got, want) {
		t.Errorf("%s: action bars = %q, want %q", what, got, want)
	}
}

func TestRegenSaturationHealing(t *testing.T) {
	t.Parallel()
	w := newRegenWorld(t)
	w.setBody(t, 10, 20, 5)
	if w.maxHp != 20 {
		t.Fatalf("max health is %v, want 20", w.maxHp)
	}

	// The first readout arrives at once; the eleven ticks before the cooldown
	// ends neither heal nor repeat it.
	for tick := int64(1); tick <= 11; tick++ {
		w.process(t, tick)
		if hp, food := w.body(t); hp != 10 || food.Saturation != 5 || food.Hunger != 20 {
			t.Fatalf("tick %d: health %v hunger %v saturation %v, want 10, 20, 5", tick, hp, food.Hunger, food.Saturation)
		}
	}
	w.checkTitles(t, "building up", "!zxsat.5")

	// The twelfth healing tick heals one, spends 1.2 saturation, and shows the
	// flash for heart 11.
	w.process(t, 12)
	hp, food := w.body(t)
	if hp != 11 || food.Saturation != 3.8 || food.Hunger != 20 {
		t.Fatalf("after heal: health %v hunger %v saturation %v, want 11, 20, 3.8", hp, food.Hunger, food.Saturation)
	}
	if w.st.pScore != 0 || w.st.flashTicks != regenFlashTicks {
		t.Errorf("after heal: pScore %d flashTicks %d, want 0 and %d", w.st.pScore, w.st.flashTicks, regenFlashTicks)
	}
	w.checkTitles(t, "heal at 12", flashCodes[11])

	// Six ticks of flash follow without a readout.
	for tick := int64(13); tick <= 18; tick++ {
		w.process(t, tick)
		if hp, _ := w.body(t); hp != 11 {
			t.Fatalf("tick %d: health %v, want 11", tick, hp)
		}
	}
	w.checkTitles(t, "flash ticks")
	if w.st.flashTicks != 0 {
		t.Errorf("flashTicks %d after six ticks, want 0", w.st.flashTicks)
	}
	if w.st.pScore != 6 { // ticks 13..18 count toward the next heal
		t.Errorf("pScore %d after six ticks, want 6", w.st.pScore)
	}

	// Tick 19 shows the reduced saturation.
	w.process(t, 19)
	w.checkTitles(t, "readout after flash", "!zxsat.3.8")
	if w.st.pScore != 7 {
		t.Errorf("pScore %d at tick 19, want 7", w.st.pScore)
	}

	// Ticks 20..23: no change on the bar while the score builds again.
	for tick := int64(20); tick <= 23; tick++ {
		w.process(t, tick)
	}
	w.checkTitles(t, "before second heal")
	w.process(t, 24) // pScore reaches 12
	hp, food = w.body(t)
	if hp != 12 || food.Saturation != 2.6 {
		t.Fatalf("after second heal: health %v saturation %v, want 12 and 2.6", hp, food.Saturation)
	}
	if w.st.pScore != 0 || w.st.flashTicks != regenFlashTicks {
		t.Errorf("after second heal: pScore %d flashTicks %d, want 0 and %d", w.st.pScore, w.st.flashTicks, regenFlashTicks)
	}
	w.checkTitles(t, "second heal", flashCodes[12])

	for tick := int64(25); tick <= 30; tick++ {
		w.process(t, tick)
	}
	w.checkTitles(t, "second flash")
	w.process(t, 31)
	w.checkTitles(t, "second readout", "!zxsat.2.6")
}

func TestRegenHeartbeat(t *testing.T) {
	t.Parallel()
	w := newRegenWorld(t)
	w.runFull(t)
	for tick := int64(1); tick <= 40; tick++ {
		w.process(t, tick)
		if got := w.takeTitles(); tick == 1 {
			if !slices.Equal(got, []string{"!zxsat.5"}) {
				t.Errorf("tick 1 action bars = %q, want [%q]", got, "!zxsat.5")
			}
		} else if tick == 21 {
			if !slices.Equal(got, []string{"!zxsat.5"}) {
				t.Errorf("tick 21 action bars = %q, want heartbeat", got)
			}
		} else if len(got) != 0 {
			t.Errorf("tick %d action bars = %q, want none", tick, got)
		}
	}
	w.process(t, 41)
	w.checkTitles(t, "second heartbeat", "!zxsat.5")
	// The zero readout is never repeated: it does not fade out.
	w.setBody(t, 20, 20, 0)
	w.process(t, 42)
	w.checkTitles(t, "zero readout", "!zxsat.0")
	for tick := int64(43); tick <= 70; tick++ {
		w.process(t, tick)
	}
	w.checkTitles(t, "zero readout not repeated")
}

func (w *regenWorld) runFull(t *testing.T) {
	t.Helper()
	w.setBody(t, w.maxHp, 20, 5)
}

func TestRegenHungerAndThresholds(t *testing.T) {
	t.Parallel()

	t.Run("hunger heals without saturation and spends one hunger", func(t *testing.T) {
		t.Parallel()
		w := newRegenWorld(t)
		w.setBody(t, 10, 19, 0)
		for tick := int64(1); tick <= 11; tick++ {
			w.process(t, tick)
			if hp, food := w.body(t); hp != 10 || food.Hunger != 19 {
				t.Fatalf("tick %d: health %v hunger %v, want untouched", tick, hp, food.Hunger)
			}
		}
		w.checkTitles(t, "building up", "!zxsat.0")
		w.process(t, 12)
		hp, food := w.body(t)
		if hp != 11 || food.Hunger != 18 || food.Saturation != 0 {
			t.Fatalf("after hunger heal: health %v hunger %v saturation %v, want 11, 18, 0", hp, food.Hunger, food.Saturation)
		}
		w.checkTitles(t, "hunger heal", flashCodes[11])
		for tick := int64(13); tick <= 18; tick++ {
			w.process(t, tick)
		}
		w.checkTitles(t, "flash")
		// Hunger is now 18, so hunger healing has stopped; the zero readout
		// returns and is not repeated.
		w.process(t, 19)
		w.checkTitles(t, "zero readout", "!zxsat.0")
		if hp, _ := w.body(t); hp != 11 {
			t.Errorf("health %v after healing stopped, want 11", hp)
		}
		for tick := int64(20); tick <= 60; tick++ {
			w.process(t, tick)
		}
		if hp, food := w.body(t); hp != 11 || food.Hunger != 18 {
			t.Errorf("later: health %v hunger %v, want 11 and 18", hp, food.Hunger)
		}
		w.checkTitles(t, "no more healing")
	})

	t.Run("saturation heals at hunger 18", func(t *testing.T) {
		t.Parallel()
		w := newRegenWorld(t)
		w.setBody(t, 10, 18, 3)
		for tick := int64(1); tick <= 12; tick++ {
			w.process(t, tick)
		}
		hp, food := w.body(t)
		if hp != 11 || food.Saturation != 1.8 || food.Hunger != 18 {
			t.Errorf("health %v hunger %v saturation %v, want 11, 18, 1.8", hp, food.Hunger, food.Saturation)
		}
		w.checkTitles(t, "sat heal at hunger 18", "!zxsat.0", flashCodes[11])
	})

	t.Run("saturation cannot heal below hunger 18", func(t *testing.T) {
		t.Parallel()
		w := newRegenWorld(t)
		w.setBody(t, 10, 17, 5)
		for tick := int64(1); tick <= 48; tick++ {
			w.process(t, tick)
		}
		if hp, food := w.body(t); hp != 10 || food.Saturation != 5 || food.Hunger != 17 {
			t.Errorf("health %v hunger %v saturation %v, want untouched 10, 17, 5", hp, food.Hunger, food.Saturation)
		}
		if w.st.pScore != 0 {
			t.Errorf("pScore %d, want 0 when saturation healing is blocked", w.st.pScore)
		}
		// Hunger 17 and saturation 5 hides the saturation readout.
		w.checkTitles(t, "blocked readout", "!zxsat.0")
	})

	t.Run("full health resets progress", func(t *testing.T) {
		t.Parallel()
		w := newRegenWorld(t)
		w.setBody(t, 10, 20, 5)
		for tick := int64(1); tick <= 5; tick++ {
			w.process(t, tick)
		}
		if w.st.pScore != 5 {
			t.Fatalf("pScore %d after five ticks, want 5", w.st.pScore)
		}
		w.runFull(t)
		w.process(t, 6)
		if w.st.pScore != 0 {
			t.Errorf("pScore %d at full health, want 0", w.st.pScore)
		}
		for tick := int64(7); tick <= 16; tick++ {
			w.process(t, tick)
		}
		if hp, _ := w.body(t); hp != 20 {
			t.Errorf("health %v, want 20", hp)
		}
	})

	t.Run("saturation below three does not heal without hunger", func(t *testing.T) {
		t.Parallel()
		w := newRegenWorld(t)
		w.setBody(t, 10, 15, 2.9)
		for tick := int64(1); tick <= 30; tick++ {
			w.process(t, tick)
		}
		if hp, food := w.body(t); hp != 10 || food.Saturation != 2.9 || food.Hunger != 15 {
			t.Errorf("health %v hunger %v saturation %v, want untouched", hp, food.Hunger, food.Saturation)
		}
	})
}

func TestRegenPeaceful(t *testing.T) {
	t.Parallel()

	t.Run("saturation is set to five and not spent", func(t *testing.T) {
		t.Parallel()
		w := newRegenWorld(t)
		w.Run(func(*world.Region) { w.HostIn.Difficulty(player.DifficultyPeaceful) })
		w.Run(func(*world.Region) {
			w.Player.SetHealth(10)
			w.Player.SetFood(player.Food{Hunger: 20, Saturation: 0, Exhaustion: 1.5})
		})
		w.process(t, 1)
		hp, food := w.body(t)
		if hp != 10 || food.Saturation != 5 || food.Hunger != 20 || food.Exhaustion != 1.5 {
			t.Fatalf("after first tick: health %v food %+v, want 10 and saturation 5, hunger 20, exhaustion 1.5", hp, food)
		}
		w.checkTitles(t, "peaceful readout", "!zxsat.5")
		for tick := int64(2); tick <= 11; tick++ {
			w.process(t, tick)
		}
		w.process(t, 12)
		hp, food = w.body(t)
		if hp != 11 || food.Saturation != 5 || food.Hunger != 20 {
			t.Errorf("after heal: health %v food %+v, want 11 and saturation 5, hunger 20", hp, food)
		}
		w.checkTitles(t, "peaceful heal", flashCodes[11])
		for tick := int64(13); tick <= 18; tick++ {
			w.process(t, tick)
		}
		w.checkTitles(t, "peaceful flash")
		w.process(t, 19)
		w.checkTitles(t, "peaceful readout after flash", "!zxsat.5")
	})

	t.Run("saturation cannot heal with low hunger", func(t *testing.T) {
		t.Parallel()
		w := newRegenWorld(t)
		w.Run(func(*world.Region) { w.HostIn.Difficulty(player.DifficultyPeaceful) })
		w.Run(func(*world.Region) {
			w.Player.SetHealth(10)
			w.Player.SetFood(player.Food{Hunger: 10, Saturation: 0})
		})
		for tick := int64(1); tick <= 30; tick++ {
			w.process(t, tick)
		}
		hp, food := w.body(t)
		if hp != 10 || food.Saturation != 5 || food.Hunger != 10 {
			t.Errorf("health %v food %+v, want health 10, saturation topped up to 5, hunger 10", hp, food)
		}
		w.checkTitles(t, "low hunger peaceful", "!zxsat.0")
	})

	t.Run("hunger healing spends no hunger", func(t *testing.T) {
		t.Parallel()
		w := newRegenWorld(t)
		w.Run(func(*world.Region) { w.HostIn.Difficulty(player.DifficultyPeaceful) })
		w.Run(func(*world.Region) {
			w.Player.SetHealth(10)
			w.Player.SetFood(player.Food{Hunger: 19, Saturation: 0})
		})
		for tick := int64(1); tick <= 12; tick++ {
			w.process(t, tick)
		}
		// Saturation is 5 after the peaceful top-up, so the saturation branch
		// (hunger 19 >= 18) heals and leaves both food values alone.
		hp, food := w.body(t)
		if hp != 11 || food.Hunger != 19 || food.Saturation != 5 {
			t.Errorf("health %v food %+v, want health 11, hunger 19, saturation 5", hp, food)
		}
	})
}

func TestRegenOtherGameModesAndDeath(t *testing.T) {
	t.Parallel()

	for _, gm := range []struct {
		name string
		mode int32
	}{
		{"creative", player.GameModeCreative},
		{"adventure", player.GameModeAdventure},
		{"spectator", player.GameModeSpectator},
	} {
		t.Run(gm.name, func(t *testing.T) {
			t.Parallel()
			w := newRegenWorld(t)
			*w.In.GameMode = gm.mode
			w.setBody(t, 10, 20, 5)
			w.st.pScore = 7
			w.st.flashTicks = 2
			w.process(t, 1)
			w.checkTitles(t, "first tick", "\u00a7e")
			w.process(t, 2)
			w.checkTitles(t, "second tick")
			if hp, food := w.body(t); hp != 10 || food.Saturation != 5 {
				t.Errorf("body changed: health %v food %+v", hp, food)
			}
			if w.st.pScore != 7 || w.st.flashTicks != 2 {
				t.Errorf("state changed: pScore %d flashTicks %d, want 7 and 2", w.st.pScore, w.st.flashTicks)
			}
			// Back in survival the preserved state resumes.
			*w.In.GameMode = player.GameModeSurvival
			w.process(t, 3)
			if w.st.pScore != 8 {
				t.Errorf("pScore %d after returning to survival, want 8", w.st.pScore)
			}
			w.st.process(nil, 4) // a nil player is ignored, not a panic
		})
	}

	t.Run("dead player", func(t *testing.T) {
		t.Parallel()
		w := newRegenWorld(t)
		w.setBody(t, 0, 20, 5)
		w.st.pScore = 4
		w.st.flashTicks = 1
		w.process(t, 1)
		w.checkTitles(t, "dead", "\u00a7e")
		if hp, _ := w.body(t); hp != 0 {
			t.Errorf("dead player health %v, want 0", hp)
		}
		if w.st.pScore != 4 || w.st.flashTicks != 1 {
			t.Errorf("dead player state changed: pScore %d flashTicks %d", w.st.pScore, w.st.flashTicks)
		}
	})
}

func TestRegenFlashRounding(t *testing.T) {
	t.Parallel()
	w := newRegenWorld(t)
	w.setBody(t, 10.6, 20, 5)
	for tick := int64(1); tick <= 12; tick++ {
		w.process(t, tick)
	}
	hp, food := w.body(t)
	if hp != 11.6 || food.Saturation != 3.8 {
		t.Fatalf("health %v saturation %v, want 11.6 and 3.8", hp, food.Saturation)
	}
	// The game stores health as a float; 11.6 is not exact. The flash index must
	// be the rounded new health, 12.
	w.checkTitles(t, "rounded flash", "!zxsat.5", flashCodes[12])
}

func TestRegenActionBarRules(t *testing.T) {
	t.Parallel()
	var s regenState
	w := newRegenWorld(t)
	w.setBody(t, 10, 20, 5)

	w.Run(func(*world.Region) {
		s.updateActionBar(w.Player, "!zxsat.5", 1)   // sent
		s.updateActionBar(w.Player, "!zxsat.5", 20)  // too early for heartbeat
		s.updateActionBar(w.Player, "!zxsat.5", 21)  // heartbeat (21-1 >= 20)
		s.updateActionBar(w.Player, "!zxsat.4", 22)  // changed text
		s.updateActionBar(w.Player, "!zxsat.0", 23)  // zero readout is not a sat text
		s.updateActionBar(w.Player, "!zxsat.0", 100) // and never heartbeats
		s.updateActionBar(w.Player, "\u00a7e", 101)  // other text only on change
		s.updateActionBar(w.Player, "\u00a7e", 200)
	})
	w.checkTitles(t, "updateActionBar", "!zxsat.5", "!zxsat.5", "!zxsat.4", "!zxsat.0", "\u00a7e")
}
