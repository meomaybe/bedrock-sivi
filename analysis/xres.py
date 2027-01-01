#!/usr/bin/env python3
"""Resolver for ELF AArch64 thunks/PLT and annotated disassembly.

Usage:
  python analysis/xres.py sym <addr> [<addr>...]        resolve addr -> symbol/PLT target
  python analysis/xres.py disasm <hexaddr> [--count N]  annotated disassembly (follows PLT)
  python analysis/xres.py func <hexaddr>                annotated disassembly of FDE function
"""
import sys, struct, re, bisect
from elftools.elf.elffile import ELFFile
from capstone import *

SO = r"lib/arm64-v8a/libminecraftpe.so"


class X:
    def __init__(self, path=SO):
        self.f = open(path, "rb")
        self.e = ELFFile(self.f)
        self.secs = []
        for s in self.e.iter_sections():
            if s["sh_addr"] and s["sh_size"]:
                self.secs.append((s.name, s["sh_addr"], s["sh_addr"] + s["sh_size"], s["sh_offset"]))
        self.secs.sort(key=lambda x: x[1])
        self.lo = [s[1] for s in self.secs]
        # dynsym
        ds = self.e.get_section_by_name(".dynsym")
        self.dynsym = [ds.get_symbol(i) for i in range(ds.num_symbols())]
        # relocations: offset -> list of (symname, addend, type)
        self.reloc = {}
        for rn in (".rela.dyn", ".rela.plt"):
            rs = self.e.get_section_by_name(rn)
            if not rs:
                continue
            data = rs.data()
            for i in range(0, len(data), 24):
                off, info, add = struct.unpack_from("<QQq", data, i)
                symi = info >> 32
                typ = info & 0xffffffff
                nm = self.dynsym[symi].name if symi and symi < len(self.dynsym) else ""
                self.reloc.setdefault(off, []).append((nm, add, typ))
        self.md = Cs(CS_ARCH_ARM64, CS_MODE_ARM)
        self.md.detail = True
        self.md.skipdata = True
        # eh_frame_hdr FDE table
        self.fdes = self._load_fdes()

    # ---------- memory ----------
    def sec_of(self, a):
        i = bisect.bisect_right(self.lo, a) - 1
        if i >= 0 and self.secs[i][1] <= a < self.secs[i][2]:
            return self.secs[i]
        return None

    def read(self, a, n):
        s = self.sec_of(a)
        if not s:
            return b""
        name, lo, hi, off = s
        self.f.seek(off + (a - lo))
        return self.f.read(min(n, hi - a))

    def cstr(self, a, maxn=200):
        b = self.read(a, maxn)
        z = b.find(b"\0")
        if z >= 0:
            b = b[:z]
        try:
            return b.decode("utf-8")
        except Exception:
            return b.decode("latin1")

    def secname(self, a):
        s = self.sec_of(a)
        return s[0] if s else "?"

    # ---------- FDE ----------
    def _load_fdes(self):
        sec = self.e.get_section_by_name(".eh_frame_hdr")
        data = sec.data()
        base = sec["sh_addr"]
        ver, eh_ptr_enc, fde_cnt_enc, tbl_enc = data[0], data[1], data[2], data[3]
        cnt = struct.unpack_from("<i", data, 4)[0]
        cnt = min(cnt, (len(data) - 8) // 8)
        # table datarel sdata4
        entries = []
        o = 8
        for i in range(cnt):
            loc_rel, fde_rel = struct.unpack_from("<ii", data, o)
            o += 8
            entries.append((base + loc_rel, base + fde_rel))
        entries.sort()
        return entries

    def func_of(self, a):
        locs = [x[0] for x in self.fdes]
        i = bisect.bisect_right(locs, a) - 1
        if i < 0:
            return None
        st = self.fdes[i][0]
        en = self.fdes[i + 1][0] if i + 1 < len(self.fdes) else st
        if st <= a < en:
            return st, en
        return None

    # ---------- PLT / thunk ----------
    def resolve_plt(self, a):
        """If a is PLT-like stub (adrp x16; ldr x17,[x16,#x]; ...), return (slot, sym, addend)."""
        b = self.read(a, 16)
        if len(b) < 12:
            return None
        ins = list(self.md.disasm(b, a))
        if len(ins) >= 2 and ins[0].mnemonic == "adrp" and ins[1].mnemonic == "ldr" and "[x16" in ins[1].op_str:
            m = re.search(r"#0x([0-9a-f]+)", ins[0].op_str)
            m2 = re.search(r"#0x([0-9a-f]+)", ins[1].op_str)
            if m and m2:
                page = int(m.group(1), 16)
                slot = page + int(m2.group(1), 16)
                rl = self.reloc.get(slot)
                if rl:
                    return slot, rl[0][0], rl[0][1]
        return None

    def resolve_b_thunk(self, a, depth=0):
        """Follow unconditional B thunks (random thunk tables) until PLT/import or real code."""
        seen = set()
        while depth < 6 and a not in seen:
            seen.add(a)
            if self.resolve_plt(a):
                return self.resolve_plt(a)
            b = self.read(a, 4)
            if len(b) < 4:
                return None
            ins = list(self.md.disasm(b, a))
            if not ins:
                return None
            ins = ins[0]
            if ins.mnemonic == "b" and ins.op_str.startswith("#0x"):
                tgt = int(ins.op_str[3:], 16)
                if self.sec_of(tgt) and self.resolve_plt(tgt):
                    return self.resolve_plt(tgt)
                a = tgt
                depth += 1
                continue
            return None
        return None

    def import_name(self, a):
        r = self.resolve_plt(a) or self.resolve_b_thunk(a)
        if r:
            slot, sym, add = r
            if sym:
                return sym
            rl = self.reloc.get(slot)
            if rl and rl[0][1]:
                return "reloc@0x%x->0x%x" % (slot, rl[0][1])
        return None


def annotate(x, st, en, max_count=None, show_all=True, out=sys.stdout):
    insns = []
    code = x.read(st, en - st)
    for ins in x.md.disasm(code, st):
        insns.append(ins)
        if max_count and len(insns) >= max_count:
            break
    for i, ins in enumerate(insns):
        line = "0x%x:\t%-8s %s" % (ins.address, ins.mnemonic, ins.op_str)
        note = ""
        if ins.mnemonic == "adrp" and i + 1 < len(insns):
            nxt = insns[i + 1]
            m = re.search(r"#0x([0-9a-f]+)", ins.op_str)
            if m and nxt.mnemonic in ("add", "ldr", "ldrb", "ldrh", "ldrsw", "str", "ldp", "stp"):
                m2 = re.search(r"#0x([0-9a-f]+)", nxt.op_str)
                ea = int(m.group(1), 16) + (int(m2.group(1), 16) if m2 else 0)
                tgt = x.sec_of(ea)
                if tgt:
                    if tgt[0] == ".rodata" or tgt[0] == ".data.rel.ro" or tgt[0] == ".data":
                        s = x.cstr(ea, 140)
                        if s and sum(1 for c in s if 32 <= ord(c) < 127) >= max(2, len(s) * 0.7):
                            note = "   ; 0x%x -> %r" % (ea, s)
                        elif tgt[0] == ".data.rel.ro":
                            note = "   ; 0x%x [data.rel.ro]" % ea
        if ins.mnemonic in ("bl", "b") and ins.op_str.startswith("#0x"):
            tgt = int(ins.op_str[3:], 16)
            imp = x.import_name(tgt)
            if imp:
                note = "   ; IMPORT %s" % imp
            elif ins.mnemonic == "bl":
                fo = x.func_of(tgt)
                note = "   ; FUNC 0x%x%s" % (tgt, (" size 0x%x" % (fo[1] - fo[0])) if fo and fo[0] == tgt else "")
        if show_all or note:
            out.write(line + note + "\n")
    return insns


def main():
    try:
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
    except Exception:
        pass
    x = X()
    cmd = sys.argv[1]
    if cmd == "sym":
        for a in sys.argv[2:]:
            addr = int(a, 16)
            plt = x.resolve_plt(addr) or x.resolve_b_thunk(addr)
            print("0x%x [%s] plt=%s func=%s" % (addr, x.secname(addr), plt, x.func_of(addr)))
    elif cmd == "disasm":
        addr = int(sys.argv[2], 16)
        n = 64
        if "--count" in sys.argv:
            n = int(sys.argv[sys.argv.index("--count") + 1])
        annotate(x, addr, addr + n * 4, max_count=n)
    elif cmd == "func":
        addr = int(sys.argv[2], 16)
        fo = x.func_of(addr)
        if not fo:
            print("no function for 0x%x" % addr)
            return
        print("; function 0x%x .. 0x%x (size 0x%x)" % (fo[0], fo[1], fo[1] - fo[0]))
        annotate(x, fo[0], fo[1])
    elif cmd == "raw":
        addr = int(sys.argv[2], 16)
        n = int(sys.argv[3]) if len(sys.argv) > 3 else 32
        annotate(x, addr, addr + n, max_count=n)


if __name__ == "__main__":
    main()
