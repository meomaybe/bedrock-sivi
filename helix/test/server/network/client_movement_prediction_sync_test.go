package network_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/helix-bedrock/helix/server/network"
	"github.com/helix-bedrock/protocol"
	"github.com/helix-bedrock/protocol/conn"
	"github.com/helix-bedrock/protocol/packet"
)

const (
	// predictionFlagCount is BDS 1.26.70's actor flag bitset width in
	// ClientMovementPredictionSync: flags 0..132, two more than the protocol
	// library's EntityDataFlagCount (131).
	predictionFlagCount = 133
	// predictionFlagUsingOffhand and predictionFlagArmorHidden are the two actor
	// flags added in 1.26.70 (BDS actor flags 131 and 132).
	predictionFlagUsingOffhand = 131
	predictionFlagArmorHidden  = 132
	// predictionPacketSize is the packet size from the owner's real client log.
	predictionPacketSize = 76
)

// predictionSync is a client encoder for ClientMovementPredictionSync with the
// 1.26.70 flag width, so tests can build packets the stale protocol library
// cannot.
type predictionSync struct {
	flags      protocol.Bitset
	scale      float32
	width      float32
	height     float32
	movement   float32
	underwater float32
	lava       float32
	jump       float32
	health     float32
	hunger     float32
	friction   float32
	bounciness float32
	airDrag    float32
	uniqueID   int64
	flying     bool
}

func (*predictionSync) ID() uint32 { return packet.IDClientMovementPredictionSync }

func (pk *predictionSync) Marshal(io protocol.IO) {
	io.Bitset(&pk.flags, predictionFlagCount)
	io.Float32(&pk.scale)
	io.Float32(&pk.width)
	io.Float32(&pk.height)
	io.Float32(&pk.movement)
	io.Float32(&pk.underwater)
	io.Float32(&pk.lava)
	io.Float32(&pk.jump)
	io.Float32(&pk.health)
	io.Float32(&pk.hunger)
	io.Float32(&pk.friction)
	io.Float32(&pk.bounciness)
	io.Float32(&pk.airDrag)
	io.ActorUniqueID(&pk.uniqueID)
	io.Bool(&pk.flying)
}

func predictionPacket(bits ...int) *predictionSync {
	flags := protocol.NewBitset(predictionFlagCount)
	for _, bit := range bits {
		flags.Set(bit)
	}
	return &predictionSync{
		flags:      flags,
		scale:      1,
		width:      0.6,
		height:     1.8,
		movement:   0.1,
		underwater: 0.02,
		lava:       0.02,
		jump:       0.42,
		health:     20,
		hunger:     20,
		friction:   0.6,
		bounciness: 0,
		airDrag:    0,
		uniqueID:   1 << 40, // six-byte signed varint: the packet totals 76 bytes
	}
}

func decodedFlags(t *testing.T, pk packet.Packet) protocol.Bitset {
	t.Helper()
	if pk.ID() != packet.IDClientMovementPredictionSync {
		t.Fatalf("packet ID %d, want %d", pk.ID(), packet.IDClientMovementPredictionSync)
	}
	if old, ok := pk.(*packet.ClientMovementPredictionSync); ok {
		return old.ActorFlags
	}
	v := reflect.ValueOf(pk)
	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	field := v.FieldByName("ClientMovementPredictionSync")
	if !field.IsValid() {
		t.Fatalf("%T has no embedded ClientMovementPredictionSync", pk)
	}
	return field.Interface().(packet.ClientMovementPredictionSync).ActorFlags
}

// TestClientMovementPredictionSyncFullFlags checks that a valid 1.26.70
// ClientMovementPredictionSync carrying flag 131 or 132 decodes, that the full
// 76-byte packet from the owner's log shape is accepted, and that the
// connection stays open for the next packet.
func TestClientMovementPredictionSyncFullFlags(t *testing.T) {
	l, tr := listen(t, network.DefaultConfig())
	cl := newClient(t, dialMemory(t, tr))
	cl.requestSettings(protocol.CurrentProtocol)
	cl.login()
	cl.encrypt()
	read[*packet.PlayStatus](cl)
	cl.packs()
	c := accept(t, l)

	cases := []struct {
		name string
		bits []int
	}{
		{"none", nil},
		{"old last flag 130", []int{130}},
		{"using offhand 131", []int{predictionFlagUsingOffhand}},
		{"hidden armour 132", []int{predictionFlagArmorHidden}},
		{"both new flags", []int{predictionFlagUsingOffhand, predictionFlagArmorHidden}},
		{"all last chunk bits 126..132", []int{126, 127, 128, 129, 130, 131, 132}},
	}
	for i, tc := range cases {
		pk := predictionPacket(tc.bits...)
		if i == 2 {
			raw, err := packet.NewRawWriter(0).Encode(pk)
			if err != nil {
				t.Fatalf("%s: encode raw: %v", tc.name, err)
			}
			if len(raw) != predictionPacketSize {
				t.Fatalf("%s: raw packet is %d bytes, want %d", tc.name, len(raw), predictionPacketSize)
			}
		}
		cl.send(pk)
		got, err := c.ReadPacket()
		if err != nil {
			t.Fatalf("%s: server read: %v", tc.name, err)
		}
		flags := decodedFlags(t, got)
		if flags.Len() != predictionFlagCount {
			t.Fatalf("%s: bitset width %d, want %d", tc.name, flags.Len(), predictionFlagCount)
		}
		for _, bit := range tc.bits {
			if !flags.Load(bit) {
				t.Fatalf("%s: flag %d not set", tc.name, bit)
			}
		}
		if len(tc.bits) == 1 && tc.bits[0] == predictionFlagUsingOffhand && flags.Load(predictionFlagArmorHidden) {
			t.Fatalf("%s: flag 132 unexpectedly set", tc.name)
		}
	}
}

// TestClientMovementPredictionSyncMalformed checks that a bitset that runs past
// its 133-bit width is still rejected with a decode error, not accepted or
// allowed to crash the reader.
func TestClientMovementPredictionSyncMalformed(t *testing.T) {
	l, tr := listen(t, network.DefaultConfig())
	cl := newClient(t, dialMemory(t, tr))
	cl.requestSettings(protocol.CurrentProtocol)
	cl.login()
	cl.encrypt()
	read[*packet.PlayStatus](cl)
	cl.packs()
	c := accept(t, l)

	bitset := make([]byte, 19)
	for i := range bitset {
		bitset[i] = 0x80
	}
	bitset[18] = 0xff // continuation past the 19-byte varint128 limit
	payload := append(bitset, make([]byte, 12*4+1+1)...)
	cl.send(&packet.Unknown{PacketID: packet.IDClientMovementPredictionSync, Payload: payload})

	_, err := c.ReadPacket()
	if err == nil {
		t.Fatal("malformed bitset decoded without error")
	}
	var bad *conn.DecodeError
	if !errors.As(err, &bad) {
		t.Fatalf("error %v is not a DecodeError", err)
	}
	if bad.PacketID != packet.IDClientMovementPredictionSync {
		t.Fatalf("DecodeError packet ID %d, want %d", bad.PacketID, packet.IDClientMovementPredictionSync)
	}
	if !strings.Contains(bad.Err.Error(), "bitset") || !strings.Contains(bad.Err.Error(), "overflow") {
		t.Fatalf("DecodeError error %q does not mention bitset overflow", bad.Err)
	}
}
