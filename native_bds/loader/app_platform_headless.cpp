#include "app_platform_headless.h"
#include "bds_log.h"

#include <algorithm>
#include <cerrno>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <fstream>
#include <initializer_list>
#include <sstream>
#include <stdlib.h>
#include <sys/stat.h>
#include <sys/types.h>
#include <unistd.h>

namespace bds {

static std::string json_escape(const std::string& s) {
    std::string o;
    o.reserve(s.size() + 8);
    for (char c : s) {
        switch (c) {
            case '\\': o += "\\\\"; break;
            case '"': o += "\\\""; break;
            case '\n': o += "\\n"; break;
            case '\r': o += "\\r"; break;
            case '\t': o += "\\t"; break;
            default:
                if (static_cast<unsigned char>(c) < 0x20) {
                    char b[8];
                    snprintf(b, sizeof(b), "\\u%04x", c);
                    o += b;
                } else {
                    o += c;
                }
        }
    }
    return o;
}

bool path_exists(const std::string& path) {
    struct stat st;
    return ::stat(path.c_str(), &st) == 0;
}

bool is_directory(const std::string& path) {
    struct stat st;
    return ::stat(path.c_str(), &st) == 0 && S_ISDIR(st.st_mode);
}

bool mkdir_p(const std::string& path, std::string& err) {
    if (path.empty()) return true;
    if (is_directory(path)) return true;
    std::string cur;
    size_t i = 0;
    if (path[0] == '/') {
        cur = "/";
        i = 1;
    }
    while (i <= path.size()) {
        size_t j = path.find('/', i);
        std::string part = (j == std::string::npos) ? path.substr(i) : path.substr(i, j - i);
        if (!part.empty()) {
            if (!cur.empty() && cur.back() != '/') cur += '/';
            cur += part;
            if (!is_directory(cur)) {
                if (::mkdir(cur.c_str(), 0755) != 0 && errno != EEXIST) {
                    err = "mkdir(" + cur + ") failed: " + std::strerror(errno);
                    return false;
                }
            }
        }
        if (j == std::string::npos) break;
        i = j + 1;
    }
    return true;
}

static std::string sanitize_world_name(const std::string& in) {
    std::string out;
    out.reserve(in.size());
    for (unsigned char c : in) {
        if (c == '/' || c == '\\' || c == ':' || c == '*' || c == '?' || c == '"' ||
            c == '<' || c == '>' || c == '|' || c < 0x20) {
            out += '_';
        } else {
            out += static_cast<char>(c);
        }
    }
    // strip leading/trailing dots and spaces
    while (!out.empty() && (out.front() == '.' || out.front() == ' ')) out.erase(out.begin());
    while (!out.empty() && (out.back() == '.' || out.back() == ' ')) out.pop_back();
    if (out.empty()) out = "Bedrock level";
    return out;
}

bool AppPlatformHeadless::init(const HeadlessConfig& cfg, std::string& err) {
    cfg_ = cfg;
    if (cfg_.data_root.empty()) {
        err = "data root is empty";
        return false;
    }
    if (cfg_.config_path.empty()) cfg_.config_path = cfg_.data_root + "/server.properties";

    paths_.data_root = cfg_.data_root;
    paths_.config_file = cfg_.config_path;
    paths_.app_data_root = cfg_.data_root + "/games/com.mojang";
    paths_.worlds_root = cfg_.worlds_root.empty()
                             ? (paths_.app_data_root + "/minecraftWorlds")
                             : cfg_.worlds_root;
    if (cfg_.packs_root.empty()) {
        paths_.resource_packs_dir = paths_.app_data_root + "/resource_packs";
        paths_.behavior_packs_dir = paths_.app_data_root + "/behavior_packs";
    } else {
        paths_.resource_packs_dir = cfg_.packs_root + "/resource_packs";
        paths_.behavior_packs_dir = cfg_.packs_root + "/behavior_packs";
    }
    paths_.minecraftpe_dir = paths_.app_data_root + "/minecraftpe";
    paths_.assets_root = cfg_.assets_root.empty() ? (cfg_.data_root + "/assets") : cfg_.assets_root;
    paths_.temp_dir = cfg_.data_root + "/tmp";
    paths_.cache_dir = cfg_.data_root + "/cache";
    paths_.log_dir = cfg_.data_root + "/logs";

    // Ensure parent of data_root and data_root exist first.
    for (const std::string& d : {paths_.data_root, paths_.app_data_root, paths_.worlds_root,
                                 paths_.resource_packs_dir, paths_.behavior_packs_dir,
                                 paths_.minecraftpe_dir, paths_.temp_dir, paths_.cache_dir,
                                 paths_.log_dir}) {
        if (!mkdir_p(d, err)) return false;
    }

    // Ensure config file's parent exists, then load (or create defaults).
    size_t slash = paths_.config_file.find_last_of('/');
    if (slash != std::string::npos) {
        if (!mkdir_p(paths_.config_file.substr(0, slash), err)) return false;
    }
    props_ = ServerProperties::load_or_create(paths_.config_file);

    world_name_ = cfg_.world_override.empty() ? props_.get("level-name", "Bedrock level")
                                              : cfg_.world_override;
    if (world_name_.empty()) world_name_ = "Bedrock level";
    world_name_ = sanitize_world_name(world_name_);
    paths_.world_dir = paths_.worlds_root + "/" + world_name_;
    if (!mkdir_p(paths_.world_dir, err)) return false;

    // Thread configuration (mirrors how the dedicated server sizes its pools).
    threads_.max_threads = std::max(1, std::min(256, props_.get_int("max-threads", 8)));
    threads_.tick_threads = 1;
    threads_.network_threads = 2;
    threads_.console_threads = 1;
    threads_.worker_threads = std::max(2, threads_.max_threads - threads_.network_threads - threads_.tick_threads);
    threads_.cpu_list = cfg_.cpu_list;
    threads_.nice_value = cfg_.nice_value;

    // Publish emulated platform state to the environment so that the library
    // (or an instrumentation shim) can discover the same paths.
    ::setenv("HOME", paths_.data_root.c_str(), 1);
    ::setenv("TMPDIR", paths_.temp_dir.c_str(), 1);
    ::setenv("XDG_CACHE_HOME", paths_.cache_dir.c_str(), 1);
    ::setenv("BDS_DATA_DIR", paths_.data_root.c_str(), 1);
    ::setenv("BDS_APP_DATA_DIR", paths_.app_data_root.c_str(), 1);
    ::setenv("BDS_WORLDS_DIR", paths_.worlds_root.c_str(), 1);
    ::setenv("BDS_WORLDS_ROOT", paths_.worlds_root.c_str(), 1);
    ::setenv("BDS_WORLD_DIR", paths_.world_dir.c_str(), 1);
    ::setenv("BDS_RESOURCE_PACKS_DIR", paths_.resource_packs_dir.c_str(), 1);
    ::setenv("BDS_BEHAVIOR_PACKS_DIR", paths_.behavior_packs_dir.c_str(), 1);
    ::setenv("BDS_LEVEL_NAME", world_name_.c_str(), 1);
    ::setenv("BDS_ASSETS_DIR", paths_.assets_root.c_str(), 1);
    ::setenv("BDS_SERVER_PORT", props_.get("server-port", "19132").c_str(), 1);
    ::setenv("BDS_MAX_THREADS", std::to_string(threads_.max_threads).c_str(), 1);
    if (!threads_.cpu_list.empty()) ::setenv("BDS_CPU_LIST", threads_.cpu_list.c_str(), 1);

    return true;
}

void AppPlatformHeadless::log_summary() const {
    LOGI("---- Headless AppPlatform (loader-side emulation) ----");
    LOGI("  data root          : %s", paths_.data_root.c_str());
    LOGI("  app data (com.mojang): %s", paths_.app_data_root.c_str());
    LOGI("  world name         : %s", world_name_.c_str());
    LOGI("  world dir          : %s", paths_.world_dir.c_str());
    LOGI("  resource_packs     : %s", paths_.resource_packs_dir.c_str());
    LOGI("  behavior_packs     : %s", paths_.behavior_packs_dir.c_str());
    LOGI("  assets root        : %s%s", paths_.assets_root.c_str(),
         is_directory(paths_.assets_root) ? "" : "  (MISSING - push APK assets/assets here)");
    LOGI("  server.properties  : %s", paths_.config_file.c_str());
    LOGI("  temp / cache / log : %s | %s | %s", paths_.temp_dir.c_str(),
         paths_.cache_dir.c_str(), paths_.log_dir.c_str());
    LOGI("  threads            : max=%d tick=%d net=%d worker=%d console=%d cpu_list=%s nice=%d",
         threads_.max_threads, threads_.tick_threads, threads_.network_threads,
         threads_.worker_threads, threads_.console_threads,
         threads_.cpu_list.empty() ? "(all)" : threads_.cpu_list.c_str(), threads_.nice_value);
    LOGI("  server.properties  : name='%s' gamemode=%s difficulty=%s max-players=%d online-mode=%s port=%s/%s allow-list=%s allow-cheats=%s level-seed='%s'",
         props_.get("server-name").c_str(), props_.get("gamemode").c_str(),
         props_.get("difficulty").c_str(), props_.get_int("max-players", 10),
         props_.get_bool("online-mode", true) ? "true" : "false",
         props_.get("server-port").c_str(), props_.get("server-portv6").c_str(),
         props_.get_bool("allow-list", false) ? "true" : "false",
         props_.get_bool("allow-cheats", false) ? "true" : "false",
         props_.get("level-seed").c_str());
}

bool AppPlatformHeadless::write_runtime_snapshot(std::string& err) const {
    std::string out_path = paths_.log_dir + "/app_platform_headless.json";
    std::ofstream out(out_path, std::ios::binary | std::ios::trunc);
    if (!out) {
        err = "cannot write " + out_path;
        return false;
    }
    out << "{\n";
    out << "  \"data_root\": \"" << json_escape(paths_.data_root) << "\",\n";
    out << "  \"app_data_root\": \"" << json_escape(paths_.app_data_root) << "\",\n";
    out << "  \"world_name\": \"" << json_escape(world_name_) << "\",\n";
    out << "  \"world_dir\": \"" << json_escape(paths_.world_dir) << "\",\n";
    out << "  \"worlds_root\": \"" << json_escape(paths_.worlds_root) << "\",\n";
    out << "  \"resource_packs_dir\": \"" << json_escape(paths_.resource_packs_dir) << "\",\n";
    out << "  \"behavior_packs_dir\": \"" << json_escape(paths_.behavior_packs_dir) << "\",\n";
    out << "  \"assets_root\": \"" << json_escape(paths_.assets_root) << "\",\n";
    out << "  \"temp_dir\": \"" << json_escape(paths_.temp_dir) << "\",\n";
    out << "  \"cache_dir\": \"" << json_escape(paths_.cache_dir) << "\",\n";
    out << "  \"log_dir\": \"" << json_escape(paths_.log_dir) << "\",\n";
    out << "  \"config_file\": \"" << json_escape(paths_.config_file) << "\",\n";
    out << "  \"threads\": {\"max\": " << threads_.max_threads
        << ", \"tick\": " << threads_.tick_threads
        << ", \"network\": " << threads_.network_threads
        << ", \"worker\": " << threads_.worker_threads
        << ", \"console\": " << threads_.console_threads
        << ", \"cpu_list\": \"" << json_escape(threads_.cpu_list) << "\""
        << ", \"nice\": " << threads_.nice_value << "},\n";
    out << "  \"properties\": {\n";
    bool first = true;
    for (const auto& kv : props_.all()) {
        if (!first) out << ",\n";
        first = false;
        out << "    \"" << json_escape(kv.first) << "\": \"" << json_escape(kv.second) << "\"";
    }
    out << "\n  }\n}\n";
    if (!out.good()) {
        err = "write failed: " + out_path;
        return false;
    }
    return true;
}

} // namespace bds
