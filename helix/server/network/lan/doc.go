// Package lan implements Minecraft: Bedrock Edition's LAN discovery and
// signalling protocol, including the reliable packets that 1.26.70 added.
//
// Helix's NetherNet transport speaks this protocol next to its HTTP signalling
// so that worlds on the same network show up in the client's Worlds tab. It is
// a port of github.com/df-mc/go-nethernet/discovery at 0bc476b, with reliable
// LAN signals from #82 and the packet length and peer expiry fixes of #67 and
// #64, because the github.com/helix-bedrock/nethernet fork pinned by go.mod
// predates them. The directed-broadcast and IPv6 multicast senders of #67 are
// not ported: Helix answers LAN requests and only sends requests when used as a
// client. Helix's local-network filter, peer cap and LocalAddr are kept.
//
// API: internal (Helix uses it for LAN signalling; nethernet owns the public
// discovery package).
package lan
