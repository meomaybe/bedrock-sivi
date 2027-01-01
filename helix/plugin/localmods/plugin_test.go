package localmods

import (
	"bytes"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/helix-bedrock/helix"
	"github.com/helix-bedrock/helix/game/gamerule"
	"github.com/helix-bedrock/helix/internal/servertest"
)

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

func pluginState(t *testing.T, s *helix.Server, name string) helix.PluginStatus {
	t.Helper()
	st, ok := s.Plugins().Status(name)
	if !ok {
		t.Fatalf("no plugin %s", name)
	}
	return st
}

// The two plugins load on a real server, turn off vanilla natural regeneration,
// log that they are active, and can be turned off and on again.
func TestLocalModsPluginsOnServer(t *testing.T) {
	v, z := &VeinMiner{}, &ZenRegeneration{}
	conf := servertest.Config(t, v, z)
	logs := &syncBuffer{}
	conf.Log = slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	s, stop := servertest.Run(t, conf)

	for _, name := range []string{"VeinMiner", "ZenRegeneration"} {
		if st := pluginState(t, s, name); st.State != helix.PluginOn {
			t.Errorf("%s state = %v, want on", name, st.State)
		}
	}
	host := s.Host()
	if host == nil {
		t.Fatal("server has no host")
	}
	if host.GameRules().NaturalRegeneration {
		t.Error("natural regeneration is on after ZenRegeneration enabled")
	}
	servertest.WaitFor(t, "plugins to log", func() bool {
		text := logs.String()
		return strings.Contains(text, "chain mining active") && strings.Contains(text, "regeneration active")
	})
	if !strings.Contains(logs.String(), "plugin=VeinMiner") || !strings.Contains(logs.String(), "plugin=ZenRegeneration") {
		t.Errorf("plugin logs lack the plugin names:\n%s", logs.String())
	}

	// The server tick keeps running the regeneration clock.
	before := z.now.Load()
	servertest.WaitFor(t, "the regeneration clock to tick", func() bool { return z.now.Load() > before })

	// The rule is forced back off whenever something turns it on.
	host.SetGameRules(func(r *gamerule.Rules) { r.NaturalRegeneration = true })
	servertest.WaitFor(t, "natural regeneration to be turned off again", func() bool {
		return !host.GameRules().NaturalRegeneration
	})

	// Turning the regeneration plugin off stops its clock; turning it on resets
	// and restarts it.
	if err := s.Plugins().Disable("ZenRegeneration"); err != nil {
		t.Fatal(err)
	}
	if st := pluginState(t, s, "ZenRegeneration"); st.State != helix.PluginOff {
		t.Errorf("ZenRegeneration state after disable = %v, want off", st.State)
	}
	stopped := z.now.Load()
	time.Sleep(150 * time.Millisecond)
	if got := z.now.Load(); got != stopped {
		t.Errorf("regeneration clock moved from %d to %d while the plugin was off", stopped, got)
	}
	if err := s.Plugins().Enable("ZenRegeneration"); err != nil {
		t.Fatal(err)
	}
	servertest.WaitFor(t, "the regeneration plugin to start again", func() bool {
		return pluginState(t, s, "ZenRegeneration").State == helix.PluginOn && z.now.Load() > 0
	})
	if host.GameRules().NaturalRegeneration {
		t.Error("natural regeneration came back on after re-enabling ZenRegeneration")
	}

	// VeinMiner can also be turned off and on; turning it off leaves the
	// regeneration plugin running.
	if err := s.Plugins().Disable("VeinMiner"); err != nil {
		t.Fatal(err)
	}
	if st := pluginState(t, s, "VeinMiner"); st.State != helix.PluginOff {
		t.Errorf("VeinMiner state after disable = %v, want off", st.State)
	}
	if err := s.Plugins().Enable("VeinMiner"); err != nil {
		t.Fatal(err)
	}
	if st := pluginState(t, s, "VeinMiner"); st.State != helix.PluginOn {
		t.Errorf("VeinMiner state after enable = %v, want on", st.State)
	}
	if got := pluginState(t, s, "ZenRegeneration").State; got != helix.PluginOn {
		t.Errorf("ZenRegeneration state = %v, want still on", got)
	}

	stop()
	for _, name := range []string{"VeinMiner", "ZenRegeneration"} {
		if st := pluginState(t, s, name); st.State != helix.PluginOff {
			t.Errorf("%s state after stop = %v, want off", name, st.State)
		}
	}
}

// Info returns the names and versions the behavior packs report, so server
// listings and this port match the packs they replace.
func TestLocalModsInfo(t *testing.T) {
	t.Parallel()
	vi := (&VeinMiner{}).Info()
	if vi.Name != "VeinMiner" || vi.Version != "1.1.0" {
		t.Errorf("VeinMiner info = %q %q, want VeinMiner 1.1.0", vi.Name, vi.Version)
	}
	zi := (&ZenRegeneration{}).Info()
	if zi.Name != "ZenRegeneration" || zi.Version != "2.0.7" {
		t.Errorf("ZenRegeneration info = %q %q, want ZenRegeneration 2.0.7", zi.Name, zi.Version)
	}
	if vi.Description == "" || zi.Description == "" {
		t.Error("plugin descriptions are empty")
	}
}
