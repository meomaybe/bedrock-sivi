// Minimal headless AppPlatform emulation layer for the Android BDS loader.
//
// libminecraftpe.so ships AppPlatform_android (see recon offsets
// 0xb51fb98 / 0xb51fd14 for setStorageDirectory).  The loader cannot inject a
// C++ object into the stripped game's internal object graph, so this class
// reproduces the observable platform state that AppPlatform_android would
// normally establish: storage directories, world path, server.properties,
// assets root and the thread pool sizing.
#pragma once

#include "server_properties.h"

#include <string>
#include <vector>

namespace bds {

struct HeadlessConfig {
    std::string data_root;       // writable app data root (default <base>/data)
    std::string assets_root;     // unpacked APK assets/assets directory (BDS_ASSETS_DIR)
    std::string worlds_root;     // worlds dir override (BDS_WORLDS_DIR, default <data>/games/com.mojang/minecraftWorlds)
    std::string packs_root;      // packs dir override (BDS_PACKS_DIR, default <data>/games/com.mojang)
    std::string config_path;     // server.properties (default <data_root>/server.properties)
    std::string world_override;  // --world overrides level-name from server.properties
    std::string cpu_list;        // performance core list, e.g. "4,5,6,7"
    int nice_value = 0;          // 0 = leave unchanged, -15 = requested in run script
};

struct AppPaths {
    std::string data_root;
    std::string app_data_root;      // <data>/games/com.mojang
    std::string worlds_root;        // <app_data_root>/minecraftWorlds
    std::string world_dir;          // <worlds_root>/<level-name>
    std::string resource_packs_dir; // <app_data_root>/resource_packs
    std::string behavior_packs_dir; // <app_data_root>/behavior_packs
    std::string minecraftpe_dir;    // <app_data_root>/minecraftpe
    std::string assets_root;
    std::string temp_dir;
    std::string cache_dir;
    std::string log_dir;
    std::string config_file;
};

struct ThreadConfig {
    int max_threads = 8;
    int tick_threads = 1;     // main server tick thread
    int network_threads = 2;  // RakNet + HTTP workers
    int worker_threads = 4;   // chunk / IO / pack workers
    int console_threads = 1;
    std::string cpu_list;     // as requested (empty = all cores)
    int nice_value = 0;
};

class AppPlatformHeadless {
public:
    bool init(const HeadlessConfig& cfg, std::string& err);

    const AppPaths& paths() const { return paths_; }
    const ServerProperties& properties() const { return props_; }
    const ThreadConfig& threads() const { return threads_; }
    const HeadlessConfig& config() const { return cfg_; }

    std::string world_name() const { return world_name_; }

    // Human-readable summary printed at startup.
    void log_summary() const;

    // Writes <data_root>/logs/app_platform_headless.json snapshot.
    bool write_runtime_snapshot(std::string& err) const;

private:
    HeadlessConfig cfg_;
    AppPaths paths_;
    ServerProperties props_;
    ThreadConfig threads_;
    std::string world_name_;
};

// Utility: recursive mkdir -p.
bool mkdir_p(const std::string& path, std::string& err);
bool path_exists(const std::string& path);
bool is_directory(const std::string& path);

} // namespace bds
