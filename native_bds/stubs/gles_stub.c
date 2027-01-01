/* Auto-generated headless GLESv2 stub for libminecraftpe.so (imports: 82 symbols).
 * Only the symbols actually imported by libminecraftpe.so are exported, plus a few
 * trivial helpers used through eglGetProcAddress(). */
#include <stdint.h>
#include <string.h>
#include <stddef.h>

#define DEFAULT_GL(ret, name, ...) __attribute__((visibility("default"))) ret name(__VA_ARGS__)
#define GEN_GL(name) __attribute__((visibility("default"))) void name(int n, unsigned int* ids) { if (!ids) return; for (int i = 0; i < n; ++i) ids[i] = 0x1000u + (unsigned int)i + 1u; }

DEFAULT_GL(unsigned int, glCheckFramebufferStatus, unsigned int target) { (void)target; return 0x8CD5u; }
DEFAULT_GL(unsigned int, glCreateProgram, void) { return 0x50520001u; }
DEFAULT_GL(unsigned int, glCreateShader, unsigned int type) { (void)type; return 0x53480001u; }
GEN_GL(glGenBuffers)
GEN_GL(glGenFramebuffers)
GEN_GL(glGenRenderbuffers)
GEN_GL(glGenTextures)
DEFAULT_GL(int, glGetAttribLocation, unsigned int program, const char* name) { (void)program; (void)name; return 0; }
__attribute__((visibility("default")))
unsigned int glGetError(void) { return 0; /* GL_NO_ERROR */ }
__attribute__((visibility("default")))
void glGetFloatv(unsigned int pname, float* data) {
    if (!data) return;
    switch (pname) {
        case 0x846E: data[0] = 1.0f; data[1] = 1.0f; break; /* GL_ALIASED_LINE_WIDTH_RANGE */
        default: *data = 0.0f; break;
    }
}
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
__attribute__((visibility("default")))
void glGetProgramInfoLog(unsigned int program, int bufSize, int* length, char* infoLog) {
    (void)program; if (length) *length = 0; if (infoLog && bufSize > 0) infoLog[0] = 0;
}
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
__attribute__((visibility("default")))
void glGetShaderInfoLog(unsigned int shader, int bufSize, int* length, char* infoLog) {
    (void)shader; if (length) *length = 0; if (infoLog && bufSize > 0) infoLog[0] = 0;
}
__attribute__((visibility("default")))
void glGetShaderPrecisionFormat(unsigned int shadertype, unsigned int precisiontype, int* range, int* precision) {
    (void)shadertype; (void)precisiontype;
    if (range) { range[0] = 127; range[1] = 127; }
    if (precision) *precision = 23;
}
__attribute__((visibility("default")))
void glGetShaderiv(unsigned int shader, unsigned int pname, int* params) {
    (void)shader;
    if (!params) return;
    if (pname == 0x8B81) *params = 1;       /* GL_COMPILE_STATUS */
    else if (pname == 0x8B84) *params = 0;  /* GL_INFO_LOG_LENGTH */
    else *params = 0;
}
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
DEFAULT_GL(int, glGetUniformLocation, unsigned int program, const char* name) { (void)program; (void)name; return 0; }

