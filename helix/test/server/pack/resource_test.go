package pack_test

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/helix-bedrock/helix/server/pack"
	"github.com/helix-bedrock/protocol/packet"
)

// resourceManifest is a resource pack's manifest, with the subpack folder names given.
func resourceManifest(name, id string, version [3]int, subpacks ...string) string {
	sub := ""
	if len(subpacks) > 0 {
		parts := make([]string, len(subpacks))
		for i, folder := range subpacks {
			parts[i] = fmt.Sprintf(`{"folder_name":%q,"name":%q,"memory_tier":0}`, folder, folder)
		}
		sub = `,"subpacks":[` + strings.Join(parts, ",") + `]`
	}
	return fmt.Sprintf(`{"format_version":2,"header":{"name":%q,"uuid":%q,"version":[%d,%d,%d]},`+
		`"modules":[{"type":"resources","uuid":"99999999-8888-4777-8666-555555555555","version":[%d,%d,%d]}]%s}`,
		name, id, version[0], version[1], version[2], version[0], version[1], version[2], sub)
}

// zipEntries reads a pack's zip archive into its files by name.
func zipEntries(t *testing.T, data []byte) map[string]string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("pack is not a zip: %v", err)
	}
	files := map[string]string{}
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		if err := rc.Close(); err != nil {
			t.Fatal(err)
		}
		files[f.Name] = string(raw)
	}
	return files
}

