package vanilla

import (
	"github.com/helix-bedrock/helix-data/commandenum"
	"github.com/helix-bedrock/helix-data/commandname"
	"github.com/helix-bedrock/helix-data/commandword"
	"github.com/helix-bedrock/helix/command"
)

// /serveridentity as BDS 1.26.70 has it: save, delete or report the NetherNet identity key.

var serverIdentitySpec = command.Spec{
	Name: commandname.Serveridentity, Permission: command.Owner,
	Overloads: []command.Runnable{serverIdentity{}},
}

// serverIdentityAction is what /serveridentity does.
type serverIdentityAction string

// Type is the enum's name in BDS.
func (serverIdentityAction) Type() string { return commandenum.ServerIdentityAction }

// serverIdentity is /serveridentity <save|delete|status>.
type serverIdentity struct {
	Action serverIdentityAction `cmd:"action"`
}

// Run saves, deletes or reports the server identity key.
func (c serverIdentity) Run(src command.Source, out *command.Output) {
	h, ok := hostOf(src, out)
	if !ok {
		return
	}
	switch string(c.Action) {
	case commandword.Save:
		if err := h.SaveIdentityKey(); err != nil {
			out.Errorf("Could not save the server identity key: %v", err)
			return
		}
		out.Print("Server identity key saved")
	case commandword.Delete:
		if err := h.DeleteIdentityKey(); err != nil {
			out.Errorf("Could not delete the server identity key: %v", err)
			return
		}
		out.Print("Server identity key deleted")
	case commandword.Status:
		out.Print(h.IdentityKeyStatus())
	default:
		out.Fail(command.KeySyntax, "", string(c.Action), "")
	}
}
