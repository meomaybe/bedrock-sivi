// jni_host.h - experimental "jni_gameactivity_host" harness.
//
// The real server bootstrap lives behind GameActivity/JNI: JNI_OnLoad requires
// a valid JNIEnv* and GameActivity_initializeNativeCode requires an Android
// Activity + JNI strings + Surface.  Without a real app process we cannot
// construct those objects.  This harness provides:
//   * a synthetic JNIEnv/JavaVM function table (JNIEnv entries return 0;
//     JavaVM GetEnv/AttachCurrentThread return the synthetic JNIEnv*)
//   * a fake ANativeWindow buffer (opaque, not a real Surface)
//   * optional invocation of libminecraftpe.so's JNI_OnLoad and, with an extra
//     dangerous flag, Java_...GameActivity_initializeNativeCode with null args.
//
// ENABLE ONLY FOR EXPERIMENTS: calls can crash or trigger PairIP checks.
#pragma once

#include <jni.h>
#include <string>

namespace bds {

struct JniHostResult {
    bool env_ready = false;
    bool avm_ready = false;
    bool jni_onload_called = false;
    jint jni_onload_result = -1;
    bool gameactivity_init_called = false;
    uintptr_t fake_anativewindow = 0;
    std::string note;
};

JniHostResult run_jni_gameactivity_host(void* lib_handle, uint64_t load_base,
                                        bool call_jni_onload,
                                        bool call_gameactivity_initialize,
                                        const std::string& lib_dir);

} // namespace bds