DEFAULT_GL(void, glActiveTexture, void) {}
DEFAULT_GL(void, glAttachShader, void) {}
DEFAULT_GL(void, glBindBuffer, void) {}
DEFAULT_GL(void, glBindFramebuffer, void) {}
DEFAULT_GL(void, glBindRenderbuffer, void) {}
DEFAULT_GL(void, glBindTexture, void) {}
DEFAULT_GL(void, glBlendColor, void) {}
DEFAULT_GL(void, glBlendEquationSeparate, void) {}
DEFAULT_GL(void, glBlendFuncSeparate, void) {}
DEFAULT_GL(void, glBufferData, void) {}
DEFAULT_GL(void, glBufferSubData, void) {}
DEFAULT_GL(void, glClear, void) {}
DEFAULT_GL(void, glClearColor, void) {}
DEFAULT_GL(void, glClearDepthf, void) {}
DEFAULT_GL(void, glClearStencil, void) {}
DEFAULT_GL(void, glColorMask, void) {}
DEFAULT_GL(void, glCompileShader, void) {}
DEFAULT_GL(void, glCompressedTexImage2D, void) {}
DEFAULT_GL(void, glCompressedTexSubImage2D, void) {}
DEFAULT_GL(void, glCullFace, void) {}
DEFAULT_GL(void, glDeleteBuffers, void) {}
DEFAULT_GL(void, glDeleteFramebuffers, void) {}
DEFAULT_GL(void, glDeleteProgram, void) {}
DEFAULT_GL(void, glDeleteRenderbuffers, void) {}
DEFAULT_GL(void, glDeleteShader, void) {}
DEFAULT_GL(void, glDeleteTextures, void) {}
DEFAULT_GL(void, glDepthFunc, void) {}
DEFAULT_GL(void, glDepthMask, void) {}
DEFAULT_GL(void, glDetachShader, void) {}
DEFAULT_GL(void, glDisable, void) {}
DEFAULT_GL(void, glDisableVertexAttribArray, void) {}
DEFAULT_GL(void, glDrawArrays, void) {}
DEFAULT_GL(void, glDrawElements, void) {}
DEFAULT_GL(void, glEnable, void) {}
DEFAULT_GL(void, glEnableVertexAttribArray, void) {}
DEFAULT_GL(void, glFlush, void) {}
DEFAULT_GL(void, glFramebufferRenderbuffer, void) {}
DEFAULT_GL(void, glFramebufferTexture2D, void) {}
DEFAULT_GL(void, glFrontFace, void) {}
DEFAULT_GL(void, glGenerateMipmap, void) {}
DEFAULT_GL(int, glGetActiveAttrib, void) { return 0; }
DEFAULT_GL(int, glGetActiveUniform, void) { return 0; }
DEFAULT_GL(void, glLinkProgram, void) {}
DEFAULT_GL(void, glPixelStorei, void) {}
DEFAULT_GL(void, glPolygonOffset, void) {}
DEFAULT_GL(void, glReadPixels, void) {}
DEFAULT_GL(void, glRenderbufferStorage, void) {}
DEFAULT_GL(void, glScissor, void) {}
DEFAULT_GL(void, glShaderSource, void) {}
DEFAULT_GL(void, glStencilFuncSeparate, void) {}
DEFAULT_GL(void, glStencilOpSeparate, void) {}
DEFAULT_GL(void, glTexImage2D, void) {}
DEFAULT_GL(void, glTexParameterf, void) {}
DEFAULT_GL(void, glTexParameterfv, void) {}
DEFAULT_GL(void, glTexParameteri, void) {}
DEFAULT_GL(void, glTexSubImage2D, void) {}
DEFAULT_GL(void, glUniform1i, void) {}
DEFAULT_GL(void, glUniform1iv, void) {}
DEFAULT_GL(void, glUniform4fv, void) {}
DEFAULT_GL(void, glUniformMatrix3fv, void) {}
DEFAULT_GL(void, glUniformMatrix4fv, void) {}
DEFAULT_GL(void, glUseProgram, void) {}
DEFAULT_GL(void, glVertexAttribPointer, void) {}
DEFAULT_GL(void, glViewport, void) {}

