#ifndef _GNU_SOURCE
#define _GNU_SOURCE 1
#endif
#include "signal_guard.h"

#include <csignal>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <ucontext.h>
#include <unistd.h>

namespace bds {

static constexpr size_t kAltStackSize = 256 * 1024;
alignas(16) static unsigned char g_alt_stack[kAltStackSize];

static void write_all(int fd, const char* s, size_t n) {
    while (n > 0) {
        ssize_t w = ::write(fd, s, n);
        if (w <= 0) break;
        s += w;
        n -= static_cast<size_t>(w);
    }
}

static void crash_handler(int sig, siginfo_t* info, void* uctx) {
    char buf[512];
    int n = std::snprintf(buf, sizeof(buf),
                          "\n[BDSLoader][FATAL] signal %d (%s) addr=%p\n",
                          sig, strsignal(sig), info ? info->si_addr : nullptr);
    if (n > 0) write_all(2, buf, static_cast<size_t>(n));

#if defined(__aarch64__)
    if (uctx) {
        const ucontext_t* uc = static_cast<const ucontext_t*>(uctx);
        unsigned long pc = 0, lr = 0, sp = 0, fault = 0;
        // bionic and glibc expose the AArch64 mcontext fields directly.
        pc = static_cast<unsigned long>(uc->uc_mcontext.pc);
        sp = static_cast<unsigned long>(uc->uc_mcontext.sp);
        lr = static_cast<unsigned long>(uc->uc_mcontext.regs[30]);
        fault = static_cast<unsigned long>(uc->uc_mcontext.fault_address);
        n = std::snprintf(buf, sizeof(buf),
                          "[BDSLoader][FATAL] pc=0x%lx lr=0x%lx sp=0x%lx fault=0x%lx\n",
                          pc, lr, sp, fault);
        if (n > 0) write_all(2, buf, static_cast<size_t>(n));
    }
#elif defined(__arm__)
    if (uctx) {
        const ucontext_t* uc = static_cast<const ucontext_t*>(uctx);
        // bionic exposes the 32-bit ARM mcontext_t fields directly
        // (arm-linux-androideabi asm/sigcontext.h: arm_pc, arm_sp, arm_lr, fault_address).
        unsigned long pc = static_cast<unsigned long>(uc->uc_mcontext.arm_pc);
        unsigned long sp = static_cast<unsigned long>(uc->uc_mcontext.arm_sp);
        unsigned long lr = static_cast<unsigned long>(uc->uc_mcontext.arm_lr);
        unsigned long fault = static_cast<unsigned long>(uc->uc_mcontext.fault_address);
        n = std::snprintf(buf, sizeof(buf),
                          "[BDSLoader][FATAL] pc=0x%lx lr=0x%lx sp=0x%lx fault=0x%lx\n",
                          pc, lr, sp, fault);
        if (n > 0) write_all(2, buf, static_cast<size_t>(n));
    }
#endif
    _exit(128 + sig);
}

void install_crash_guard() {
    stack_t ss;
    std::memset(&ss, 0, sizeof(ss));
    ss.ss_sp = g_alt_stack;
    ss.ss_size = sizeof(g_alt_stack);
    ss.ss_flags = 0;
    sigaltstack(&ss, nullptr);

    struct sigaction sa;
    std::memset(&sa, 0, sizeof(sa));
    sa.sa_sigaction = crash_handler;
    sa.sa_flags = SA_SIGINFO | SA_ONSTACK | SA_RESETHAND;
    sigemptyset(&sa.sa_mask);
    const int sigs[] = {SIGSEGV, SIGBUS, SIGILL, SIGFPE, SIGABRT};
    for (int s : sigs) sigaction(s, &sa, nullptr);
}

} // namespace bds
