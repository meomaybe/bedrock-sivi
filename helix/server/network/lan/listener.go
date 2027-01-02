package lan

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/helix-bedrock/nethernet"
)

// ListenConfig holds settings for a discovery Listener.
type ListenConfig struct {
	// NetworkID specifies the network ID for the NetherNet network being announced to the clients in the
	// same network. In NetherNet, it is explicitly defined as a string, but in LAN discovery it is sent as an uint8.
	NetworkID uint64

	// BroadcastAddress specifies the UDP address request packets are sent to. If nil, they go to the
	// IPv4 limited broadcast address on [DefaultPort].
	BroadcastAddress *net.UDPAddr

	// DisableRequests stops the Listener sending request packets, for one that only announces a server.
	// Whatever its port, a Listener answers requests once [Listener.ServerData] or [Listener.PongData] is set.
	DisableRequests bool

	// AllowPublic takes packets from any address. By default only those that can come from this
	// network are taken (see the note on local addresses), so a server reachable from the
	// internet cannot be used to reflect replies at a forged address.
	AllowPublic bool

	// Log is used for logging messages at various levels.
	Log *slog.Logger
}

// listenAddress is the address to bind for the one given to Listen: an empty one means any free port
// on every interface.
func listenAddress(addr string) string {
	if addr == "" {
		return ":0"
	}
	return addr
}

// randomUint64 returns a random uint64 for a network ID or nonce.
func randomUint64() (uint64, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint64(b[:]), nil
}

// Listen starts listening on the specified address. For servers, it should be typically composed for using port
// 7551 to respond from request packets broadcasted from clients. For clients, it can be an empty string or any
// address with any port, as it doesn't need to response with other clients; when you expect that port 7551 is
// already in use by the game itself, you might want to specify the address in this way.
func (conf ListenConfig) Listen(addr string) (*Listener, error) {
	if conf.Log == nil {
		conf.Log = slog.Default()
	}
	if conf.NetworkID == 0 {
		id, err := randomUint64()
		if err != nil {
			return nil, fmt.Errorf("lan network id: %w", err)
		}
		conf.NetworkID = id
	}
	conn, err := net.ListenPacket("udp", listenAddress(addr))
	if err != nil {
		return nil, err
	}

	localAddr, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok {
		_ = conn.Close()
		return nil, fmt.Errorf("unexpected local address type %T", conn.LocalAddr())
	}

	if conf.DisableRequests {
		conf.BroadcastAddress = nil
	} else if conf.BroadcastAddress == nil && localAddr.Port != DefaultPort {
		// If the port for the address is 7551, it means no applications are listening on this network
		// and server discovery using limited broadcast on net.IPv4bcast is not meaningful.
		conf.BroadcastAddress = &net.UDPAddr{
			IP:   net.IPv4bcast,
			Port: DefaultPort,
		}
	}

	nonce, err := randomUint64()
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("lan nonce: %w", err)
	}
	l := &Listener{
		conn: conn,

		conf: conf,

		addresses: make(map[uint64]address),

		notifiers: make(map[uint32]nethernet.Notifier),
		responses: make(map[uint64]response),

		nonce:    nonce,
		received: make(map[reliableKey]time.Time),

		closed: make(chan struct{}),
	}
	if !conf.AllowPublic {
		l.networks = localPrefixes()
	}

	go l.listen()
	if !conf.DisableRequests && conf.BroadcastAddress != nil {
		go l.background()
	}

	return l, nil
}

// DefaultPort is the port used for LAN discovery in Minecraft: Bedrock Edition.
// Servers should listen on this port to receive RequestPacket broadcasted from clients.
const DefaultPort = 7551

