#!/usr/bin/env python3
"""Generate stub C sources for EGL / GLESv2 / FMOD from the real DT_NEEDED imports."""
import json, os

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OUT = os.path.join(ROOT, "native_bds", "stubs")
os.makedirs(OUT, exist_ok=True)

d = json.load(open(os.path.join(ROOT, "analysis", "imports_v1.json")))
unmatched = d["unmatched"]
fmod_syms = sorted(s for s, libs in d["provided_by_bundled"].items() if "libfmod.so" in libs)
egl_syms = sorted(n for n in unmatched if n.startswith("egl"))
gl_syms = sorted(n for n in unmatched if n.startswith("gl"))

# ---------------- EGL ----------------
egl = r'''/* Auto-generated headless EGL stub for libminecraftpe.so (imports: %(n)d symbols). */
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
''' % {"n": len(egl_syms)}

open(os.path.join(OUT, "egl_stub.c"), "w", encoding="utf-8").write(egl)

# ---------------- GLESv2 ----------------
special_gl = {
    "glGetString": r'''
__attribute__((visibility("default")))
const unsigned char* glGetString(unsigned int name) {
    switch (name) {
        case 0x1F00: return (const unsigned char*)"HeadlessBDS";           /* GL_VENDOR */
        case 0x1F01: return (const unsigned char*)"Software Stub";         /* GL_RENDERER */
        case 0x1F02: return (const unsigned char*)"OpenGL ES 3.2 Headless";/* GL_VERSION */
        case 0x1F03: return (const unsigned char*)"OpenGL ES GLSL ES 3.20 (HeadlessBDS)"; /* GL_SHADING_LANGUAGE_VERSION */
        case 0x1F04: return (const unsigned char*)"OpenGL ES GLSL ES 3.20 (HeadlessBDS)"; /* GL_EXTENSIONS (legacy query) */
        default: return (const unsigned char*)"";
    }
}
''',
    "glGetError": r'''
__attribute__((visibility("default")))
unsigned int glGetError(void) { return 0; /* GL_NO_ERROR */ }
''',
    "glGetIntegerv": r'''
__attribute__((visibility("default")))
void glGetIntegerv(unsigned int pname, int* data) {
    if (!data) return;
    switch (pname) {
        case 0x0D33: *data = 4096; break; /* GL_MAX_TEXTURE_SIZE */
        case 0x851C: *data = 4096; break; /* GL_MAX_CUBE_MAP_TEXTURE_SIZE */
        case 0x8869: *data = 16; break;   /* GL_MAX_VERTEX_ATTRIBS */
        case 0x8DFB: *data = 256; break;  /* GL_MAX_VERTEX_UNIFORM_VECTORS */
        case 0x8DFD: *data = 256; break;  /* GL_MAX_FRAGMENT_UNIFORM_VECTORS */
        case 0x8DFC: *data = 32; break;   /* GL_MAX_VARYING_VECTORS */
        case 0x8B4D: *data = 16; break;   /* GL_MAX_COMBINED_TEXTURE_IMAGE_UNITS */
        case 0x8B4C: *data = 16; break;   /* GL_MAX_VERTEX_TEXTURE_IMAGE_UNITS */
        case 0x8872: *data = 16; break;   /* GL_MAX_TEXTURE_IMAGE_UNITS */
        case 0x8A2F: *data = 4; break;    /* GL_MAX_VERTEX_UNIFORM_BLOCKS */
        case 0x8A30: *data = 0; break;    /* GL_MAX_COMBINED_VERTEX_UNIFORM_COMPONENTS */
        case 0x8CDF: *data = 16; break;   /* GL_MAX_COLOR_ATTACHMENTS */
        case 0x84E8: *data = 2048; break; /* GL_MAX_RENDERBUFFER_SIZE */
        case 0x0D3A: { int v[2] = {16384, 16384}; data[0]=v[0]; data[1]=v[1]; } break; /* GL_MAX_VIEWPORT_DIMS */
        case 0x821D: *data = 1; break;    /* GL_NUM_EXTENSIONS */
        case 0x0BA2: { int v[4] = {0,0,1280,720}; for (int i=0;i<4;i++) data[i]=v[i]; } break; /* GL_VIEWPORT */
        default: *data = 0; break;
    }
}
''',
    "glGetFloatv": r'''
__attribute__((visibility("default")))
void glGetFloatv(unsigned int pname, float* data) {
    if (!data) return;
    switch (pname) {
        case 0x846E: data[0] = 1.0f; data[1] = 1.0f; break; /* GL_ALIASED_LINE_WIDTH_RANGE */
        default: *data = 0.0f; break;
    }
}
''',
    "glCreateShader": "DEFAULT_GL(unsigned int, glCreateShader, unsigned int type) { (void)type; return 0x53480001u; }\n",
    "glCreateProgram": "DEFAULT_GL(unsigned int, glCreateProgram, void) { return 0x50520001u; }\n",
    "glGetShaderiv": r'''
__attribute__((visibility("default")))
void glGetShaderiv(unsigned int shader, unsigned int pname, int* params) {
    (void)shader;
    if (!params) return;
    if (pname == 0x8B81) *params = 1;       /* GL_COMPILE_STATUS */
    else if (pname == 0x8B84) *params = 0;  /* GL_INFO_LOG_LENGTH */
    else *params = 0;
}
''',
    "glGetProgramiv": r'''
__attribute__((visibility("default")))
void glGetProgramiv(unsigned int program, unsigned int pname, int* params) {
    (void)program;
    if (!params) return;
    if (pname == 0x8B82) *params = 1;       /* GL_LINK_STATUS */
    else if (pname == 0x8B84) *params = 0;  /* GL_INFO_LOG_LENGTH */
    else if (pname == 0x8B86) *params = 0;  /* GL_ACTIVE_UNIFORMS */
    else if (pname == 0x8B89) *params = 0;  /* GL_ACTIVE_ATTRIBUTES */
    else *params = 0;
}
''',
    "glGetShaderInfoLog": r'''
__attribute__((visibility("default")))
void glGetShaderInfoLog(unsigned int shader, int bufSize, int* length, char* infoLog) {
    (void)shader; if (length) *length = 0; if (infoLog && bufSize > 0) infoLog[0] = 0;
}
''',
    "glGetProgramInfoLog": r'''
__attribute__((visibility("default")))
void glGetProgramInfoLog(unsigned int program, int bufSize, int* length, char* infoLog) {
    (void)program; if (length) *length = 0; if (infoLog && bufSize > 0) infoLog[0] = 0;
}
''',
    "glGetShaderPrecisionFormat": r'''
__attribute__((visibility("default")))
void glGetShaderPrecisionFormat(unsigned int shadertype, unsigned int precisiontype, int* range, int* precision) {
    (void)shadertype; (void)precisiontype;
    if (range) { range[0] = 127; range[1] = 127; }
    if (precision) *precision = 23;
}
''',
    "glGetUniformLocation": "DEFAULT_GL(int, glGetUniformLocation, unsigned int program, const char* name) { (void)program; (void)name; return 0; }\n",
    "glGetAttribLocation": "DEFAULT_GL(int, glGetAttribLocation, unsigned int program, const char* name) { (void)program; (void)name; return 0; }\n",
    "glCheckFramebufferStatus": "DEFAULT_GL(unsigned int, glCheckFramebufferStatus, unsigned int target) { (void)target; return 0x8CD5u; }\n",
    "glGenBuffers": "GEN_GL(glGenBuffers)\n",
    "glGenTextures": "GEN_GL(glGenTextures)\n",
    "glGenFramebuffers": "GEN_GL(glGenFramebuffers)\n",
    "glGenRenderbuffers": "GEN_GL(glGenRenderbuffers)\n",
}

