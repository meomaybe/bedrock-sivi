#include "pairip_check.h"

#include "bds_log.h"
#include "common/sha256.h"

#include <cstdio>
#include <cstring>
#include <elf.h>
#include <fstream>
#include <set>
#include <sys/stat.h>
#include <vector>

namespace bds {

namespace {

constexpr const char* kExpectedSha256 =
    "816226fe9006702bc85e0524be19962ed734993db1b59f178af8b6a5c89599a2";
constexpr uint64_t kExpectedSize = 608120;

std::string json_escape(const std::string& s) {
    std::string o;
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

struct ElfAudit {
    bool ok = false;
    std::set<std::string> exports;
    unsigned init_entries = 0;
};

template <typename Ehdr, typename Shdr, typename Sym>
bool audit_elf_class(std::ifstream& in, const Ehdr& eh, bool is64, ElfAudit& a) {
    if (eh.e_shnum == 0 || eh.e_shstrndx >= eh.e_shnum) return false;
    std::vector<Shdr> sh(eh.e_shnum);
    in.seekg(static_cast<std::streamoff>(eh.e_shoff), std::ios::beg);
    in.read(reinterpret_cast<char*>(sh.data()), static_cast<std::streamsize>(sh.size() * sizeof(Shdr)));
    if (!in) return false;
    std::vector<char> shstr(sh[eh.e_shstrndx].sh_size);
    in.seekg(static_cast<std::streamoff>(sh[eh.e_shstrndx].sh_offset), std::ios::beg);
    in.read(shstr.data(), static_cast<std::streamsize>(shstr.size()));
    if (!in) return false;

    const size_t ptr_size = is64 ? 8 : 4;
    int dynsym_idx = -1, dynstr_idx = -1;
    for (unsigned i = 0; i < eh.e_shnum; ++i) {
        if (sh[i].sh_name >= shstr.size()) continue;
        const char* name = shstr.data() + sh[i].sh_name;
        if (std::strcmp(name, ".init_array") == 0) a.init_entries = static_cast<unsigned>(sh[i].sh_size / ptr_size);
        else if (std::strcmp(name, ".dynsym") == 0) dynsym_idx = static_cast<int>(i);
        else if (std::strcmp(name, ".dynstr") == 0) dynstr_idx = static_cast<int>(i);
    }
    if (dynsym_idx < 0 || dynstr_idx < 0) return true;  // valid parse, just no exports
    const Shdr& symsh = sh[dynsym_idx];
    const Shdr& strsh = sh[dynstr_idx];
    std::vector<Sym> syms(symsh.sh_size / sizeof(Sym));
    in.seekg(static_cast<std::streamoff>(symsh.sh_offset), std::ios::beg);
    in.read(reinterpret_cast<char*>(syms.data()), static_cast<std::streamsize>(syms.size() * sizeof(Sym)));
    std::vector<char> strs(strsh.sh_size);
    in.seekg(static_cast<std::streamoff>(strsh.sh_offset), std::ios::beg);
    in.read(strs.data(), static_cast<std::streamsize>(strs.size()));
    if (!in) return false;
    for (const auto& s : syms) {
        if (s.st_shndx == SHN_UNDEF || s.st_name == 0 || s.st_name >= strs.size()) continue;
        const unsigned char bind = ELF64_ST_BIND(s.st_info);  // same encoding as ELF32_ST_BIND
        if (bind != STB_GLOBAL && bind != STB_WEAK) continue;
        a.exports.insert(std::string(strs.data() + s.st_name));
    }
    return true;
}

ElfAudit audit_elf(const std::string& path) {
    ElfAudit a;
    std::ifstream in(path, std::ios::binary);
    if (!in) return a;
    unsigned char ident[EI_NIDENT];
    in.read(reinterpret_cast<char*>(ident), EI_NIDENT);
    if (!in || std::memcmp(ident, ELFMAG, SELFMAG) != 0) return a;
    in.seekg(0, std::ios::beg);
    bool parsed = false;
    if (ident[EI_CLASS] == ELFCLASS64) {
        Elf64_Ehdr eh;
        in.read(reinterpret_cast<char*>(&eh), sizeof(eh));
        if (!in) return a;
        parsed = audit_elf_class<Elf64_Ehdr, Elf64_Shdr, Elf64_Sym>(in, eh, true, a);
    } else if (ident[EI_CLASS] == ELFCLASS32) {
        Elf32_Ehdr eh;
        in.read(reinterpret_cast<char*>(&eh), sizeof(eh));
        if (!in) return a;
        parsed = audit_elf_class<Elf32_Ehdr, Elf32_Shdr, Elf32_Sym>(in, eh, false, a);
    }
    a.ok = parsed;
    return a;
}

} // namespace

std::string PairipReport::to_json() const {
    auto b = [](bool v) { return v ? "true" : "false"; };
    std::string o = "{";
    o += "\"policy\":\"" + json_escape(policy) + "\"";
    o += ",\"status\":\"" + json_escape(status) + "\"";
    o += ",\"path\":\"" + json_escape(path) + "\"";
    o += ",\"present\":" + std::string(b(present));
    o += ",\"file_size\":" + std::to_string(file_size);
    o += ",\"sha256\":\"" + json_escape(sha256) + "\"";
    o += ",\"sha_match\":" + std::string(b(sha_match));
    o += ",\"exports_ok\":" + std::string(b(exports_ok));
    o += ",\"init_array_entries\":" + std::to_string(init_array_entries);
    o += ",\"jni_env_present\":" + std::string(b(jni_env_present));
    o += ",\"synthetic_jni_env\":" + std::string(b(synthetic_jni_env));
    o += ",\"app_context\":" + std::string(b(app_context));
    o += ",\"allowed\":" + std::string(b(allowed));
    o += ",\"verdict\":\"" + json_escape(verdict) + "\"";
    o += ",\"risks\":\"" + json_escape(risks) + "\"}";
    return o;
}

PairipReport run_pairip_check(const std::string& lib_dir, const std::string& policy,
                              bool jni_env_present, bool synthetic_jni_env,
                              bool app_context) {
    PairipReport r;
    r.policy = policy.empty() ? "warn" : policy;
    r.jni_env_present = jni_env_present;
    r.synthetic_jni_env = synthetic_jni_env;
    r.app_context = app_context;
    r.path = lib_dir + "/libpairipcore.so";

    if (r.policy == "off" || r.policy == "skip") {
        r.status = "skipped";
        r.allowed = true;
        r.verdict = "pairip_check disabled by policy=off";
        return r;
    }

    struct stat st;
    r.present = (::stat(r.path.c_str(), &st) == 0 && S_ISREG(st.st_mode));
    if (r.present) {
        r.file_size = static_cast<uint64_t>(st.st_size);
        bool ok = false;
        r.sha256 = bds_common::sha256_file(r.path, &ok);
        r.sha_match = ok && r.sha256 == kExpectedSha256;
        ElfAudit ea = audit_elf(r.path);
        r.init_array_entries = ea.init_entries;
        r.exports_ok = ea.ok && ea.exports.count("JNI_OnLoad") && ea.exports.count("JNI_OnUnload") &&
                       ea.exports.count("ExecuteProgram");
    }

    std::vector<std::string> risks;
    if (!r.present) risks.push_back("libpairipcore.so missing (libminecraftpe.so DT_NEEDED it)");
    else {
        if (!r.sha_match) risks.push_back("libpairipcore.so SHA-256 differs from analyzed build");
        if (r.file_size != kExpectedSize) risks.push_back("libpairipcore.so size differs from analyzed build (608120)");
        if (!r.exports_ok) risks.push_back("libpairipcore exports JNI_OnLoad/JNI_OnUnload/ExecuteProgram not all present");
        if (r.init_array_entries > 0)
            risks.push_back("libpairipcore .init_array has " + std::to_string(r.init_array_entries) +
                            " constructors that execute inside dlopen()");
    }
    if (!r.jni_env_present)
        risks.push_back("no JNIEnv/JavaVM in this process (JNI_OnLoad/PairIP VM checks cannot run)");
    else if (r.synthetic_jni_env)
        risks.push_back("JNIEnv is a synthetic stub table, not a real ART JNIEnv");
    if (!r.app_context)
        risks.push_back("process is not running inside the Bedrock app sandbox (installed APK signature/package context absent)");
    risks.push_back("PairIP anti-tamper may abort with SIGILL/SIGSEGV/SIGABRT when constructors or JNI_OnLoad run");

    for (size_t i = 0; i < risks.size(); ++i) {
        if (i) r.risks += "; ";
        r.risks += risks[i];
    }

    bool fatal_mismatch = !r.present || !r.sha_match || !r.exports_ok;
    bool env_mismatch = !r.jni_env_present || r.synthetic_jni_env || !r.app_context;
    if (r.policy == "strict") {
        if (fatal_mismatch || env_mismatch) {
            r.allowed = false;
            r.status = "blocked";
            r.verdict = "strict policy blocked dlopen(): runtime is not a verified app/JNI environment for PairIP";
        } else {
            r.allowed = true;
            r.status = "ok";
            r.verdict = "strict policy: fingerprint + real JNI app context verified";
        }
    } else {
        r.allowed = true;
        if (fatal_mismatch || env_mismatch) {
            r.status = "warn";
            r.verdict = "warn policy: dlopen() allowed with PairIP risks (crash/SIGILL possible)";
        } else {
            r.status = "ok";
            r.verdict = "pairip audit passed";
        }
    }
    return r;
}

void log_pairip_report(const PairipReport& r) {
    if (r.status == "blocked") {
        LOGE("pairip_check: %s", r.verdict.c_str());
    } else if (r.status == "ok") {
        LOGI("pairip_check: %s (sha256=%s init_array=%u jni=%d synthetic=%d app_ctx=%d)",
             r.verdict.c_str(), r.sha256.c_str(), r.init_array_entries,
             r.jni_env_present ? 1 : 0, r.synthetic_jni_env ? 1 : 0, r.app_context ? 1 : 0);
    } else {
        LOGW("pairip_check: %s", r.verdict.c_str());
        LOGW("  policy=%s path=%s size=%llu sha_match=%d exports_ok=%d init_array=%u",
             r.policy.c_str(), r.path.c_str(), static_cast<unsigned long long>(r.file_size),
             r.sha_match ? 1 : 0, r.exports_ok ? 1 : 0, r.init_array_entries);
        LOGW("  jni_env=%d synthetic=%d app_context=%d", r.jni_env_present ? 1 : 0,
             r.synthetic_jni_env ? 1 : 0, r.app_context ? 1 : 0);
        LOGW("  risks: %s", r.risks.c_str());
    }
}

} // namespace bds
