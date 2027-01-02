// bds_android_loader.cpp
//
// Headless loader / probe for libminecraftpe.so (Minecraft Bedrock Android,
// arm64-v8a, Play Store build, stripped + PairIP protected).
//
// What it does:
//   * sets LD_LIBRARY_PATH (re-execs itself once so bionic picks it up) and
//     preloads headless stub libraries for EGL / GLESv2 / FMOD;
//   * runs a minimal AppPlatform emulation (paths, server.properties, threads);
//   * dlopen()s libminecraftpe.so with its real dependencies (PairIP, PlayFab,
//     HttpClient, maesdk, libc++_shared, real fmod or our stub...);
//   * resolves the stripped server functions through static analysis offsets
//     (bds_offsets.json) because the core game symbols are not exported;
//   * --probe (default): validates every layer without entering game code;
//   * --run: invokes the configured entry offset through an AAPCS64 trampoline
//     (experimental, see README/REPORT for limitations);
//   * --console: interactive management shell (stop/list/op/gamemode/...).
//
// Build with the Android NDK (see CMakeLists.txt / build_loader.sh).

#ifndef _GNU_SOURCE
#define _GNU_SOURCE 1
#endif
#include "app_platform_headless.h"
#include "bds_log.h"
#include "control_server.h"
#include "jni_host.h"
#include "pairip_check.h"
#include "recon_offsets.h"
#include "server_properties.h"
#include "signal_guard.h"

#include <android/log.h>
#include <atomic>
#include <cctype>
#include <cerrno>
#include <cstdint>
#include <chrono>
#include <csignal>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <dlfcn.h>
#include <elf.h>
#include <fstream>
#include <functional>
#include <iostream>
#include <limits.h>
#include <link.h>
#include <poll.h>
#include <sched.h>
#include <string>
#include <sys/resource.h>
#include <sys/stat.h>
#include <sys/types.h>
#include <thread>
#include <unistd.h>
#include <vector>

#ifndef BDS_TARGET_ABI
#if defined(__aarch64__)
#define BDS_TARGET_ABI "arm64-v8a"
#elif defined(__arm__)
#define BDS_TARGET_ABI "armeabi-v7a"
#else
#define BDS_TARGET_ABI "unknown"
#endif
#endif

#if defined(__aarch64__)
static constexpr bool kLoaderIs64 = true;
static constexpr uint16_t kLoaderElfMachine = EM_AARCH64;
static constexpr const char* kLoaderArch = "AArch64";
#elif defined(__arm__)
static constexpr bool kLoaderIs64 = false;
static constexpr uint16_t kLoaderElfMachine = EM_ARM;
static constexpr const char* kLoaderArch = "ARM (32-bit)";
#else
#error "unsupported loader architecture (expected aarch64 or arm)"
#endif

extern "C" {
// Defined in trampoline.S (arm64-v8a) or trampoline_arm.cpp (armeabi-v7a)
void bds_call_sret(void* fn, void* self, void* args, void* retbuf,
                   uint64_t a2, uint64_t a3);
void bds_call_void_this_args(void* fn, void* self, void* args);
void bds_call_void_this(void* fn, void* self);
void bds_call_generic(void* fn, const uint64_t regs[8]);
}

