package vanilla

import (
	"strings"
	"unicode"

	"github.com/helix-bedrock/helix-data/commandname"
	"github.com/helix-bedrock/helix-data/messagekey"
	"github.com/helix-bedrock/helix/command"
)

// /scriptevent as BDS 1.26.70 has it. Helix has no Script API yet, so a well-formed event is
// accepted and reaches no listener.

const scriptEventMax = 256

var scriptEventSpec = command.Spec{
	Name: commandname.Scriptevent, Permission: command.GameDirectors,
	Overloads: []command.Runnable{scriptEvent{}},
}

// scriptEvent is /scriptevent <messageId> <message>.
type scriptEvent struct {
	MessageID string       `cmd:"messageId"`
	Message   command.Text `cmd:"message"`
}

// Run checks the event as BDS does.
func (c scriptEvent) Run(_ command.Source, out *command.Output) {
	if !scriptNamespace(c.MessageID) {
		out.Fail(messagekey.CommandsScripteventInvalidNamespace)
		return
	}
	if len(c.Message) > scriptEventMax {
		out.Fail(messagekey.CommandsScripteventMessageSizeExceed)
		return
	}
	out.Succeed()
}

// scriptNamespace reports whether id is namespace:name, as BDS requires.
func scriptNamespace(id string) bool {
	ns, name, ok := strings.Cut(id, ":")
	if !ok || ns == "" || name == "" {
		return false
	}
	for _, r := range ns + name {
		if r != '_' && r != '-' && r != '.' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}