typedef struct { const char* name; void* fn; } BdsGlSym;
static const BdsGlSym g_bds_gl_syms[] = {
    { "glActiveTexture", (void*)&glActiveTexture },
    { "glAttachShader", (void*)&glAttachShader },
    { "glBindBuffer", (void*)&glBindBuffer },
    { "glBindFramebuffer", (void*)&glBindFramebuffer },
    { "glBindRenderbuffer", (void*)&glBindRenderbuffer },
    { "glBindTexture", (void*)&glBindTexture },
    { "glBlendColor", (void*)&glBlendColor },
    { "glBlendEquationSeparate", (void*)&glBlendEquationSeparate },
    { "glBlendFuncSeparate", (void*)&glBlendFuncSeparate },
    { "glBufferData", (void*)&glBufferData },
    { "glBufferSubData", (void*)&glBufferSubData },
    { "glCheckFramebufferStatus", (void*)&glCheckFramebufferStatus },
    { "glClear", (void*)&glClear },
    { "glClearColor", (void*)&glClearColor },
    { "glClearDepthf", (void*)&glClearDepthf },
    { "glClearStencil", (void*)&glClearStencil },
    { "glColorMask", (void*)&glColorMask },
    { "glCompileShader", (void*)&glCompileShader },
    { "glCompressedTexImage2D", (void*)&glCompressedTexImage2D },
    { "glCompressedTexSubImage2D", (void*)&glCompressedTexSubImage2D },
    { "glCreateProgram", (void*)&glCreateProgram },
    { "glCreateShader", (void*)&glCreateShader },
    { "glCullFace", (void*)&glCullFace },
    { "glDeleteBuffers", (void*)&glDeleteBuffers },
    { "glDeleteFramebuffers", (void*)&glDeleteFramebuffers },
    { "glDeleteProgram", (void*)&glDeleteProgram },
    { "glDeleteRenderbuffers", (void*)&glDeleteRenderbuffers },
    { "glDeleteShader", (void*)&glDeleteShader },
    { "glDeleteTextures", (void*)&glDeleteTextures },
    { "glDepthFunc", (void*)&glDepthFunc },
    { "glDepthMask", (void*)&glDepthMask },
    { "glDetachShader", (void*)&glDetachShader },
    { "glDisable", (void*)&glDisable },
    { "glDisableVertexAttribArray", (void*)&glDisableVertexAttribArray },
    { "glDrawArrays", (void*)&glDrawArrays },
    { "glDrawElements", (void*)&glDrawElements },
    { "glEnable", (void*)&glEnable },
    { "glEnableVertexAttribArray", (void*)&glEnableVertexAttribArray },
    { "glFlush", (void*)&glFlush },
    { "glFramebufferRenderbuffer", (void*)&glFramebufferRenderbuffer },
    { "glFramebufferTexture2D", (void*)&glFramebufferTexture2D },
    { "glFrontFace", (void*)&glFrontFace },
    { "glGenBuffers", (void*)&glGenBuffers },
    { "glGenFramebuffers", (void*)&glGenFramebuffers },
    { "glGenRenderbuffers", (void*)&glGenRenderbuffers },
    { "glGenTextures", (void*)&glGenTextures },
    { "glGenerateMipmap", (void*)&glGenerateMipmap },
    { "glGetActiveAttrib", (void*)&glGetActiveAttrib },
    { "glGetActiveUniform", (void*)&glGetActiveUniform },
    { "glGetAttribLocation", (void*)&glGetAttribLocation },
    { "glGetError", (void*)&glGetError },
    { "glGetFloatv", (void*)&glGetFloatv },
    { "glGetIntegerv", (void*)&glGetIntegerv },
    { "glGetProgramInfoLog", (void*)&glGetProgramInfoLog },
    { "glGetProgramiv", (void*)&glGetProgramiv },
    { "glGetShaderInfoLog", (void*)&glGetShaderInfoLog },
    { "glGetShaderPrecisionFormat", (void*)&glGetShaderPrecisionFormat },
    { "glGetShaderiv", (void*)&glGetShaderiv },
    { "glGetString", (void*)&glGetString },
    { "glGetUniformLocation", (void*)&glGetUniformLocation },
    { "glLinkProgram", (void*)&glLinkProgram },
    { "glPixelStorei", (void*)&glPixelStorei },
    { "glPolygonOffset", (void*)&glPolygonOffset },
    { "glReadPixels", (void*)&glReadPixels },
    { "glRenderbufferStorage", (void*)&glRenderbufferStorage },
    { "glScissor", (void*)&glScissor },
    { "glShaderSource", (void*)&glShaderSource },
    { "glStencilFuncSeparate", (void*)&glStencilFuncSeparate },
    { "glStencilOpSeparate", (void*)&glStencilOpSeparate },
    { "glTexImage2D", (void*)&glTexImage2D },
    { "glTexParameterf", (void*)&glTexParameterf },
    { "glTexParameterfv", (void*)&glTexParameterfv },
    { "glTexParameteri", (void*)&glTexParameteri },
    { "glTexSubImage2D", (void*)&glTexSubImage2D },
    { "glUniform1i", (void*)&glUniform1i },
    { "glUniform1iv", (void*)&glUniform1iv },
    { "glUniform4fv", (void*)&glUniform4fv },
    { "glUniformMatrix3fv", (void*)&glUniformMatrix3fv },
    { "glUniformMatrix4fv", (void*)&glUniformMatrix4fv },
    { "glUseProgram", (void*)&glUseProgram },
    { "glVertexAttribPointer", (void*)&glVertexAttribPointer },
    { "glViewport", (void*)&glViewport },
};