// TestOpenResourcePacks checks that a world's resource packs are found as folders and .mcpack
// files in each folder they may stand in, the newest copy of each, in the order of the list, and
// that each is sent as a zip archive of its files with the subpack the list picks.
func TestOpenResourcePacks(t *testing.T) {
	t.Parallel()
	server := t.TempDir()
	world := filepath.Join(server, "worlds", "w")
	const (
		idTwo  = "22222222-2222-4222-8222-000000000002"
		idZip  = "33333333-3333-4333-8333-000000000003"
		idOne  = "11111111-1111-4111-8111-000000000001"
		idGone = "44444444-4444-4444-8444-000000000004"
	)
	// An older copy in server/resource_packs and a newer one in development_resource_packs.
	write(t, filepath.Join(server, pack.ResourceFolder, "one", "manifest.json"), resourceManifest("old", idOne, [3]int{1, 0, 0}))
	write(t, filepath.Join(server, pack.ResourceDevelopmentFolder, "one", "manifest.json"), resourceManifest("new", idOne, [3]int{1, 2, 0}))
	write(t, filepath.Join(server, pack.ResourceDevelopmentFolder, "one", "ui", "a.json"), `{"a":1}`)
	// A folder pack in the world's own folder, with subpacks.
	write(t, filepath.Join(world, pack.ResourceFolder, "two", "manifest.json"), resourceManifest("two", idTwo, [3]int{2, 0, 7}, "only_sat", "default"))
	write(t, filepath.Join(world, pack.ResourceFolder, "two", "ui", "x.json"), `{"x":1}`)
	// A .mcpack file in server/resource_packs.
	f, err := os.Create(filepath.Join(server, pack.ResourceFolder, "zip.mcpack")) //nolint:gosec // the test's folder
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for name, text := range map[string]string{"manifest.json": resourceManifest("zip", idZip, [3]int{0, 0, 1}), "ui/z.json": `{"z":1}`} {
		e, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(z.Close(), f.Close()); err != nil {
		t.Fatal(err)
	}
	list := `[{"pack_id":"` + idTwo + `","version":[2,0,7],"subpack":"only_sat"},` +
		`{"pack_id":"` + idGone + `","version":[1,0,0]},` +
		`{"pack_id":"` + idZip + `","version":[0,0,1],"subpack":"nope"},` +
		`{"pack_id":"` + idOne + `","version":[1,2,0],"subpack":"only_sat"}]`
	write(t, filepath.Join(world, pack.ResourceListFile), list)
	stack, err := pack.OpenResourcePacks(server, world)
	if !errors.Is(err, pack.ErrMissing) {
		t.Errorf("error %v, want the missing pack", err)
	}
	if len(stack) != 3 {
		t.Fatalf("packs %d, want 3", len(stack))
	}
	got := []string{stack[0].Name + " " + stack[0].Version.String(), stack[1].Name + " " + stack[1].Version.String(), stack[2].Name + " " + stack[2].Version.String()}
	if got[0] != "two 2.0.7" || got[1] != "zip 0.0.1" || got[2] != "new 1.2.0" {
		t.Fatalf("packs %q", got)
	}
	for i, want := range []struct {
		id        string
		version   string
		subPack   string
		file, txt string
	}{
		{idTwo, "2.0.7", "only_sat", "ui/x.json", `{"x":1}`},
		{idZip, "0.0.1", "", "ui/z.json", `{"z":1}`},
		{idOne, "1.2.0", "", "ui/a.json", `{"a":1}`},
	} {
		p := stack[i]
		info := p.Info()
		if info.UUID.String() != want.id || info.Version != want.version || info.SubPackName != want.subPack || info.ContentIdentity != want.id {
			t.Errorf("pack %d: info %+v, want id %s version %s subpack %q", i, info, want.id, want.version, want.subPack)
		}
		if p.Type() != packet.ResourcePackTypeResources {
			t.Errorf("pack %d: type %d, want resources", i, p.Type())
		}
		if info.Size == 0 {
			t.Fatalf("pack %d: size 0", i)
		}
		data := make([]byte, info.Size)
		if _, err := p.ReadAt(data, 0); err != nil && !errors.Is(err, io.EOF) {
			t.Fatalf("pack %d: read: %v", i, err)
		}
		if sum := sha256.Sum256(data); sum != p.Checksum() {
			t.Errorf("pack %d: checksum is not the archive's SHA-256", i)
		}
		files := zipEntries(t, data)
		if files[want.file] != want.txt {
			t.Errorf("pack %d: file %s = %q, want %q", i, want.file, files[want.file], want.txt)
		}
		if _, ok := files["manifest.json"]; !ok {
			t.Errorf("pack %d: archive has no manifest.json", i)
		}
	}
	if got := stack[0].SubPacks; len(got) != 2 || got[0] != "only_sat" || got[1] != "default" {
		t.Errorf("subpacks %q", got)
	}
}

// TestOpenResourcePacksSubpackVersion checks that a subpack is only kept when the list entry is
// for the pack's own version, while the pack itself is still sent.
func TestOpenResourcePacksSubpackVersion(t *testing.T) {
	t.Parallel()
	server := t.TempDir()
	world := filepath.Join(server, "worlds", "w")
	const id = "55555555-5555-4555-8555-000000000005"
	write(t, filepath.Join(server, pack.ResourceFolder, "p", "manifest.json"), resourceManifest("p", id, [3]int{1, 2, 0}, "only_sat"))
	write(t, filepath.Join(world, pack.ResourceListFile), `[{"pack_id":"`+id+`","version":[1,0,0],"subpack":"only_sat"}]`)
	stack, err := pack.OpenResourcePacks(server, world)
	if err != nil || len(stack) != 1 {
		t.Fatalf("packs %v, %v", stack, err)
	}
	if got := stack[0].Info().SubPackName; got != "" {
		t.Errorf("subpack %q, want none for a list entry of another version", got)
	}
}

// TestOpenResourcePacksNone checks a world without a resource pack list or with an empty one.
func TestOpenResourcePacksNone(t *testing.T) {
	t.Parallel()
	if stack, err := pack.OpenResourcePacks(t.TempDir(), t.TempDir()); len(stack) != 0 || err != nil {
		t.Errorf("%v, %v", stack, err)
	}
	server := t.TempDir()
	world := filepath.Join(server, "worlds", "w")
	write(t, filepath.Join(world, pack.ResourceListFile), `[]`)
	if stack, err := pack.OpenResourcePacks(server, world); len(stack) != 0 || err != nil {
		t.Errorf("%v, %v", stack, err)
	}
}

// TestOpenResourcePacksKeptBDSList checks that a converted world reads its resource pack list
// from the BDS world kept beside it while it has none of its own, and that its own list then
// takes over.
func TestOpenResourcePacksKeptBDSList(t *testing.T) {
	t.Parallel()
	server := t.TempDir()
	world := filepath.Join(server, "worlds", "w")
	kept := world + "-bds"
	const (
		idOne = "11111111-1111-4111-8111-000000000011"
		idTwo = "22222222-2222-4222-8222-000000000022"
	)
	write(t, filepath.Join(server, pack.ResourceFolder, "one", "manifest.json"), resourceManifest("one", idOne, [3]int{1, 0, 0}))
	write(t, filepath.Join(server, pack.ResourceFolder, "two", "manifest.json"), resourceManifest("two", idTwo, [3]int{1, 0, 0}))
	write(t, filepath.Join(kept, pack.ResourceListFile), `[{"pack_id":"`+idOne+`","version":[1,0,0]}]`)
	stack, err := pack.OpenResourcePacks(server, world)
	if err != nil || len(stack) != 1 || stack[0].Name != "one" {
		t.Fatalf("packs %v, %v, want one from the kept BDS world", stack, err)
	}
	write(t, filepath.Join(world, pack.ResourceListFile), `[{"pack_id":"`+idTwo+`","version":[1,0,0]}]`)
	stack, err = pack.OpenResourcePacks(server, world)
	if err != nil || len(stack) != 1 || stack[0].Name != "two" {
		t.Fatalf("packs %v, %v, want two from the world's own list", stack, err)
	}
}

// TestResourcePackZipIsReadable checks that a folder pack's archive reads as a normal zip of the
// folder's files.
func TestResourcePackZipIsReadable(t *testing.T) {
	t.Parallel()
	server := t.TempDir()
	world := filepath.Join(server, "worlds", "w")
	const id = "66666666-6666-4666-8666-000000000006"
	dir := filepath.Join(server, pack.ResourceFolder, "folder")
	write(t, filepath.Join(dir, "manifest.json"), resourceManifest("folder", id, [3]int{1, 0, 0}))
	write(t, filepath.Join(dir, "ui", "_ui_defs.json"), `{"ui_defs":[]}`)
	write(t, filepath.Join(world, pack.ResourceListFile), `[{"pack_id":"`+id+`","version":[1,0,0]}]`)
	stack, err := pack.OpenResourcePacks(server, world)
	if err != nil || len(stack) != 1 {
		t.Fatalf("packs %v, %v", stack, err)
	}
	data := make([]byte, stack[0].Info().Size)
	if _, err := stack[0].ReadAt(data, 0); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(z.File))
	for _, f := range z.File {
		names = append(names, f.Name)
	}
	if len(names) != 2 || names[0] != "manifest.json" || names[1] != "ui/_ui_defs.json" {
		t.Fatalf("zip files %q", names)
	}
	if _, err := fs.Stat(os.DirFS(dir), "ui/_ui_defs.json"); err != nil {
		t.Fatal(err)
	}
}
