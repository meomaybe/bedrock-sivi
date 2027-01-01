#include "jni_host.h"

#include "bds_log.h"

#include <cstdint>
#include <cstring>
#include <dlfcn.h>

namespace bds {

JavaVM* bds_fake_java_vm();

namespace {

// All synthetic JNI entries point here.  AAPCS64 returns x0=0 / AAPCS32 returns r0=0
// (null / false / 0).
extern "C" uintptr_t bds_jni_stub_return_zero() { return 0; }

extern "C" jint bds_jni_stub_get_version(JNIEnv*) { return JNI_VERSION_1_6; }

extern "C" jint bds_jni_stub_get_javavm(JNIEnv*, JavaVM** vm) {
    if (vm) *vm = bds_fake_java_vm();
    return JNI_OK;
}

JNINativeInterface g_jni_table;
JNIInvokeInterface g_vm_table;
const JNINativeInterface* g_env_slot = &g_jni_table;
const JNIInvokeInterface* g_vm_slot = &g_vm_table;
alignas(16) unsigned char g_fake_anativewindow[256];

// The synthetic JavaVM must return a usable JNIEnv* from GetEnv /
// AttachCurrentThread; otherwise libminecraftpe's EnvHolder helper
// (0x136e39a8) stores NULL and crashes at 0x136e3e70 (`ldr x8,[x19]`).
extern "C" jint bds_jni_stub_get_env(JavaVM* vm, void** penv, jint version) {
    (void)vm;
    (void)version;
    if (penv) *penv = const_cast<JNINativeInterface**>(&g_env_slot);
    return JNI_OK;
}

extern "C" jint bds_jni_stub_attach_current_thread(JavaVM* vm, JNIEnv** penv, void* args) {
    (void)vm;
    (void)args;
    if (penv) *penv = reinterpret_cast<JNIEnv*>(const_cast<JNINativeInterface**>(&g_env_slot));
    return JNI_OK;
}

extern "C" jint bds_jni_stub_detach_current_thread(JavaVM* vm) {
    (void)vm;
    return JNI_OK;
}

extern "C" jint bds_jni_stub_destroy_java_vm(JavaVM* vm) {
    (void)vm;
    return JNI_OK;
}

void init_tables() {
    uintptr_t* jni_slots = reinterpret_cast<uintptr_t*>(&g_jni_table);
    for (size_t i = 0; i < sizeof(g_jni_table) / sizeof(uintptr_t); ++i) {
        jni_slots[i] = reinterpret_cast<uintptr_t>(&bds_jni_stub_return_zero);
    }
    g_jni_table.GetVersion = &bds_jni_stub_get_version;
    g_jni_table.GetJavaVM = &bds_jni_stub_get_javavm;
    uintptr_t* vm_slots = reinterpret_cast<uintptr_t*>(&g_vm_table);
    for (size_t i = 0; i < sizeof(g_vm_table) / sizeof(uintptr_t); ++i) {
        vm_slots[i] = reinterpret_cast<uintptr_t>(&bds_jni_stub_return_zero);
    }
    g_vm_table.DestroyJavaVM = &bds_jni_stub_destroy_java_vm;
    g_vm_table.AttachCurrentThread = &bds_jni_stub_attach_current_thread;
    g_vm_table.DetachCurrentThread = &bds_jni_stub_detach_current_thread;
    g_vm_table.GetEnv = &bds_jni_stub_get_env;
    g_vm_table.AttachCurrentThreadAsDaemon = &bds_jni_stub_attach_current_thread;
    std::memset(g_fake_anativewindow, 0, sizeof(g_fake_anativewindow));
}

} // namespace

JavaVM* bds_fake_java_vm() {
    // In C++ the JavaVM*/JNIEnv* ABI is a pointer to a struct whose first word
    // is a pointer to the function table.
    return reinterpret_cast<JavaVM*>(const_cast<JNIInvokeInterface**>(&g_vm_slot));
}

JniHostResult run_jni_gameactivity_host(void* lib_handle, uint64_t load_base,
                                        bool call_jni_onload,
                                        bool call_gameactivity_initialize,
                                        const std::string& lib_dir) {
    JniHostResult r;
    init_tables();
    r.env_ready = true;
    r.avm_ready = true;
    r.fake_anativewindow = reinterpret_cast<uintptr_t>(g_fake_anativewindow);

    JNIEnv* env = reinterpret_cast<JNIEnv*>(const_cast<JNINativeInterface**>(&g_env_slot));
    JavaVM* vm = bds_fake_java_vm();

    LOGW("==== jni_gameactivity_host harness ====");
    LOGW("lib_dir=%s handle=%p base=0x%llx", lib_dir.c_str(), lib_handle,
         static_cast<unsigned long long>(load_base));
    LOGW("synthetic JNIEnv*=%p JavaVM*=%p (all JNI entries return 0); fake ANativeWindow=%p",
         static_cast<void*>(env), static_cast<void*>(vm), static_cast<void*>(g_fake_anativewindow));
    LOGW("NOTE: this is NOT a real ART JNIEnv/Activity/Surface; GameActivity bootstrap cannot complete.");

    void* jni_onload = dlsym(lib_handle, "JNI_OnLoad");
#if defined(__aarch64__)
    LOGW("dlsym(JNI_OnLoad) = %p (expected base+0x7b9ac0c = 0x%llx)", jni_onload,
         static_cast<unsigned long long>(load_base + 0x7b9ac0c));
#else
    LOGW("dlsym(JNI_OnLoad) = %p (arm64-only offset 0x7b9ac0c not applicable on 32-bit)", jni_onload);
#endif

    if (call_jni_onload) {
        if (!jni_onload) {
            r.note = "JNI_OnLoad export not found";
            LOGE("%s", r.note.c_str());
        } else {
            LOGW("calling synthetic-register JNI_OnLoad(vm=%p, nullptr) ...", static_cast<void*>(vm));
            auto fn = reinterpret_cast<jint (*)(JavaVM*, void*)>(jni_onload);
            r.jni_onload_called = true;
            r.jni_onload_result = fn(vm, nullptr);
            LOGW("JNI_OnLoad returned 0x%x (%d)", static_cast<unsigned>(r.jni_onload_result),
                 static_cast<int>(r.jni_onload_result));
            r.note = "JNI_OnLoad called with synthetic JNIEnv";
        }
    } else {
        LOGW("JNI_OnLoad invocation disabled (--jni-gameactivity not set)");
        r.note = "harness initialized only";
    }

    const char* init_sym = "Java_com_google_androidgamesdk_GameActivity_initializeNativeCode";
    void* init_fn = dlsym(lib_handle, init_sym);
#if defined(__aarch64__)
    LOGW("dlsym(%s) = %p (expected base+0x74b1444 = 0x%llx)", init_sym, init_fn,
         static_cast<unsigned long long>(load_base + 0x74b1444));
#else
    LOGW("dlsym(%s) = %p (arm64-only offset 0x74b1444 not applicable on 32-bit)", init_sym, init_fn);
#endif
    if (call_gameactivity_initialize) {
        if (!init_fn) {
            LOGE("GameActivity initializeNativeCode export not found");
        } else {
            LOGW("DANGEROUS: calling %s with null Activity/strings/Surface ...", init_sym);
            // Signature: (JNIEnv*, jobject thiz, jstring, jstring, jstring, jobject surface, jint, ...)
            auto fn = reinterpret_cast<void (*)(JNIEnv*, jobject, jstring, jstring, jstring, jobject, jint, jlong)>(init_fn);
            r.gameactivity_init_called = true;
            fn(env, nullptr, nullptr, nullptr, nullptr, nullptr, 0, 0);
            LOGW("%s returned", init_sym);
        }
    } else {
        LOGW("GameActivity_initializeNativeCode invocation disabled (requires --jni-gameactivity-call-init)");
    }
    return r;
}

} // namespace bds
