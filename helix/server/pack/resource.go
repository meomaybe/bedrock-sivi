package pack

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/helix-bedrock/protocol"
	"github.com/helix-bedrock/protocol/packet"
)

// The names of the files and folders resource packs are kept in.
const (
	// ResourceListFile lists, in a world's folder, the resource packs it uses, the topmost first.
	ResourceListFile = "world_resource_packs.json"
	// ResourceFolder holds resource packs, in the server's folder and in a world's.
	ResourceFolder = "resource_packs"
	// ResourceDevelopmentFolder holds the server's resource packs that are being worked on.
	ResourceDevelopmentFolder = "development_resource_packs"
)

// ResourcePack is a resource pack sent to clients: its zip archive, held whole in memory, and
// what its manifest says. It is a network.Pack: a client downloads it in chunks from ReadAt.
type ResourcePack struct {
	// Name is the pack's name, from its manifest.
	Name string
	// ID is the pack's UUID, from its manifest; a world's list names it by it.
	ID uuid.UUID
	// Version is the pack's own version.
	Version Version
	// Path is where the pack is: its folder or its file.
	Path string
	// SubPackName is the subpack a world's list picks, empty for none.
	SubPackName string
	// SubPacks are the folder names of the subpacks the manifest lists.
	SubPacks []string
	// data is the pack as one zip archive, what a client downloads.
	data []byte
	// sum is the SHA-256 of data.
	sum [32]byte
}

// Info describes the pack to clients, as ResourcePacksInfo and ResourcePackStack carry it.
func (p *ResourcePack) Info() protocol.TexturePackInfo {
	return protocol.TexturePackInfo{
		UUID:            p.ID,
		Version:         p.Version.String(),
		Size:            uint64(len(p.data)),
		SubPackName:     p.SubPackName,
		ContentIdentity: p.ID.String(),
	}
}

// Type is the pack's kind in ResourcePackDataInfo: a resource pack.
func (p *ResourcePack) Type() byte { return packet.ResourcePackTypeResources }

// Checksum is the SHA-256 of the zip archive the client downloads.
func (p *ResourcePack) Checksum() [32]byte { return p.sum }

// ReadAt reads the zip archive.
func (p *ResourcePack) ReadAt(b []byte, off int64) (int, error) {
	return bytes.NewReader(p.data).ReadAt(b, off)
}

// resourceListed is one pack of a world's resource pack list.
type resourceListed struct {
	// ID is the pack's.
	ID uuid.UUID `json:"pack_id"`
	// Version is the version the list was made for.
	Version Version `json:"version"`
	// SubPack is the subpack's folder name, if the list picks one. subpack_name is accepted too.
	SubPack     string `json:"subpack"`
	SubPackName string `json:"subpack_name"`
}

// OpenResourcePacks finds the resource packs the world in the folder worldDir uses, in the order
// of its list: the packs stand in the world's own folder or in one of serverDir's, as folders or
// .mcpack files. As with behaviour packs a pack is found by its ID and of several copies the
// newest counts; a subpack the list picks is kept only when it is one the pack's manifest lists.
// It returns what could be opened together with what was wrong with the rest.
func OpenResourcePacks(serverDir, worldDir string) ([]*ResourcePack, error) {
	raw, err := readList(worldDir, ResourceListFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("pack: %w", err)
	}
	var list []resourceListed
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("pack: %s: %w", ResourceListFile, err)
	}
	if len(list) == 0 {
		return nil, nil
	}
	used := make(map[uuid.UUID]*ResourcePack, len(list))
	for _, l := range list {
		used[l.ID] = nil
	}
	var errs []error
	for _, dir := range []string{
		filepath.Join(worldDir, ResourceFolder), filepath.Join(serverDir, ResourceDevelopmentFolder), filepath.Join(serverDir, ResourceFolder),
	} {
		errs = append(errs, findResources(dir, used))
	}
	var stack []*ResourcePack
	for _, l := range list {
		p := used[l.ID]
		if p == nil {
			errs = append(errs, fmt.Errorf("pack: %s: %w", l.ID, ErrMissing))
			continue
		}
		if slices.Contains(stack, p) {
			continue
		}
		sub := l.SubPack
		if sub == "" {
			sub = l.SubPackName
		}
		if sub != "" && (l.Version != (Version{}) && l.Version != p.Version || !slices.Contains(p.SubPacks, sub)) {
			sub = ""
		}
		p.SubPackName = sub
		stack = append(stack, p)
	}
	return stack, errors.Join(errs...)
}

// findResources opens the resource packs of a folder that used asks for, and keeps the newest of each.
func findResources(dir string, used map[uuid.UUID]*ResourcePack) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("pack: %w", err)
	}
	var errs []error
	for _, e := range entries {
		p, err := openResource(filepath.Join(dir, e.Name()))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if p == nil {
			continue
		}
		old, wanted := used[p.ID]
		if !wanted || old != nil && slices.Compare(p.Version[:], old.Version[:]) <= 0 {
			continue
		}
		used[p.ID] = p
	}
	return errors.Join(errs...)
}

// openResource reads the pack at path: a folder, which is zipped into the archive a client
// downloads, or a .mcpack file; nil for something that is no pack.
func openResource(path string) (*ResourcePack, error) {
	p := &ResourcePack{Path: path}
	if strings.EqualFold(filepath.Ext(path), archiveSuffix) {
		data, err := os.ReadFile(path) //nolint:gosec // the server's own pack folder
		if err != nil {
			return nil, fmt.Errorf("pack: %s: %w", path, err)
		}
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, fmt.Errorf("pack: %s: %w", path, err)
		}
		m, err := readManifest(z)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil, nil
			}
			return nil, fmt.Errorf("pack: %s: %w", path, err)
		}
		p.data = data
		p.setManifest(m)
	} else {
		m, err := readManifest(os.DirFS(path))
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil, nil
			}
			return nil, fmt.Errorf("pack: %s: %w", path, err)
		}
		data, err := zipFolder(path)
		if err != nil {
			return nil, fmt.Errorf("pack: %s: %w", path, err)
		}
		p.data = data
		p.setManifest(m)
	}
	p.sum = sha256.Sum256(p.data)
	return p, nil
}

// setManifest takes the pack's name, ID, version and subpacks from its manifest.
func (p *ResourcePack) setManifest(m manifest) {
	p.Name, p.ID, p.Version = m.Header.Name, m.Header.ID, m.Header.Version
	p.SubPacks = p.SubPacks[:0]
	for _, s := range m.SubPacks {
		if s.FolderName != "" {
			p.SubPacks = append(p.SubPacks, s.FolderName)
		}
	}
}

// zipFolder packs the files of a pack folder into one zip archive, with names relative to the
// folder and `/` separators, as a client expects to unzip it.
func zipFolder(dir string) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		hdr.Name = filepath.ToSlash(rel)
		hdr.Method = zip.Deflate
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		f, err := os.Open(path) //nolint:gosec // the server's own pack folder
		if err != nil {
			return err
		}
		_, err = io.Copy(w, f)
		return errors.Join(err, f.Close())
	})
	if err != nil {
		_ = zw.Close()
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
