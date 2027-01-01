#!/usr/bin/env python3
"""Extract real arm64 libraries from the Android 11 arm64 system image zip.

Pipeline:
  1. Stream raw-deflate decompress zip entry `arm64-v8a/system.img` from either an
     assembled zip (`--zip`) or arbitrary stream pieces (`--pieces "path:start,..."`).
     Skips the 0x300000-byte GPT super header and writes the ext4 `/system`
     partition (789,696,512 bytes) to `system_full.img` in 1 MiB input chunks.
  2. Parse the ext4 image read-only (extents, depth>0 trees, htree/linear dirs)
     and list a directory (default /system/lib64), then extract requested files
     with SHA-256 + size reporting.

Examples:
  # full extraction using stream pieces (zip absolute offsets)
  python extract_system_libs.py ^
    --pieces "arm64-v8a-30_r02.zip:0,partD.bin:223355244,partD2.bin:242147692,partE.bin:335000000,partE2.bin:355471808,partF.bin:445000000,partF2.bin:460921152" ^
    --out-dir out_libs

  # or an assembled zip:
  python extract_system_libs.py --zip arm64_full.zip --out-dir out_dir

  # only validate piece coverage/contiguity (no decompression):
  python extract_system_libs.py --pieces "..." --check-pieces

  # inspect an existing ext4 image (full or partial) without decompressing:
  python extract_system_libs.py --no-decompress --img system_p.img --list-dir /system/lib64 --allow-partial
"""
import argparse
import hashlib
import os
import re
import struct
import sys
import time
import zlib

# ---- Known layout of arm64-v8a-30_r02.zip / arm64-v8a/system.img -------------
ZIP_DATA_START = 15175327          # raw deflate data start of entry arm64-v8a/system.img
ENTRY_PATH = "arm64-v8a/system.img"
ENTRY_SKIP = 0x300000              # GPT super header before the /system ext4 partition
PART_SIZE = 789696512              # /system partition extent size
ENTRY_TOTAL = ENTRY_SKIP + PART_SIZE  # 792,696,512 bytes of decompressed entry
MIN_COVERAGE_END = 460000000       # default minimum compressed coverage end (absolute zip offset)
DEFAULT_DIR = "/system/lib64"
DEFAULT_FILES = ["liblog.so", "libandroid.so", "libnativewindow.so", "libvulkan.so"]

FTYPE_NAMES = {0: "?", 1: "f", 2: "d", 3: "c", 4: "b", 5: "p", 6: "s", 7: "l"}
CHUNK = 1 << 20


def eprint(*a):
    print(*a, file=sys.stderr, flush=True)


# ---------------------------------------------------------------------------
# Stream pieces -> contiguous compressed segments
# ---------------------------------------------------------------------------
def _resolve_piece_path(p, base_dir):
    if os.path.isabs(p) and os.path.exists(p):
        return p
    cand = p if os.path.exists(p) else os.path.join(base_dir, p)
    if os.path.exists(cand):
        return cand
    raise SystemExit("ERROR: piece not found: %r (also tried %r)" % (p, cand))


