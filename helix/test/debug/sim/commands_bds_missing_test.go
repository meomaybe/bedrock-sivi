package sim_test

import (
	"strings"
	"testing"

	"github.com/helix-bedrock/helix/debug/sim"
	"github.com/helix-bedrock/helix/world"
)

// TestMissingBDSCommands runs the commands Helix newly registers, as a running server sees them.
func TestMissingBDSCommands(t *testing.T) {
	t.Parallel()
	runCommandCasesOn(t, []commandCase{
		{"tp @s 0 -60 0", ""},
	}, func(w *sim.World) {
		far := w.Host.Overworld().KeepLoaded(world.Radius(4000, 4000, 40), true)
		t.Cleanup(far.Release)
		eventually(t, "the far chunk", func() bool { return console(w, "testforblock 4000 -64 4000 air") != `-testforblock.outOfWorld` })
		for _, c := range []commandCase{
			{"reload", "+reload.success"},
			{"scriptevent helix:test hello", ""},
			{"scriptevent nosuch hello", "-scriptevent.invalidNamespace"},
			{"place structure minecraft:nosuch 4000 -60 4000", "-place.invalidstructure.error"},
			{"place structure minecraft:trail_ruins 4000 -60 4000", "+place.success"},
			{"serveridentity status", ""},
			{"script profiler start", ""},
			{"gametest pos", ""},
			{"editor-allowlist reload", ""},
		} {
			got := console(w, c.line)
			if c.want != "" && !strings.Contains(got, strings.TrimPrefix(strings.TrimPrefix(c.want, "+"), "-")) {
				t.Errorf("%s = %s, want %s", c.line, got, c.want)
			}
			if c.want == "" && strings.HasPrefix(got, "-generic.unknown") {
				t.Errorf("%s = %s, command missing", c.line, got)
			}
		}
	})
}
