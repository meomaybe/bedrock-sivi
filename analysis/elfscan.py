#!/usr/bin/env python3
"""
Lightweight static-analysis helper for stripped aarch64 ELF shared objects.

Uses .eh_frame_hdr as a function-start table (the binary has no .symtab), then
finds ADRP+ADD/LDR string references and BL/B callers with vectorised scans.

Usage:
  python elfscan.py func <hex_addr>
  python elfscan.py disasm <hex_addr> [--count N]
  python elfscan.py xref <hex_addr> [--window 4]
  python elfscan.py str "<substring>" [--min-len 4]
  python elfscan.py callers <hex_addr>
  python elfscan.py info
"""
import argparse
import bisect
import re
import struct
import sys

import numpy as np
from capstone import Cs, CS_ARCH_ARM64, CS_MODE_ARM
from elftools.elf.elffile import ELFFile

DEFAULT_SO = r"lib/arm64-v8a/libminecraftpe.so"
DEFAULT_STRINGS = r"analysis/strings.txt"


class Elves:
    def __init__(self, path):
        self.fh = open(path, "rb")
        self.elf = ELFFile(self.fh)

        text = self.elf.get_section_by_name(".text")
        self.text_addr = text["sh_addr"]
        self.text_size = text["sh_size"]
        self.words = np.frombuffer(text.data(), dtype="<u4")

        self.sections = []
        for sec in self.elf.iter_sections():
            self.sections.append((sec["sh_addr"], sec["sh_addr"] + sec["sh_size"], sec.name))

        eh = self.elf.get_section_by_name(".eh_frame_hdr")
        eh_addr = eh["sh_addr"]
        eh_data = eh.data()
        self.eh_count = struct.unpack_from("<i", eh_data, 8)[0]
        arr = np.frombuffer(eh_data, dtype="<i4", offset=12, count=2 * self.eh_count).reshape(-1, 2)
        self.func_starts = np.sort(eh_addr + arr[:, 0].astype(np.int64))
        self._load_strings()

        self.md = Cs(CS_ARCH_ARM64, CS_MODE_ARM)
        self.md.detail = True
        self.md.skipdata = True

    def _load_strings(self):
        # parse `strings -t x` output into (file offset, text). For the first
        # PT_LOAD vaddr == file offset, so offset doubles as a virtual address.
        self.strings = []
        try:
            with open(DEFAULT_STRINGS, "r", encoding="utf-8", errors="replace") as fh:
                for line in fh:
                    m = re.match(r"^\s*([0-9a-fA-F]+)\s+(.*)$", line.rstrip("\n"))
                    if m:
                        self.strings.append((int(m.group(1), 16), m.group(2)))
        except FileNotFoundError:
            pass

    def func_of(self, addr):
        i = int(np.searchsorted(self.func_starts, addr, side="right")) - 1
        if i < 0:
            return None
        start = int(self.func_starts[i])
        end = int(self.func_starts[i + 1]) if i + 1 < len(self.func_starts) else self.text_addr + self.text_size
        return start, end

    def sec_of(self, addr):
        for a, b, name in self.sections:
            if a <= addr < b:
                return name
        return None

    def string_at(self, addr):
        for a, s in self.strings:
            if a == addr:
                return s
        return None

    def near_string(self, addr, span=64):
        # file offset == vaddr in first LOAD for .rodata; scan raw bytes
        off = addr
        if not (0 <= off < 0x14000000):
            return None
        self.fh.seek(off)
        data = self.fh.read(span)
        end = data.find(b"\x00")
        if end > 0:
            try:
                return data[:end].decode("utf-8", errors="replace")
            except Exception:
                return None
        return None

    def find_adrp_refs(self, targets, window=6, include_ldr=True):
        """Return {target: [(ref_addr, adrp_idx, func_start, description)]}."""
        words = self.words
        idx = np.nonzero((words & 0x9F000000) == 0x90000000)[0]
        ins = words[idx].astype(np.int64)
        immlo = (ins >> 29) & 0x3
        immhi = (ins >> 5) & 0x7FFFF
        imm = (immhi << 2) | immlo
        imm = np.where(imm >= (1 << 20), imm - (1 << 21), imm)
        pc = self.text_addr + idx.astype(np.int64) * 4
        page = (pc & ~0xFFF) + (imm << 12)

        wanted_pages = {t & ~0xFFF for t in targets}
        wanted = set(targets)
        sel = np.array([int(p) in wanted_pages for p in page], dtype=bool)
        sel_idx = idx[sel]
        sel_page = page[sel]

        out = {t: [] for t in targets}
        for k in range(len(sel_idx)):
            i = int(sel_idx[k])
            base = int(sel_page[k])
            rd = int(words[i]) & 31
            for d in range(1, window + 1):
                j = i + d
                if j >= len(words):
                    break
                w = int(words[j])
                # ADD (immediate), 64-bit, no shift: 0x91000000
                if (w & 0xFF800000) == 0x91000000:
                    rn = (w >> 5) & 31
                    imm12 = (w >> 10) & 0xFFF
                    if rn == rd:
                        tgt = base + imm12
                        if tgt in wanted:
                            out[tgt].append((self.text_addr + j * 4, i, base, "ADRP+ADD"))
                # LDR (unsigned offset), 64-bit: 0xF9400000
                elif include_ldr and (w & 0xFFC00000) == 0xF9400000:
                    rn = (w >> 5) & 31
                    imm12 = (w >> 10) & 0xFFF
                    if rn == rd:
                        tgt = base + imm12 * 8
                        if tgt in wanted:
                            out[tgt].append((self.text_addr + j * 4, i, base, "ADRP+LDR"))
        return out

    def find_callers(self, func_addr, include_b=True):
        words = self.words
        mask = 0xFC000000
        op_bl = words & mask
        sel = np.nonzero((op_bl == 0x94000000) | ((op_bl == 0x14000000) if include_b else False))[0]
        w = words[sel].astype(np.int64)
        imm26 = w & 0x03FFFFFF
        imm = np.where(imm26 >= (1 << 25), imm26 - (1 << 26), imm26) << 2
        pc = self.text_addr + sel.astype(np.int64) * 4
        tgt = pc + imm
        hit = np.nonzero(tgt == func_addr)[0]
        res = []
        for h in hit:
            addr = int(pc[h])
            kind = "BL" if (int(words[sel[h]]) & 0xFC000000) == 0x94000000 else "B"
            res.append((addr, kind, self.func_of(addr)))
        return res

    def disasm_range(self, start, end, max_insn=400, annotate_strings=True):
        off = start - self.text_addr
        size = min(end - start, max_insn * 4)
        idx = off // 4
        code = self.words[idx: idx + size // 4].tobytes()
        lines = []
        # track adrp page per register for annotation
        regs = {}
        for ins in self.md.disasm(code, start):
            note = ""
            m = ins.mnemonic
            ops = ins.op_str
            if m == "adrp":
                try:
                    rd = ins.reg_name(ins.operands[0].reg)
                    imm = ins.operands[1].imm
                    regs[rd] = imm
                except Exception:
                    pass
            elif annotate_strings and m == "add":
                try:
                    if len(ins.operands) == 3 and ins.operands[2].type == 2:
                        rn = ins.reg_name(ins.operands[1].reg)
                        imm = ins.operands[2].imm
                        rd = ins.reg_name(ins.operands[0].reg)
                        if rn in regs:
                            tgt = regs[rn] + imm
                            s = self.string_at(tgt) or self.near_string(tgt)
                            if s:
                                note = '  ; -> 0x%x "%s"' % (tgt, s[:100].replace("\n", " "))
                            regs[rd] = tgt
                except Exception:
                    pass
            elif annotate_strings and m == "ldr":
                try:
                    ops_list = ins.operands
                    if len(ops_list) >= 2 and ops_list[1].type == 3:
                        rn = ins.reg_name(ops_list[1].mem.base)
                        disp = ops_list[1].mem.disp
                        if rn in regs:
                            tgt = regs[rn] + disp
                            s = self.string_at(tgt) or self.near_string(tgt)
                            if s:
                                note = '  ; -> 0x%x "%s"' % (tgt, s[:100].replace("\n", " "))
                except Exception:
                    pass
            lines.append("0x%x:\t%-8s %s%s" % (ins.address, m, ops, note))
        return lines


def parse_addr(s):
    return int(s, 16) if not s.startswith("0x") else int(s, 16)


def cmd_info(e, args):
    print("func_starts:", e.eh_count)
    print("text: 0x%x .. 0x%x (%d bytes, %d words)" % (e.text_addr, e.text_addr + e.text_size, e.text_size, len(e.words)))
    for a, b, n in e.sections:
        print("  %-20s 0x%09x - 0x%09x  (0x%x)" % (n, a, b, b - a))


def cmd_func(e, args):
    addr = parse_addr(args.addr)
    st, en = e.func_of(addr)
    print("0x%x is in function 0x%x .. 0x%x (size 0x%x)" % (addr, st, en, en - st))


def cmd_disasm(e, args):
    addr = parse_addr(args.addr)
    st, en = e.func_of(addr)
    if args.func:
        start, end = st, en
    else:
        start = addr
        end = min(en, addr + args.count * 4)
    print("; function 0x%x .. 0x%x (%d bytes)" % (st, en, en - st))
    for line in e.disasm_range(start, end, max_insn=args.count if not args.func else 100000):
        print(line)


def cmd_xref(e, args):
    tgt = parse_addr(args.addr)
    refs = e.find_adrp_refs([tgt], window=args.window)
    rows = refs.get(tgt, [])
    if not rows:
        print("no ADRP reference found for 0x%x" % tgt)
        return
    print("string:", e.string_at(tgt))
    seen = set()
    for ref, adrp_i, page, kind in rows:
        st, en = e.func_of(ref)
        key = (st, ref)
        if key in seen:
            continue
        seen.add(key)
        print("ref @ 0x%x (%s) in func 0x%x..0x%x size 0x%x" % (ref, kind, st, en, en - st))


def cmd_str(e, args):
    pat = args.pattern
    matches = [(a, s) for a, s in e.strings if pat in s]
    print("strings matching %r: %d" % (pat, len(matches)))
    for a, s in matches[: args.limit]:
        print("0x%09x  %s" % (a, s[:160]))
    if not args.no_xref:
        targets = [a for a, _ in matches[: args.limit]]
        refs = e.find_adrp_refs(targets, window=args.window)
        for a in targets:
            rows = refs.get(a, [])
            if rows:
                print("  xrefs for 0x%x %r:" % (a, e.string_at(a)[:90]))
                for ref, _, _, kind in rows:
                    st, en = e.func_of(ref)
                    print("    ref 0x%x (%s) in func 0x%x..0x%x (size 0x%x)" % (ref, kind, st, en, en - st))


def cmd_callers(e, args):
    addr = parse_addr(args.addr)
    rows = e.find_callers(addr, include_b=not args.no_b)
    print("callers of 0x%x: %d" % (addr, len(rows)))
    for ref, kind, fr in rows:
        if fr:
            print("  %s @ 0x%x in func 0x%x..0x%x" % (kind, ref, fr[0], fr[1]))


def main():
    try:
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
    except Exception:
        pass
    ap = argparse.ArgumentParser()
    ap.add_argument("--so", default=DEFAULT_SO)
    sub = ap.add_subparsers(dest="cmd", required=True)

    p = sub.add_parser("info"); p.set_defaults(fn=cmd_info)
    p = sub.add_parser("func"); p.add_argument("addr"); p.set_defaults(fn=cmd_func)
    p = sub.add_parser("disasm"); p.add_argument("addr"); p.add_argument("--count", type=int, default=80); p.add_argument("--func", action="store_true"); p.set_defaults(fn=cmd_disasm)
    p = sub.add_parser("xref"); p.add_argument("addr"); p.add_argument("--window", type=int, default=6); p.set_defaults(fn=cmd_xref)
    p = sub.add_parser("str"); p.add_argument("pattern"); p.add_argument("--limit", type=int, default=10); p.add_argument("--window", type=int, default=6); p.add_argument("--no-xref", action="store_true"); p.set_defaults(fn=cmd_str)
    p = sub.add_parser("callers"); p.add_argument("addr"); p.add_argument("--no-b", action="store_true"); p.set_defaults(fn=cmd_callers)

    args = ap.parse_args()
    e = Elves(args.so)
    args.fn(e, args)


if __name__ == "__main__":
    main()
