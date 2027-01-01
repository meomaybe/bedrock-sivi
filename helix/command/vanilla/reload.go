package vanilla

import (
	"github.com/helix-bedrock/helix-data/commandname"
	"github.com/helix-bedrock/helix-data/messagekey"
	"github.com/helix-bedrock/helix/command"
)

// /reload as BDS 1.26.70 has it: functions and dialogues of the behaviour packs, read again.

var reloadSpec = command.Spec{
	Name: commandname.Reload, Permission: command.Admin,
	Overloads: []command.Runnable{reload{}},
}

// reload is /reload.
type reload struct{}

// Run reads the world's functions and dialogues again.
func (reload) Run(src command.Source, out *command.Output) {
	h, ok := hostOf(src, out)
	if !ok {
		return
	}
	out.Also(messagekey.CommandsReloadStarted)
	h.ReloadPacks()
	out.Success(messagekey.CommandsReloadSuccess)
}
