package lan

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
)

// Packet describes a packet used in LAN discovery.
type Packet interface {
	// ID uniquely returns the ID of the packet. It is one of the first bytes
	// in the Header and used to identify which packet to decode in [Unmarshal].
	ID() uint16

	// Read reads/decodes the packet data from the [io.Reader].
	Read(r io.Reader) error
	// Write writes the packet data into the [io.Writer].
	Write(w io.Writer)
}

// Marshal encodes the packet into the bytes with using the sender ID.
func Marshal(pk Packet, senderID uint64) []byte {
	payload := marshalPayload(pk, senderID)
	b := encrypt(payload)

	hash := hmac.New(sha256.New, key[:])
	hash.Write(payload)
	b = append(hash.Sum(nil), b...)
	return b
}

// marshalPayload encodes the packet with its length prefix and Header, without encrypting it.
func marshalPayload(pk Packet, senderID uint64) []byte {
	buf := &bytes.Buffer{}

	h := &Header{
		PacketID: pk.ID(),
		SenderID: senderID,
		Version:  discoveryVersion,
	}
	h.Write(buf)

	pk.Write(buf)

	// Vanilla counts the whole decrypted payload, including this prefix.
	length := buf.Len() + 2
	if m, ok := pk.(*MessagePacket); ok {
		length = messageHeaderLength + declaredMessageLength(m.Data)
	}
	return append(
		binary.LittleEndian.AppendUint16(nil, uint16(length)),
		buf.Bytes()...,
	)
}

// Unmarshal decodes the packet from the bytes and returns them with an ID of the sender
// which has sent the packet. An error may be returned during decoding the content.
func Unmarshal(b []byte) (Packet, uint64, error) {
	pk, h, err := unmarshal(b)
	return pk, h.SenderID, err
}

// unmarshal decodes the packet from the bytes and returns it with its Header.
func unmarshal(b []byte) (Packet, Header, error) {
	if len(b) < 32 {
		return nil, Header{}, io.ErrUnexpectedEOF
	}
	payload, err := decrypt(b[32:])
	if err != nil {
		return nil, Header{}, fmt.Errorf("decrypt: %w", err)
	}

	hash := hmac.New(sha256.New, key[:])
	hash.Write(payload)
	if checksum := hash.Sum(nil); !hmac.Equal(b[:32], checksum) {
		return nil, Header{}, fmt.Errorf("checksum mismatch: %x != %x", b[:32], checksum)
	}
	h, body, err := readPayload(payload)
	if err != nil {
		return nil, Header{}, err
	}

	var pk Packet
	switch h.PacketID {
	case IDRequestPacket:
		pk = &RequestPacket{}
	case IDResponsePacket:
		pk = &ResponsePacket{}
	case IDMessagePacket:
		pk = &MessagePacket{}
	case IDReliablePacket:
		pk = &ReliablePacket{}
	case IDAcknowledgementPacket:
		pk = &AcknowledgementPacket{}
	default:
		return nil, h, fmt.Errorf("unknown packet ID: %d", h.PacketID)
	}
	if err := pk.Read(body); err != nil {
		return nil, h, err
	}
	return pk, h, nil
}

// readPayload checks the length prefix of a decrypted payload and decodes its Header.
// The returned [io.Reader] holds the packet data that follows.
func readPayload(payload []byte) (Header, io.Reader, error) {
	if len(payload) < 4 {
		return Header{}, nil, io.ErrUnexpectedEOF
	}
	// Vanilla drops payloads shorter than their declared length but reads past it.
	if declared := binary.LittleEndian.Uint16(payload); len(payload) < int(declared) {
		return Header{}, nil, fmt.Errorf("payload length %d is less than declared %d", len(payload), declared)
	}
	buf := bytes.NewBuffer(payload[2:])
	var h Header
	if err := h.Read(buf); err != nil {
		return Header{}, nil, fmt.Errorf("read header: %w", err)
	}
	return h, buf, nil
}

// readRemaining skips a uint32 length prefix and returns every byte after it,
// since vanilla ignores that prefix and reads to the end of the payload.
func readRemaining(r io.Reader) ([]byte, error) {
	var length uint32
	if err := binary.Read(r, binary.LittleEndian, &length); err != nil {
		return nil, fmt.Errorf("read length: %w", err)
	}
	return io.ReadAll(r)
}