def build_plan(specs, base_dir, data_start=ZIP_DATA_START, limit_compressed=None):
    """Parse pieces, merge overlaps, validate contiguity from data_start.

    Returns (segments, start, end):
      segments = [(path, file_offset, length), ...] covering [start, end) contiguously
    """
    raw = []
    for spec in specs:
        for part in spec.split(","):
            part = part.strip().strip('"')
            if not part:
                continue
            path, start = part, 0
            if ":" in part:
                head, tail = part.rsplit(":", 1)
                if tail.strip().isdigit():
                    path, start = head, int(tail)
            path = _resolve_piece_path(path.strip(), base_dir)
            size = os.path.getsize(path)
            if size == 0:
                eprint("WARN: ignoring empty piece %s (start %d)" % (path, start))
                continue
            raw.append((start, start + size, path))
    if not raw:
        raise SystemExit("ERROR: no non-empty pieces given")
    raw.sort()

    hard_end = data_start + limit_compressed if limit_compressed is not None else None
    segments = []  # (abs_start, abs_end, path, file_off)
    cursor = data_start
    last_end_of_all = max(e for _, e, _ in raw)
    for ps, pe, path in raw:
        if pe <= cursor:
            continue
        if ps > cursor:
            raise SystemExit(
                "ERROR: gap in piece coverage: have bytes up to zip offset %d, next piece starts at %d "
                "(missing %d bytes: [%d, %d))" % (cursor, ps, ps - cursor, cursor, ps))
        skip = cursor - ps  # overlap bytes already covered by previous piece
        take_start = cursor
        take_end = min(pe, hard_end) if hard_end is not None else pe
        if take_end <= take_start:
            break
        if skip > 0:
            # sanity: verify overlapping bytes agree (up to 64 KiB)
            nchk = min(skip, 65536, take_end - take_start)
            prev_path, prev_off = None, None
            # find where `cursor` lives in previous segments
            for a, b, pp, pf in reversed(segments):
                if a <= cursor - 1 < b:
                    prev_path = pp
                    prev_off = pf + (cursor - 1 - a)  # last covered byte
                    break
            if prev_path is not None:
                with open(prev_path, "rb") as f1:
                    f1.seek(prev_off - nchk + 1)
                    b1 = f1.read(nchk)
                with open(path, "rb") as f2:
                    f2.seek(skip - nchk)  # file offset inside the new piece at zip position `cursor`
                    b2 = f2.read(nchk)
                if b1 != b2:
                    raise SystemExit(
                        "ERROR: overlapping pieces disagree at zip offset %d..%d: %s vs %s"
                        % (cursor - nchk, cursor, prev_path, path))
        segments.append((take_start, take_end, path, skip))  # skip = cursor - ps = file offset inside piece
        cursor = take_end
        if cursor >= last_end_of_all or (hard_end is not None and cursor >= hard_end):
            break

    return segments, data_start, cursor


def print_plan(segments, start, end):
    print("Piece plan: contiguous zip bytes [%d, %d) = %d bytes" % (start, end, end - start))
    for a, b, path, off in segments:
        print("  zip [%d, %d) len=%d  <- %s @ file offset %d" % (a, b, b - a, path, off))


def iter_segments(segments):
    for a, b, path, foff in segments:
        with open(path, "rb") as f:
            f.seek(foff)
            remaining = b - a
            while remaining > 0:
                chunk = f.read(min(CHUNK, remaining))
                if not chunk:
                    raise SystemExit("ERROR: short read from piece %s at zip offset %d" % (path, a + (b - a - remaining)))
                remaining -= len(chunk)
                yield a + (b - a - remaining) - len(chunk), chunk


# ---------------------------------------------------------------------------
# Raw-deflate decompression -> system_full.img
# ---------------------------------------------------------------------------
def decompress_to_img(segments, img_path, skip=ENTRY_SKIP, part_size=PART_SIZE,
                      limit_partition=None, allow_partial=False, progress=True):
    target_part = part_size if limit_partition is None else min(part_size, limit_partition)
    entry_target = skip + target_part
    tmp = img_path + ".part"
    d = zlib.decompressobj(-15)
    pos = 0            # decompressed bytes produced from start of entry
    written = 0        # bytes written to partition image
    fed = 0            # compressed bytes fed to zlib
    last_chunk_zip_off = segments[0][0] if segments else ZIP_DATA_START
    t0 = time.time()
    next_report = 128 << 20
    eof = False
    try:
        with open(tmp, "wb") as out:
            for chunk_zip_off, chunk in iter_segments(segments):
                last_chunk_zip_off = chunk_zip_off + len(chunk)
                fed += len(chunk)
                try:
                    o = d.decompress(chunk)
                except zlib.error as e:
                    raise SystemExit("ERROR: deflate error after %d compressed bytes (zip offset ~%d): %s"
                                     % (fed, last_chunk_zip_off, e))
                if o:
                    s, e = pos, pos + len(o)
                    pos = e
                    if e > skip and s < entry_target:
                        lo = max(0, skip - s)
                        hi = min(len(o), entry_target - s)
                        if hi > lo:
                            out.write(o[lo:hi])
                            written += hi - lo
                if written >= next_report and progress:
                    el = time.time() - t0
                    print("  ... wrote %d / %d MiB (%.1f%%) compressed fed=%d MiB %.1fs"
                          % (written >> 20, target_part >> 20, 100.0 * written / target_part,
                             fed >> 20, el), flush=True)
                    next_report += 128 << 20
                if pos >= entry_target:
                    break
                if d.eof:
                    eof = True
                    break
        if not eof and pos < entry_target:
            try:
                tail = d.flush()
            except zlib.error:
                tail = b""
            if tail:
                s, e = pos, pos + len(tail)
                pos = e
                if e > skip and s < entry_target:
                    lo = max(0, skip - s)
                    hi = min(len(tail), entry_target - s)
                    if hi > lo:
                        with open(tmp, "ab") as out:
                            out.write(tail[lo:hi])
                        written += hi - lo
    except BaseException:
        try:
            os.remove(tmp)
        except OSError:
            pass
        raise

    complete = (written >= target_part)
    el = time.time() - t0
    print("Decompress: wrote %d / %d partition bytes (entry %d bytes) in %.1fs; compressed fed=%d bytes (last zip off %d)%s"
          % (written, target_part, pos, el, fed, last_chunk_zip_off,
             "" if complete else "  [INCOMPLETE: compressed pieces ended or deflate EOF]"), flush=True)
    if complete:
        os.replace(tmp, img_path)
        return img_path, True, written
    if not allow_partial:
        try:
            os.remove(tmp)
        except OSError:
            pass
        raise SystemExit(
            "ERROR: decompression incomplete (%d / %d partition bytes). Pieces do not reach far enough "
            "in the zip stream; pass --allow-partial to keep the partial image as *.partial" % (written, target_part))
    partial_path = img_path + ".partial"
    os.replace(tmp, partial_path)
    print("WARN: partial image kept at %s" % partial_path)
    return partial_path, False, written


