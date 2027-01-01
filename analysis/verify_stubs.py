#!/usr/bin/env python3
"""Verify that the built headless stubs + system/bundled libs resolve every
dynamic import of libminecraftpe.so and its bundled dependency closure.

Usage: python analysis/verify_stubs.py [--ndk PATH] [--stubs DIR] [--lib DIR]
"""
import argparse
import os
import sys
from elftools.elf.elffile import ELFFile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


def load_elf(path):
    with open(path, "rb") as f:
        ef = ELFFile(f)
        dyn = ef.get_section_by_name(".dynamic")
        needed, soname = [], None
        if dyn:
            for t in dyn.iter_tags():
                if t.entry.d_tag == "DT_NEEDED":
                    needed.append(t.needed)
                if t.entry.d_tag == "DT_SONAME":
                    soname = t.soname
        st = ef.get_section_by_name(".dynsym")
        exports, imports = set(), []
        if st:
            for s in st.iter_symbols():
                bind = s.entry.st_info.bind
                if s.entry.st_shndx != "SHN_UNDEF" and s.name and bind in ("STB_GLOBAL", "STB_WEAK"):
                    exports.add(s.name)
                elif s.entry.st_shndx == "SHN_UNDEF" and s.name:
                    imports.append((s.name, bind))
        return {"needed": needed, "soname": soname, "exports": exports, "imports": imports}


def find_sysroot(ndk):
    candidates = []
    if ndk:
        for host in ("windows-x86_64", "linux-x86_64", "darwin-x86_64"):
            for api in ("34", "35", "33", "32", "31", "30"):
                candidates.append(os.path.join(ndk, "toolchains", "llvm", "prebuilt", host,
                                               "sysroot", "usr", "lib", "aarch64-linux-android", api))
    for c in candidates:
        if os.path.isdir(c):
            return c
    return None


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--ndk", default=os.environ.get("ANDROID_NDK_HOME") or os.environ.get("ANDROID_NDK_ROOT") or "")
    ap.add_argument("--lib", default=os.path.join(ROOT, "lib", "arm64-v8a"))
    ap.add_argument("--stubs", default=os.path.join(ROOT, "native_bds", "dist", "stubs"))
    args = ap.parse_args()

    sysroot = find_sysroot(args.ndk)
    if not sysroot:
        print("ERROR: NDK sysroot not found; pass --ndk or set ANDROID_NDK_HOME", file=sys.stderr)
        return 2

    bundled = {fn: load_elf(os.path.join(args.lib, fn)) for fn in os.listdir(args.lib) if fn.endswith(".so")}
    stubs = {fn: load_elf(os.path.join(args.stubs, fn)) for fn in os.listdir(args.stubs) if fn.endswith(".so")}
    syslibs = {}
    for fn in os.listdir(sysroot):
        if fn.endswith(".so"):
            try:
                syslibs[fn] = load_elf(os.path.join(sysroot, fn))
            except Exception:
                pass

    # Runtime lookup order: preloaded stubs (stubs dir) win over lib dir; system libs last.
    order, seen = [], set()

    def resolve(soname):
        return stubs.get(soname) or bundled.get(soname) or syslibs.get(soname)

    def visit(son):
        if son in seen:
            return
        seen.add(son)
        lib = resolve(son)
        if lib:
            for n in lib["needed"]:
                visit(n)
        order.append(son)

    visit("libminecraftpe.so")

    prov = {}
    for s in order:
        lib = resolve(s)
        if not lib:
            continue
        for sym in lib["exports"]:
            prov.setdefault(sym, []).append(s)
    # Loader preloads every stub with RTLD_GLOBAL before libminecraftpe.so.
    for s, lib in stubs.items():
        for sym in lib["exports"]:
            prov.setdefault(sym, []).append(s + " (preload)")

    print("sysroot:", sysroot)
    print("closure (runtime lookup order: stubs > bundled > sysroot):")
    for s in order:
        kind = "stub" if s in stubs else ("bundled" if s in bundled else ("sysroot" if s in syslibs else "UNKNOWN"))
        print("  %-28s %s" % (s, kind))

    print("\nDT_NEEDED stub coverage for libminecraftpe.so:")
    for n in bundled["libminecraftpe.so"]["needed"]:
        if n in ("libGLESv2.so", "libEGL.so", "libfmod.so"):
            print("  %-16s -> stub SONAME=%s exports=%d" % (n, stubs[n]["soname"], len(stubs[n]["exports"])))

    print("\nImports of libminecraftpe.so satisfied by stubs:")
    for s in ("libGLESv2.so", "libEGL.so", "libfmod.so", "libbdsshims.so"):
        names = sorted(n for n, _ in bundled["libminecraftpe.so"]["imports"] if n in stubs[s]["exports"])
        print("  %-16s %3d symbols" % (s, len(names)))
        if s in ("libEGL.so", "libbdsshims.so"):
            print("      " + ", ".join(names))
        elif s == "libfmod.so":
            nonm = [x for x in names if not x.startswith("_Z")]
            print("      non-mangled: %s; mangled FMOD:: methods: %d" % (", ".join(nonm), len(names) - len(nonm)))

    print("\nResidual unresolved imports per closure module:")
    total_strong = total_weak = 0
    for s in order:
        lib = resolve(s)
        if not lib or s in stubs or s in syslibs:
            continue
        miss = [(n, b) for n, b in lib["imports"] if n not in prov]
        strong = [x for x in miss if x[1] != "STB_WEAK"]
        weak = [x for x in miss if x[1] == "STB_WEAK"]
        total_strong += len(strong)
        total_weak += len(weak)
        print("  %-28s unresolved=%d (strong=%d weak=%d)" % (s, len(miss), len(strong), len(weak)))
        for n, _ in strong:
            print("      STRONG MISSING:", n)
    print("TOTAL strong=%d weak=%d" % (total_strong, total_weak))

    print("\nStub export counts: " + ", ".join("%s=%d" % (s, len(stubs[s]["exports"])) for s in sorted(stubs)))

    with open(os.path.join(ROOT, "native_bds", "dist", "bds_android_loader"), "rb") as f:
        ef = ELFFile(f)
        dyn = ef.get_section_by_name(".dynamic")
        needed = [t.needed for t in dyn.iter_tags() if t.entry.d_tag == "DT_NEEDED"]
        print("Loader: machine=%s type=%s DT_NEEDED=%s" % (ef.header.e_machine, ef.header.e_type, needed))
    return 0 if total_strong == 0 and total_weak == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
