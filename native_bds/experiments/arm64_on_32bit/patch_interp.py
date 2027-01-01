#!/usr/bin/env python3
"""Replace the PT_INTERP string of an ELF with a same-length (or shorter) custom path.

Usage: python patch_interp.py <src_elf> <dst_elf> <new_interp_path>

Requires pyelftools (import elftools). The PT_INTERP slot is not resized:
the new path plus NUL must fit in the original p_filesz (e.g. 21 bytes for
"/system/bin/linker64" + NUL), so the replacement path can be at most 20 chars,
for example "/data/local/tmp/lk11".
"""
import os
import shutil
import sys

from elftools.elf.elffile import ELFFile


def main():
    if len(sys.argv) != 4:
        raise SystemExit("usage: patch_interp.py <src_elf> <dst_elf> <new_interp_path>")
    src, dst, newpath = sys.argv[1], sys.argv[2], sys.argv[3]
    with open(src, "rb") as f:
        elf = ELFFile(f)
        interp = None
        for seg in elf.iter_segments():
            if seg["p_type"] == "PT_INTERP":
                interp = seg
                break
        if interp is None:
            raise SystemExit("no PT_INTERP")
        off = interp["p_offset"]
        sz = interp["p_filesz"]
        f.seek(off)
        old = f.read(sz)
    newb = newpath.encode() + b"\0"
    if len(newb) > sz:
        raise SystemExit("new path too long: %d > %d" % (len(newb), sz))
    if len(newb) < sz:
        newb += b"\0" * (sz - len(newb))
    print("old interp:", old)
    print("new interp:", newb)
    shutil.copyfile(src, dst)
    with open(dst, "r+b") as f:
        f.seek(off)
        f.write(newb)
    os.chmod(dst, 0o755)
    print("patched ->", dst)


if __name__ == "__main__":
    main()
