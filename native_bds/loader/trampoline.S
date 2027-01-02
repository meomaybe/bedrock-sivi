// AArch64 call trampolines used by the loader to invoke stripped game
// functions with explicit control over x8 (AAPCS64 indirect result register).
//
// C prototypes:
//   void bds_call_sret(void* fn, void* self, void* args, void* retbuf,
//                      uint64_t a2, uint64_t a3);
//   void bds_call_void_this_args(void* fn, void* self, void* args);
//   void bds_call_void_this(void* fn, void* self);
//   void bds_call_generic(void* fn, const uint64_t regs[8]);
//
// All functions follow AAPCS64 and clobber only caller-saved registers.

    .text
    .p2align 2

    .global bds_call_sret
    .type bds_call_sret, %function
bds_call_sret:
    // x0=fn, x1=self, x2=args, x3=retbuf, x4=a2, x5=a3
    stp     x29, x30, [sp, #-16]!
    mov     x16, x0
    mov     x8, x3          // AAPCS64 indirect result location
    mov     x0, x1          // this
    mov     x1, x2          // args
    mov     x2, x4
    mov     x3, x5
    mov     x4, xzr
    mov     x5, xzr
    mov     x6, xzr
    mov     x7, xzr
    blr     x16
    ldp     x29, x30, [sp], #16
    ret
    .size bds_call_sret, .-bds_call_sret

    .global bds_call_void_this_args
    .type bds_call_void_this_args, %function
bds_call_void_this_args:
    // x0=fn, x1=self, x2=args
    stp     x29, x30, [sp, #-16]!
    mov     x16, x0
    mov     x0, x1
    mov     x1, x2
    mov     x2, xzr
    mov     x3, xzr
    mov     x4, xzr
    mov     x5, xzr
    mov     x6, xzr
    mov     x7, xzr
    blr     x16
    ldp     x29, x30, [sp], #16
    ret
    .size bds_call_void_this_args, .-bds_call_void_this_args

    .global bds_call_void_this
    .type bds_call_void_this, %function
bds_call_void_this:
    // x0=fn, x1=self
    stp     x29, x30, [sp, #-16]!
    mov     x16, x0
    mov     x0, x1
    mov     x1, xzr
    mov     x2, xzr
    mov     x3, xzr
    mov     x4, xzr
    mov     x5, xzr
    mov     x6, xzr
    mov     x7, xzr
    blr     x16
    ldp     x29, x30, [sp], #16
    ret
    .size bds_call_void_this, .-bds_call_void_this

    .global bds_call_generic
    .type bds_call_generic, %function
bds_call_generic:
    // x0=fn, x1=uint64_t regs[8] -> x0..x7
    stp     x29, x30, [sp, #-16]!
    mov     x16, x0
    mov     x9, x1
    ldp     x0, x1, [x9]
    ldp     x2, x3, [x9, #16]
    ldp     x4, x5, [x9, #32]
    ldp     x6, x7, [x9, #48]
    blr     x16
    ldp     x29, x30, [sp], #16
    ret
    .size bds_call_generic, .-bds_call_generic

    .section .note.GNU-stack,"",%progbits