// Listener represents a listener for LAN discovery. It uses UDP as the underlying protocol
// and allows both discovering servers on the network using broadcast or announcing servers
// to the clients in the network.
type Listener struct {
	conn net.PacketConn

	// conf is the ListenConfig used for [ListenConfig.Listen].
	conf ListenConfig
	// networks are this host's networks, from which packets are taken.
	networks []netip.Prefix

	// pongData atomically stores the application data for responding to the clients
	// broadcasting RequestPacket with a ResponsePacket containing the same data.
	// Since it is specific to applications, it is not represented in ServerData
	// and instead []byte.
	pongData atomic.Pointer[[]byte]

	// addresses maps NetherNet network IDs to the UDP address that last sent a
	// response or message, with its time for expiry. It is guarded by addressesMu.
	addresses   map[uint64]address
	addressesMu sync.RWMutex

	// notifyCount counts the total notifiers registered for the Listener.
	// It is used as the ID for notifiers and should not be decreased at all.
	// notifyCount should be atomically accessed by holding a lock on notifiersMu.
	notifyCount uint32
	notifiers   map[uint32]nethernet.Notifier
	notifiersMu sync.RWMutex

	// responses maps NetherNet network IDs to the application data each server
	// last answered with, and when.
	responses   map[uint64]response
	responsesMu sync.RWMutex

	// nonce and sequence identify each ReliablePacket sent by the Listener.
	nonce    uint64
	sequence atomic.Uint64
	// pending holds the reliableKey of each ReliablePacket sent that is not acknowledged yet.
	pending sync.Map
	// received holds the time each ReliablePacket first arrived. Only the listen goroutine uses it.
	received map[reliableKey]time.Time

	// closed is a channel that is closed when the Listener closes.
	closed chan struct{}
	// once ensures the Listener is closed only once.
	once sync.Once
}

// Signal sends a NetherNet signal to the corresponding address for the network ID.
// A peer that supports [ReliablePacket] is sent one, which is repeated in the background until it
// is acknowledged. An older peer is sent a single [MessagePacket].
func (l *Listener) Signal(ctx context.Context, signal *nethernet.Signal) error {
	select {
	case <-ctx.Done():
		return context.Cause(ctx)
	case <-l.closed:
		return net.ErrClosed
	default:
		networkID, err := strconv.ParseUint(signal.NetworkID, 10, 64)
		if err != nil {
			return fmt.Errorf("parse network ID as uint64: %w", err)
		}

		// A joined client can stop sending discovery packets. Signaling still
		// has to reach that peer, or a later ICE candidate closes the game connection.
		l.addressesMu.RLock()
		addr, ok := l.addresses[networkID]
		l.addressesMu.RUnlock()

		if !ok {
			return fmt.Errorf("no address found for network ID: %d", networkID)
		}

		msg := &MessagePacket{
			RecipientID: networkID,
			Data:        signal.String(),
		}
		if addr.version == 0 {
			return l.write(msg, addr.addr)
		}
		return l.writeReliable(msg, addr.addr)
	}
}

// Notify registers n to receive incoming NetherNet signals.
func (l *Listener) Notify(n nethernet.Notifier) func() {
	if n == nil {
		// Nothing to notify: register nothing instead of panicking.
		return func() {}
	}
	l.notifiersMu.Lock()
	i := l.notifyCount
	l.notifiers[i] = n
	l.notifyCount++
	l.notifiersMu.Unlock()

	return sync.OnceFunc(func() {
		l.notifiersMu.Lock()
		delete(l.notifiers, i)
		l.notifiersMu.Unlock()
	})
}

// LocalAddr returns the UDP address the Listener is on.
func (l *Listener) LocalAddr() net.Addr { return l.conn.LocalAddr() }

// Context returns a context that is canceled when the Listener is closed.
func (l *Listener) Context() context.Context {
	return listenerContext{l.closed}
}

// Credentials returns a nil *nethernet.Credentials with a nil error if the Listener is not closed.
func (l *Listener) Credentials(context.Context) (*nethernet.Credentials, error) {
	select {
	case <-l.closed:
		return nil, net.ErrClosed
	default:
		return nil, nil
	}
}

