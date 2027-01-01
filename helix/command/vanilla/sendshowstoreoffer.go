package vanilla

import (
	"github.com/google/uuid"
	"github.com/helix-bedrock/helix-data/commandenum"
	"github.com/helix-bedrock/helix-data/commandname"
	"github.com/helix-bedrock/helix-data/commandword"
	"github.com/helix-bedrock/helix/command"
	"github.com/helix-bedrock/protocol/packet"
)

// /sendshowstoreoffer as BDS 1.26.70 has it.

var sendShowStoreOfferSpec = command.Spec{
	Name: commandname.Sendshowstoreoffer, Permission: command.Owner,
	Description: "Sends a request to show a store offer to the target player.",
	Overloads:   []command.Runnable{showStoreOffer{}, showServerOffer{}},
}

// redirectLocation is marketplace or character.
type redirectLocation string

// Type is the enum's name in BDS.
func (redirectLocation) Type() string { return commandenum.RedirectLocation }

// serverOfferList is the server store page.
type serverOfferList string

// Type is the enum's name in BDS.
func (serverOfferList) Type() string { return commandenum.N3PServerOfferList }

// showStoreOffer is /sendshowstoreoffer <player> <marketplace|character> <offerId>.
type showStoreOffer struct {
	Player       command.Targets `cmd:"player"`
	RedirectType redirectLocation
	OfferID      string `cmd:"offerId"`
}

// showServerOffer is /sendshowstoreoffer <player> server.
type showServerOffer struct {
	Player       command.Targets `cmd:"player"`
	RedirectType serverOfferList
}

// Run shows a marketplace or character offer.
func (c showStoreOffer) Run(_ command.Source, out *command.Output) {
	players, ok := onlyPlayers(out, c.Player.List)
	if !ok {
		return
	}
	id, err := uuid.Parse(c.OfferID)
	if err != nil {
		out.Errorf("Invalid offer id: %s", c.OfferID)
		return
	}
	kind := byte(packet.StoreOfferTypeMarketplace)
	if string(c.RedirectType) == commandword.Character {
		kind = packet.StoreOfferTypeDressingRoom
	}
	for _, p := range players {
		p.Send(&packet.ShowStoreOffer{OfferID: id, Type: kind})
	}
	out.Succeed()
}

// Run shows the server store page.
func (c showServerOffer) Run(_ command.Source, out *command.Output) {
	players, ok := onlyPlayers(out, c.Player.List)
	if !ok {
		return
	}
	for _, p := range players {
		p.Send(&packet.ShowStoreOffer{Type: packet.StoreOfferTypeServerPage})
	}
	out.Succeed()
}
