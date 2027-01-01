package main

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"runtime/debug"
	"strings"
	"time"

	"github.com/helix-bedrock/helix-data/commandword"

	"github.com/helix-bedrock/helix"
)

// maxConsoleLine is the longest console line read, in bytes; longer lines are skipped.
const maxConsoleLine = 64 << 10

// readConsole runs each line typed on the server console as a command of the server's owner
// (the Owner command level: /op, /deop, /permission and every other command) and logs what
// the command answers. "stop" while the server is still starting calls shutdown. It returns when
// in ends or ctx is done; a server with no console (in closed) simply has none.
func readConsole(ctx context.Context, log *slog.Logger, srv *helix.Server, in io.Reader, shutdown func()) {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 4096), maxConsoleLine)
	for sc.Scan() {
		if ctx.Err() != nil {
			return
		}
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		// Local mod for the Android local server: export the running world to a
		// new BDS world without stopping the server. The daemon sends this
		// private console line and waits for bds_export_ok / bds_export_failed
		// in the log. It is not a Minecraft command and cannot be typed by a
		// player in game.
		if dst, ok := strings.CutPrefix(line, "__bds_export "); ok {
			dst = strings.TrimSpace(dst)
			if dst == "" {
				log.Error("bds_export_failed", "err", "empty destination")
				continue
			}
			start := time.Now()
			log.Info("bds_export_start", "dst", dst)
			err := srv.ExportBDS(dst, nil)
			if err != nil {
				log.Error("bds_export_failed", "dst", dst, "err", err)
			} else {
				log.Info("bds_export_ok", "dst", dst, "time", time.Since(start).Round(time.Millisecond))
			}
			// The export allocates a full copy of the world and the BDS
			// encoder state; hand it back to the OS right away (the Go heap
			// otherwise keeps it resident, which matters on phones).
			debug.FreeOSMemory()
			continue
		}
		out := srv.RunCommandAndWait(line)
		if out == nil && line == commandword.Stop {
			log.Info("Stopping the server")
			shutdown()
			return
		}
		if out == nil {
			log.Warn("The server is still starting; try the command again", "command", line)
			continue
		}
		for _, m := range out.Messages() {
			level := slog.LevelInfo
			if !m.Success {
				level = slog.LevelWarn
			}
			if m.Translate {
				log.Log(ctx, level, "Command", "command", line, "key", m.Text, "params", m.Params)
			} else {
				log.Log(ctx, level, "Command", "command", line, "text", m.Text)
			}
		}
	}
	if err := sc.Err(); err != nil {
		log.Warn("The console stopped reading", "err", err)
	}
}
