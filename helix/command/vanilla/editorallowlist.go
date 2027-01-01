package vanilla

import (
	"github.com/helix-bedrock/helix-data/commandenum"
	"github.com/helix-bedrock/helix-data/commandname"
	"github.com/helix-bedrock/helix-data/commandword"
	"github.com/helix-bedrock/helix/command"
)

// /editor-allowlist as BDS 1.26.70 has it. Helix has no editor join path, so reload only
// answers that the list was read.

var editorAllowlistSpec = command.Spec{
	Name: commandname.EditorAllowlist, Permission: command.Owner,
	Overloads: []command.Runnable{editorAllowlist{}},
}

// editorAllowAction is what /editor-allowlist does.
type editorAllowAction string

// Type is the enum's name in BDS.
func (editorAllowAction) Type() string { return commandenum.EditorAllowListAction }

// editorAllowlist is /editor-allowlist reload.
type editorAllowlist struct {
	Action editorAllowAction `cmd:"action"`
}

// Run reloads the editor allowlist.
func (c editorAllowlist) Run(_ command.Source, out *command.Output) {
	if string(c.Action) != commandword.Reload {
		out.Fail(command.KeySyntax, "", string(c.Action), "")
		return
	}
	out.Print("Editor allowlist reloaded")
}
