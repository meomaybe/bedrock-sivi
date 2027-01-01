// Minimal logging helper for the headless BDS loader.
// Prints to stdout (captured by bds_rootd into data/logs/loader.log) and to logcat.
#pragma once

#include <android/log.h>
#include <cstdarg>
#include <cstdio>
#include <ctime>

namespace bds {

inline int log_min_prio = ANDROID_LOG_DEBUG;

inline void log_msg(int prio, const char* tag, const char* fmt, ...) {
    if (prio < log_min_prio) return;
    char buf[4096];
    va_list ap;
    va_start(ap, fmt);
    vsnprintf(buf, sizeof(buf), fmt, ap);
    va_end(ap);

    struct timespec ts;
    clock_gettime(CLOCK_REALTIME, &ts);
    struct tm tmv;
    localtime_r(&ts.tv_sec, &tmv);
    const char* lvl = (prio >= ANDROID_LOG_FATAL) ? "F" :
                      (prio >= ANDROID_LOG_ERROR) ? "E" :
                      (prio >= ANDROID_LOG_WARN)  ? "W" :
                      (prio >= ANDROID_LOG_INFO)  ? "I" : "D";
    // Format parsed by libbds_ctrl_jni.so (parseServerLog) and the app log viewer:
    //   [YYYY-MM-DD HH:MM:SS.mmm][LEVEL][TAG] message
    fprintf(stdout, "[%04d-%02d-%02d %02d:%02d:%02d.%03ld][%s][%s] %s\n",
            tmv.tm_year + 1900, tmv.tm_mon + 1, tmv.tm_mday,
            tmv.tm_hour, tmv.tm_min, tmv.tm_sec, (long)(ts.tv_nsec / 1000000L),
            lvl, tag, buf);
    fflush(stdout);
    __android_log_print(prio, tag, "%s", buf);
}

#define LOGD(...) ::bds::log_msg(ANDROID_LOG_DEBUG, "BDSLoader", __VA_ARGS__)
#define LOGI(...) ::bds::log_msg(ANDROID_LOG_INFO,  "BDSLoader", __VA_ARGS__)
#define LOGW(...) ::bds::log_msg(ANDROID_LOG_WARN,  "BDSLoader", __VA_ARGS__)
#define LOGE(...) ::bds::log_msg(ANDROID_LOG_ERROR, "BDSLoader", __VA_ARGS__)

} // namespace bds