// writeBytes writes bytes into the [io.Writer] prefixed with a length for the generic type (uint32 or uint8).
func writeBytes[L ~uint32 | ~uint8](w io.Writer, b []byte) {
	_ = binary.Write(w, binary.LittleEndian, (L)(len(b)))
	_, _ = w.Write(b)
}

// IDs of LAN discovery packets.
const (
	IDRequestPacket uint16 = iota
	IDResponsePacket
	IDMessagePacket
	IDReliablePacket
	IDAcknowledgementPacket
)

// discoveryVersion is the Header.Version vanilla writes in every packet since 1.26.70.
const discoveryVersion = 1

// Header describes the binary structure of the initial bytes of a packet
// transmitted during LAN discovery.
type Header struct {
	// PacketID is the ID of the packet.
	PacketID uint16
	// SenderID is the ID of the network that sent the packet.
	SenderID uint64
	// Version is the discovery version of the sender. Peers older than 1.26.70 write zero and
	// ignore the field when reading. Only peers with a non-zero version support [ReliablePacket].
	Version uint64
}

// Read reads and decodes the Header from the [io.Reader].
func (h *Header) Read(r io.Reader) error {
	if err := binary.Read(r, binary.LittleEndian, &h.PacketID); err != nil {
		return fmt.Errorf("read packet ID: %w", err)
	}
	if err := binary.Read(r, binary.LittleEndian, &h.SenderID); err != nil {
		return fmt.Errorf("read sender ID: %w", err)
	}
	if err := binary.Read(r, binary.LittleEndian, &h.Version); err != nil {
		return fmt.Errorf("read version: %w", err)
	}

	return nil
}

// Write writes the binary structure of Header into the [io.Writer].
func (h *Header) Write(w io.Writer) {
	_ = binary.Write(w, binary.LittleEndian, h.PacketID)
	_ = binary.Write(w, binary.LittleEndian, h.SenderID)
	_ = binary.Write(w, binary.LittleEndian, h.Version)
}

// RequestPacket is sent by clients to discover servers on the same network using the
// broadcast address on port 7551. Servers listen on the same port and respond with a
// ResponsePacket containing basic information about their world.
type RequestPacket struct{}

// ID returns [IDRequestPacket].
func (*RequestPacket) ID() uint16 { return IDRequestPacket }

// Read reads the request, which has no body.
func (*RequestPacket) Read(io.Reader) error { return nil }

// Write writes the request, which has no body.
func (*RequestPacket) Write(io.Writer) {}

// ResponsePacket is a packet sent by servers in response to a RequestPacket from clients to advertise the world.
type ResponsePacket struct {
	// ApplicationData contains application-specific data for the packet. In Minecraft: Bedrock Edition, it is
	// typically structured as ServerData.
	ApplicationData []byte
}

// ID returns [IDResponsePacket].
func (*ResponsePacket) ID() uint16 { return IDResponsePacket }

// Read decodes the hex-encoded application data from r.
func (pk *ResponsePacket) Read(r io.Reader) error {
	data, err := readRemaining(r)
	if err != nil {
		return fmt.Errorf("read application data: %w", err)
	}
	n, err := hex.Decode(data, data)
	if err != nil {
		return fmt.Errorf("decode application data: %w", err)
	}
	pk.ApplicationData = data[:n]
	return nil
}

// Write writes the application data hex-encoded.
func (pk *ResponsePacket) Write(w io.Writer) {
	data := make([]byte, hex.EncodedLen(len(pk.ApplicationData)))
	hex.Encode(data, pk.ApplicationData)
	writeBytes[uint32](w, data)
}

// MessagePacket is sent by both server and client to negotiate a NetherNet connection.
type MessagePacket struct {
	// RecipientID is the network ID to be signaled by MessagePacket. Note that this is
	// not the connection ID. The connection ID is included in the Data field and used only
	// during a single negotiation, whereas the network ID may be used across multiple connections.
	RecipientID uint64
	// Data is the actual data for signaling. It contains the string form of nethernet.Signal.
	Data string
}

// ID returns [IDMessagePacket].
func (*MessagePacket) ID() uint16 { return IDMessagePacket }

