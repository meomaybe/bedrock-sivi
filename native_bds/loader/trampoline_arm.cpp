// ARM32 (AAPCS) equivalents of the AArch64 trampolines in trampoline.S.
//
// AArch64 passes the address of a large struct return buffer in x8, so the
// loader can control both the return slot and x0..x5 explicitly.  AAPCS32 has
// no such indirect-result register: a function returning a large struct simply
// receives the hidden result pointer as its first argument (r0), followed by
// `this` (r1) and the remaining arguments.  These plain C wrappers express that
// mapping and are selected by build_loader.sh for BDS_ABI=armeabi-v7a.
//
// NOTE: the built-in recon offsets target the arm64-v8a libminecraftpe.so;
// these trampolines only make --run / --call-ctor usable once 32-bit offsets
// are supplied in bds_offsets.json.

#include <cstdint>

#if !defined(__arm__)
#error "trampoline_arm.cpp is only for 32-bit ARM (armeabi-v7a)"
#endif

extern "C" {

// Signature kept identical to trampoline.S so bds_android_loader.cpp compiles
// unchanged.  sret: r0 = retbuf (hidden result pointer), r1 = this, r2 = args,
// r3 = a2 (low 32 bits of a2), stack = a3 -- modelled as a 5-arg C call.
void bds_call_sret(void* fn, void* self, void* args, void* retbuf,
                   uint64_t a2, uint64_t a3) {
    using Fn = void (*)(void* ret, void* self_ptr, void* args_ptr, uint32_t a2_lo, uint32_t a3_lo);
    reinterpret_cast<Fn>(fn)(retbuf, self, args, static_cast<uint32_t>(a2), static_cast<uint32_t>(a3));
}

void bds_call_void_this_args(void* fn, void* self, void* args) {
    using Fn = void (*)(void*, void*);
    reinterpret_cast<Fn>(fn)(self, args);
}

void bds_call_void_this(void* fn, void* self) {
    using Fn = void (*)(void*);
    reinterpret_cast<Fn>(fn)(self);
}

void bds_call_generic(void* fn, const uint64_t regs[8]) {
    // r0..r3 from regs[0..3]; 64-bit entries are truncated to the 32-bit register width.
    using Fn = void (*)(uint32_t, uint32_t, uint32_t, uint32_t);
    reinterpret_cast<Fn>(fn)(static_cast<uint32_t>(regs[0]), static_cast<uint32_t>(regs[1]),
                             static_cast<uint32_t>(regs[2]), static_cast<uint32_t>(regs[3]));
}

} // extern "C"
