package vanilla

import (
	"net/url"
	"strings"

	"github.com/helix-bedrock/helix-data/commandname"
	"github.com/helix-bedrock/helix-data/messagekey"
	"github.com/helix-bedrock/helix/actor/player"
	"github.com/helix-bedrock/helix/command"
	"github.com/helix-bedrock/protocol/packet"
)

// /wsserver as BDS 1.26.70 has it: the player who runs it is told to connect to a websocket.

// wsServerAlias is the other name of /wsserver.
const wsServerAlias = "connect"

// Websocket URL schemes /wsserver accepts.
const (
	wsScheme    = "ws"
	wssScheme   = "wss"
	httpScheme  = "http"
	httpsScheme = "https"
)

var wsServerSpec = command.Spec{
	Name: commandname.Wsserver, Permission: command.Admin, Aliases: []string{wsServerAlias},
	Overloads: []command.Runnable{wsServer{}},
}

// wsServer is /wsserver <serverUri>.
type wsServer struct {
	ServerURI command.Text `cmd:"serverUri"`
}

// Run asks the player to connect to the websocket.
func (c wsServer) Run(src command.Source, out *command.Output) {
	p, ok := player.SourcePlayer(src)
	if !ok {
		out.Fail(messagekey.CommandsGenericTargetNotPlayer)
		return
	}
	uri := strings.TrimSpace(string(c.ServerURI))
	if !validWSURI(uri) {
		out.Fail(messagekey.CommandsWsserverInvalidUrl)
		return
	}
	p.Send(&packet.AutomationClientConnect{ServerURI: uri})
	out.Success(messagekey.CommandsWsserverSuccess)
}

// validWSURI reports whether uri is a websocket address BDS would send.
func validWSURI(uri string) bool {
	if uri == "" {
		return false
	}
	u, err := url.Parse(uri)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case wsScheme, wssScheme, httpScheme, httpsScheme:
		return u.Host != ""
	case "":
		return strings.Contains(uri, ":")
	}
	return false
}