def check_ext4_magic(path):
    try:
        with open(path, "rb") as f:
            f.seek(1024 + 0x38)
            return f.read(2) == b"\x53\xef"
    except OSError:
        return False


# ---------------------------------------------------------------------------
# ext4 read-only reader
# ---------------------------------------------------------------------------
class Ext4Error(Exception):
    pass


class Ext4:
    def __init__(self, path):
        self.path = path
        self.f = open(path, "rb")
        self.img_size = os.path.getsize(path)
        sb = self.read_at(1024, 1024, exact=True)
        if sb[0x38:0x3A] != b"\x53\xef":
            raise Ext4Error("not an ext4 image (bad superblock magic %s in %s)" % (sb[0x38:0x3A].hex(), path))
        self.bs = 1024 << struct.unpack_from("<I", sb, 0x18)[0]
        self.inodes_count = struct.unpack_from("<I", sb, 0x0)[0]
        self.blocks_count = struct.unpack_from("<I", sb, 0x4)[0]
        self.first_data_block = struct.unpack_from("<I", sb, 0x14)[0]
        incompat = struct.unpack_from("<I", sb, 0x60)[0]
        self.features_incompat = incompat
        self.features_ro = struct.unpack_from("<I", sb, 0x64)[0]
        if incompat & 0x80:  # 64BIT
            self.blocks_count |= struct.unpack_from("<I", sb, 0x150)[0] << 32
            self.desc_size = struct.unpack_from("<H", sb, 0xFE)[0] or 64
        else:
            self.desc_size = 32
        self.blocks_per_group = struct.unpack_from("<I", sb, 0x20)[0]
        self.inodes_per_group = struct.unpack_from("<I", sb, 0x28)[0]
        self.inode_size = struct.unpack_from("<H", sb, 0x58)[0]
        if self.inode_size < 128:
            self.inode_size = 128
        self.volname = sb[0x78:0x88].split(b"\0")[0]
        self.fs_bytes = self.blocks_count * self.bs

    def close(self):
        try:
            self.f.close()
        except Exception:
            pass

    def read_at(self, off, n, exact=False):
        if off < 0 or off + n > self.img_size:
            if exact:
                raise Ext4Error("read [%d, %d) is beyond available image size %d (partial image)"
                                % (off, off + n, self.img_size))
            return b"\0" * n
        self.f.seek(off)
        d = self.f.read(n)
        if len(d) < n:
            if exact:
                raise Ext4Error("short read at %d" % off)
            d += b"\0" * (n - len(d))
        return d

    def gdt_entry(self, group):
        gdt_off = (self.first_data_block + 1) * self.bs + group * self.desc_size
        d = self.read_at(gdt_off, self.desc_size, exact=True)
        inode_table = struct.unpack_from("<I", d, 8)[0]
        if self.desc_size >= 64:
            inode_table |= struct.unpack_from("<I", d, 0x28)[0] << 32
        return inode_table

    def inode_offset(self, ino):
        if ino < 1 or ino > self.inodes_count:
            raise Ext4Error("inode %d out of range (1..%d)" % (ino, self.inodes_count))
        group = (ino - 1) // self.inodes_per_group
        idx = (ino - 1) % self.inodes_per_group
        itable = self.gdt_entry(group)
        return itable * self.bs + idx * self.inode_size

    def read_inode(self, ino):
        off = self.inode_offset(ino)
        d = self.read_at(off, self.inode_size, exact=True)
        mode = struct.unpack_from("<H", d, 0)[0]
        size = struct.unpack_from("<I", d, 4)[0]
        flags = struct.unpack_from("<I", d, 0x20)[0]
        if (mode & 0xF000) in (0x8000, 0x4000):  # regular file or directory: use i_size_high
            size |= struct.unpack_from("<I", d, 0x6C)[0] << 32
        return {"ino": ino, "mode": mode, "size": size, "flags": flags,
                "block_raw": d[0x28:0x28 + 60], "inode_off": off}

    def extent_runs(self, raw, depth_guard=0):
        """Return [(logical, phys, length, unwritten)] from an extent tree node."""
        if depth_guard > 8:
            raise Ext4Error("extent tree too deep")
        magic, entries, maxe, depth, gen = struct.unpack_from("<HHHHI", raw, 0)
        if magic != 0xF30A:
            raise Ext4Error("bad extent header magic 0x%x" % magic)
        if 12 + entries * 12 > len(raw):
            raise Ext4Error("extent entries exceed node size")
        out = []
        for i in range(entries):
            off = 12 + i * 12
            if depth == 0:
                ee_block, ee_len, ee_start_hi, ee_start_lo = struct.unpack_from("<IHHI", raw, off)
                unwritten = ee_len > 32768
                if unwritten:
                    ee_len -= 32768
                if ee_len == 0:
                    continue
                out.append((ee_block, (ee_start_hi << 32) | ee_start_lo, ee_len, unwritten))
            else:
                ei_block, ei_leaf_lo, ei_leaf_hi, _ = struct.unpack_from("<IIHH", raw, off)
                leaf_blk = (ei_leaf_hi << 32) | ei_leaf_lo
                leaf = self.read_at(leaf_blk * self.bs, self.bs, exact=True)
                out.extend(self.extent_runs(leaf, depth_guard + 1))
        out.sort(key=lambda r: r[0])
        return out

    def file_runs(self, ino):
        ind = self.read_inode(ino)
        if ind["flags"] & 0x80000:  # EXT4_EXTENTS_FL
            return ind, self.extent_runs(ind["block_raw"])
        # legacy direct-block fallback (no extents)
        runs = []
        for i in range(12):
            b = struct.unpack_from("<I", ind["block_raw"], i * 4)[0]
            if b:
                runs.append((i, b, 1, False))
        if ind["size"] > 12 * self.bs:
            raise Ext4Error("inode %d has no extents and needs indirect blocks (unsupported)" % ino)
        return ind, runs

    def _write_zeros(self, out, n):
        z = b"\0" * min(n, CHUNK)
        while n > 0:
            k = min(n, len(z))
            out.write(z[:k])
            n -= k

    def read_file(self, ino, out_stream=None, max_bytes=None):
        """Read a file. Returns (data_or_None, missing_bytes).
        If out_stream is given, data is streamed to it (never held in RAM)."""
        ind, runs = self.file_runs(ino)
        size = ind["size"]
        if max_bytes is not None:
            size = min(size, max_bytes)
        missing = 0
        if out_stream is None:
            buf = bytearray(size)
            for logical, phys, length, unwritten in runs:
                start = logical * self.bs
                if start >= size:
                    continue
                n = min(size, start + length * self.bs) - start
                if n <= 0:
                    continue
                if unwritten:
                    continue  # already zeros
                foff = phys * self.bs
                avail = max(0, min(n, self.img_size - foff))
                if avail < n:
                    missing += n - avail
                if avail > 0:
                    buf[start:start + avail] = self.read_at(foff, avail)
            return bytes(buf), missing

        cursor = 0
        for logical, phys, length, unwritten in runs:
            if cursor >= size:
                break
            start = logical * self.bs
            if start > cursor:
                gap = min(start, size) - cursor
                self._write_zeros(out_stream, gap)  # sparse hole
                cursor += gap
            if start + length * self.bs <= cursor:
                continue
            n = min(size, start + length * self.bs) - start
            if n <= 0:
                continue
            # offset inside this run where writing starts (usually 0)
            skip_in_run = max(0, cursor - start)
            n -= skip_in_run
            if n <= 0:
                continue
            if unwritten:
                self._write_zeros(out_stream, n)
                cursor += n
                continue
            foff = phys * self.bs + skip_in_run
            avail = max(0, min(n, self.img_size - foff))
            if avail < n:
                missing += n - avail
            done = 0
            while done < avail:
                k = min(CHUNK, avail - done)
                out_stream.write(self.read_at(foff + done, k, exact=True))
                done += k
            if avail < n:
                self._write_zeros(out_stream, n - avail)
            cursor += n
        if cursor < size:
            self._write_zeros(out_stream, size - cursor)
        return None, missing

    def readlink(self, ino):
        ind = self.read_inode(ino)
        if (ind["mode"] & 0xF000) != 0xA000:
            raise Ext4Error("inode %d is not a symlink" % ino)
        if ind["size"] <= 60 and not (ind["flags"] & 0x80000):
            return ind["block_raw"][:ind["size"]].decode("utf-8", "replace")
        data, _ = self.read_file(ino, max_bytes=4096)
        return data.split(b"\0", 1)[0].decode("utf-8", "replace")

    def _map_block(self, runs, lblk):
        for logical, phys, length, unwritten in runs:
            if logical <= lblk < logical + length:
                return phys + (lblk - logical), unwritten
        return None, False

    def list_dir(self, ino, strict=False):
        """Return (inode, entries{name:(ino, ftype)}, info{blocks_total, blocks_missing, blocks_unavailable_bytes})."""
        ind, runs = self.file_runs(ino)
        if (ind["mode"] & 0xF000) != 0x4000:
            raise Ext4Error("inode %d is not a directory (mode %o)" % (ino, ind["mode"]))
        nblocks = (ind["size"] + self.bs - 1) // self.bs
        entries = {}
        missing_blocks = []
        zero_blocks = 0
        for lblk in range(nblocks):
            phys, unwritten = self._map_block(runs, lblk)
            if phys is None:
                missing_blocks.append(("hole", lblk, None))
                continue
            foff = phys * self.bs
            if unwritten or foff + self.bs > self.img_size:
                missing_blocks.append(("beyond", lblk, foff))
                continue
            blk = self.read_at(foff, self.bs, exact=True)
            if not any(blk):
                zero_blocks += 1
                continue
            off = 0
            while off + 8 <= len(blk):
                e_ino, rec_len, name_len, ftype = struct.unpack_from("<IHBB", blk, off)
                if rec_len < 8 or rec_len % 4 != 0 or off + rec_len > len(blk):
                    break
                if e_ino != 0 and name_len > 0 and 8 + name_len <= rec_len:
                    name = blk[off + 8:off + 8 + name_len]
                    try:
                        entries[name.decode("utf-8", "replace")] = (e_ino, ftype)
                    except Exception:
                        pass
                off += rec_len
        info = {"blocks_total": nblocks, "blocks_missing": len(missing_blocks),
                "zero_blocks": zero_blocks, "zero_padded": (zero_blocks == nblocks and not entries and not missing_blocks),
                "missing_detail": missing_blocks, "runs": runs}
        if strict and (missing_blocks or info["zero_padded"]):
            raise Ext4Error("directory inode %d has %d/%d blocks beyond image%s (needs full image)"
                            % (ino, len(missing_blocks), nblocks,
                               " and all blocks are zero-padded" if info["zero_padded"] else ""))
        return ind, entries, info

    def lookup(self, path):
        """Returns (ino, ftype, missing_blocks_seen). ino is None if not found."""
        ino = 2
        missing_seen = 0
        parts = [p for p in path.split("/") if p and p != "."]
        for part in parts:
            _, ents, info = self.list_dir(ino)
            missing_seen += info["blocks_missing"]
            if part not in ents:
                return None, None, missing_seen
            ino, ftype = ents[part]
        return ino, ftype, missing_seen

    def stat_path(self, path, resolve=False):
        ino, ftype, missing = self.lookup(path)
        if ino is None:
            return None
        ind = self.read_inode(ino)
        ind["ftype"] = ftype
        if resolve and ftype == 7:
            target = self.readlink(ino)
            base = path.rsplit("/", 1)[0] if "/" in path else ""
            full = target if target.startswith("/") else (base + "/" + target)
            norm = os.path.normpath(full).replace("\\", "/")
            r = self.stat_path(norm, resolve=True)
            if r is not None:
                r["symlink_target"] = target
                r["resolved_path"] = norm
            return r
        return ind