// NetworkID returns the numerical NetherNet network ID for the Listener in string form.
func (l *Listener) NetworkID() string {
	return strconv.FormatUint(l.conf.NetworkID, 10)
}

// Responses returns the application data of servers that answered a RequestPacket sent to
// [ListenConfig.BroadcastAddress] within the last five seconds, as vanilla lists LAN worlds.
func (l *Listener) Responses() map[uint64][]byte {
	return l.responsesAt(time.Now())
}

// responsesAt drops responses older than responseLifetime at now and returns the rest.
func (l *Listener) responsesAt(now time.Time) map[uint64][]byte {
	l.responsesMu.Lock()
	defer l.responsesMu.Unlock()
	maps.DeleteFunc(l.responses, func(_ uint64, r response) bool {
		return now.Sub(r.t) > responseLifetime
	})
	responses := make(map[uint64][]byte, len(l.responses))
	for id, r := range l.responses {
		responses[id] = r.data
	}
	return responses
}

// listen continuously reads packets received in the conn and calls handlePacket.
func (l *Listener) listen() {
	b := make([]byte, maxUDPPacketSize)
	for {
		n, addr, err := l.conn.ReadFrom(b)
		if err != nil {
			if !errors.Is(err, net.ErrClosed) {
				l.conf.Log.Error("error reading from conn", slog.Any("error", err))
			}
			_ = l.Close()
			return
		}
		if err := l.handlePacket(b[:n], addr); err != nil {
			l.conf.Log.Error("error handling packet", slog.Any("error", err), "from", addr)
		}
	}
}

// maxUDPPacketSize is 65,535 bytes, the maximum UDP payload size.
const maxUDPPacketSize = 65535

// write marshals pk with the Listener's network ID and sends it to addr.
func (l *Listener) write(pk Packet, addr net.Addr) error {
	_, err := l.conn.WriteTo(Marshal(pk, l.conf.NetworkID), addr)
	return err
}

// ServerData stores the ServerData for responding to the clients broadcasting
// RequestPacket with a ResponsePacket containing the binary representation.
func (l *Listener) ServerData(d *ServerData) {
	b, err := d.MarshalBinary()
	if err != nil {
		if l.conf.Log != nil {
			l.conf.Log.Error("error marshaling server data", slog.Any("error", err))
		}
		return
	}
	l.pongData.Store(&b)
}

// PongData sets the application data contained in ResponsePacket in response
// to clients broadcasting RequestPacket. It currently decodes the data as a
// pong data from Minecraft listeners.
func (l *Listener) PongData(b []byte) {
	parts := strings.Split(string(b), ";")
	if len(parts) < 9 {
		l.conf.Log.Error("unexpected pong data format", slog.String("data", string(b)))
		return
	}
	players, _ := strconv.ParseInt(parts[4], 10, 32)
	maxPlayers, _ := strconv.ParseInt(parts[5], 10, 32)
	gameType, ok := parsePongGameType(parts[8])
	if !ok {
		l.conf.Log.Debug("unexpected pong game type", slog.String("gametype", parts[8]))
	}

	d := &ServerData{
		ServerName:            parts[1],
		LevelName:             parts[7],
		GameType:              gameType,
		PlayerCount:           int32(players),
		MaxPlayerCount:        int32(maxPlayers),
		EditorWorld:           false,
		Hardcore:              false,
		AcceptsOnlineAuth:     true,
		AcceptsSelfSignedAuth: true,
		ConnectionType:        4,
	}
	l.ServerData(d)
}

// Game type names of a RakNet pong, as vanilla writes them.
const (
	pongGameTypeSurvival  = "survival"
	pongGameTypeCreative  = "creative"
	pongGameTypeAdventure = "adventure"
)