// Read decodes the recipient and the message data from r.
func (pk *MessagePacket) Read(r io.Reader) error {
	if err := binary.Read(r, binary.LittleEndian, &pk.RecipientID); err != nil {
		return fmt.Errorf("read recipient ID: %w", err)
	}
	data, err := readRemaining(r)
	if err != nil {
		return fmt.Errorf("read data: %w", err)
	}
	pk.Data = string(data)
	return nil
}

// Write writes the recipient and the message data.
func (pk *MessagePacket) Write(w io.Writer) {
	_ = binary.Write(w, binary.LittleEndian, pk.RecipientID)
	_ = binary.Write(w, binary.LittleEndian, uint32(declaredMessageLength(pk.Data)))
	_, _ = io.WriteString(w, pk.Data)
}

const (
	// messageHeaderLength is the decrypted size of a message before its data.
	messageHeaderLength = 32
	// maxDeclaredMessageData caps the data length vanilla declares; the full data still follows.
	maxDeclaredMessageData = 1140
	// messagePing is the [MessagePacket.Data] that carries no signal.
	messagePing = "Ping"
)

// declaredMessageLength returns the data length vanilla writes for a message.
func declaredMessageLength(data string) int {
	return min(len(data), maxDeclaredMessageData)
}

// ReliablePacket is sent by both server and client since 1.26.70 to deliver a MessagePacket reliably.
// The sender repeats it until the recipient answers with an AcknowledgementPacket holding the same
// Nonce and Sequence.
type ReliablePacket struct {
	// RecipientID is the network ID of the recipient.
	RecipientID uint64
	// Nonce is a random number the sender uses for all of its packets.
	Nonce uint64
	// Sequence numbers the packets of a sender, starting from 1. Vanilla ignores packets where it is 0.
	Sequence uint64
	// SenderID is the network ID in the Header of the encapsulated Message.
	SenderID uint64
	// Message is the encapsulated packet, which contains the actual data used for signaling.
	Message MessagePacket
}

// ID returns [IDReliablePacket].
func (*ReliablePacket) ID() uint16 { return IDReliablePacket }

// Read decodes the reliable header and the encapsulated [MessagePacket] from r.
func (pk *ReliablePacket) Read(r io.Reader) error {
	if err := binary.Read(r, binary.LittleEndian, &pk.RecipientID); err != nil {
		return fmt.Errorf("read recipient ID: %w", err)
	}
	if err := binary.Read(r, binary.LittleEndian, &pk.Nonce); err != nil {
		return fmt.Errorf("read nonce: %w", err)
	}
	if err := binary.Read(r, binary.LittleEndian, &pk.Sequence); err != nil {
		return fmt.Errorf("read sequence: %w", err)
	}
	payload, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("read encapsulated packet: %w", err)
	}
	h, body, err := readPayload(payload)
	if err != nil {
		return fmt.Errorf("read encapsulated packet: %w", err)
	}
	if h.PacketID != IDMessagePacket {
		return fmt.Errorf("unexpected encapsulated packet ID: %d", h.PacketID)
	}
	pk.SenderID = h.SenderID
	if err := pk.Message.Read(body); err != nil {
		return fmt.Errorf("read encapsulated message: %w", err)
	}
	return nil
}

// Write encodes the reliable header and the encapsulated [MessagePacket].
func (pk *ReliablePacket) Write(w io.Writer) {
	_ = binary.Write(w, binary.LittleEndian, [3]uint64{pk.RecipientID, pk.Nonce, pk.Sequence})
	_, _ = w.Write(marshalPayload(&pk.Message, pk.SenderID))
}

// AcknowledgementPacket is sent in response to every ReliablePacket, including repeated ones.
type AcknowledgementPacket struct {
	// RecipientID is the network ID that sent the ReliablePacket.
	RecipientID uint64
	// Nonce is the Nonce of the ReliablePacket.
	Nonce uint64
	// Sequence is the Sequence of the ReliablePacket.
	Sequence uint64
}

// ID returns [IDAcknowledgementPacket].
func (*AcknowledgementPacket) ID() uint16 { return IDAcknowledgementPacket }

// Read decodes the recipient, nonce and sequence from r.
func (pk *AcknowledgementPacket) Read(r io.Reader) error {
	return binary.Read(r, binary.LittleEndian, pk)
}

// Write writes the recipient, nonce and sequence.
func (pk *AcknowledgementPacket) Write(w io.Writer) {
	_ = binary.Write(w, binary.LittleEndian, pk)
}