# ---------------------------------------------------------------------------
# Reporting helpers
# ---------------------------------------------------------------------------
def describe_runs(e, runs):
    for logical, phys, length, unwritten in runs:
        print("    run logical=%d phys=%d len=%d bytes=[%d, %d)%s"
              % (logical, phys, length, phys * e.bs, (phys + length) * e.bs,
                 " UNWRITTEN" if unwritten else ""))


def list_and_report(e, path, strict=False):
    ino, ftype, missing = e.lookup(path)
    if ino is None:
        if missing:
            eprint("ERROR: %s not found, but parent directory listing was incomplete (%d blocks beyond image size %d)"
                   % (path, missing, e.img_size))
        else:
            eprint("ERROR: path not found: %s" % path)
        return None, None, None
    ind, ents, info = e.list_dir(ino)
    print("Directory %s: ino=%d size=%d blocks=%d runs=%d blocks_available=%d blocks_missing=%d zero_blocks=%d"
          % (path, ino, ind["size"], info["blocks_total"], len(info["runs"]),
             info["blocks_total"] - info["blocks_missing"], info["blocks_missing"], info["zero_blocks"]))
    if info["zero_padded"]:
        eprint("WARN: all %d directory data blocks are ZERO at their physical locations -> image is "
               "zero-padded/partial there (directory content not present)" % info["blocks_total"])
    describe_runs(e, info["runs"])
    for name, (ei, ft) in sorted(ents.items()):
        if name in (".", ".."):
            continue
        print("  %s %8d %s" % (FTYPE_NAMES.get(ft, "?"), ei, name))
    print("Entries: %d (%d blocks missing)" % (len([n for n in ents if n not in (".", "..")]), info["blocks_missing"]))
    return ind, ents, info