gen_gl = [
    "/* Auto-generated headless GLESv2 stub for libminecraftpe.so (imports: %d symbols)." % len(gl_syms),
    " * Only the symbols actually imported by libminecraftpe.so are exported, plus a few",
    " * trivial helpers used through eglGetProcAddress(). */",
    "#include <stdint.h>",
    "#include <stddef.h>",
    "",
    "#define DEFAULT_GL(ret, name, ...) __attribute__((visibility(\"default\"))) ret name(__VA_ARGS__)",
    "#define GEN_GL(name) __attribute__((visibility(\"default\"))) void name(int n, unsigned int* ids) { if (!ids) return; for (int i = 0; i < n; ++i) ids[i] = 0x1000u + (unsigned int)i + 1u; }",
    "",
]
remaining = []
for name in gl_syms:
    if name in special_gl:
        gen_gl.append(special_gl[name].strip())
    else:
        # generated no-op; harmless for args/return on AArch64
        remaining.append(name)
gen_gl.append("")
for name in remaining:
    if name.startswith("glGet"):
        gen_gl.append("DEFAULT_GL(int, %s, void) { return 0; }" % name)
    elif name.startswith("glCreate") or name.startswith("glCheck") or name.startswith("glIs"):
        gen_gl.append("DEFAULT_GL(unsigned int, %s, void) { return 0; }" % name)
    else:
        gen_gl.append("DEFAULT_GL(void, %s, void) {}" % name)

# lookup table for eglGetProcAddress
gen_gl.append("")
gen_gl.append("typedef struct { const char* name; void* fn; } BdsGlSym;")
gen_gl.append("static const BdsGlSym g_bds_gl_syms[] = {")
for name in gl_syms:
    gen_gl.append('    { "%s", (void*)&%s },' % (name, name))
