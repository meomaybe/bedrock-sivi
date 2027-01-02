#include "recon_offsets.h"

#include <cctype>
#include <cerrno>
#include <cstdlib>
#include <fstream>
#include <sstream>

namespace bds {

const std::vector<ReconSymbol>& builtin_recon_symbols() {
    static const std::vector<ReconSymbol> kTable = {
        {"jni_onload", 0x7b9ac0c,
         "int JNI_OnLoad(JavaVM* x0, void* x1)",
         "Exported (dlsym). Logs 'Entering JNI_OnLoad', installs SIGSEGV handler, initializes JavaClassLoader for com/mojang/minecraftpe/MainActivity, returns 0x10004 (JNI_VERSION_1_4)."},
        {"gameactivity_initialize_native", 0x74b1444,
         "void/ptr Java_..._GameActivity_initializeNativeCode(env, clazz, x2..x7)",
         "Exported JNI entry (dlsym). Calls GameActivity_register, then tail-calls 0x74b14b8 (GameActivity glue, allocates 0x278 object, reads ro.build.version.sdk, ALooper_forThread, AAssetManager_fromJava)."},
        {"gameactivity_on_create", 0x74b4938,
         "void GameActivity_onCreate(ANativeActivity* x0, void* savedState x1, size_t x2)",
         "Exported GameActivity glue callback; populates ANativeActivity->callbacks and creates 0x180-byte state."},
        {"app_platform_set_storage_external", 0xb51fb98,
         "void AppPlatform_android::setStorageDirectory(this x0) [External variant]",
         "Logs 'AppPlatform_android::setStorageDirectory - using External dir ({})'; part of AppPlatform_android."},
        {"app_platform_set_storage_appdata", 0xb51fd14,
         "void AppPlatform_android::setStorageDirectory(this x0) [AppData variant]",
         "Logs 'AppPlatform_android::setStorageDirectory - using AppData dir'; called from func 0x7bb1f3c (storage selection)."},
        {"server_instance_factory", 0x8e7588c,
         "sret x8 (returns pointer) << (arg x0)",
         "Allocates 0x3a0 bytes, calls 0xecc88ec(alloc, &stack_obj), stores result pointer through x8 (factory / create candidate)."},
        {"server_instance_ctor", 0xecc88ec,
         "void ctor(this x0 = 0x3a0-byte object, config x1)",
         "Writes vtable 0x1404e378 at [x0]; references 'ServerInstance Thread' (0x21e553b); sets up thread-related members. Candidate ServerInstance constructor."},
        {"server_instance_bootstrap", 0x8e75920,
         "sret x8, args x0..x7",
         "0x29f0 bytes. Prepares startup arguments (packetlimitconfig.json, ...), then calls 0xecca1bc at 0x8e77460. Called only via vtable slot at 0x13a67e40."},
        {"server_instance_initialize_server", 0xecca1bc,
         "sret x8: void ServerInstance::initializeServer(this x0, Arguments* x1)",
         "0x4b08-byte FDE. References profiler tags 'ServerInstance::initializeServer - AssetExtractionCheck / StorageStateCheck / FinalStateCheck' and level storage/pack JSON; forwards x8 to virtual call [vtable+0x48] at 0xeccacf8. This is the default --run entry candidate."},
    };
    return kTable;
}

// ---------- tiny JSON value extractor (sufficient for bds_offsets.json) ----------
static bool json_lookup_raw(const std::string& text, const std::string& key, std::string& out) {
    std::string pat = "\"" + key + "\"";
    size_t pos = 0;
    while ((pos = text.find(pat, pos)) != std::string::npos) {
        size_t i = pos + pat.size();
        while (i < text.size() && std::isspace(static_cast<unsigned char>(text[i]))) ++i;
        if (i >= text.size() || text[i] != ':') { pos = i; continue; }
        ++i;
        while (i < text.size() && std::isspace(static_cast<unsigned char>(text[i]))) ++i;
        if (i >= text.size()) return false;
        if (text[i] == '"') {
            ++i;
            std::string v;
            while (i < text.size() && text[i] != '"') {
                if (text[i] == '\\' && i + 1 < text.size()) {
                    char n = text[i + 1];
                    if (n == 'n') v += '\n';
                    else if (n == 't') v += '\t';
                    else v += n;
                    i += 2;
                } else {
                    v += text[i++];
                }
            }
            out = v;
            return true;
        }
        if (text.compare(i, 4, "true") == 0) { out = "true"; return true; }
        if (text.compare(i, 5, "false") == 0) { out = "false"; return true; }
        if (text.compare(i, 4, "null") == 0) { out = "null"; return true; }
        size_t j = i;
        while (j < text.size() && (std::isalnum(static_cast<unsigned char>(text[j])) ||
                                   text[j] == 'x' || text[j] == 'X' || text[j] == '-' ||
                                   text[j] == '+' || text[j] == '.')) ++j;
        if (j == i) return false;
        out = text.substr(i, j - i);
        return true;
    }
    return false;
}

static bool parse_u64(const std::string& s, uint64_t& out) {
    if (s.empty() || s[0] == '-' ||
        std::isspace(static_cast<unsigned char>(s[0]))) {
        return false;
    }
    char* end = nullptr;
    errno = 0;
    unsigned long long v = std::strtoull(s.c_str(), &end, 0);
    if (errno == ERANGE || end == s.c_str() || *end != '\0') return false;
    out = static_cast<uint64_t>(v);
    return true;
}

static bool parse_size(const std::string& s, size_t& out) {
    uint64_t v = 0;
    if (!parse_u64(s, v) || v > static_cast<uint64_t>(SIZE_MAX)) return false;
    out = static_cast<size_t>(v);
    return true;
}

bool load_offsets_file(const std::string& path, OffsetsConfig& cfg, std::string& err) {
    std::ifstream in(path);
    if (!in) {
        err = "cannot open offsets file: " + path;
        return false;
    }
    std::ostringstream ss;
    ss << in.rdbuf();
    std::string text = ss.str();
    cfg.source_file = path;

    std::string v;
    if (json_lookup_raw(text, "entry", v) && v != "null") cfg.entry = v;
    if (json_lookup_raw(text, "entry_mode", v)) cfg.entry_mode = v;
    uint64_t num = 0;
    if (json_lookup_raw(text, "this_size", v)) parse_size(v, cfg.this_size);
    if (json_lookup_raw(text, "args_size", v)) parse_size(v, cfg.args_size);
    if (json_lookup_raw(text, "ret_size", v)) parse_size(v, cfg.ret_size);
    if (json_lookup_raw(text, "call_ctor", v)) cfg.call_ctor = (v == "true" || v == "1");
    // Every entry in the built-in table can be overridden by name; the value is a hex string.
    for (const auto& rs : builtin_recon_symbols()) {
        if (json_lookup_raw(text, rs.name, v)) {
            if (parse_u64(v, num)) cfg.custom[rs.name] = num;
        }
    }
    return true;
}

bool resolve_symbol_offset(const OffsetsConfig& cfg, const std::string& name, uint64_t& out) {
    auto it = cfg.custom.find(name);
    if (it != cfg.custom.end()) {
        out = it->second;
        return true;
    }
    for (const auto& rs : builtin_recon_symbols()) {
        if (name == rs.name) {
            out = rs.offset;
            return true;
        }
    }
    return false;
}

} // namespace bds