DEFAULT_GL(int, bds_ext_glGetStringi, void) { return 0; }
DEFAULT_GL(int, bds_ext_glGetInteger64v, void) { return 0; }
DEFAULT_GL(int, bds_ext_glTexStorage2D, void) { return 0; }
DEFAULT_GL(int, bds_ext_glBindVertexArray, void) { return 0; }
DEFAULT_GL(int, bds_ext_glGenVertexArrays, void) { return 0; }
DEFAULT_GL(int, bds_ext_glDeleteVertexArrays, void) { return 0; }
DEFAULT_GL(int, bds_ext_glBindSampler, void) { return 0; }
DEFAULT_GL(int, bds_ext_glGenSamplers, void) { return 0; }
DEFAULT_GL(int, bds_ext_glDeleteSamplers, void) { return 0; }
DEFAULT_GL(int, bds_ext_glSamplerParameteri, void) { return 0; }
DEFAULT_GL(int, bds_ext_glDrawArraysInstanced, void) { return 0; }
DEFAULT_GL(int, bds_ext_glDrawElementsInstanced, void) { return 0; }
DEFAULT_GL(int, bds_ext_glVertexAttribDivisor, void) { return 0; }
DEFAULT_GL(int, bds_ext_glBlendEquation, void) { return 0; }
DEFAULT_GL(int, bds_ext_glBlendFunc, void) { return 0; }
DEFAULT_GL(int, bds_ext_glDepthRangef, void) { return 0; }
DEFAULT_GL(int, bds_ext_glLineWidth, void) { return 0; }
DEFAULT_GL(int, bds_ext_glPointSize, void) { return 0; }
DEFAULT_GL(int, bds_ext_glPolygonMode, void) { return 0; }
DEFAULT_GL(int, bds_ext_glMapBufferRange, void) { return 0; }
DEFAULT_GL(int, bds_ext_glUnmapBuffer, void) { return 0; }
DEFAULT_GL(int, bds_ext_glFlushMappedBufferRange, void) { return 0; }
DEFAULT_GL(int, bds_ext_glInvalidateFramebuffer, void) { return 0; }
DEFAULT_GL(int, bds_ext_glBlitFramebuffer, void) { return 0; }
DEFAULT_GL(int, bds_ext_glRenderbufferStorageMultisample, void) { return 0; }
DEFAULT_GL(int, bds_ext_glUseProgramStages, void) { return 0; }
DEFAULT_GL(int, bds_ext_glActiveShaderProgram, void) { return 0; }
DEFAULT_GL(int, bds_ext_glGetProgramBinary, void) { return 0; }
DEFAULT_GL(int, bds_ext_glDispatchCompute, void) { return 0; }
DEFAULT_GL(int, bds_ext_glMemoryBarrier, void) { return 0; }

