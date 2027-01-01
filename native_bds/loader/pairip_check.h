// pairip_check.h - pre-dlopen audit for libpairipcore.so / PairIP protection.
//
// libminecraftpe.so has DT_NEEDED libpairipcore.so (608.120 bytes, SHA-256
// 816226fe9006702bc85e0524be19962ed734993db1b59f178af8b6a5c89599a2).
// libpairipcore exports JNI_OnLoad, JNI_OnUnload, ExecuteProgram and has its own
// .init_array (7 constructors) that run inside dlopen() of libminecraftpe.so.
//
// This module does NOT bypass or patch PairIP.  It performs an honest
// pre-flight audit and selects a policy:
//   warn   (default): log risks, continue dlopen()
//   strict          : refuse dlopen() when the runtime context is not an app/JNI
//                     process (no JNIEnv, running from /data/local/tmp) or when
//                     libpairipcore.so fingerprint/exports do not match
//   off             : skip the audit entirely (dangerous)
#pragma once

#include <string>

namespace bds {

struct PairipReport {
    std::string policy = "warn";       // warn | strict | off
    std::string status = "unknown";    // ok | warn | blocked | skipped
    std::string path;
    bool present = false;
    uint64_t file_size = 0;
    std::string sha256;
    bool sha_match = false;
    bool exports_ok = false;
    unsigned init_array_entries = 0;
    bool jni_env_present = false;
    bool synthetic_jni_env = false;
    bool app_context = false;
    bool allowed = true;
    std::string verdict;               // human readable summary
    std::string risks;                 // semicolon separated risk list

    std::string to_json() const;
};

// Runs the audit.  `jni_env_present`/`synthetic_jni_env` describe the host
// environment the loader is about to provide; `app_context` should be true only
// when the process runs inside an Android app sandbox (not /data/local/tmp).
PairipReport run_pairip_check(const std::string& lib_dir, const std::string& policy,
                              bool jni_env_present, bool synthetic_jni_env,
                              bool app_context);
void log_pairip_report(const PairipReport& r);

} // namespace bds