// parsePongGameType converts the game type string from the pong data to its int32 representation.
// Returns 0 and false if the game type is not valid.
func parsePongGameType(v string) (int32, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case pongGameTypeSurvival:
		return GameTypeSurvival, true
	case pongGameTypeCreative:
		return GameTypeCreative, true
	case pongGameTypeAdventure:
		return GameTypeAdventure, true
	}
	return 0, false
}

// Close closes the Listener. Any notifiers registered to the Listener will be stopped.
func (l *Listener) Close() (err error) {
	l.once.Do(func() {
		close(l.closed)
		err = l.conn.Close()

		l.notifiersMu.Lock()
		clear(l.notifiers)
		l.notifiersMu.Unlock()
	})
	return err
}

// requestInterval is how often vanilla broadcasts a RequestPacket to find LAN servers.
const requestInterval = 2 * time.Second

// background broadcasts a RequestPacket at vanilla's 2 second interval until the Listener closes.
func (l *Listener) background() {
	ticker := time.NewTicker(requestInterval)
	defer ticker.Stop()
	_ = l.sendRequest(l.conf.BroadcastAddress)
	for {
		select {
		case <-l.closed:
			return
		case <-ticker.C:
			_ = l.sendRequest(l.conf.BroadcastAddress)
		}
	}
}

// sendRequest sends a RequestPacket to addr and logs a failure.
func (l *Listener) sendRequest(addr *net.UDPAddr) error {
	err := l.write(&RequestPacket{}, addr)
	if err != nil && !errors.Is(err, net.ErrClosed) {
		l.conf.Log.Debug("error broadcasting request", slog.Any("to", addr), slog.Any("error", err))
	}
	return err
}

// listenerContext implements [context.Context] for a Listener.
type listenerContext struct{ closed <-chan struct{} }

// Deadline returns the zero [time.Time] and false, indicating that deadlines are not used.
func (listenerContext) Deadline() (zero time.Time, ok bool) {
	return zero, false
}

// Done returns a channel that is closed when the Listener has been closed.
func (ctx listenerContext) Done() <-chan struct{} {
	return ctx.closed
}

// Err returns [net.ErrClosed] if the Listener has been closed. Returns nil otherwise.
func (ctx listenerContext) Err() error {
	select {
	case <-ctx.closed:
		return net.ErrClosed
	default:
		return nil
	}
}

// Value returns nil for any key, as no values are associated with the context.
func (listenerContext) Value(any) any {
	return nil
}

const (
	// maxPeers is how many senders a Listener remembers at once. Senders choose their own IDs, so
	// without it one host could fill memory with made-up ones.
	maxPeers = 1024
)

// sharedAddressSpace is 100.64.0.0/10, used by carrier NAT and by VPNs such as Tailscale.
var sharedAddressSpace = netip.PrefixFrom(netip.AddrFrom4([4]byte{100, 64, 0, 0}), 10)

// localPrefixes are the networks of this host's interfaces.
func localPrefixes() []netip.Prefix {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var out []netip.Prefix
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip, ok := netip.AddrFromSlice(n.IP)
		if !ok {
			continue
		}
		ones, _ := n.Mask.Size()
		if p, err := ip.Unmap().Prefix(ones); err == nil {
			out = append(out, p)
		}
	}
	return out
}

// isLocal reports whether a packet from addr can come from this network: a loopback, private,
// link-local or shared address, or one on a network of this host. LAN discovery is broadcast on
// the local network, so anything else is someone on the internet, who could otherwise use the
// replies to flood a forged source address.
func (l *Listener) isLocal(addr net.Addr) bool {
	if l.conf.AllowPublic {
		return true
	}
	u, ok := addr.(*net.UDPAddr)
	if !ok {
		return false
	}
	ip, ok := netip.AddrFromSlice(u.IP)
	if !ok {
		return false
	}
	ip = ip.Unmap()
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || sharedAddressSpace.Contains(ip) {
		return true
	}
	for _, p := range l.networks {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}