def extract_one(e, dir_path, name, out_dir, allow_partial=False, resolve_symlink=True):
    """Extract one directory entry. Returns (ok, record dict)."""
    rec = {"name": name, "ok": False}
    # Resolve directly (fresh lookup of dir, then entry)
    dino, dftype, dmiss = e.lookup(dir_path)
    if dino is None:
        rec["error"] = "directory not found: %s" % dir_path
        return False, rec
    _, ents, info = e.list_dir(dino)
    if name not in ents:
        if info["blocks_missing"]:
            rec["error"] = ("entry not found in available part of %s; directory has %d/%d blocks beyond image "
                            "(partial image, full image required)" % (dir_path, info["blocks_missing"], info["blocks_total"]))
        elif info["zero_padded"]:
            rec["error"] = ("entry not found: %s directory blocks are all zero (zero-padded partial image; "
                            "full image required)" % dir_path)
        else:
            rec["error"] = "entry %s not present in %s" % (name, dir_path)
        return False, rec
    ino, ftype = ents[name]
    path = dir_path.rstrip("/") + "/" + name
    if ftype == 7 and resolve_symlink:
        try:
            target = e.readlink(ino)
            base = dir_path.rstrip("/")
            full = target if target.startswith("/") else base + "/" + target
            norm = os.path.normpath(full).replace("\\", "/")
            r = e.stat_path(norm, resolve=True)
            if r is None:
                rec["error"] = "dangling symlink %s -> %s" % (path, target)
                return False, rec
            rec["symlink"] = "%s -> %s" % (path, target)
            ino, ftype, path = r["ino"], r["ftype"], norm
        except Ext4Error as ex:
            rec["error"] = "symlink resolve failed for %s: %s" % (path, ex)
            return False, rec
    ind, runs = e.file_runs(ino)
    if (ind["mode"] & 0xF000) != 0x8000:
        rec["error"] = "%s is not a regular file (ino=%d mode=%o ftype=%s)" % (path, ino, ind["mode"], ftype)
        return False, rec
    size = ind["size"]
    # availability check
    missing = 0
    for logical, phys, length, unwritten in runs:
        start = logical * e.bs
        if start >= size:
            continue
        n = min(size, start + length * e.bs) - start
        if n <= 0 or unwritten:
            continue
        foff = phys * e.bs
        avail = max(0, min(n, e.img_size - foff))
        missing += n - avail
    rec.update({"path": path, "ino": ino, "size": size,
                "mode": oct(ind["mode"]), "ftype": ftype})
    if missing:
        # report required fs offsets
        max_end = max(((p + l) * e.bs for _, p, l, u in runs if not u), default=0)
        rec["error"] = ("file data beyond available image: %d/%d bytes missing (image size %d, file blocks need up to fs offset %d); full image required"
                        % (missing, size, e.img_size, max_end))
        return False, rec
    if size == 0:
        rec["error"] = "file is empty"
        return False, rec
    out_path = os.path.join(out_dir, os.path.basename(path))
    tmp = out_path + ".tmp"
    h = hashlib.sha256()
    written = 0
    with open(tmp, "wb") as w:
        # stream + hash via wrapper
        class HashingWriter:
            def write(self, b):
                nonlocal written
                h.update(b)
                written += len(b)
                return w.write(b)
        _, miss2 = e.read_file(ino, out_stream=HashingWriter())
    if miss2:
        os.remove(tmp)
        rec["error"] = "I/O shortfall: %d bytes missing while reading" % miss2
        return False, rec
    os.replace(tmp, out_path)
    rec.update({"ok": True, "out": out_path, "written": written, "sha256": h.hexdigest()})
    return True, rec