__attribute__((visibility("default")))
void* __bds_stub_lookup(const char* name) {
    if (!name) return 0;
    for (size_t i = 0; i < sizeof(g_bds_gl_syms)/sizeof(g_bds_gl_syms[0]); ++i) {
        const char* a = g_bds_gl_syms[i].name; const char* b = name;
        while (*a && *a == *b) { ++a; ++b; }
        if (*a == 0 && *b == 0) return g_bds_gl_syms[i].fn;
    }
    if (strcmp(name, "glGetStringi") == 0) return (void*)&bds_ext_glGetStringi;
    if (strcmp(name, "glGetInteger64v") == 0) return (void*)&bds_ext_glGetInteger64v;
    if (strcmp(name, "glTexStorage2D") == 0) return (void*)&bds_ext_glTexStorage2D;
    if (strcmp(name, "glBindVertexArray") == 0) return (void*)&bds_ext_glBindVertexArray;
    if (strcmp(name, "glGenVertexArrays") == 0) return (void*)&bds_ext_glGenVertexArrays;
    if (strcmp(name, "glDeleteVertexArrays") == 0) return (void*)&bds_ext_glDeleteVertexArrays;
    if (strcmp(name, "glBindSampler") == 0) return (void*)&bds_ext_glBindSampler;
    if (strcmp(name, "glGenSamplers") == 0) return (void*)&bds_ext_glGenSamplers;
    if (strcmp(name, "glDeleteSamplers") == 0) return (void*)&bds_ext_glDeleteSamplers;
    if (strcmp(name, "glSamplerParameteri") == 0) return (void*)&bds_ext_glSamplerParameteri;
    if (strcmp(name, "glDrawArraysInstanced") == 0) return (void*)&bds_ext_glDrawArraysInstanced;
    if (strcmp(name, "glDrawElementsInstanced") == 0) return (void*)&bds_ext_glDrawElementsInstanced;
    if (strcmp(name, "glVertexAttribDivisor") == 0) return (void*)&bds_ext_glVertexAttribDivisor;
    if (strcmp(name, "glBlendEquation") == 0) return (void*)&bds_ext_glBlendEquation;
    if (strcmp(name, "glBlendFunc") == 0) return (void*)&bds_ext_glBlendFunc;
    if (strcmp(name, "glDepthRangef") == 0) return (void*)&bds_ext_glDepthRangef;
    if (strcmp(name, "glLineWidth") == 0) return (void*)&bds_ext_glLineWidth;
    if (strcmp(name, "glPointSize") == 0) return (void*)&bds_ext_glPointSize;
    if (strcmp(name, "glPolygonMode") == 0) return (void*)&bds_ext_glPolygonMode;
    if (strcmp(name, "glMapBufferRange") == 0) return (void*)&bds_ext_glMapBufferRange;
    if (strcmp(name, "glUnmapBuffer") == 0) return (void*)&bds_ext_glUnmapBuffer;
    if (strcmp(name, "glFlushMappedBufferRange") == 0) return (void*)&bds_ext_glFlushMappedBufferRange;
    if (strcmp(name, "glInvalidateFramebuffer") == 0) return (void*)&bds_ext_glInvalidateFramebuffer;
    if (strcmp(name, "glBlitFramebuffer") == 0) return (void*)&bds_ext_glBlitFramebuffer;
    if (strcmp(name, "glRenderbufferStorageMultisample") == 0) return (void*)&bds_ext_glRenderbufferStorageMultisample;
    if (strcmp(name, "glUseProgramStages") == 0) return (void*)&bds_ext_glUseProgramStages;
    if (strcmp(name, "glActiveShaderProgram") == 0) return (void*)&bds_ext_glActiveShaderProgram;
    if (strcmp(name, "glGetProgramBinary") == 0) return (void*)&bds_ext_glGetProgramBinary;
    if (strcmp(name, "glDispatchCompute") == 0) return (void*)&bds_ext_glDispatchCompute;
    if (strcmp(name, "glMemoryBarrier") == 0) return (void*)&bds_ext_glMemoryBarrier;
    return 0;
}