namespace {

constexpr const char* kLoaderVersion = "1.0.0";

struct Options {
    std::string base_dir, lib_dir, stub_dir, data_dir, assets_dir, worlds_dir, packs_dir;
    std::string config_path, offsets_file;
    std::string world, cpu_list;
    std::string entry_name, entry_mode;
    std::string state_dir;
    std::string ipc_socket, fifo_path;
    std::string pairip_policy = "warn";
    uint64_t entry_offset = 0;
    size_t this_size = 0, args_size = 0, ret_size = 0;
    int nice_value = 0;
    bool run = false;
    bool console = false;
    bool call_ctor = false;
    bool fake_context = false;
    bool verbose = false;
    bool no_reexec = false;
    bool no_stubs = false;
    bool help = false;
    bool list_offsets = false;
    bool serve = false;
    bool no_ipc = false;
    bool jni_gameactivity = false;
    bool jni_gameactivity_call_init = false;
};

std::string g_exe_path;

std::string readlink_self() {
    char buf[4096];
    ssize_t n = ::readlink("/proc/self/exe", buf, sizeof(buf) - 1);
    if (n <= 0) return "";
    buf[n] = '\0';
    return std::string(buf);
}

std::string dirname_of(const std::string& p) {
    size_t s = p.find_last_of('/');
    if (s == std::string::npos) return ".";
    if (s == 0) return "/";
    return p.substr(0, s);
}

std::string abs_path_of(const std::string& p) {
    char buf[PATH_MAX];
    if (::realpath(p.c_str(), buf)) return std::string(buf);
    if (!p.empty() && p[0] == '/') return p;
    char cwd[PATH_MAX];
    if (::getcwd(cwd, sizeof(cwd))) return std::string(cwd) + "/" + p;
    return p;
}

bool ends_with(const std::string& s, const std::string& suffix) {
    return s.size() >= suffix.size() &&
           s.compare(s.size() - suffix.size(), suffix.size(), suffix) == 0;
}

void print_usage() {
    std::printf(
        "bds_android_loader %s - headless loader/probe for libminecraftpe.so (%s)\n"
        "\n"
        "Usage: bds_android_loader [options]\n"
        "\n"
        "Paths (defaults relative to the executable directory, env overrides in brackets):\n"
        "  --lib-dir DIR        directory with libminecraftpe.so + bundled .so  [BDS_LIB_DIR]\n"
        "  --stub-dir DIR       directory with stub libEGL/libGLESv2/libfmod    [BDS_STUB_DIR]\n"
        "  --data-dir DIR       writable data root (logs, tmp, config)          [BDS_DATA_DIR]\n"
        "  --assets-dir DIR     unpacked APK assets/assets                      [BDS_ASSETS_DIR]\n"
        "  --worlds-dir DIR     worlds root (default <base>/worlds)             [BDS_WORLDS_DIR]\n"
        "  --packs-dir DIR      packs root (default <base>/packs)               [BDS_PACKS_DIR]\n"
        "  --config FILE        server.properties (default <data-dir>/server.properties)\n"
        "  --offsets FILE       offset table JSON (default <base>/bds_offsets.json)\n"
        "  --world NAME         override level-name from server.properties\n"
        "\n"
        "Mode:\n"
        "  --probe              load + validate stubs/deps/base; do not call game code (default)\n"
        "  --run                EXPERIMENTAL: call the configured entry offset\n"
        "  --entry-offset HEX   override entry offset (e.g. 0xecca1bc)\n"
        "  --entry NAME         entry key from bds_offsets.json\n"
        "  --entry-mode MODE    sret_x8 | void_this_args | void_this\n"
        "  --this-size N        synthetic 'this' buffer size (default 0x3a0)\n"
        "  --args-size N        synthetic args buffer size (default 0x800)\n"
        "  --ret-size N         sret buffer size (default 0x400)\n"
        "  --call-ctor          call server_instance_ctor(this, args) before entry\n"
        "  --fake-context       EXPERIMENTAL (--run): fill this+0x120/+0x130 with minimal fake objects\n"
        "  --console            interactive console (after probe, or concurrent with --run)\n"
        "  --serve              keep running after probe serving IPC until STOP\n"
        "  --ipc-socket PATH    control Unix socket (default <data-dir>/run/bds_ctl.sock) [BDS_CTL_SOCKET]\n"
        "  --fifo PATH          named pipe for fire-and-forget commands (default <data-dir>/run/loader.fifo)\n"
        "  --no-ipc             disable control socket + fifo\n"
        "  --pairip-policy P    warn (default) | strict | off  (pre-dlopen libpairipcore audit)\n"
        "  --jni-gameactivity   EXPERIMENTAL: synthetic JNIEnv harness, calls JNI_OnLoad\n"
        "  --jni-gameactivity-call-init  DANGEROUS: also call GameActivity initializeNativeCode with nulls\n"
        "  --cpus LIST          pin to cores, e.g. 4,5,6,7 or 6-7 (sched_setaffinity)\n"
        "  --nice N             setpriority(PRIO_PROCESS, 0, N), e.g. -15 (needs root)\n"
        "  --no-stubs           do not preload stub libraries\n"
        "  --no-reexec          do not re-exec to apply LD_LIBRARY_PATH\n"
        "  --verbose            debug logging\n"
        "  --list-offsets       print the built-in recon offset table and exit\n"
        "  --help               show this help\n"
        "\n"
        "Offsets are ELF virtual addresses: runtime = load_base + offset.\n",
        kLoaderVersion, BDS_TARGET_ABI);
}

bool parse_args(int argc, char** argv, Options& o, std::string& err) {
    for (int i = 1; i < argc; ++i) {
        std::string a = argv[i];
        auto need = [&](const char* name, std::string& out) -> bool {
            size_t eq = a.find('=');
            if (eq != std::string::npos) {
                out = a.substr(eq + 1);
                return true;
            }
            if (i + 1 < argc) {
                out = argv[++i];
                return true;
            }
            err = std::string("missing value for ") + name;
            return false;
        };
        auto need_u64 = [&](const char* name, uint64_t& out) -> bool {
            std::string v;
            if (!need(name, v)) return false;
            if (v.empty() || v[0] == '-' || std::isspace(static_cast<unsigned char>(v[0]))) {
                err = std::string("invalid number for ") + name + ": " + v;
                return false;
            }
            char* end = nullptr;
            errno = 0;
            unsigned long long x = std::strtoull(v.c_str(), &end, 0);
            if (errno == ERANGE || end == v.c_str() || *end != '\0') {
                err = std::string("invalid number for ") + name + ": " + v;
                return false;
            }
            out = static_cast<uint64_t>(x);
            return true;
        };
        auto need_size = [&](const char* name, size_t& out) -> bool {
            uint64_t x = 0;
            if (!need_u64(name, x)) return false;
            if (x > static_cast<uint64_t>(SIZE_MAX)) {
                err = std::string("number out of range for ") + name;
                return false;
            }
            out = static_cast<size_t>(x);
            return true;
        };

        std::string v;
        if (a == "--help" || a == "-h") o.help = true;
        else if (a == "--probe") o.run = false;
        else if (a == "--run") o.run = true;
        else if (a == "--console") o.console = true;
        else if (a == "--serve") o.serve = true;
        else if (a == "--no-ipc") o.no_ipc = true;
        else if (a == "--jni-gameactivity") o.jni_gameactivity = true;
        else if (a == "--jni-gameactivity-call-init") { o.jni_gameactivity = true; o.jni_gameactivity_call_init = true; }
        else if (a == "--call-ctor") o.call_ctor = true;
        else if (a == "--fake-context") o.fake_context = true;
        else if (a == "--verbose") o.verbose = true;
        else if (a == "--no-reexec") o.no_reexec = true;
        else if (a == "--no-stubs") o.no_stubs = true;
        else if (a == "--list-offsets") o.list_offsets = true;
        else if (a == "--lib-dir" || a.rfind("--lib-dir=", 0) == 0) { if (!need("--lib-dir", o.lib_dir)) return false; }
        else if (a == "--stub-dir" || a.rfind("--stub-dir=", 0) == 0) { if (!need("--stub-dir", o.stub_dir)) return false; }
        else if (a == "--data-dir" || a.rfind("--data-dir=", 0) == 0) { if (!need("--data-dir", o.data_dir)) return false; }
        else if (a == "--assets-dir" || a.rfind("--assets-dir=", 0) == 0) { if (!need("--assets-dir", o.assets_dir)) return false; }
        else if (a == "--worlds-dir" || a.rfind("--worlds-dir=", 0) == 0) { if (!need("--worlds-dir", o.worlds_dir)) return false; }
        else if (a == "--packs-dir" || a.rfind("--packs-dir=", 0) == 0) { if (!need("--packs-dir", o.packs_dir)) return false; }
        else if (a == "--ipc-socket" || a.rfind("--ipc-socket=", 0) == 0) { if (!need("--ipc-socket", o.ipc_socket)) return false; }
        else if (a == "--fifo" || a.rfind("--fifo=", 0) == 0) { if (!need("--fifo", o.fifo_path)) return false; }
        else if (a == "--pairip-policy" || a.rfind("--pairip-policy=", 0) == 0) { if (!need("--pairip-policy", o.pairip_policy)) return false; }
        else if (a == "--config" || a.rfind("--config=", 0) == 0) { if (!need("--config", o.config_path)) return false; }
        else if (a == "--offsets" || a.rfind("--offsets=", 0) == 0) { if (!need("--offsets", o.offsets_file)) return false; }
        else if (a == "--world" || a.rfind("--world=", 0) == 0) { if (!need("--world", o.world)) return false; }
        else if (a == "--entry" || a.rfind("--entry=", 0) == 0) { if (!need("--entry", o.entry_name)) return false; }
        else if (a == "--entry-mode" || a.rfind("--entry-mode=", 0) == 0) { if (!need("--entry-mode", o.entry_mode)) return false; }
        else if (a == "--cpus" || a.rfind("--cpus=", 0) == 0) { if (!need("--cpus", o.cpu_list)) return false; }
        else if (a == "--entry-offset" || a.rfind("--entry-offset=", 0) == 0) {
            uint64_t x = 0;
            if (!need_u64("--entry-offset", x)) return false;
            o.entry_offset = x;
        } else if (a == "--this-size" || a.rfind("--this-size=", 0) == 0) {
            if (!need_size("--this-size", o.this_size)) return false;
        } else if (a == "--args-size" || a.rfind("--args-size=", 0) == 0) {
            if (!need_size("--args-size", o.args_size)) return false;
        } else if (a == "--ret-size" || a.rfind("--ret-size=", 0) == 0) {
            if (!need_size("--ret-size", o.ret_size)) return false;
        } else if (a == "--nice" || a.rfind("--nice=", 0) == 0) {
            std::string nv;
            if (!need("--nice", nv)) return false;
            if (nv.empty() || std::isspace(static_cast<unsigned char>(nv[0]))) {
                err = "invalid number for --nice: " + nv;
                return false;
            }
            char* end = nullptr;
            errno = 0;
            long n = std::strtol(nv.c_str(), &end, 10);
            if (errno == ERANGE || end == nv.c_str() || *end != '\0' ||
                n < INT_MIN || n > INT_MAX) {
                err = "invalid number for --nice: " + nv;
                return false;
            }
            o.nice_value = static_cast<int>(n);
        } else {
            err = "unknown argument: " + a;
            return false;
        }
    }
    return true;
}

void fill_default_paths(Options& o) {
    g_exe_path = readlink_self();
    std::string exe_dir = g_exe_path.empty() ? "." : dirname_of(g_exe_path);
    const char* env;
    if (o.base_dir.empty()) {
        env = std::getenv("BDS_BASE");
        o.base_dir = (env && *env) ? env : exe_dir;
    }
    if (o.lib_dir.empty()) {
        env = std::getenv("BDS_LIB_DIR");
        o.lib_dir = (env && *env) ? env : (o.base_dir + "/lib");
    }
    if (o.stub_dir.empty()) {
        env = std::getenv("BDS_STUB_DIR");
        o.stub_dir = (env && *env) ? env : (o.base_dir + "/stubs");
    }
    if (o.data_dir.empty()) {
        env = std::getenv("BDS_DATA_DIR");
        o.data_dir = (env && *env) ? env : (o.base_dir + "/data");
    }
    if (o.assets_dir.empty()) {
        env = std::getenv("BDS_ASSETS_DIR");
        if (env && *env) o.assets_dir = env;
        else if (bds::is_directory(o.data_dir + "/assets")) o.assets_dir = o.data_dir + "/assets";
        else if (bds::is_directory(o.base_dir + "/assets")) o.assets_dir = o.base_dir + "/assets";
        else o.assets_dir = o.data_dir + "/assets";
    }
    if (o.worlds_dir.empty()) {
        env = std::getenv("BDS_WORLDS_DIR");
        o.worlds_dir = (env && *env) ? env : (o.base_dir + "/worlds");
    }
    if (o.packs_dir.empty()) {
        env = std::getenv("BDS_PACKS_DIR");
        o.packs_dir = (env && *env) ? env : (o.base_dir + "/packs");
    }
    if (o.ipc_socket.empty()) {
        env = std::getenv("BDS_CTL_SOCKET");
        o.ipc_socket = (env && *env) ? env : (o.data_dir + "/run/bds_ctl.sock");
    }
    if (o.fifo_path.empty()) {
        env = std::getenv("BDS_CTL_FIFO");
        o.fifo_path = (env && *env) ? env : (o.data_dir + "/run/loader.fifo");
    }
    if (o.config_path.empty()) o.config_path = o.data_dir + "/server.properties";
    if (o.offsets_file.empty()) {
        env = std::getenv("BDS_OFFSETS_FILE");
        o.offsets_file = (env && *env) ? env : (o.base_dir + "/bds_offsets.json");
    }
}

void print_offsets_table() {
    std::printf("Built-in recon offsets for libminecraftpe.so (ELF vaddr; runtime = base + offset):\n");
    for (const auto& s : bds::builtin_recon_symbols()) {
        std::printf("  %-38s 0x%08llx  %s\n", s.name,
                    static_cast<unsigned long long>(s.offset), s.abi);
        std::printf("      %s\n", s.note);
    }
}

void ensure_ld_library_path(const Options& o, char** argv) {
    if (o.no_reexec) return;
    const char* ready = std::getenv("BDS_LD_ENV_READY");
    if (ready && std::strcmp(ready, "1") == 0) return;

    std::string abs_lib = abs_path_of(o.lib_dir);
    std::string abs_stub = abs_path_of(o.stub_dir);
    std::string ld = abs_stub + ":" + abs_lib;
    const char* old = std::getenv("LD_LIBRARY_PATH");
    if (old && *old) ld += std::string(":") + old;

    ::setenv("LD_LIBRARY_PATH", ld.c_str(), 1);
    ::setenv("BDS_LD_ENV_READY", "1", 1);
    std::fflush(nullptr);
    ::execv("/proc/self/exe", argv);
    LOGW("re-exec to apply LD_LIBRARY_PATH failed (%s); continuing with in-process preloading",
         std::strerror(errno));
}

struct ElfMeta {
    bool ok = false;
    bool is_64 = false;
    uint16_t machine = 0;
    uint64_t text_size = 0;
    uint32_t init_array_entries = 0;
    uint32_t rela_plt_entries = 0;
    uint32_t rela_dyn_entries = 0;
};

template <typename Ehdr, typename Shdr>
bool read_elf_meta_class(FILE* f, const Ehdr& eh, bool is64, ElfMeta& m) {
    if (eh.e_shnum == 0 || eh.e_shstrndx >= eh.e_shnum) return false;
    std::vector<Shdr> sh(eh.e_shnum);
    if (::fseeko(f, static_cast<off_t>(eh.e_shoff), SEEK_SET) != 0 ||
        std::fread(sh.data(), sizeof(Shdr), eh.e_shnum, f) != eh.e_shnum) {
        return false;
    }
    std::vector<char> strtab(sh[eh.e_shstrndx].sh_size);
    if (::fseeko(f, static_cast<off_t>(sh[eh.e_shstrndx].sh_offset), SEEK_SET) != 0 ||
        std::fread(strtab.data(), 1, strtab.size(), f) != strtab.size()) {
        return false;
    }
    const size_t ptr_size = is64 ? 8 : 4;
    const size_t rela_size = is64 ? 24 : 12;  // Elf64_Rela / Elf32_Rela
    const size_t rel_size = is64 ? 16 : 8;    // Elf64_Rel / Elf32_Rel
    for (const auto& s : sh) {
        if (s.sh_name >= strtab.size()) continue;
        const char* n = strtab.data() + s.sh_name;
        if (std::strcmp(n, ".text") == 0) m.text_size = s.sh_size;
        else if (std::strcmp(n, ".init_array") == 0) m.init_array_entries = static_cast<uint32_t>(s.sh_size / ptr_size);
        else if (std::strcmp(n, ".rela.plt") == 0) m.rela_plt_entries = static_cast<uint32_t>(s.sh_size / rela_size);
        else if (std::strcmp(n, ".rela.dyn") == 0) m.rela_dyn_entries = static_cast<uint32_t>(s.sh_size / rela_size);
        else if (std::strcmp(n, ".rel.plt") == 0) m.rela_plt_entries = static_cast<uint32_t>(s.sh_size / rel_size);
        else if (std::strcmp(n, ".rel.dyn") == 0) m.rela_dyn_entries = static_cast<uint32_t>(s.sh_size / rel_size);
    }
    return true;
}

ElfMeta read_elf_meta(const std::string& path) {
    ElfMeta m;
    FILE* f = std::fopen(path.c_str(), "rb");
    if (!f) return m;
    unsigned char ident[EI_NIDENT];
    if (std::fread(ident, 1, EI_NIDENT, f) != EI_NIDENT || std::memcmp(ident, ELFMAG, SELFMAG) != 0) {
        std::fclose(f);
        return m;
    }
    bool parsed = false;
    if (ident[EI_CLASS] == ELFCLASS64) {
        Elf64_Ehdr eh;
        if (::fseeko(f, 0, SEEK_SET) == 0 && std::fread(&eh, 1, sizeof(eh), f) == sizeof(eh)) {
            m.is_64 = true;
            m.machine = eh.e_machine;
            parsed = read_elf_meta_class<Elf64_Ehdr, Elf64_Shdr>(f, eh, true, m);
        }
    } else if (ident[EI_CLASS] == ELFCLASS32) {
        Elf32_Ehdr eh;
        if (::fseeko(f, 0, SEEK_SET) == 0 && std::fread(&eh, 1, sizeof(eh), f) == sizeof(eh)) {
            m.is_64 = false;
            m.machine = eh.e_machine;
            parsed = read_elf_meta_class<Elf32_Ehdr, Elf32_Shdr>(f, eh, false, m);
        }
    }
    std::fclose(f);
    m.ok = parsed;
    return m;
}

const char* elf_machine_name(uint16_t machine) {
    switch (machine) {
        case EM_AARCH64: return "EM_AARCH64";
        case EM_ARM: return "EM_ARM";
        default: return "EM_?";
    }
}

struct ModuleInfo {
    std::string path;
    uintptr_t base = 0;
    size_t size = 0;
};

int phdr_collect_cb(struct dl_phdr_info* info, size_t, void* data) {
    auto* vec = static_cast<std::vector<ModuleInfo>*>(data);
    ModuleInfo m;
    m.path = info->dlpi_name ? info->dlpi_name : "";
    m.base = info->dlpi_addr;
    uintptr_t end = 0;
    for (int i = 0; i < info->dlpi_phnum; ++i) {
        const ElfW(Phdr)& p = info->dlpi_phdr[i];
        if (p.p_type == PT_LOAD) {
            uintptr_t e = static_cast<uintptr_t>(info->dlpi_addr + p.p_vaddr + p.p_memsz);
            if (e > end) end = e;
        }
    }
    m.size = (end > m.base) ? static_cast<size_t>(end - m.base) : 0;
    vec->push_back(m);
    return 0;
}

void* preload_from(const std::string& dir, const char* soname, bool required) {
    std::string p = dir + "/" + soname;
    if (!bds::path_exists(p)) {
        if (required) LOGE("stub/preload %s not found in %s", soname, dir.c_str());
        return nullptr;
    }
    void* h = dlopen(p.c_str(), RTLD_NOW | RTLD_GLOBAL);
    if (!h) {
        LOGE("preload %s failed: %s", p.c_str(), dlerror());
        return nullptr;
    }
    LOGI("preloaded %-14s @ %p (%s)", soname, h, p.c_str());
    return h;
}

static bool parse_cpu_id(const std::string& s, int& out) {
    if (s.empty()) return false;
    for (char c : s) {
        if (c < '0' || c > '9') return false;
    }
    errno = 0;
    char* end = nullptr;
    long v = std::strtol(s.c_str(), &end, 10);
    if (errno == ERANGE || end == s.c_str() || *end != '\0' ||
        v < 0 || v >= CPU_SETSIZE) {
        return false;
    }
    out = static_cast<int>(v);
    return true;
}

bool apply_cpu_list(const std::string& list, std::string& applied) {
    if (list.empty()) return false;
    cpu_set_t set;
    CPU_ZERO(&set);
    int count = 0;
    size_t i = 0;
    while (i < list.size()) {
        size_t j = list.find(',', i);
        std::string tok = (j == std::string::npos) ? list.substr(i) : list.substr(i, j - i);
        int lo = -1, hi = -1;
        bool ok = false;
        size_t dash = tok.find('-');
        if (dash == std::string::npos) {
            if (parse_cpu_id(tok, lo)) { hi = lo; ok = true; }
        } else if (tok.find('-', dash + 1) == std::string::npos) {
            int a = -1, b = -1;
            if (parse_cpu_id(tok.substr(0, dash), a) &&
                parse_cpu_id(tok.substr(dash + 1), b) && b >= a) {
                lo = a; hi = b; ok = true;
            }
        }
        if (ok) {
            for (int c = lo; c <= hi; ++c) {
                CPU_SET(c, &set);
                ++count;
            }
        } else {
            LOGW("--cpus: ignoring invalid token '%s'", tok.c_str());
        }
        if (j == std::string::npos) break;
        i = j + 1;
    }
    if (count == 0) {
        LOGE("--cpus '%s' selected no valid CPU (max %d)", list.c_str(), CPU_SETSIZE - 1);
        return false;
    }
    if (::sched_setaffinity(0, sizeof(set), &set) != 0) {
        LOGE("sched_setaffinity failed: %s", std::strerror(errno));
        return false;
    }
    cpu_set_t back;
    CPU_ZERO(&back);
    if (::sched_getaffinity(0, sizeof(back), &back) == 0) {
        std::string s;
        for (int c = 0; c < CPU_SETSIZE; ++c) {
            if (CPU_ISSET(c, &back)) {
                if (!s.empty()) s += ",";
                s += std::to_string(c);
            }
        }
        applied = s;
        LOGI("CPU affinity applied (%d cores requested): %s", count, s.c_str());
    } else {
        applied = list;
        LOGI("CPU affinity applied: %s", list.c_str());
    }
    return true;
}

void hexdump_line(const unsigned char* p, size_t n) {
    std::string s;
    char b[8];
    for (size_t i = 0; i < n; ++i) {
        std::snprintf(b, sizeof(b), "%02x ", p[i]);
        s += b;
    }
    LOGI("  %s", s.c_str());
}

// ---------------------------------------------------------------------------
// Console
// ---------------------------------------------------------------------------
struct ConsoleState {
    const bds::AppPlatformHeadless* platform = nullptr;
    const bds::OffsetsConfig* offsets = nullptr;
    uint64_t base = 0;
    uint64_t entry = 0;
    std::string entry_name;
    std::string entry_mode;
    std::atomic<bool>* server_active = nullptr;
    std::ofstream log;
};

std::atomic<bool> g_console_exit{false};
std::atomic<bool> g_stop_requested{false};
std::atomic<bool>* g_server_active = nullptr;
volatile sig_atomic_t g_signal_stop = 0;

extern "C" void handle_stop_signal(int) { g_signal_stop = 1; }

std::string json_escape(const std::string& s) {
    std::string o;
    o.reserve(s.size() + 8);
    for (unsigned char c : s) {
        switch (c) {
            case '\\': o += "\\\\"; break;
            case '"': o += "\\\""; break;
            case '\n': o += "\\n"; break;
            case '\r': o += "\\r"; break;
            case '\t': o += "\\t"; break;
            default:
                if (c < 0x20) {
                    char b[8];
                    std::snprintf(b, sizeof(b), "\\u%04x", c);
                    o += b;
                } else {
                    o += static_cast<char>(c);
                }
        }
    }
    return o;
}

void console_help() {
    std::printf(
        "Commands:\n"
        "  help                         show this help\n"
        "  status                       loader / platform / server-call status\n"
        "  offsets                      show recon offsets and runtime addresses\n"
        "  version                      print loader version\n"
        "  list                         list players (requires live server bridge)\n"
        "  op <player> / deop <player>  operator management (requires live bridge)\n"
        "  gamemode <mode> <player>     change game mode (requires live bridge)\n"
        "  difficulty <level>           change difficulty (requires live bridge)\n"
        "  save [flush]                 save world (requires live bridge)\n"
        "  say <message>                broadcast message (requires live bridge)\n"
        "  stop | quit | exit           stop loader / server call\n");
}

void console_reply(ConsoleState& st, const std::string& line) {
    std::printf("%s\n", line.c_str());
    std::fflush(stdout);
    if (st.log.is_open()) {
        st.log << line << "\n";
        st.log.flush();
    }
}

// Evaluates one console line and returns its textual response (may be multi-line).
std::string console_eval(ConsoleState& st, const std::string& t) {
    std::string cmd, rest;
    size_t sp = t.find(' ');
    if (sp == std::string::npos) cmd = t; else { cmd = t.substr(0, sp); rest = bds::trim_copy(t.substr(sp + 1)); }
    (void)rest;

    bool active = st.server_active && st.server_active->load();
    if (cmd == "help" || cmd == "?") {
        return "Commands: help | status | offsets | version | list | op <player> | deop <player> |\n"
               "  gamemode <mode> <player> | difficulty <level> | save | say <message> |\n"
               "  time <value> | weather <value> | stop | quit | exit\n"
               "Note: game-logic commands require a live RPC bridge; this build logs them locally.";
    }
    if (cmd == "version") {
        return std::string("bds_android_loader ") + kLoaderVersion;
    }
    if (cmd == "status") {
        char buf[768];
        std::snprintf(buf, sizeof(buf),
                      "status: platform=%s world=%s mode=%s entry=%s (0x%llx, runtime 0x%llx) server_call=%s",
                      "headless-emulated", st.platform ? st.platform->world_name().c_str() : "?",
                      st.entry_mode.c_str(), st.entry_name.c_str(),
                      static_cast<unsigned long long>(st.entry),
                      static_cast<unsigned long long>(st.base + st.entry),
                      active ? "ACTIVE" : "inactive");
        return buf;
    }
    if (cmd == "offsets") {
        std::string out = "recon offsets (runtime = base + offset, base=" + std::to_string(st.base) + "):";
        for (const auto& s : bds::builtin_recon_symbols()) {
            char buf[256];
            std::snprintf(buf, sizeof(buf), "\n  %-38s 0x%08llx -> 0x%llx",
                          s.name, static_cast<unsigned long long>(s.offset),
                          static_cast<unsigned long long>(st.base + s.offset));
            out += buf;
        }
        return out;
    }
    if (cmd == "list" || cmd == "op" || cmd == "deop" || cmd == "gamemode" ||
        cmd == "difficulty" || cmd == "save" || cmd == "say" || cmd == "kick" ||
        cmd == "ban" || cmd == "pardon" || cmd == "whitelist" || cmd == "allowlist" ||
        cmd == "tell" || cmd == "tp" || cmd == "time" || cmd == "weather") {
        return "[console] no live RPC bridge to game code in this build; logged locally: " + t;
    }
    if (cmd == "stop" || cmd == "quit" || cmd == "exit") {
        if (active) {
            LOGW("stop requested while server call is active - terminating process");
            std::fflush(nullptr);
            ::_exit(0);
        }
        g_console_exit.store(true);
        g_stop_requested.store(true);
        return "[console] exiting";
    }
    return "[console] unknown command '" + cmd + "' (type help)";
}

void run_console_loop(ConsoleState& st) {
    console_help();
    std::string line;
    while (!g_console_exit.load()) {
        std::printf("bds> ");
        std::fflush(stdout);
        if (!std::getline(std::cin, line)) {
            std::printf("\n");
            if (st.server_active && st.server_active->load()) {
                console_reply(st, "[console] stdin closed; detached from input while server call is active");
            }
            return;
        }
        std::string t = bds::trim_copy(line);
        if (t.empty()) continue;
        if (st.log.is_open()) {
            st.log << "[input] " << t << "\n";
            st.log.flush();
        }
        std::string resp = console_eval(st, t);
        size_t pos = 0;
        while (pos <= resp.size()) {
            size_t nl = resp.find('\n', pos);
            console_reply(st, nl == std::string::npos ? resp.substr(pos) : resp.substr(pos, nl - pos));
            if (nl == std::string::npos) break;
            pos = nl + 1;
        }
    }
}

// ---------------------------------------------------------------------------
// Stub self-test
// ---------------------------------------------------------------------------
void verify_stub_symbol(const char* sym) {
    void* p = dlsym(RTLD_DEFAULT, sym);
    if (!p) {
        LOGW("stub symbol %-28s NOT FOUND", sym);
        return;
    }
    Dl_info info;
    std::memset(&info, 0, sizeof(info));
    if (dladdr(p, &info) && info.dli_fname) {
        LOGI("stub symbol %-28s @ %p  from %s", sym, p, info.dli_fname);
    } else {
        LOGI("stub symbol %-28s @ %p", sym, p);
    }
}

void stub_self_test() {
    LOGI("---- stub self-test ----");
    typedef void* (*EglGetDisplayFn)(void*);
    typedef unsigned int (*EglInitFn)(void*, int*, int*);
    typedef void* (*EglGetProcFn)(const char*);
    typedef const unsigned char* (*GlGetStringFn)(unsigned int);
    typedef void (*GlGetIntegervFn)(unsigned int, int*);
    typedef int (*FmodCreateFn)(void**, unsigned int);

    auto eglGetDisplay = reinterpret_cast<EglGetDisplayFn>(dlsym(RTLD_DEFAULT, "eglGetDisplay"));
    auto eglInitialize = reinterpret_cast<EglInitFn>(dlsym(RTLD_DEFAULT, "eglInitialize"));
    auto eglGetProcAddress = reinterpret_cast<EglGetProcFn>(dlsym(RTLD_DEFAULT, "eglGetProcAddress"));
    auto fmodCreate = reinterpret_cast<FmodCreateFn>(dlsym(RTLD_DEFAULT, "FMOD_System_Create"));
    if (!eglGetDisplay || !eglInitialize || !eglGetProcAddress) {
        LOGW("EGL stub incomplete; skipping self-test");
        return;
    }
    void* dpy = eglGetDisplay(nullptr);
    int maj = 0, min = 0;
    unsigned int init_ok = eglInitialize(dpy, &maj, &min);
    LOGI("  eglGetDisplay=%p eglInitialize=%u (EGL %d.%d)", dpy, init_ok, maj, min);

    auto glGetString = reinterpret_cast<GlGetStringFn>(eglGetProcAddress("glGetString"));
    auto glGetIntegerv = reinterpret_cast<GlGetIntegervFn>(eglGetProcAddress("glGetIntegerv"));
    if (glGetString) {
        const unsigned char* r = glGetString(0x1F01);  // GL_RENDERER
        LOGI("  eglGetProcAddress(glGetString) -> %p; GL_RENDERER='%s'", (void*)glGetString, r ? (const char*)r : "(null)");
    } else {
        LOGW("  eglGetProcAddress(glGetString) returned null");
    }
    if (glGetIntegerv) {
        int maxTex = 0;
        glGetIntegerv(0x0D33, &maxTex);  // GL_MAX_TEXTURE_SIZE
        LOGI("  eglGetProcAddress(glGetIntegerv) -> %p; GL_MAX_TEXTURE_SIZE=%d", (void*)glGetIntegerv, maxTex);
    }
    if (fmodCreate) {
        void* system = nullptr;
        int r = fmodCreate(&system, 0x00020000);
        LOGI("  FMOD_System_Create -> result=%d system=%p", r, system);
    }
}

} // namespace