# ---------------------------------------------------------------------------
# main
# ---------------------------------------------------------------------------
def main(argv=None):
    ap = argparse.ArgumentParser(
        description="Extract arm64 libs from Android 11 arm64 system image zip pieces (ext4 /system).",
        formatter_class=argparse.RawDescriptionHelpFormatter,
        epilog=__doc__)
    src = ap.add_argument_group("zip stream source (omit with --no-decompress/--reuse-img)")
    src.add_argument("--zip", help="assembled zip path (treated as one piece at offset 0)")
    src.add_argument("--pieces", action="append", default=[],
                     help='comma-separated pieces "path:start_zip_offset,..." (repeatable; start defaults to 0)')
    src.add_argument("--check-pieces", action="store_true", help="only validate piece coverage/contiguity and exit")
    src.add_argument("--limit-compressed", type=int, default=None,
                     help="only use first N compressed bytes starting at zip offset 15,175,327 (partial test)")
    src.add_argument("--min-coverage-end", type=int, default=MIN_COVERAGE_END,
                     help="minimum required compressed coverage end as absolute zip offset when decompressing (default %d)" % MIN_COVERAGE_END)
    src.add_argument("--limit-partition", type=int, default=None,
                     help="only decompress first N bytes of the /system partition (partial test)")
    src.add_argument("--allow-partial", action="store_true",
                     help="keep partial outputs (*.partial) and report unavailable files instead of failing")
    src.add_argument("--no-decompress", action="store_true", help="use --img as-is (no zip needed)")
    src.add_argument("--reuse-img", action="store_true", help="reuse complete --img if it already exists")
    ap.add_argument("--img", default=None, help="ext4 /system image path (default: <out-dir>/system_full.img)")
    ap.add_argument("--out-dir", default=None, help="output directory for image and extracted .so files (default: script dir)")
    ap.add_argument("--list-dir", default=DEFAULT_DIR, help="directory to list in the image (default %s)" % DEFAULT_DIR)
    ap.add_argument("--extract", default=",".join(DEFAULT_FILES),
                    help="comma-separated file names in --list-dir to extract (default: %s)" % ",".join(DEFAULT_FILES))
    ap.add_argument("--list-only", action="store_true", help="list directory but do not extract files")
    ap.add_argument("--strict-dir", action="store_true", help="fail if --list-dir has any blocks beyond image")
    args = ap.parse_args(argv)

    base_dir = os.path.dirname(os.path.abspath(__file__))
    out_dir = os.path.abspath(args.out_dir) if args.out_dir else base_dir
    os.makedirs(out_dir, exist_ok=True)
    img_path = os.path.abspath(args.img) if args.img else os.path.join(out_dir, "system_full.img")
    need_part = PART_SIZE if args.limit_partition is None else min(PART_SIZE, args.limit_partition)

    specs = list(args.pieces)
    if args.zip:
        specs.insert(0, args.zip)

    # ---- piece plan ----
    segments = None
    if specs:
        plan_limit = args.limit_compressed
        segments, pstart, pend = build_plan(specs, base_dir, ZIP_DATA_START, plan_limit)
        print_plan(segments, pstart, pend)
        if args.check_pieces:
            needed_end = (ZIP_DATA_START + plan_limit) if plan_limit is not None else args.min_coverage_end
            if pend < needed_end:
                print("CHECK FAILED: coverage ends at %d < required %d (short by %d bytes)"
                      % (pend, needed_end, needed_end - pend))
                return 3
            print("CHECK OK: contiguous coverage [%d, %d), %d bytes (need >= %d)"
                  % (pstart, pend, pend - pstart, needed_end))
            return 0
        if plan_limit is None and args.limit_partition is None and pend < args.min_coverage_end and not args.no_decompress:
            raise SystemExit(
                "ERROR: piece coverage ends at zip offset %d, below required minimum %d. "
                "Need more pieces, or lower --min-coverage-end / use --limit-compressed for a partial run."
                % (pend, args.min_coverage_end))
    elif args.check_pieces:
        raise SystemExit("ERROR: --check-pieces requires --pieces or --zip")
    elif not args.no_decompress:
        if not (args.reuse_img and os.path.exists(img_path) and os.path.getsize(img_path) >= need_part and check_ext4_magic(img_path)):
            raise SystemExit("ERROR: no zip source given (use --pieces or --zip, or --no-decompress/--reuse-img with --img)")

    # ---- decompress ----
    img_complete = check_ext4_magic(img_path) and os.path.getsize(img_path) >= PART_SIZE if os.path.exists(img_path) else False
    effective_img = img_path
    if not args.no_decompress:
        reuse = (args.reuse_img and os.path.exists(img_path)
                 and os.path.getsize(img_path) >= need_part and check_ext4_magic(img_path))
        if reuse:
            print("Reusing existing image %s (%d bytes)" % (img_path, os.path.getsize(img_path)))
        else:
            effective_img, complete, written = decompress_to_img(
                segments, img_path, ENTRY_SKIP, PART_SIZE,
                limit_partition=args.limit_partition, allow_partial=args.allow_partial)
            if not check_ext4_magic(effective_img):
                raise SystemExit("ERROR: decompressed %s does not contain an ext4 superblock at offset 1024" % effective_img)
    elif not os.path.exists(img_path):
        raise SystemExit("ERROR: --no-decompress image not found: %s" % img_path)

    # ---- ext4 ----
    try:
        e = Ext4(effective_img)
    except Ext4Error as ex:
        raise SystemExit("ERROR: %s" % ex)
    print("ext4 image: %s (%d bytes; fs blocks=%d bs=%d fs_bytes=%d inodes=%d inode_size=%d desc_size=%d)"
          % (effective_img, e.img_size, e.blocks_count, e.bs, e.fs_bytes, e.inodes_count,
             e.inode_size, e.desc_size))

    rc = 0
    list_dir = args.list_dir
    _, ents, info = list_and_report(e, list_dir, strict=args.strict_dir)
    if info is None or (info["blocks_missing"] and args.strict_dir):
        if info is not None:
            eprint("ERROR: directory %s is incomplete (%d/%d blocks beyond image)" %
                   (list_dir, info["blocks_missing"], info["blocks_total"]))
        rc = 2
    elif info["blocks_missing"]:
        eprint("WARN: directory %s is INCOMPLETE: %d/%d data blocks lie beyond image EOF (%d bytes) "
               "-> listing only covers available blocks" %
               (list_dir, info["blocks_missing"], info["blocks_total"], e.img_size))
        if args.strict_dir:
            rc = 2
    elif info["zero_padded"]:
        eprint("WARN: directory %s data blocks are all zero at their physical locations "
               "(zero-padded partial image) -> directory cannot be listed from this image" % list_dir)
        if args.strict_dir:
            rc = 2

    results = []
    if not args.list_only and list_dir in ("/" + list_dir.strip("/"), list_dir.strip("/")) and (ents is not None or args.allow_partial):
        names = [n.strip() for n in args.extract.split(",") if n.strip()]
        for name in names:
            if "/" in name:
                eprint("ERROR: --extract takes bare names inside --list-dir, got %r" % name)
                results.append({"name": name, "ok": False, "error": "contains '/'"})
                rc = 2
                continue
            ok, rec = extract_one(e, list_dir, name, out_dir, allow_partial=args.allow_partial)
            results.append(rec)
            if ok:
                print("EXTRACTED %s: size=%d sha256=%s ino=%d out=%s%s" % (
                    name, rec["written"], rec["sha256"], rec["ino"], rec["out"],
                    (" (%s)" % rec["symlink"]) if rec.get("symlink") else ""))
            else:
                eprint("UNAVAILABLE %s: %s" % (name, rec.get("error")))
                rc = 2

    # also emit compact machine-readable summary
    for r in results:
        if r.get("ok"):
            print("RESULT OK name=%s size=%d sha256=%s ino=%d out=%s" % (
                r["name"], r["written"], r["sha256"], r["ino"], r["out"]))
        else:
            print("RESULT FAIL name=%s error=%s" % (r["name"], r.get("error", "?")))
    e.close()
    return rc


if __name__ == "__main__":
    sys.exit(main())
