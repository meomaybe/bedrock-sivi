package network_test

import (
	"bytes"
	"crypto/sha256"
	"testing"

	"github.com/google/uuid"
	"github.com/helix-bedrock/helix/server/network"
	"github.com/helix-bedrock/protocol"
	"github.com/helix-bedrock/protocol/packet"
)

// servedPack is a resource pack a login offers to clients.
type servedPack struct {
	info protocol.TexturePackInfo
	data []byte
	sum  [32]byte
}

func (p *servedPack) Info() protocol.TexturePackInfo { return p.info }
func (p *servedPack) Type() byte                     { return packet.ResourcePackTypeResources }
func (p *servedPack) Checksum() [32]byte             { return p.sum }
func (p *servedPack) ReadAt(b []byte, off int64) (int, error) {
	return bytes.NewReader(p.data).ReadAt(b, off)
}

// TestResourcePackDownload checks that a login lists a configured resource pack, sends its data
// in the chunks the client asks for after SendPacks, and puts it in the stack once downloaded.
func TestResourcePackDownload(t *testing.T) {
	id := uuid.New()
	data := make([]byte, 300<<10)
	for i := range data {
		data[i] = byte(i * 31)
	}
	p := &servedPack{
		info: protocol.TexturePackInfo{UUID: id, Version: "1.2.3", Size: uint64(len(data)), SubPackName: "default", ContentIdentity: id.String()},
		data: data, sum: sha256.Sum256(data),
	}
	conf := network.DefaultConfig()
	conf.Packs = []network.Pack{p}
	conf.PacksRequired = true
	l, tr := listen(t, conf)
	cl := newClient(t, dialMemory(t, tr))
	cl.requestSettings(protocol.CurrentProtocol)
	cl.login()
	cl.encrypt()
	if ps := read[*packet.PlayStatus](cl); ps.Status != packet.PlayStatusLoginSuccess {
		t.Fatalf("play status %d", ps.Status)
	}
	info := read[*packet.ResourcePacksInfo](cl)
	if !info.TexturePackRequired || len(info.TexturePacks) != 1 {
		t.Fatalf("info required %v, packs %d", info.TexturePackRequired, len(info.TexturePacks))
	}
	got := info.TexturePacks[0]
	if got.UUID != id || got.Version != "1.2.3" || got.Size != uint64(len(data)) || got.SubPackName != "default" || got.ContentIdentity != id.String() {
		t.Fatalf("pack info %+v", got)
	}
	name := id.String() + "_" + got.Version
	cl.send(&packet.ResourcePackClientResponse{Response: packet.PackResponseSendPacks, PacksToDownload: []string{name}})
	di := read[*packet.ResourcePackDataInfo](cl)
	if di.UUID != name || di.Size != uint64(len(data)) || di.ChunkCount != 2 || di.DataChunkSize != 256<<10 ||
		di.PackType != packet.ResourcePackTypeResources || !bytes.Equal(di.Hash, p.sum[:]) {
		t.Fatalf("data info %+v", di)
	}
	var downloaded []byte
	for i := int32(0); i < int32(di.ChunkCount); i++ {
		cl.send(&packet.ResourcePackChunkRequest{UUID: name, ChunkIndex: i})
		ch := read[*packet.ResourcePackChunkData](cl)
		if ch.UUID != name || ch.ChunkIndex != uint32(i) || ch.DataOffset != uint64(i)*(256<<10) {
			t.Fatalf("chunk %d header %+v", i, ch)
		}
		downloaded = append(downloaded, ch.Data...)
	}
	if !bytes.Equal(downloaded, data) {
		t.Fatalf("downloaded %d bytes, not the pack's", len(downloaded))
	}
	cl.send(&packet.ResourcePackClientResponse{Response: packet.PackResponseAllPacksDownloaded})
	st := read[*packet.ResourcePackStack](cl)
	if !st.TexturePackRequired || len(st.TexturePacks) != 1 {
		t.Fatalf("stack required %v, packs %d", st.TexturePackRequired, len(st.TexturePacks))
	}
	if sp := st.TexturePacks[0]; sp.UUID != id.String() || sp.Version != "1.2.3" || sp.SubPackName != "default" {
		t.Fatalf("stack pack %+v", sp)
	}
	if st.BaseGameVersion != protocol.CurrentVersion {
		t.Fatalf("stack base game version %q", st.BaseGameVersion)
	}
	cl.send(&packet.ResourcePackClientResponse{Response: packet.PackResponseCompleted})
	if c := accept(t, l); c.Identity().Identity != cl.id.Identity {
		t.Fatalf("identity %+v", c.Identity())
	}
}

// TestExperimentInPackStack checks that the experiments set on a listener reach the
// client in the resource pack stack, as they do in StartGame.
func TestExperimentInPackStack(t *testing.T) {
	l, tr := listen(t, network.DefaultConfig())
	l.SetExperiments([]protocol.ExperimentData{{Name: "offhand_parity", Enabled: true}}, true)
	if got, prev := l.Experiments(); len(got) != 1 || got[0].Name != "offhand_parity" || !got[0].Enabled || !prev {
		t.Fatalf("listener experiments = %+v, %v", got, prev)
	}
	cl := newClient(t, dialMemory(t, tr))
	cl.requestSettings(protocol.CurrentProtocol)
	cl.login()
	cl.encrypt()
	if ps := read[*packet.PlayStatus](cl); ps.Status != packet.PlayStatusLoginSuccess {
		t.Fatalf("play status %d", ps.Status)
	}
	read[*packet.ResourcePacksInfo](cl)
	cl.send(&packet.ResourcePackClientResponse{Response: packet.PackResponseAllPacksDownloaded})
	st := read[*packet.ResourcePackStack](cl)
	if len(st.Experiments) != 1 || st.Experiments[0].Name != "offhand_parity" || !st.Experiments[0].Enabled || !st.ExperimentsPreviouslyToggled {
		t.Fatalf("pack stack experiments = %+v, previously toggled %v", st.Experiments, st.ExperimentsPreviouslyToggled)
	}
	cl.send(&packet.ResourcePackClientResponse{Response: packet.PackResponseCompleted})
}