int main(int argc, char** argv) {
    Options opt;
    std::string err;
    if (!parse_args(argc, argv, opt, err)) {
        std::fprintf(stderr, "bds_android_loader: %s\n\n", err.c_str());
        print_usage();
        return 2;
    }
    if (opt.help) {
        print_usage();
        return 0;
    }
    if (opt.list_offsets) {
        print_offsets_table();
        return 0;
    }
    bds::log_min_prio = opt.verbose ? ANDROID_LOG_DEBUG : ANDROID_LOG_INFO;
    fill_default_paths(opt);

    LOGI("bds_android_loader %s (%s headless loader, %s)", kLoaderVersion, BDS_TARGET_ABI, kLoaderArch);
    LOGI("mode: %s%s", opt.run ? "RUN (experimental entry call)" : "PROBE (load + validate only)",
         opt.console ? " + console" : "");

    ensure_ld_library_path(opt, argv);  // may not return

    // Make directories absolute for linker/runtime use.
    opt.lib_dir = abs_path_of(opt.lib_dir);
    opt.stub_dir = abs_path_of(opt.stub_dir);

    // ---- offsets config ----
    bds::OffsetsConfig off;
    if (bds::path_exists(opt.offsets_file)) {
        if (bds::load_offsets_file(opt.offsets_file, off, err)) {
            LOGI("offsets file loaded: %s (entry=%s mode=%s)", opt.offsets_file.c_str(),
                 off.entry.c_str(), off.entry_mode.c_str());
        } else {
            LOGW("offsets file %s not usable: %s (using built-in table)", opt.offsets_file.c_str(), err.c_str());
        }
    } else {
        LOGW("offsets file not found: %s (using built-in table)", opt.offsets_file.c_str());
    }
    if (!opt.entry_name.empty()) off.entry = opt.entry_name;
    if (!opt.entry_mode.empty()) off.entry_mode = opt.entry_mode;
    if (opt.entry_offset != 0) off.entry_override = opt.entry_offset;
    if (opt.this_size != 0) off.this_size = opt.this_size;
    if (opt.args_size != 0) off.args_size = opt.args_size;
    if (opt.ret_size != 0) off.ret_size = opt.ret_size;
    if (opt.call_ctor) off.call_ctor = true;

    uint64_t entry_offset = 0;
    bool have_entry = false;
    if (off.entry_override != 0) {
        entry_offset = off.entry_override;
        have_entry = true;
    } else if (!off.entry.empty()) {
        have_entry = bds::resolve_symbol_offset(off, off.entry, entry_offset);
        if (!have_entry) LOGW("entry symbol '%s' not found in offsets table", off.entry.c_str());
    }

    // ---- headless AppPlatform emulation ----
    bds::HeadlessConfig hc;
    hc.data_root = opt.data_dir;
    hc.assets_root = opt.assets_dir;
    hc.worlds_root = opt.worlds_dir;
    hc.packs_root = opt.packs_dir;
    hc.config_path = opt.config_path;
    hc.world_override = opt.world;
    hc.cpu_list = opt.cpu_list;
    hc.nice_value = opt.nice_value;

    bds::AppPlatformHeadless platform;
    if (!platform.init(hc, err)) {
        LOGE("AppPlatformHeadless init failed: %s", err.c_str());
        return 1;
    }
    platform.log_summary();
    if (!platform.write_runtime_snapshot(err)) {
        LOGW("runtime snapshot not written: %s", err.c_str());
    } else {
        LOGI("runtime snapshot: %s/app_platform_headless.json", platform.paths().log_dir.c_str());
    }

    // ---- CPU affinity / nice ----
    if (!opt.cpu_list.empty()) {
        std::string applied;
        apply_cpu_list(opt.cpu_list, applied);
    }
    if (opt.nice_value != 0) {
        errno = 0;
        if (::setpriority(PRIO_PROCESS, 0, opt.nice_value) != 0) {
            LOGW("setpriority(%d) failed: %s (root required for negative values)",
                 opt.nice_value, std::strerror(errno));
        } else {
            errno = 0;
            int cur = ::getpriority(PRIO_PROCESS, 0);
            LOGI("nice set to %d (getpriority=%d)", opt.nice_value, cur);
        }
    }

    // ---- environment for the library ----
    ::setenv("BDS_LIB_DIR", opt.lib_dir.c_str(), 1);
    ::setenv("BDS_STUB_DIR", opt.stub_dir.c_str(), 1);
    ::setenv("BDS_OFFSETS_FILE", opt.offsets_file.c_str(), 1);

    ::signal(SIGTERM, handle_stop_signal);
    ::signal(SIGINT, handle_stop_signal);
    ::signal(SIGHUP, handle_stop_signal);

    bds::install_crash_guard();

    // ---- PairIP / libpairipcore pre-dlopen audit ----
    bool app_context = false;
    {
        const char* ac = std::getenv("BDS_APP_CONTEXT");
        app_context = (ac && std::strcmp(ac, "1") == 0);
    }
    bds::PairipReport pairip = bds::run_pairip_check(
        opt.lib_dir, opt.pairip_policy, opt.jni_gameactivity, opt.jni_gameactivity, app_context);
    bds::log_pairip_report(pairip);
    if (!pairip.allowed) {
        LOGE("pairip_check blocked dlopen() under policy=%s (use --pairip-policy warn to override)",
             pairip.policy.c_str());
        return 7;
    }

    // ---- preload stubs so they satisfy libminecraftpe.so's DT_NEEDED ----
    if (!opt.no_stubs) {
        LOGI("---- preloading headless stubs from %s ----", opt.stub_dir.c_str());
        preload_from(opt.stub_dir, "libGLESv2.so", true);
        preload_from(opt.stub_dir, "libEGL.so", true);
        if (bds::path_exists(opt.stub_dir + "/libfmod.so")) {
            preload_from(opt.stub_dir, "libfmod.so", true);
        } else {
            LOGW("no libfmod.so stub in %s; bundled real libfmod.so will be used", opt.stub_dir.c_str());
        }
        if (bds::path_exists(opt.stub_dir + "/libbdsshims.so")) {
            preload_from(opt.stub_dir, "libbdsshims.so", false);
        }
    } else {
        LOGW("--no-stubs: skipping stub preload (system libEGL/libGLESv2 + bundled libfmod will be used)");
    }

    // ---- dlopen libminecraftpe.so ----
    std::string lib_path = opt.lib_dir + "/libminecraftpe.so";
    if (!bds::path_exists(lib_path)) {
        LOGE("target library not found: %s", lib_path.c_str());
        return 1;
    }
    ElfMeta meta = read_elf_meta(lib_path);
    if (meta.ok) {
        LOGI("ELF meta: %s %s, .text=%.2f MB, .init_array=%u entries, .rela/.rel.plt=%u, .rela/.rel.dyn=%u",
             meta.is_64 ? "ELF64" : "ELF32", elf_machine_name(meta.machine),
             static_cast<double>(meta.text_size) / (1024.0 * 1024.0), meta.init_array_entries,
             meta.rela_plt_entries, meta.rela_dyn_entries);
        if (meta.is_64 != kLoaderIs64 || meta.machine != kLoaderElfMachine) {
            LOGW("ABI mismatch: %s is %s/%s but this loader is %s (%s, %s); dlopen will fail on a real device",
                 lib_path.c_str(), meta.is_64 ? "ELF64" : "ELF32", elf_machine_name(meta.machine),
                 BDS_TARGET_ABI, kLoaderIs64 ? "ELF64" : "ELF32", kLoaderArch);
        }
    } else {
        LOGW("could not parse ELF header/section table of %s", lib_path.c_str());
    }
    LOGI("dlopen(%s, RTLD_NOW|RTLD_LOCAL) ...", lib_path.c_str());
    auto t0 = std::chrono::steady_clock::now();
    void* handle = dlopen(lib_path.c_str(), RTLD_NOW | RTLD_LOCAL);
    if (!handle) {
        const char* e1 = dlerror();
        LOGE("dlopen RTLD_NOW failed: %s", e1 ? e1 : "(null)");
        LOGW("retrying with RTLD_LAZY|RTLD_LOCAL ...");
        handle = dlopen(lib_path.c_str(), RTLD_LAZY | RTLD_LOCAL);
        if (!handle) {
            const char* e2 = dlerror();
            LOGE("dlopen RTLD_LAZY failed: %s", e2 ? e2 : "(null)");
            return 2;
        }
    }
    auto t1 = std::chrono::steady_clock::now();
    double load_ms = std::chrono::duration<double, std::milli>(t1 - t0).count();
    LOGI("dlopen OK: handle=%p, constructors(.init_array) finished in %.1f ms", handle, load_ms);

    // ---- locate load base ----
    std::vector<ModuleInfo> modules;
    dl_iterate_phdr(phdr_collect_cb, &modules);
    uint64_t base = 0;
    size_t lib_size = 0;
    for (const auto& m : modules) {
        if (ends_with(m.path, "/libminecraftpe.so") || m.path == "libminecraftpe.so") {
            base = m.base;
            lib_size = m.size;
            break;
        }
    }
    if (base == 0) {
        LOGE("could not locate libminecraftpe.so in dl_iterate_phdr module list");
        return 3;
    }
    LOGI("libminecraftpe.so load base=0x%llx, mapped span=%zu bytes (0x%zx)",
         static_cast<unsigned long long>(base), lib_size, lib_size);
    LOGI("---- loaded modules matching lib/stub dirs (%zu modules total) ----", modules.size());
    for (const auto& m : modules) {
        if (m.path.empty()) continue;
        bool interesting = m.path.find(opt.lib_dir) == 0 || m.path.find(opt.stub_dir) == 0 ||
                           m.path.find("libminecraftpe") != std::string::npos ||
                           m.path.find("libEGL") != std::string::npos ||
                           m.path.find("libGLESv2") != std::string::npos ||
                           m.path.find("libfmod") != std::string::npos ||
                           m.path.find("libpairipcore") != std::string::npos ||
                           m.path.find("libMallocRedirect") != std::string::npos;
        if (interesting) {
            LOGI("  base=0x%llx size=0x%zx %s", static_cast<unsigned long long>(m.base), m.size, m.path.c_str());
        }
    }

    // ---- exported symbol checks vs recon offsets ----
    LOGI("---- export / offset cross-check ----");
#if defined(__aarch64__)
    struct ExportCheck { const char* sym; uint64_t off; };
    const ExportCheck checks[] = {
        {"JNI_OnLoad", 0x7b9ac0c},
        {"GameActivity_onCreate", 0x74b4938},
        {"GameActivity_register", 0x74b037c},
        {"Java_com_google_androidgamesdk_GameActivity_initializeNativeCode", 0x74b1444},
    };
    for (const auto& c : checks) {
        void* p = dlsym(handle, c.sym);
        uint64_t expect = base + c.off;
        if (p) {
            LOGI("  dlsym(%-66s) = %p  expected base+0x%llx = 0x%llx  %s", c.sym, p,
                 static_cast<unsigned long long>(c.off), static_cast<unsigned long long>(expect),
                 reinterpret_cast<uintptr_t>(p) == expect ? "MATCH" : "MISMATCH");
        } else {
            LOGW("  dlsym(%-66s) = NULL (expected 0x%llx)", c.sym, static_cast<unsigned long long>(expect));
        }
    }
#else
    LOGW("built-in export/offset cross-check skipped on %s: those offsets were derived from the arm64-v8a libminecraftpe.so",
         BDS_TARGET_ABI);
#endif
    const char* hidden_markers[] = {"ServerInstance", "DedicatedServer", "AppPlatform", "RakNet", "Minecraft", "ServerLevel"};
    for (const char* nm : hidden_markers) {
        void* p = dlsym(handle, nm);
        LOGI("  dlsym(\"%s\") = %s", nm, p ? "FOUND" : "null (not exported)");
    }

#if !defined(__aarch64__)
    LOGW("NOTE: built-in recon offsets (recon_offsets.cpp / bds_offsets.json) target the arm64-v8a build;");
    LOGW("      on %s they are printed for reference only. --run/--call-ctor need 32-bit offsets in bds_offsets.json.",
         BDS_TARGET_ABI);
#endif
    LOGI("---- recon offsets relative to load base ----");
    for (const auto& s : bds::builtin_recon_symbols()) {
        uint64_t sym_off = s.offset;
        auto it = off.custom.find(s.name);
        if (it != off.custom.end()) sym_off = it->second;
        else { uint64_t tmp = 0; if (bds::resolve_symbol_offset(off, s.name, tmp)) sym_off = tmp; }
        LOGI("  %-38s off=0x%08llx  runtime=0x%llx", s.name,
             static_cast<unsigned long long>(sym_off),
             static_cast<unsigned long long>(base + sym_off));
    }
    if (have_entry) {
        LOGI("entry selection: '%s' mode=%s offset=0x%llx runtime=0x%llx this_size=0x%zx args_size=0x%zx ret_size=0x%zx",
             off.entry.c_str(), off.entry_mode.c_str(), static_cast<unsigned long long>(entry_offset),
             static_cast<unsigned long long>(base + entry_offset), off.this_size, off.args_size, off.ret_size);
    } else if (opt.run) {
        LOGE("--run requested but no entry offset could be resolved (use --entry-offset 0x... or --entry <name>)");
        return 4;
    }

    // ---- stub verification ----
    if (!opt.no_stubs) {
        verify_stub_symbol("eglGetDisplay");
        verify_stub_symbol("eglGetProcAddress");
        verify_stub_symbol("glGetString");
        verify_stub_symbol("glGetIntegerv");
        verify_stub_symbol("FMOD_System_Create");
        stub_self_test();
    }

    // Confirm which libEGL/libGLESv2/libfmod objects actually got linked in.
    for (const char* son : {"libEGL.so", "libGLESv2.so", "libfmod.so"}) {
        void* h = dlopen(son, RTLD_NOLOAD | RTLD_LAZY);
        if (h) {
            Dl_info di;
            std::memset(&di, 0, sizeof(di));
            if (dladdr(h, &di) && di.dli_fname) LOGI("DT_NEEDED %-12s satisfied by: %s", son, di.dli_fname);
            else LOGI("DT_NEEDED %-12s already loaded (handle=%p)", son, h);
        } else {
            LOGW("DT_NEEDED %-12s not loaded yet? (%s)", son, dlerror());
        }
    }

    LOGI("PROBE OK: libminecraftpe.so is loaded, dependencies + stubs resolved, base=0x%llx",
         static_cast<unsigned long long>(base));

    // ---- experimental jni_gameactivity_host (disabled unless --jni-gameactivity) ----
    if (opt.jni_gameactivity) {
        LOGW("==== experimental jni_gameactivity_host (flag enabled) ====");
        bds::run_jni_gameactivity_host(handle, base, true, opt.jni_gameactivity_call_init, opt.lib_dir);
    }

    // ---- shared state for console + IPC ----
    auto uptime_start = std::chrono::steady_clock::now();
    std::atomic<bool> server_active{false};
    g_server_active = &server_active;
    auto make_console_state = [&]() {
        ConsoleState cs;
        cs.platform = &platform;
        cs.offsets = &off;
        cs.base = base;
        cs.entry = entry_offset;
        cs.entry_name = off.entry;
        cs.entry_mode = off.entry_mode;
        cs.server_active = &server_active;
        cs.log.open(platform.paths().log_dir + "/console.log", std::ios::app);
        return cs;
    };

    // ---- control IPC server (Unix socket + FIFO) ----
    bds::ControlServer ctl;
    bool ctl_started = false;
    if (!opt.no_ipc) {
        bds::ControlCallbacks cb;
        cb.status_json = [&]() -> std::string {
            auto now = std::chrono::steady_clock::now();
            long long uptime_ms = std::chrono::duration_cast<std::chrono::milliseconds>(now - uptime_start).count();
            char buf[1024];
            std::snprintf(buf, sizeof(buf),
                          "{\"ok\":true,\"service\":\"bds_control\",\"pid\":%d,\"mode\":\"%s\","
                          "\"run\":%s,\"serve\":%s,\"server_active\":%s,\"base\":\"0x%llx\","
                          "\"entry\":\"0x%llx\",\"entry_name\":\"%s\",\"entry_mode\":\"%s\","
                          "\"world\":\"%s\",\"data_dir\":\"%s\",\"uptime_ms\":%lld,"
                          "\"pairip\":{\"policy\":\"%s\",\"status\":\"%s\",\"allowed\":%s}}",
                          static_cast<int>(::getpid()), opt.run ? "run" : "probe",
                          opt.run ? "true" : "false", opt.serve ? "true" : "false",
                          server_active.load() ? "true" : "false",
                          static_cast<unsigned long long>(base),
                          static_cast<unsigned long long>(entry_offset),
                          json_escape(off.entry).c_str(), json_escape(off.entry_mode).c_str(),
                          json_escape(platform.world_name()).c_str(), json_escape(opt.data_dir).c_str(),
                          uptime_ms, json_escape(pairip.policy).c_str(),
                          json_escape(pairip.status).c_str(), pairip.allowed ? "true" : "false");
            return buf;
        };
        cb.execute = [&](const std::string& cmd) -> std::string {
            ConsoleState cs = make_console_state();
            LOGI("IPC command: %s", cmd.c_str());
            std::string out = console_eval(cs, bds::trim_copy(cmd));
            std::string resp = "{\"ok\":true,\"output\":\"" + json_escape(out) + "\"}";
            LOGI("IPC command response: %s", resp.c_str());
            return resp;
        };
        cb.on_stop = [&]() {
            LOGW("IPC STOP requested");
            if (g_server_active && g_server_active->load()) {
                LOGW("server call is active and has no live RPC bridge; terminating process");
                std::fflush(nullptr);
                ::_exit(0);
            }
            g_stop_requested.store(true);
            g_console_exit.store(true);
        };
        std::string ipc_err;
        ctl_started = ctl.start(opt.ipc_socket, opt.fifo_path, cb, ipc_err);
        if (!ctl_started) {
            LOGW("control IPC failed to start: %s", ipc_err.c_str());
        } else {
            LOGI("control IPC: socket=%s fifo=%s", opt.ipc_socket.c_str(), opt.fifo_path.c_str());
        }
    }

    if (!opt.run) {
        if (opt.console) {
            ConsoleState cs = make_console_state();
            run_console_loop(cs);
        }
        bool keep_serving = opt.serve;
        if (keep_serving) {
            LOGI("serving IPC (socket=%s fifo=%s); send STOP or SIGTERM to exit ...",
                 ctl_started ? opt.ipc_socket.c_str() : "(disabled)",
                 ctl_started ? opt.fifo_path.c_str() : "(disabled)");
            while (!g_stop_requested.load() && !g_console_exit.load() && !g_signal_stop) {
                ::usleep(100 * 1000);
            }
            LOGI("IPC serve loop exiting (stop=%d console=%d signal=%d)",
                 g_stop_requested.load() ? 1 : 0, g_console_exit.load() ? 1 : 0,
                 static_cast<int>(g_signal_stop));
        }
        ctl.stop();
        return 0;
    }

    // ---- experimental --run ----
    LOGW("==== EXPERIMENTAL --run ====");
    LOGW("Calling 0x%llx (%s, mode %s) with ZERO-FILLED synthetic buffers (this=0x%zx args=0x%zx ret=0x%zx).",
         static_cast<unsigned long long>(base + entry_offset), off.entry.c_str(),
         off.entry_mode.c_str(), off.this_size, off.args_size, off.ret_size);
    LOGW("ServerInstance::initializeServer dereferences this+0x88, this+0x368 (virtual object) and");
    LOGW("args+0x270/0x3f8; a zeroed object graph is expected to fault. Use --call-ctor / adjust offsets");
    LOGW("only if you have reconstructed those objects. See native_bds/README.md.");

    void* this_buf = nullptr;
    void* args_buf = nullptr;
    void* ret_buf = nullptr;
    if (::posix_memalign(&this_buf, 16, off.this_size ? off.this_size : 16) != 0 ||
        ::posix_memalign(&args_buf, 16, off.args_size ? off.args_size : 16) != 0 ||
        ::posix_memalign(&ret_buf, 16, off.ret_size ? off.ret_size : 16) != 0) {
        LOGE("posix_memalign failed");
        return 5;
    }
    std::memset(this_buf, 0, off.this_size);
    std::memset(args_buf, 0, off.args_size);
    std::memset(ret_buf, 0, off.ret_size);

    if (off.call_ctor) {
        uint64_t ctor_off = 0;
        if (bds::resolve_symbol_offset(off, "server_instance_ctor", ctor_off)) {
            LOGW("--call-ctor: invoking server_instance_ctor(this=0x%zx, args=0x%zx) at 0x%llx", off.this_size,
                 off.args_size, static_cast<unsigned long long>(base + ctor_off));
            bds_call_void_this_args(reinterpret_cast<void*>(base + ctor_off), this_buf, args_buf);
            LOGW("--call-ctor returned");
        } else {
            LOGW("--call-ctor: server_instance_ctor offset not available; skipped");
        }
    }

    // --fake-context: minimal stand-in for the 3 context pointers the ctor
    // (0xecc88ec) copies from [x0+0x18] into this+0x120/+0x128/+0x130:
    //   this+0x120 -> object whose byte[0] bit0 must be 1 (guard 0xecca2c0..2cc)
    //   this+0x130 -> object with byte[0x60] flag and [0x58] scratch (0xecca2d0..2dc)
    // this+0x128 is left 0.  Only intended for --run experiments.
    void* fake_ctx_a = nullptr;
    void* fake_ctx_b = nullptr;
    void* fake_var = nullptr;    // args+0x348 -> {void* mask, ..., void* mask_b @+0x18} (hypothesis for 0x11a7cc98)
    void* fake_mask = nullptr;   // [fake_var]      -> qword of 7 flag bits, 0 = no flags
    void* fake_mask_b = nullptr; // [fake_var+0x18] -> qword mask for global experiment list, 0 = no entries
    if (opt.fake_context) {
        if (off.this_size < 0x138) {
            LOGE("--fake-context requires this buffer >= 0x138 bytes (got 0x%zx)", off.this_size);
            std::free(this_buf);
            std::free(args_buf);
            std::free(ret_buf);
            return 5;
        }
        if (off.args_size < 0x350) {
            LOGE("--fake-context requires args buffer >= 0x350 bytes (got 0x%zx)", off.args_size);
            std::free(this_buf);
            std::free(args_buf);
            std::free(ret_buf);
            return 5;
        }
        if (::posix_memalign(&fake_ctx_a, 16, 0x80) != 0 || ::posix_memalign(&fake_ctx_b, 16, 0x100) != 0 ||
            ::posix_memalign(&fake_var, 16, 0x40) != 0 || ::posix_memalign(&fake_mask, 16, 0x10) != 0 ||
            ::posix_memalign(&fake_mask_b, 16, 0x10) != 0) {
            LOGE("--fake-context: posix_memalign failed");
            std::free(this_buf);
            std::free(args_buf);
            std::free(ret_buf);
            return 5;
        }
        std::memset(fake_ctx_a, 0, 0x80);
        std::memset(fake_ctx_b, 0, 0x100);
        std::memset(fake_var, 0, 0x40);
        std::memset(fake_mask, 0, 0x10);
        std::memset(fake_mask_b, 0, 0x10);
        *reinterpret_cast<unsigned char*>(fake_ctx_a) = 1;
        *reinterpret_cast<void**>(fake_var) = fake_mask;
        *reinterpret_cast<void**>(static_cast<unsigned char*>(fake_var) + 0x18) = fake_mask_b;
        *reinterpret_cast<void**>(static_cast<unsigned char*>(this_buf) + 0x120) = fake_ctx_a;
        *reinterpret_cast<void**>(static_cast<unsigned char*>(this_buf) + 0x130) = fake_ctx_b;
        *reinterpret_cast<void**>(static_cast<unsigned char*>(args_buf) + 0x348) = fake_var;
        LOGW("--fake-context: this+0x120=0x%zx (byte0=1), this+0x130=0x%zx (zeroed, +0x60 flag, +0x58 scratch)",
             reinterpret_cast<uintptr_t>(fake_ctx_a), reinterpret_cast<uintptr_t>(fake_ctx_b));
        LOGW("  layout from ctor 0xecc88ec: this+0x120/+0x128/+0x130 <- context+0/+8/+0x10; this+0x128 left null");
        LOGW("  args+0x348=0x%zx -> [0]=0x%zx (flags=0), [+0x18]=0x%zx (global-list mask=0): hypothesis for 0x11a7cc98",
             reinterpret_cast<uintptr_t>(fake_var), reinterpret_cast<uintptr_t>(fake_mask),
             reinterpret_cast<uintptr_t>(fake_mask_b));
        // Evidence for the next branch at 0xecca428..0xecca448 (read-only, .bss globals):
        const auto* gbase = reinterpret_cast<const unsigned char*>(static_cast<uintptr_t>(base));
        uint64_t g40 = 0, g48 = 0, g50 = 0;
        std::memcpy(&g40, gbase + 0x14177540, sizeof(g40));
        std::memcpy(&g48, gbase + 0x14177548, sizeof(g48));
        std::memcpy(&g50, gbase + 0x14177550, sizeof(g50));
        LOGI("--fake-context: runtime globals [0x14177540]=0x%llx [0x14177548]=0x%llx [0x14177550]=0x%llx",
             static_cast<unsigned long long>(g40), static_cast<unsigned long long>(g48),
             static_cast<unsigned long long>(g50));
    }

    server_active.store(true);
    std::thread console_thread;
    if (opt.console) {
        console_thread = std::thread([&]() {
            ConsoleState cs = make_console_state();
            run_console_loop(cs);
        });
    }

    void* fn = reinterpret_cast<void*>(base + entry_offset);
    LOGW("entering 0x%llx ...", static_cast<unsigned long long>(base + entry_offset));
    if (off.entry_mode == "sret_x8") {
        bds_call_sret(fn, this_buf, args_buf, ret_buf, 0, 0);
    } else if (off.entry_mode == "void_this_args") {
        bds_call_void_this_args(fn, this_buf, args_buf);
    } else if (off.entry_mode == "void_this") {
        bds_call_void_this(fn, this_buf);
    } else if (off.entry_mode == "generic") {
        uint64_t regs[8] = {reinterpret_cast<uint64_t>(this_buf), reinterpret_cast<uint64_t>(args_buf),
                            reinterpret_cast<uint64_t>(ret_buf), 0, 0, 0, 0, 0};
        bds_call_generic(fn, regs);
    } else {
        LOGE("unknown entry mode '%s' (supported: sret_x8, void_this_args, void_this, generic)",
             off.entry_mode.c_str());
        server_active.store(false);
        ctl.stop();
        if (console_thread.joinable()) console_thread.join();
        return 6;
    }
    server_active.store(false);
    LOGW("entry returned");
    if (off.ret_size >= 32) {
        LOGI("sret buffer (first 32 bytes):");
        hexdump_line(static_cast<const unsigned char*>(ret_buf), 32);
    }
    ctl.stop();
    if (console_thread.joinable()) {
        if (g_stop_requested.load()) {
            LOGI("stop requested via IPC; exiting without waiting for stdin");
            std::fflush(nullptr);
            ::_exit(0);
        }
        if (!g_console_exit.load()) {
            LOGI("entry returned; console still attached (type 'stop' or Ctrl-D to exit)");
        }
        console_thread.join();
    }
    std::free(fake_ctx_a);
    std::free(fake_ctx_b);
    std::free(fake_var);
    std::free(fake_mask);
    std::free(fake_mask_b);
    std::free(this_buf);
    std::free(args_buf);
    std::free(ret_buf);
    return 0;
}
