package lan

import (
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/helix-bedrock/nethernet"
)

// handlePacket handles a packet data received from the remote network. An addr will be mapped
// for the NetherNet ID for future use in [Listener.Signal], if decoding was successful.
func (l *Listener) handlePacket(data []byte, addr net.Addr) error {
	if !l.isLocal(addr) {
		// Not decrypted, not answered, not logged: there may be very many.
		return nil
	}
	pk, h, err := unmarshal(data)
	if err != nil {
		return fmt.Errorf("decode: %w", err)
	}

	senderID := h.SenderID
	if senderID == l.conf.NetworkID {
		return nil
	}

	// Like vanilla, only responses and messages from a non-zero sender locate a peer.
	if _, request := pk.(*RequestPacket); !request && senderID != 0 {
		now := time.Now()
		l.addressesMu.Lock()
		l.deleteInactiveAddressesLocked(now)
		if _, ok := l.addresses[senderID]; ok || len(l.addresses) < maxPeers {
			l.addresses[senderID] = address{networkID: senderID, version: h.Version, t: now, addr: addr}
		}
		l.addressesMu.Unlock()
	}

	switch pk := pk.(type) {
	case *RequestPacket:
		err = l.handleRequest(addr)
	case *ResponsePacket:
		err = l.handleResponse(pk, senderID)
	case *MessagePacket:
		err = l.handleMessage(pk, senderID)
	case *ReliablePacket:
		err = l.handleReliable(pk, h, addr)
	case *AcknowledgementPacket:
		l.handleAcknowledgement(pk, senderID)
	default:
		err = fmt.Errorf("unknown packet: %T", pk)
	}

	return err
}

// handleRequest responds to a RequestPacket with a ResponsePacket containing the pongData. A Listener
// without pongData hosts nothing and ignores it.
func (l *Listener) handleRequest(addr net.Addr) error {
	data := l.pongData.Load()
	if data == nil {
		return nil
	}
	if err := l.write(&ResponsePacket{
		ApplicationData: *data,
	}, addr); err != nil {
		return fmt.Errorf("write response: %w", err)
	}
	return nil
}

// responseLifetime is how long vanilla keeps a LAN world listed after its latest response.
const responseLifetime = 5 * time.Second

// response is one server's latest application data and when it arrived.
type response struct {
	data []byte
	t    time.Time
}

// handleResponse records a server's ApplicationData and when it arrived.
func (l *Listener) handleResponse(pk *ResponsePacket, senderID uint64) error {
	l.responsesMu.Lock()
	if _, ok := l.responses[senderID]; ok || len(l.responses) < maxPeers {
		l.responses[senderID] = response{data: pk.ApplicationData, t: time.Now()}
	}
	l.responsesMu.Unlock()

	return nil
}

// handleMessage handles a MessagePacket sent from the remote NetherNet network.
// It discards the packet if the Data is "Ping" or empty, otherwise decodes them as a [nethernet.Signal].
func (l *Listener) handleMessage(pk *MessagePacket, senderID uint64) error {
	if pk.RecipientID != l.conf.NetworkID {
		return nil
	}
	if pk.Data == messagePing || pk.Data == "" {
		return nil
	}

	signal := &nethernet.Signal{}
	if err := signal.UnmarshalText([]byte(pk.Data)); err != nil {
		return fmt.Errorf("decode signal: %w", err)
	}
	signal.NetworkID = strconv.FormatUint(senderID, 10)

	l.notifiersMu.RLock()
	notifiers := make([]nethernet.Notifier, 0, len(l.notifiers))
	for _, n := range l.notifiers {
		notifiers = append(notifiers, n)
	}
	l.notifiersMu.RUnlock()
	for _, n := range notifiers {
		_ = n.NotifySignal(signal)
	}

	return nil
}

// deleteInactiveAddressesLocked forgets peers silent for addressLifetime, as vanilla
// does whenever it updates or reads its address table. addressesMu must be held.
func (l *Listener) deleteInactiveAddressesLocked(now time.Time) {
	for id, a := range l.addresses {
		if now.Sub(a.t) >= addressLifetime {
			delete(l.addresses, id)
		}
	}
}

// addressLifetime is how long vanilla keeps a LAN peer's address after its last response or message.
const addressLifetime = time.Minute

// address encapsulates a mapping for NetherNet IDs and the UDP address responsible for sending
// packets. It is used for signaling a NetherNet network with an ID in [Listener.Signal].
type address struct {
	// networkID is the NetherNet network ID in packets sent from the addr.
	networkID uint64
	// version is the Header.Version of the last packet received from networkID.
	version uint64
	// t is the last timestamp that the packet was received from the addr with networkID.
	t time.Time
	// addr is the UDP address known for sending packets with the networkID.
	addr net.Addr
}
