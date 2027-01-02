package network

import (
	"fmt"
	"net"
	"time"

	"github.com/helix-bedrock/helix/server/skin"
	"github.com/helix-bedrock/protocol"
	"github.com/helix-bedrock/protocol/conn"
	"github.com/helix-bedrock/protocol/login"
	"github.com/helix-bedrock/protocol/packet"
	"github.com/helix-bedrock/protocol/version"
)

// Conn is a player's connection after the login sequence. Reads must come
// from one goroutine; writes, Flush and Close are safe from any.
type Conn struct {
	c     *conn.Conn
	login *Login
	// limiter counts the player's packets; nil without limits. Used by the reading goroutine.
	limiter *packetLimiter
}

// Identity is who the player is, from the login token.
func (c *Conn) Identity() login.IdentityData { return c.login.Identity }

// Client is what the client said about itself at login.
func (c *Conn) Client() login.ClientData { return c.login.Client }

// Authenticated reports whether Xbox Live vouched for the player.
func (c *Conn) Authenticated() bool { return c.login.Authenticated }

// Protocol is the client's protocol version.
func (c *Conn) Protocol() int32 { return c.login.Protocol }

// CacheEnabled reports whether the client caches chunk blobs.
func (c *Conn) CacheEnabled() bool { return c.login.CacheEnabled }

// Skin is the skin the player joined with, as StepSkin decided it. When that step was removed it
// is checked here, and a plain one if it is refused: no way in leads around the checks.
func (c *Conn) Skin() protocol.Skin {
	if c.login.Skin.SkinID != "" {
		return c.login.Skin
	}
	s, err := c.Skins().FromLogin(&c.login.Client)
	if err != nil {
		return skin.Plain()
	}
	out, refuse, _ := c.Skins().Apply(s)
	if refuse {
		return skin.Plain()
	}
	return out
}

// Skins is what skins are allowed, for one changed while playing.
func (c *Conn) Skins() *skin.Policy { return &c.login.l.conf.Skins }

// ReadPacket returns the next packet from the client that is within Config.PacketLimits, or
// ErrFlood.
func (c *Conn) ReadPacket() (packet.Packet, error) {
	for {
		pk, err := c.c.ReadPacket()
		if err != nil || c.limiter == nil {
			return pk, err
		}
		v := c.limiter.count(pk.ID(), time.Since(c.limiter.start).Milliseconds())
		if v.report > 0 {
			c.login.log.Info("packets over the limit", "packet", pk.ID(), "count", v.report, "dropped", c.limiter.enforces())
		}
		if !v.over || !c.limiter.enforces() {
			return pk, nil
		}
		if v.flood {
			return nil, ErrFlood
		}
		c.c.Release(pk)
	}
}

// WritePacket queues a packet; it is sent at the next flush.
func (c *Conn) WritePacket(pk packet.Packet) error { return c.c.WritePacket(pk) }

// WriteRaw buffers a packet already encoded in the latest version (packet.RawWriter), for
// a packet encoded once for many players. Check RawOK first. The bytes are copied.
func (c *Conn) WriteRaw(b []byte) error { return c.c.WriteRaw(b) }

// RawOK reports whether WriteRaw of the latest version's bytes can stand in for
// WritePacket: the client speaks the latest version and no packet-out hook would miss it.
func (c *Conn) RawOK() bool { return c.c.RawOK() }

// Release hands back a packet read from the connection once it was handled. The packets
// the listener reuses (PlayerAuthInput, read 20 times a second per player) are read into
// again, so nothing of one may be used after it. Safe from any goroutine.
func (c *Conn) Release(pk packet.Packet) { c.c.Release(pk) }

// Flush sends the queued packets.
func (c *Conn) Flush() error { return c.c.Flush() }

// Disconnect sends the player a disconnect reason and message, and closes
// the connection. The connection is closed even if sending failed; the
// error says what failed.
func (c *Conn) Disconnect(reason int32, message string) error {
	err := c.c.WritePacket(&packet.Disconnect{Reason: reason, Message: message})
	if err == nil {
		err = c.c.Flush()
	}
	if cerr := c.c.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("network: disconnect: %w", err)
	}
	return nil
}

// Close closes the connection.
func (c *Conn) Close() error { return c.c.Close() }

// RemoteAddr is the client's address.
func (c *Conn) RemoteAddr() net.Addr { return c.c.RemoteAddr() }

// Latency is the transport's measured round trip, or 0 if it measures none.
func (c *Conn) Latency() time.Duration {
	if l, ok := c.c.Transport().(interface{ Latency() time.Duration }); ok {
		return l.Latency()
	}
	return 0
}

// Hooks are the connection's own packet hooks.
func (c *Conn) Hooks() *conn.Hooks { return c.c.Hooks() }

// movementPredictionFlagCount is the actor flag bitset width in a 1.26.70
// ClientMovementPredictionSync. BDS 1.26.70 has 133 actor flags: the 131 named
// flags in the protocol library plus USING_OFFHAND_ITEM (131) and hidden armour
// (132). The protocol library's packet still reads
// protocol.EntityDataFlagCount (131) bits, so a valid client packet with either
// new flag set fails with "bitset overflows size". The wire format is a
// varint128, whose 19 groups of 7 bits hold at most 133 bits, so this is the full
// width and still rejects any continuation beyond it.
const movementPredictionFlagCount = 133

// movementPredictionSync decodes ClientMovementPredictionSync with the full
// 1.26.70 actor flag set. It embeds the protocol library's packet so its fields
// and ID stay the same; only the bitset width differs.
type movementPredictionSync struct {
	packet.ClientMovementPredictionSync
}

// ID returns the packet's ID.
func (*movementPredictionSync) ID() uint32 {
	return packet.IDClientMovementPredictionSync
}

// Marshal reads or writes the packet with the 133-bit actor flag bitset.
func (pk *movementPredictionSync) Marshal(io protocol.IO) {
	io.Bitset(&pk.ActorFlags, movementPredictionFlagCount)
	io.Float32(&pk.BoundingBoxScale)
	io.Float32(&pk.BoundingBoxWidth)
	io.Float32(&pk.BoundingBoxHeight)
	io.Float32(&pk.MovementSpeed)
	io.Float32(&pk.UnderwaterMovementSpeed)
	io.Float32(&pk.LavaMovementSpeed)
	io.Float32(&pk.JumpStrength)
	io.Float32(&pk.Health)
	io.Float32(&pk.Hunger)
	io.Float32(&pk.FrictionModifier)
	io.Float32(&pk.Bounciness)
	io.Float32(&pk.AirDragModifier)
	io.ActorUniqueID(&pk.EntityUniqueID)
	io.Bool(&pk.Flying)
}

// clientPackets returns the packets a client sends, with
// ClientMovementPredictionSync reading the full 1.26.70 actor flag bitset
// instead of the protocol library's outdated 131-bit width.
func clientPackets() packet.Pool {
	pool := version.Latest.Packets(true)
	pool[packet.IDClientMovementPredictionSync] = func() packet.Packet {
		return &movementPredictionSync{}
	}
	return pool
}