# extras commonly resolved through eglGetProcAddress (not directly imported)
extras = ["glGetStringi", "glGetInteger64v", "glTexStorage2D", "glBindVertexArray", "glGenVertexArrays",
          "glDeleteVertexArrays", "glBindSampler", "glGenSamplers", "glDeleteSamplers", "glSamplerParameteri",
          "glDrawArraysInstanced", "glDrawElementsInstanced", "glVertexAttribDivisor", "glBlendEquation",
          "glBlendFunc", "glDepthRangef", "glLineWidth", "glPointSize", "glPolygonMode", "glMapBufferRange",
          "glUnmapBuffer", "glFlushMappedBufferRange", "glInvalidateFramebuffer", "glBlitFramebuffer",
          "glRenderbufferStorageMultisample", "glUseProgramStages", "glActiveShaderProgram",
          "glGetProgramBinary", "glDispatchCompute", "glMemoryBarrier"]
gen_gl.append("};")
gen_gl.append("")
for ex in extras:
    gen_gl.append("DEFAULT_GL(int, bds_ext_%s, void) { return 0; }" % ex)
gen_gl.append("")
gen_gl.append("__attribute__((visibility(\"default\")))")
gen_gl.append("void* __bds_stub_lookup(const char* name) {")
gen_gl.append("    if (!name) return 0;")
gen_gl.append("    for (size_t i = 0; i < sizeof(g_bds_gl_syms)/sizeof(g_bds_gl_syms[0]); ++i) {")
gen_gl.append("        const char* a = g_bds_gl_syms[i].name; const char* b = name;")
gen_gl.append("        while (*a && *a == *b) { ++a; ++b; }")
gen_gl.append("        if (*a == 0 && *b == 0) return g_bds_gl_syms[i].fn;")
gen_gl.append("    }")
for ex in extras:
    gen_gl.append('    if (strcmp(name, "%s") == 0) return (void*)&bds_ext_%s;' % (ex, ex))
gen_gl.append("    return 0;")
gen_gl.append("}")
gen_gl.insert(4, "#include <string.h>")
open(os.path.join(OUT, "gles_stub.c"), "w", encoding="utf-8").write("\n".join(gen_gl) + "\n")

# ---------------- FMOD ----------------
fmod = []
fmod.append("/* Auto-generated headless FMOD stub for libminecraftpe.so (imports: %d symbols)." % len(fmod_syms))
fmod.append(" * FMOD_RESULT == int; 0 == FMOD_OK. Methods never dereference 'this'. */")
fmod.append("#include <stdint.h>")
fmod.append("")
for s in fmod_syms:
    if s == "FMOD_System_Create":
        fmod.append("typedef int FMOD_RESULT;")
        fmod.append("__attribute__((visibility(\"default\")))")
        fmod.append("FMOD_RESULT FMOD_System_Create(void** system, unsigned int version) {")
        fmod.append("    (void)version;")
        fmod.append("    if (system) *system = (void*)(uintptr_t)0x464d4f44u; /* 'FMOD' fake handle */")
        fmod.append("    return 0;")
        fmod.append("}")
    elif s == "FMOD_Memory_GetStats":
        fmod.append("__attribute__((visibility(\"default\")))")
        fmod.append("int FMOD_Memory_GetStats(int* currentalloced, int* maxalloced, int blocking) {")
        fmod.append("    (void)blocking;")
        fmod.append("    if (currentalloced) *currentalloced = 0;")
        fmod.append("    if (maxalloced) *maxalloced = 0;")
        fmod.append("    return 0;")
        fmod.append("}")
    else:
        fmod.append("__attribute__((visibility(\"default\"))) int %s(void) { return 0; }" % s)
open(os.path.join(OUT, "fmod_stub.c"), "w", encoding="utf-8").write("\n".join(fmod) + "\n")

# ---------------- weak TLS-init shims ----------------
# libminecraftpe.so has 9 WEAK undefined _ZTH* (thread_local dynamic init)
# references for TLS variables owned by inlined/third-party code (ChunkSource,
# v8 wasm trap handler, cohtml, renoir).  Weak references resolve to NULL, but
# if the code ever calls one it would fault; export no-op shims in a preloaded
# helper so the references resolve to valid functions.
tls_syms = sorted(n for n in unmatched if n.startswith("_ZTH"))
tls = [
    "/* Auto-generated shim for %d weak TLS-init symbols imported by libminecraftpe.so. */" % len(tls_syms),
    "#include <stdint.h>",
    "",
]
for s in tls_syms:
    tls.append("__attribute__((visibility(\"default\"))) void %s(void) {}" % s)
# Also provide the matching _ZTW* TLS wrappers? They are not imported; skip.
open(os.path.join(OUT, "tls_stub.c"), "w", encoding="utf-8").write("\n".join(tls) + "\n")

print("EGL:", len(egl_syms), "GLES:", len(gl_syms), "FMOD:", len(fmod_syms), "TLS:", len(tls_syms))
print("EGL syms:", ", ".join(egl_syms))
print("GLES syms:", ", ".join(gl_syms))
print("FMOD non-mangled:", [s for s in fmod_syms if not s.startswith("_Z")])
