/* Auto-generated headless EGL stub for libminecraftpe.so (imports: 16 symbols). */
#include <stdint.h>
#include <stddef.h>
#include <string.h>

typedef int32_t EGLint;
typedef uint32_t EGLBoolean;
typedef uint32_t EGLenum;
typedef void* EGLDisplay;
typedef void* EGLConfig;
typedef void* EGLSurface;
typedef void* EGLContext;
typedef void* EGLClientBuffer;
typedef void (*__eglMustCastToProperFunctionPointerType)(void);

#define EGL_TRUE 1
#define EGL_FALSE 0
#define EGL_SUCCESS 0x3000
#define EGL_NOT_INITIALIZED 0x3001
#define EGL_BAD_ATTRIBUTE 0x3004
#define EGL_BAD_PARAMETER 0x300C
#define EGL_NO_DISPLAY ((EGLDisplay)0)
#define EGL_NO_SURFACE ((EGLSurface)0)
#define EGL_NO_CONTEXT ((EGLContext)0)

static int g_egl_inited = 0;
static int g_egl_err = EGL_SUCCESS;

#define FAKE_DISPLAY ((EGLDisplay)(uintptr_t)0x45474c01)
#define FAKE_CONFIG  ((EGLConfig)(uintptr_t)0x45474c02)
#define FAKE_SURFACE ((EGLSurface)(uintptr_t)0x45474c03)
#define FAKE_CONTEXT ((EGLContext)(uintptr_t)0x45474c04)

__attribute__((visibility("default")))
EGLDisplay eglGetDisplay(void* display_id) {
    (void)display_id;
    return FAKE_DISPLAY;
}

__attribute__((visibility("default")))
EGLBoolean eglInitialize(EGLDisplay dpy, EGLint* major, EGLint* minor) {
    (void)dpy;
    if (major) *major = 1;
    if (minor) *minor = 4;
    g_egl_inited = 1;
    g_egl_err = EGL_SUCCESS;
    return EGL_TRUE;
}

__attribute__((visibility("default")))
EGLBoolean eglTerminate(EGLDisplay dpy) {
    (void)dpy;
    g_egl_inited = 0;
    return EGL_TRUE;
}

__attribute__((visibility("default")))
EGLBoolean eglChooseConfig(EGLDisplay dpy, const EGLint* attrib_list,
                           EGLConfig* configs, EGLint config_size, EGLint* num_config) {
    (void)dpy; (void)attrib_list;
    if (configs && config_size > 0) configs[0] = FAKE_CONFIG;
    if (num_config) *num_config = 1;
    return EGL_TRUE;
}

__attribute__((visibility("default")))
EGLBoolean eglGetConfigAttrib(EGLDisplay dpy, EGLConfig config, EGLint attribute, EGLint* value) {
    (void)dpy; (void)config;
    if (!value) { g_egl_err = EGL_BAD_PARAMETER; return EGL_FALSE; }
    switch (attribute) {
        case 0x3024: *value = 8; break;    /* EGL_RED_SIZE */
        case 0x3023: *value = 8; break;    /* EGL_GREEN_SIZE */
        case 0x3022: *value = 8; break;    /* EGL_BLUE_SIZE */
        case 0x3021: *value = 8; break;    /* EGL_ALPHA_SIZE */
        case 0x3025: *value = 24; break;   /* EGL_DEPTH_SIZE */
        case 0x3026: *value = 8; break;    /* EGL_STENCIL_SIZE */
        case 0x3027: *value = 0; break;    /* EGL_CONFIG_CAVEAT = NONE */
        case 0x3033: *value = 1; break;    /* EGL_SURFACE_TYPE = PBUFFER_BIT */
        case 0x3040: *value = 0x40; break; /* EGL_RENDERABLE_TYPE = ES3_BIT */
        case 0x302E: *value = 4; break;    /* EGL_SAMPLES */
        case 0x3031: *value = 32; break;   /* EGL_NATIVE_VISUAL_ID */
        default: *value = 0; break;
    }
    return EGL_TRUE;
}

__attribute__((visibility("default")))
EGLContext eglCreateContext(EGLDisplay dpy, EGLConfig config, EGLContext share_context,
                            const EGLint* attrib_list) {
    (void)dpy; (void)config; (void)share_context; (void)attrib_list;
    return FAKE_CONTEXT;
}

__attribute__((visibility("default")))
EGLBoolean eglDestroyContext(EGLDisplay dpy, EGLContext ctx) {
    (void)dpy; (void)ctx;
    return EGL_TRUE;
}

__attribute__((visibility("default")))
EGLSurface eglCreateWindowSurface(EGLDisplay dpy, EGLConfig config, void* win,
                                  const EGLint* attrib_list) {
    (void)dpy; (void)config; (void)win; (void)attrib_list;
    return FAKE_SURFACE;
}

__attribute__((visibility("default")))
EGLBoolean eglDestroySurface(EGLDisplay dpy, EGLSurface surface) {
    (void)dpy; (void)surface;
    return EGL_TRUE;
}

__attribute__((visibility("default")))
EGLBoolean eglMakeCurrent(EGLDisplay dpy, EGLSurface draw, EGLSurface read, EGLContext ctx) {
    (void)dpy; (void)draw; (void)read; (void)ctx;
    g_egl_err = EGL_SUCCESS;
    return EGL_TRUE;
}

__attribute__((visibility("default")))
EGLBoolean eglSwapBuffers(EGLDisplay dpy, EGLSurface surface) {
    (void)dpy; (void)surface;
    return EGL_TRUE;
}

__attribute__((visibility("default")))
EGLBoolean eglSwapInterval(EGLDisplay dpy, EGLint interval) {
    (void)dpy; (void)interval;
    return EGL_TRUE;
}

__attribute__((visibility("default")))
EGLint eglGetError(void) {
    int e = g_egl_err;
    g_egl_err = EGL_SUCCESS;
    return e;
}

__attribute__((visibility("default")))
const char* eglQueryString(EGLDisplay dpy, EGLint name) {
    (void)dpy;
    switch (name) {
        case 0x3053: return "HeadlessBDS";                 /* EGL_VENDOR */
        case 0x3054: return "HeadlessBDS EGL stub";        /* EGL_VERSION */
        case 0x3055: return "EGL_KHR_image_base EGL_ANDROID_image_native_buffer"; /* EGL_EXTENSIONS */
        case 0x308D: return "OpenGL_ES";                   /* EGL_CLIENT_APIS */
        default: return "";
    }
}

/* Defined by libGLESv2.so stub (weak so libEGL.so also loads standalone). */
extern void* __bds_stub_lookup(const char*) __attribute__((weak));

__attribute__((visibility("default")))
__eglMustCastToProperFunctionPointerType eglGetProcAddress(const char* procname) {
    if (!procname) return 0;
    if (!__bds_stub_lookup) return 0;
    return (__eglMustCastToProperFunctionPointerType)__bds_stub_lookup(procname);
}

__attribute__((visibility("default")))
EGLBoolean eglWaitClient(void) {
    return EGL_TRUE;
}

/* Optional convenience aliases some engines probe via eglGetProcAddress. */
__attribute__((visibility("default")))
EGLBoolean eglWaitGL(void) { return EGL_TRUE; }
__attribute__((visibility("default")))
EGLBoolean eglWaitNative(EGLint engine) { (void)engine; return EGL_TRUE; }
__attribute__((visibility("default")))
EGLSurface eglCreatePbufferSurface(EGLDisplay dpy, EGLConfig config, const EGLint* attrib_list) {
    (void)dpy; (void)config; (void)attrib_list;
    return FAKE_SURFACE;
}
