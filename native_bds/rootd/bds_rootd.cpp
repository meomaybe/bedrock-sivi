// bds_rootd.cpp - privileged helper daemon for the Bedrock local server app.
//
// Runs as root (started once via `su -c` / Magisk, never by the UI directly).
// Listens on a Unix domain socket, authenticates a per-install token, and
// brokers everything the unprivileged app cannot do itself:
//   * spawn / monitor / gracefully stop bds_android_loader
//   * proxy console commands to the loader control socket
//   * read tail of loader logs and /proc stats (RSS, CPU ticks, temperature)
//   * scoped file operations under the base directory (config, offsets, worlds,
//     resource/behavior packs, logs)
//   * COPYIN / EXPORT between the app sandbox (or /sdcard) and the base dir
//
// Wire protocol (AF_UNIX SOCK_STREAM, UTF-8 lines, one request per line):
//   client: AUTH <token>
//   server: {"ok":true,"authenticated":true,...}
//   client: <COMMAND> [arg...]
//   server: <single-line JSON>
// Commands: PING STATUS START [helix|headless|jni] STOP KILL RESTART [mode]
//           CONSOLE <line> LOGTAIL <n> ENV
//           EXPORTBDS <world_folder>\t<dest_abs.mcworld>  (tab-separated)
// Mode "helix": Helix 1.26.70 native ARM64 server (source-available Go
//           rewrite of BDS, protocol 2259), using <base>/helix (see
//           experiments/helix_native/README.md). Console goes to Helix stdin.
//           Official BDS under box64 is no longer supported.
//           STAT READ WRITE MKDIR DELETE RENAME LIST COPY  (paths relative to base)
//           COPYIN <src_abs> <dest_rel>  EXPORT <src_rel> <dest_abs>
//           Two-path commands (WRITE RENAME COPY COPYIN EXPORT) take their two
//           arguments separated by a TAB so paths may contain spaces (legacy
//           space-separated form is still accepted when there is no tab).
//           EXPORTBDS converts a Helix world to a BDS (LevelDB) world in a
//           staging dir under <base>/exports/ and zips it into dest_abs (must
//           end with .mcworld, under the app sandbox or /sdcard). The running
//           active world is exported live via the in-server console hook
//           (`__bds_export`, patch 0002); other/stopped worlds via a
//           short-lived `helix -export-bds`. The .mcworld has level.dat at
//           the archive root.
//
// Build: Android NDK r27c, arm64-v8a, static libc++ (see build_loader.sh).

#ifndef _GNU_SOURCE
#define _GNU_SOURCE 1
#endif

#include <algorithm>
#include <cctype>
#include <cerrno>
#include <chrono>
#include <climits>
#include <csignal>
#include <cstdarg>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <ctime>
#include <dirent.h>
#include <fcntl.h>
#include <fstream>
#include <limits.h>
#include <poll.h>
#include <sstream>
#include <string>
#include <sys/resource.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/time.h>
#include <sys/types.h>
#include <sys/un.h>
#include <sys/wait.h>
#include <thread>
#include <unistd.h>
#include <vector>

#include "common/sha256.h"

namespace {

constexpr const char* kVersion = "1.4.1";
constexpr size_t kMaxFileBytes = 32 * 1024 * 1024;
// Base64 of kMaxFileBytes plus command/path prefix and margin, so a maximum
// size WRITE reaches op_write() and gets a JSON answer instead of being cut
// off silently by the request-line reader.
constexpr size_t kMaxRequestLineBytes = ((kMaxFileBytes + 2) / 3) * 4 + 64 * 1024;

volatile sig_atomic_t g_terminate = 0;
int g_signal_pipe[2] = {-1, -1};

void on_term_signal(int) {
    g_terminate = 1;
    if (g_signal_pipe[1] >= 0) {
        char b = 1;
        ssize_t ignored = ::write(g_signal_pipe[1], &b, 1);
        (void)ignored;
    }
}

// ---------------------------------------------------------------------------
// Small string / json / base64 / fs helpers
// ---------------------------------------------------------------------------
std::string json_escape(const std::string& s) {
    std::string o;
    o.reserve(s.size() + 16);
    for (unsigned char c : s) {
        switch (c) {
            case '\\': o += "\\\\"; break;
            case '"': o += "\\\""; break;
            case '\n': o += "\\n"; break;
            case '\r': o += "\\r"; break;
            case '\t': o += "\\t"; break;
            case '\b': o += "\\b"; break;
            case '\f': o += "\\f"; break;
            default:
                if (c < 0x20) {
                    char b[8];
                    std::snprintf(b, sizeof(b), "\\u%04x", c);
                    o += b;
                } else {
                    o += static_cast<char>(c);
                }
        }
    }
    return o;
}

std::string json_str(const std::string& s) { return "\"" + json_escape(s) + "\""; }

// Remove ANSI CSI/escape sequences (the server can emit colour codes such as
// "\x1b[31m..." or "\x1b[0m") so CONSOLE output stays readable in the app.
std::string strip_ansi(const std::string& s) {
    std::string out;
    out.reserve(s.size());
    for (size_t i = 0; i < s.size(); ++i) {
        unsigned char c = static_cast<unsigned char>(s[i]);
        if (c == 0x1b) {
            if (i + 1 < s.size() && s[i + 1] == '[') {
                size_t j = i + 2;
                while (j < s.size() && !(s[j] >= '@' && s[j] <= '~')) ++j;
                if (j < s.size()) { i = j; continue; }
            } else if (i + 1 < s.size()) {
                i += 1;
                continue;
            }
            continue;
        }
        if (c == '\r') continue;
        out.push_back(s[i]);
    }
    return out;
}

std::string json_error(const std::string& msg) {
    return "{\"ok\":false,\"error\":" + json_str(msg) + "}";
}

std::string trim(const std::string& s) {
    size_t a = 0, b = s.size();
    while (a < b && (s[a] == ' ' || s[a] == '\t' || s[a] == '\r' || s[a] == '\n')) ++a;
    while (b > a && (s[b - 1] == ' ' || s[b - 1] == '\t' || s[b - 1] == '\r' || s[b - 1] == '\n')) --b;
    return s.substr(a, b - a);
}

bool parse_int_arg(const std::string& s, long min_v, long max_v, long& out) {
    if (s.empty() || std::isspace(static_cast<unsigned char>(s[0]))) return false;
    char* end = nullptr;
    errno = 0;
    long v = std::strtol(s.c_str(), &end, 10);
    if (errno == ERANGE || end == s.c_str() || *end != '\0' || v < min_v || v > max_v) {
        return false;
    }
    out = v;
    return true;
}

std::vector<std::string> split_ws(const std::string& s, size_t max_parts = 0) {
    std::vector<std::string> out;
    size_t i = 0;
    while (i < s.size()) {
        while (i < s.size() && (s[i] == ' ' || s[i] == '\t')) ++i;
        if (i >= s.size()) break;
        if (max_parts && out.size() + 1 == max_parts) {
            out.push_back(s.substr(i));
            break;
        }
        size_t j = i;
        while (j < s.size() && s[j] != ' ' && s[j] != '\t') ++j;
        out.push_back(s.substr(i, j - i));
        i = j;
    }
    return out;
}

// Splits the rest of a two-argument command. Prefer a TAB between the two
// arguments so paths can contain spaces (pack/world names such as
// "worlds/Bedrock level/..." or "packs/.../Vein Miner BP/..."); if there is no
// tab, fall back to the legacy whitespace-separated form.
bool split_pair(const std::string& rest, std::string& first, std::string& second,
                bool allow_empty_second = false) {
    size_t tab = rest.find('\t');
    if (tab != std::string::npos) {
        first = trim(rest.substr(0, tab));
        second = trim(rest.substr(tab + 1));
        return !first.empty() && (allow_empty_second || !second.empty());
    }
    auto parts = split_ws(rest, 3);
    if (parts.size() < 2) return false;
    first = parts[0];
    second = parts[1];
    return true;
}

const char kB64[] = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";

std::string base64_encode(const std::string& in) {
    std::string out;
    out.reserve(((in.size() + 2) / 3) * 4);
    size_t i = 0;
    while (i + 2 < in.size()) {
        uint32_t v = (static_cast<unsigned char>(in[i]) << 16) |
                     (static_cast<unsigned char>(in[i + 1]) << 8) |
                     static_cast<unsigned char>(in[i + 2]);
        out.push_back(kB64[(v >> 18) & 63]);
        out.push_back(kB64[(v >> 12) & 63]);
        out.push_back(kB64[(v >> 6) & 63]);
        out.push_back(kB64[v & 63]);
        i += 3;
    }
    if (i < in.size()) {
        uint32_t v = static_cast<unsigned char>(in[i]) << 16;
        if (i + 1 < in.size()) v |= static_cast<unsigned char>(in[i + 1]) << 8;
        out.push_back(kB64[(v >> 18) & 63]);
        out.push_back(kB64[(v >> 12) & 63]);
        out.push_back(i + 1 < in.size() ? kB64[(v >> 6) & 63] : '=');
        out.push_back('=');
    }
    return out;
}

bool base64_decode(const std::string& in, std::string& out, std::string& err) {
    auto val = [](unsigned char c) -> int {
        if (c >= 'A' && c <= 'Z') return c - 'A';
        if (c >= 'a' && c <= 'z') return c - 'a' + 26;
        if (c >= '0' && c <= '9') return c - '0' + 52;
        if (c == '+') return 62;
        if (c == '/') return 63;
        return -1;
    };
    std::string s;
    s.reserve(in.size());
    for (unsigned char c : in) {
        if (c == '\r' || c == '\n' || c == ' ') continue;
        s.push_back(static_cast<char>(c));
    }
    if (s.size() % 4 != 0) {
        err = "invalid base64 length";
        return false;
    }
    out.clear();
    out.reserve((s.size() / 4) * 3);
    for (size_t i = 0; i < s.size(); i += 4) {
        int vals[4] = {0, 0, 0, 0};
        int pad = 0;
        for (int j = 0; j < 4; ++j) {
            char c = s[i + static_cast<size_t>(j)];
            if (c == '=') {
                if (j < 2 || i + 4 != s.size()) {
                    err = "invalid base64 padding";
                    return false;
                }
                if (j == 2 && s[i + 3] != '=') {
                    err = "invalid base64 padding";
                    return false;
                }
                ++pad;
                vals[j] = 0;
            } else {
                if (pad) {
                    err = "invalid base64 padding";
                    return false;
                }
                int v = val(static_cast<unsigned char>(c));
                if (v < 0) {
                    err = "invalid base64 character";
                    return false;
                }
                vals[j] = v;
            }
        }
        if ((pad == 1 && (vals[2] & 0x03) != 0) ||
            (pad == 2 && (vals[1] & 0x0F) != 0)) {
            err = "non-canonical base64 padding bits";
            return false;
        }
        uint32_t v = (static_cast<uint32_t>(vals[0]) << 18) |
                     (static_cast<uint32_t>(vals[1]) << 12) |
                     (static_cast<uint32_t>(vals[2]) << 6) |
                     static_cast<uint32_t>(vals[3]);
        out.push_back(static_cast<char>((v >> 16) & 0xFF));
        if (pad < 2) out.push_back(static_cast<char>((v >> 8) & 0xFF));
        if (pad < 1) out.push_back(static_cast<char>(v & 0xFF));
    }
    return true;
}

bool read_file(const std::string& path, std::string& out, size_t max_bytes = 32 * 1024 * 1024) {
    FILE* f = std::fopen(path.c_str(), "rb");
    if (!f) return false;
    out.clear();
    char buf[65536];
    size_t n;
    while ((n = std::fread(buf, 1, sizeof(buf), f)) > 0) {
        out.append(buf, n);
        if (out.size() > max_bytes) { std::fclose(f); return false; }
    }
    bool ok = std::ferror(f) == 0;
    std::fclose(f);
    return ok;
}

bool ensure_parent_dirs(const std::string& path) {
    size_t pos = path.find_last_of('/');
    if (pos == std::string::npos || pos == 0) return true;
    std::string dir = path.substr(0, pos);
    for (size_t i = 1; i <= dir.size(); ++i) {
        if (i == dir.size() || dir[i] == '/') {
            std::string sub = dir.substr(0, i);
            if (::mkdir(sub.c_str(), 0755) != 0 && errno != EEXIST) return false;
        }
    }
    return true;
}

// Create a unique O_EXCL temp file next to target (mkstemp also prevents
// symlink attacks on predictable ".part.<pid>" names).
int open_temp_single(const std::string& target, std::string& tmp_path, mode_t mode, std::string& err) {
    std::string tmpl = target + ".part.XXXXXX";
    std::vector<char> buf(tmpl.begin(), tmpl.end());
    buf.push_back('\0');
    int fd = ::mkstemp(buf.data());
    if (fd < 0) {
        err = std::string("mkstemp ") + target + ": " + std::strerror(errno);
        return -1;
    }
    ::fcntl(fd, F_SETFD, FD_CLOEXEC);
    if (::fchmod(fd, mode) != 0) {
        err = std::string("chmod temp: ") + std::strerror(errno);
        ::close(fd);
        ::unlink(buf.data());
        return -1;
    }
    tmp_path.assign(buf.data());
    return fd;
}

bool write_file_atomic(const std::string& path, const std::string& data, std::string& err,
                       mode_t mode = 0644) {
    if (!ensure_parent_dirs(path)) { err = std::string("mkdir parent: ") + std::strerror(errno); return false; }
    std::string tmp;
    int fd = open_temp_single(path, tmp, mode, err);
    if (fd < 0) return false;
    FILE* f = ::fdopen(fd, "wb");
    if (!f) {
        err = std::string("open ") + tmp + ": " + std::strerror(errno);
        ::close(fd);
        ::unlink(tmp.c_str());
        return false;
    }
    bool ok = data.empty() || std::fwrite(data.data(), 1, data.size(), f) == data.size();
    ok = std::fflush(f) == 0 && ok;
    ok = std::fclose(f) == 0 && ok;
    if (!ok) { ::unlink(tmp.c_str()); err = "write failed"; return false; }
    if (::rename(tmp.c_str(), path.c_str()) != 0) {
        ::unlink(tmp.c_str());
        err = std::string("rename: ") + std::strerror(errno);
        return false;
    }
    return true;
}

struct ScopedFd {
    int fd = -1;
    explicit ScopedFd(int f = -1) : fd(f) {}
    ~ScopedFd() { if (fd >= 0) ::close(fd); }
    ScopedFd(const ScopedFd&) = delete;
    ScopedFd& operator=(const ScopedFd&) = delete;
    int release() { int f = fd; fd = -1; return f; }
};

bool read_fd_path(int fd, std::string& out) {
    char buf[PATH_MAX + 1];
    std::string link = "/proc/self/fd/" + std::to_string(fd);
    ssize_t n = ::readlink(link.c_str(), buf, PATH_MAX);
    if (n <= 0 || n > PATH_MAX) return false;
    buf[n] = '\0';
    out.assign(buf, static_cast<size_t>(n));
    return true;
}

bool path_syntax_ok(const std::string& abs, std::string& err) {
    if (abs.empty() || abs[0] != '/') { err = "path must be absolute"; return false; }
    if (abs.find('\0') != std::string::npos) { err = "invalid path: NUL byte"; return false; }
    size_t i = 0;
    while (i < abs.size()) {
        size_t j = abs.find('/', i);
        std::string comp = (j == std::string::npos) ? abs.substr(i) : abs.substr(i, j - i);
        if (!comp.empty() && (comp == "." || comp == "..")) {
            err = "invalid path component: " + comp;
            return false;
        }
        if (j == std::string::npos) break;
        i = j + 1;
    }
    return true;
}

bool path_allowed_for_host(const std::string& abs) {
    std::string serr;
    if (!path_syntax_ok(abs, serr)) return false;
    static const char* prefixes[] = {
        "/data/data/", "/data/user/", "/data/user_de/", "/data/local/tmp/",
        "/sdcard/", "/storage/emulated/", "/storage/self/primary/",
        "/mnt/user/", "/mnt/pass_through/",
    };
    for (const char* p : prefixes) {
        if (abs.rfind(p, 0) == 0) return true;
    }
    return false;
}

// Returns the package directory component of an app-private sandbox path.
bool app_sandbox_pkg_dir(const std::string& abs, std::string& pkgdir) {
    const std::string ddata = "/data/data/";
    const std::string duser = "/data/user/";
    const std::string duserde = "/data/user_de/";
    if (abs.rfind(ddata, 0) == 0) {
        std::string rest = abs.substr(ddata.size());
        size_t slash = rest.find('/');
        std::string pkg = (slash == std::string::npos) ? rest : rest.substr(0, slash);
        if (pkg.empty()) return false;
        pkgdir = ddata + pkg;
        return true;
    }
    const std::string* prefix = nullptr;
    if (abs.rfind(duser, 0) == 0) prefix = &duser;
    else if (abs.rfind(duserde, 0) == 0) prefix = &duserde;
    if (!prefix) return false;
    std::string rest = abs.substr(prefix->size());
    size_t s1 = rest.find('/');
    if (s1 == std::string::npos) return false;
    std::string user = rest.substr(0, s1);
    std::string rest2 = rest.substr(s1 + 1);
    size_t s2 = rest2.find('/');
    std::string pkg = (s2 == std::string::npos) ? rest2 : rest2.substr(0, s2);
    if (user.empty() || pkg.empty()) return false;
    pkgdir = *prefix + user + "/" + pkg;
    return true;
}

bool host_path_owner_allowed(const std::string& canonical_abs, int app_uid, std::string& err) {
    if (!path_allowed_for_host(canonical_abs)) {
        err = "host path not allowed: " + canonical_abs;
        return false;
    }
    std::string pkgdir;
    bool app_area = canonical_abs.rfind("/data/data/", 0) == 0 ||
                    canonical_abs.rfind("/data/user/", 0) == 0 ||
                    canonical_abs.rfind("/data/user_de/", 0) == 0;
    bool has_pkg = app_sandbox_pkg_dir(canonical_abs, pkgdir);
    if (app_area && !has_pkg) {
        err = "invalid app sandbox path: " + canonical_abs;
        return false;
    }
    if (has_pkg) {
        if (app_uid < 0) {
            err = "app sandbox path requires --uid: " + canonical_abs;
            return false;
        }
        struct stat st;
        if (::lstat(pkgdir.c_str(), &st) != 0) {
            err = "cannot stat app sandbox dir " + pkgdir + ": " + std::strerror(errno);
            return false;
        }
        if (!S_ISDIR(st.st_mode)) {
            err = "app sandbox path is not a directory: " + pkgdir;
            return false;
        }
        if (st.st_uid != static_cast<uid_t>(app_uid)) {
            err = "app sandbox path does not belong to app uid: " + canonical_abs;
            return false;
        }
    }
    return true;
}

int open_temp_in_dir(int dirfd, std::string& tmp_name, std::string& err) {
    static unsigned long counter = 0;
    for (int attempt = 0; attempt < 32; ++attempt) {
        struct timespec ts;
        clock_gettime(CLOCK_REALTIME, &ts);
        std::string name = ".bds_tmp." + std::to_string(::getpid()) + "." +
                           std::to_string(static_cast<unsigned long long>(ts.tv_nsec)) + "." +
                           std::to_string(++counter);
        int fd = ::openat(dirfd, name.c_str(),
                          O_WRONLY | O_CREAT | O_EXCL | O_NOFOLLOW | O_CLOEXEC, 0600);
        if (fd >= 0) {
            tmp_name = name;
            return fd;
        }
        if (errno != EEXIST) {
            err = std::string("create temp file: ") + std::strerror(errno);
            return -1;
        }
    }
    err = "cannot create temporary file in destination directory";
    return -1;
}

bool open_host_parent_dir(const std::string& dest_abs, int app_uid, int& dirfd,
                          std::string& base_name, std::string& canonical_dest, std::string& err) {
    dirfd = -1;
    if (!path_syntax_ok(dest_abs, err)) return false;
    if (!path_allowed_for_host(dest_abs)) {
        err = "destination path not allowed: " + dest_abs;
        return false;
    }
    if (dest_abs.back() == '/') {
        err = "destination must be a file path";
        return false;
    }
    size_t slash = dest_abs.rfind('/');
    base_name = dest_abs.substr(slash + 1);
    if (base_name.empty() || base_name == "." || base_name == "..") {
        err = "invalid destination file name";
        return false;
    }
    std::string parent = (slash == 0) ? "/" : dest_abs.substr(0, slash);
    int fd = ::open(parent.c_str(), O_RDONLY | O_DIRECTORY | O_CLOEXEC);
    if (fd < 0) {
        err = "open destination directory " + parent + ": " + std::strerror(errno);
        return false;
    }
    std::string canonical_dir;
    if (!read_fd_path(fd, canonical_dir)) {
        ::close(fd);
        err = "cannot resolve destination directory: " + parent;
        return false;
    }
    if (canonical_dir.size() >= 10 &&
        canonical_dir.compare(canonical_dir.size() - 10, 10, " (deleted)") == 0) {
        ::close(fd);
        err = "destination directory was deleted: " + parent;
        return false;
    }
    canonical_dest = (canonical_dir == "/") ? ("/" + base_name) : (canonical_dir + "/" + base_name);
    if (!host_path_owner_allowed(canonical_dest, app_uid, err)) {
        ::close(fd);
        return false;
    }
    dirfd = fd;
    return true;
}

bool open_host_source_file(const std::string& src_abs, int app_uid, FILE*& out,
                           struct stat& st, std::string& err) {
    out = nullptr;
    if (!path_syntax_ok(src_abs, err)) return false;
    if (!path_allowed_for_host(src_abs)) {
        err = "source path not allowed: " + src_abs;
        return false;
    }
    int fd = ::open(src_abs.c_str(), O_RDONLY | O_CLOEXEC | O_NOFOLLOW | O_NONBLOCK);
    if (fd < 0) {
        err = std::string("source: ") + std::strerror(errno);
        return false;
    }
    if (::fstat(fd, &st) != 0) {
        err = std::string("source stat: ") + std::strerror(errno);
        ::close(fd);
        return false;
    }
    if (!S_ISREG(st.st_mode)) {
        ::close(fd);
        err = "source is not a regular file";
        return false;
    }
    std::string canonical;
    if (!read_fd_path(fd, canonical)) {
        ::close(fd);
        err = "cannot resolve source path: " + src_abs;
        return false;
    }
    if (!host_path_owner_allowed(canonical, app_uid, err)) {
        ::close(fd);
        return false;
    }
    FILE* f = ::fdopen(fd, "rb");
    if (!f) {
        err = std::string("fdopen source: ") + std::strerror(errno);
        ::close(fd);
        return false;
    }
    out = f;
    return true;
}

bool write_data_to_dir(int dirfd, const std::string& base_name, const std::string& data,
                       mode_t final_mode, int owner_uid, int owner_gid, std::string& err) {
    std::string tmp;
    int fd = open_temp_in_dir(dirfd, tmp, err);
    if (fd < 0) return false;
    FILE* f = ::fdopen(fd, "wb");
    if (!f) {
        err = std::string("fdopen temp: ") + std::strerror(errno);
        ::close(fd);
        ::unlinkat(dirfd, tmp.c_str(), 0);
        return false;
    }
    bool ok = data.empty() || std::fwrite(data.data(), 1, data.size(), f) == data.size();
    ok = std::fflush(f) == 0 && ok;
    if (ok && ::fchmod(fd, final_mode) != 0) {
        err = std::string("chmod temp: ") + std::strerror(errno);
        ok = false;
    }
    if (ok && owner_uid >= 0 &&
        ::fchown(fd, static_cast<uid_t>(owner_uid),
                 static_cast<gid_t>(owner_gid >= 0 ? owner_gid : owner_uid)) != 0) {
        err = std::string("chown temp: ") + std::strerror(errno);
        ok = false;
    }
    if (std::fclose(f) != 0 && ok) { err = "close temp failed"; ok = false; }
    if (!ok) {
        ::unlinkat(dirfd, tmp.c_str(), 0);
        return false;
    }
    if (::renameat(dirfd, tmp.c_str(), dirfd, base_name.c_str()) != 0) {
        ::unlinkat(dirfd, tmp.c_str(), 0);
        err = std::string("rename: ") + std::strerror(errno);
        return false;
    }
    return true;
}

bool copy_stream_to_dir(int dirfd, const std::string& base_name, FILE* in, mode_t final_mode,
                        int owner_uid, int owner_gid, std::string& err) {
    std::string tmp;
    int fd = open_temp_in_dir(dirfd, tmp, err);
    if (fd < 0) return false;
    FILE* out = ::fdopen(fd, "wb");
    if (!out) {
        err = std::string("fdopen temp: ") + std::strerror(errno);
        ::close(fd);
        ::unlinkat(dirfd, tmp.c_str(), 0);
        return false;
    }
    char buf[262144];
    size_t n;
    bool ok = true;
    while ((n = std::fread(buf, 1, sizeof(buf), in)) > 0) {
        if (std::fwrite(buf, 1, n, out) != n) { ok = false; break; }
    }
    if (std::ferror(in)) ok = false;
    if (std::fflush(out) != 0) ok = false;
    if (ok && ::fchmod(fd, final_mode) != 0) {
        err = std::string("chmod temp: ") + std::strerror(errno);
        ok = false;
    }
    if (ok && owner_uid >= 0 &&
        ::fchown(fd, static_cast<uid_t>(owner_uid),
                 static_cast<gid_t>(owner_gid >= 0 ? owner_gid : owner_uid)) != 0) {
        err = std::string("chown temp: ") + std::strerror(errno);
        ok = false;
    }
    if (std::fclose(out) != 0 && ok) { err = "close temp failed"; ok = false; }
    if (!ok) {
        ::unlinkat(dirfd, tmp.c_str(), 0);
        if (err.empty()) err = "copy failed";
        return false;
    }
    if (::renameat(dirfd, tmp.c_str(), dirfd, base_name.c_str()) != 0) {
        ::unlinkat(dirfd, tmp.c_str(), 0);
        err = std::string("rename: ") + std::strerror(errno);
        return false;
    }
    return true;
}

bool rm_rf(const std::string& path) {
    struct stat st;
    if (::lstat(path.c_str(), &st) != 0) return errno == ENOENT;
    if (!S_ISDIR(st.st_mode)) return ::unlink(path.c_str()) == 0;
    DIR* d = ::opendir(path.c_str());
    if (!d) return false;
    struct dirent* de;
    bool ok = true;
    while ((de = ::readdir(d)) != nullptr) {
        if (std::strcmp(de->d_name, ".") == 0 || std::strcmp(de->d_name, "..") == 0) continue;
        if (!rm_rf(path + "/" + de->d_name)) ok = false;
    }
    ::closedir(d);
    if (::rmdir(path.c_str()) != 0) ok = false;
    return ok;
}

bool copy_file_stream(const std::string& src, const std::string& dst, std::string& err);
bool mkdir_p(const std::string& path);

bool copy_tree(const std::string& src, const std::string& dst, std::string& err) {
    struct stat st;
    if (::lstat(src.c_str(), &st) != 0) { err = std::string("stat ") + src + ": " + std::strerror(errno); return false; }
    if (S_ISLNK(st.st_mode)) { err = "refusing to copy symlink: " + src; return false; }
    if (S_ISDIR(st.st_mode)) {
        if (!mkdir_p(dst)) { err = "mkdir " + dst + ": " + std::strerror(errno); return false; }
        DIR* d = ::opendir(src.c_str());
        if (!d) { err = "opendir " + src + ": " + std::strerror(errno); return false; }
        struct dirent* de;
        bool ok = true;
        while ((de = ::readdir(d)) != nullptr) {
            if (std::strcmp(de->d_name, ".") == 0 || std::strcmp(de->d_name, "..") == 0) continue;
            if (!copy_tree(src + "/" + de->d_name, dst + "/" + de->d_name, err)) { ok = false; break; }
        }
        ::closedir(d);
        return ok;
    }
    if (S_ISREG(st.st_mode)) {
        std::string cerr;
        if (!copy_file_stream(src, dst, cerr)) { err = cerr; return false; }
        ::chmod(dst.c_str(), st.st_mode & 0777);
        return true;
    }
    err = "unsupported file type: " + src;
    return false;
}

bool copy_stream_to_path(FILE* in, const std::string& dst, mode_t mode, std::string& err) {
    if (!ensure_parent_dirs(dst)) { err = "mkdir dest parent failed"; return false; }
    std::string tmp;
    int fd = open_temp_single(dst, tmp, mode, err);
    if (fd < 0) return false;
    FILE* out = ::fdopen(fd, "wb");
    if (!out) {
        err = std::string("open dest: ") + std::strerror(errno);
        ::close(fd);
        ::unlink(tmp.c_str());
        return false;
    }
    char buf[262144];
    size_t n;
    bool ok = true;
    while ((n = std::fread(buf, 1, sizeof(buf), in)) > 0) {
        if (std::fwrite(buf, 1, n, out) != n) { ok = false; break; }
    }
    if (std::ferror(in)) ok = false;
    if (std::fflush(out) != 0) ok = false;
    if (std::fclose(out) != 0 && ok) ok = false;
    if (!ok) { ::unlink(tmp.c_str()); err = "copy failed"; return false; }
    if (::rename(tmp.c_str(), dst.c_str()) != 0) {
        ::unlink(tmp.c_str());
        err = std::string("rename: ") + std::strerror(errno);
        return false;
    }
    return true;
}

bool copy_file_stream(const std::string& src, const std::string& dst, std::string& err) {
    FILE* in = std::fopen(src.c_str(), "rb");
    if (!in) { err = std::string("open source: ") + std::strerror(errno); return false; }
    bool ok = copy_stream_to_path(in, dst, 0644, err);
    std::fclose(in);
    return ok;
}

bool mkdir_p(const std::string& path) {
    for (size_t i = 1; i <= path.size(); ++i) {
        if (i == path.size() || path[i] == '/') {
            std::string sub = path.substr(0, i);
            if (::mkdir(sub.c_str(), 0755) != 0 && errno != EEXIST) return false;
        }
    }
    return true;
}

bool normalize_rel(const std::string& rel, std::string& out, std::string& err) {
    if (rel.empty()) { err = "empty relative path"; return false; }
    std::vector<std::string> parts;
    size_t i = 0;
    while (i < rel.size()) {
        size_t j = rel.find('/', i);
        std::string p = (j == std::string::npos) ? rel.substr(i) : rel.substr(i, j - i);
        if (p.empty() || p == ".") {
            // skip
        } else if (p == "..") {
            if (parts.empty()) { err = "path escapes base directory"; return false; }
            parts.pop_back();
        } else {
            if (p.find('\0') != std::string::npos) { err = "invalid path"; return false; }
            parts.push_back(p);
        }
        if (j == std::string::npos) break;
        i = j + 1;
    }
    if (parts.empty()) { err = "empty relative path"; return false; }
    out.clear();
    for (size_t k = 0; k < parts.size(); ++k) {
        if (k) out += "/";
        out += parts[k];
    }
    return true;
}



bool send_all(int fd, const char* data, size_t len) {
    size_t off = 0;
    while (off < len) {
        ssize_t n = ::send(fd, data + off, len - off, MSG_NOSIGNAL);
        if (n <= 0) {
            if (n < 0 && errno == EINTR) continue;
            return false;
        }
        off += static_cast<size_t>(n);
    }
    return true;
}

bool send_line(int fd, const std::string& line) {
    std::string out = line;
    out.push_back('\n');
    return send_all(fd, out.data(), out.size());
}

bool write_all_fd(int fd, const char* data, size_t len) {
    size_t off = 0;
    while (off < len) {
        ssize_t n = ::write(fd, data + off, len - off);
        if (n < 0) {
            if (errno == EINTR) continue;
            return false;
        }
        if (n == 0) return false;
        off += static_cast<size_t>(n);
    }
    return true;
}

bool recv_line(int fd, std::string& out, int timeout_ms, size_t max_len = 16 * 1024 * 1024) {
    out.clear();
    char buf[4096];
    auto deadline = std::chrono::steady_clock::now() + std::chrono::milliseconds(timeout_ms);
    for (;;) {
        auto remain = std::chrono::duration_cast<std::chrono::milliseconds>(
            deadline - std::chrono::steady_clock::now()).count();
        if (remain <= 0) return false;
        struct pollfd pfd{fd, POLLIN, 0};
        int pr = ::poll(&pfd, 1, static_cast<int>(remain));
        if (pr < 0) {
            if (errno == EINTR) continue;
            return false;
        }
        if (pr == 0) return false;
        ssize_t n = ::recv(fd, buf, sizeof(buf), 0);
        if (n < 0) {
            if (errno == EINTR) continue;
            return false;
        }
        if (n == 0) return false;  // require a completed newline-terminated line
        for (ssize_t i = 0; i < n; ++i) {
            char c = buf[i];
            if (c == '\n') {
                if (!out.empty() && out.back() == '\r') out.pop_back();
                return true;
            }
            if (out.size() >= max_len) return false;
            out.push_back(c);
        }
    }
}

bool connect_ctl(const std::string& path, int timeout_ms) {
    if (path.empty() || path.size() >= sizeof(sockaddr_un::sun_path)) return -1;
    int fd = ::socket(AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC, 0);
    if (fd < 0) return -1;
    struct sockaddr_un addr;
    std::memset(&addr, 0, sizeof(addr));
    addr.sun_family = AF_UNIX;
    std::strncpy(addr.sun_path, path.c_str(), sizeof(addr.sun_path) - 1);
    // Non-blocking connect with timeout so a stuck loader never hangs daemon.
    int flags = ::fcntl(fd, F_GETFL, 0);
    ::fcntl(fd, F_SETFL, flags | O_NONBLOCK);
    int rc = ::connect(fd, reinterpret_cast<struct sockaddr*>(&addr), sizeof(addr));
    if (rc != 0 && errno != EINPROGRESS) {
        ::close(fd);
        return -1;
    }
    if (rc != 0) {
        struct pollfd pfd{fd, POLLOUT, 0};
        int pr = ::poll(&pfd, 1, timeout_ms);
        if (pr <= 0) { ::close(fd); return -1; }
        int soerr = 0;
        socklen_t sl = sizeof(soerr);
        if (::getsockopt(fd, SOL_SOCKET, SO_ERROR, &soerr, &sl) != 0 || soerr != 0) {
            ::close(fd);
            return -1;
        }
    }
    ::fcntl(fd, F_SETFL, flags);
    struct timeval tv{static_cast<long>(timeout_ms / 1000), static_cast<long>((timeout_ms % 1000) * 1000)};
    ::setsockopt(fd, SOL_SOCKET, SO_RCVTIMEO, &tv, sizeof(tv));
    ::setsockopt(fd, SOL_SOCKET, SO_SNDTIMEO, &tv, sizeof(tv));
    return fd;
}

std::string ctl_request(const std::string& path, const std::string& line, int timeout_ms = 3000) {
    int fd = connect_ctl(path, timeout_ms);
    if (fd < 0) return "";
    send_line(fd, line);
    std::string resp;
    recv_line(fd, resp, timeout_ms);
    ::close(fd);
    return resp;
}

// ---------------------------------------------------------------------------
// Store-only ZIP writer for .mcworld exports (no compression dependency)
// ---------------------------------------------------------------------------
uint32_t zip_crc32_update(uint32_t crc, const void* data, size_t len) {
    static uint32_t table[256];
    static bool ready = false;
    if (!ready) {
        for (uint32_t i = 0; i < 256; ++i) {
            uint32_t c = i;
            for (int k = 0; k < 8; ++k) c = (c & 1u) ? (0xEDB88320u ^ (c >> 1)) : (c >> 1);
            table[i] = c;
        }
        ready = true;
    }
    const unsigned char* p = static_cast<const unsigned char*>(data);
    crc ^= 0xFFFFFFFFu;
    for (size_t i = 0; i < len; ++i) crc = table[(crc ^ p[i]) & 0xFFu] ^ (crc >> 8);
    return crc ^ 0xFFFFFFFFu;
}

void zip_put16(std::string& s, uint16_t v) {
    s.push_back(static_cast<char>(v & 0xFF));
    s.push_back(static_cast<char>((v >> 8) & 0xFF));
}

void zip_put32(std::string& s, uint32_t v) {
    s.push_back(static_cast<char>(v & 0xFF));
    s.push_back(static_cast<char>((v >> 8) & 0xFF));
    s.push_back(static_cast<char>((v >> 16) & 0xFF));
    s.push_back(static_cast<char>((v >> 24) & 0xFF));
}

struct ZipSrcFile {
    std::string name;
    std::string path;
    struct stat st;
};

void zip_collect_files(const std::string& root, const std::string& rel,
                       std::vector<ZipSrcFile>& out, std::string& err) {
    std::string dir = rel.empty() ? root : root + "/" + rel;
    DIR* d = ::opendir(dir.c_str());
    if (!d) { err = "opendir " + (rel.empty() ? root : rel) + ": " + std::strerror(errno); return; }
    struct dirent* de;
    while ((de = ::readdir(d)) != nullptr) {
        if (std::strcmp(de->d_name, ".") == 0 || std::strcmp(de->d_name, "..") == 0) continue;
        std::string childRel = rel.empty() ? de->d_name : rel + "/" + de->d_name;
        std::string childAbs = root + "/" + childRel;
        struct stat st;
        if (::lstat(childAbs.c_str(), &st) != 0) {
            err = "stat " + childRel + ": " + std::strerror(errno);
            ::closedir(d);
            return;
        }
        if (S_ISDIR(st.st_mode)) {
            zip_collect_files(root, childRel, out, err);
            if (!err.empty()) { ::closedir(d); return; }
        } else if (S_ISREG(st.st_mode)) {
            ZipSrcFile f;
            f.name = childRel;
            f.path = childAbs;
            f.st = st;
            out.push_back(f);
        } else if (S_ISLNK(st.st_mode)) {
            err = "refusing symlink in world: " + childRel;
            ::closedir(d);
            return;
        } else {
            err = "unsupported file type in world: " + childRel;
            ::closedir(d);
            return;
        }
    }
    ::closedir(d);
}

struct ZipCdEntry {
    std::string name;
    uint32_t crc;
    uint32_t size;
    uint32_t offset;
    uint16_t dtime;
    uint16_t ddate;
};

// Writes every regular file under src_dir into dest_file as a ZIP archive
// (method 0 = stored), with file paths relative to src_dir and level.dat at
// the archive root, the layout Minecraft/BDS expect in a .mcworld.
bool zip_store_tree(const std::string& src_dir, int out_dirfd, const std::string& dest_name,
                    mode_t final_mode, int owner_uid, int owner_gid,
                    long long& total_bytes, int& file_count, std::string& err) {
    std::vector<ZipSrcFile> files;
    zip_collect_files(src_dir, "", files, err);
    if (!err.empty()) return false;
    std::sort(files.begin(), files.end(),
              [](const ZipSrcFile& a, const ZipSrcFile& b) { return a.name < b.name; });
    if (files.empty()) { err = "nothing to zip"; return false; }
    if (files.size() > 0xFFFF) { err = "too many files for ZIP32 export"; return false; }
    std::string tmp;
    int out_fd = open_temp_in_dir(out_dirfd, tmp, err);
    if (out_fd < 0) return false;
    FILE* out = ::fdopen(out_fd, "wb");
    if (!out) {
        err = std::string("fdopen temp: ") + std::strerror(errno);
        ::close(out_fd);
        ::unlinkat(out_dirfd, tmp.c_str(), 0);
        return false;
    }

    std::vector<ZipCdEntry> cd;
    cd.reserve(files.size());
    bool ok = true;
    uint64_t offset = 0;
    total_bytes = 0;
    file_count = 0;
    auto write_bytes = [&](const void* p, size_t n) -> bool {
        if (n == 0) return true;
        if (std::fwrite(p, 1, n, out) != n) return false;
        offset += n;
        return true;
    };
    char buf[262144];
    for (const auto& fe : files) {
        uint64_t fsize = static_cast<uint64_t>(fe.st.st_size);
        if (fsize >= 0xFFFFFFFFull || fe.name.size() > 0xFFFF || offset >= 0x3FFFFFFFull) {
            err = "world too large for ZIP32 export";
            ok = false;
            break;
        }
        uint32_t size = static_cast<uint32_t>(fsize);
        FILE* in = std::fopen(fe.path.c_str(), "rb");
        if (!in) { err = "open " + fe.name + ": " + std::strerror(errno); ok = false; break; }
        uint32_t crc = 0;
        uint64_t count = 0;
        size_t n;
        while ((n = std::fread(buf, 1, sizeof(buf), in)) > 0) {
            crc = zip_crc32_update(crc, buf, n);
            count += n;
        }
        if (std::ferror(in) || count != fsize) {
            std::fclose(in);
            err = "read " + fe.name + " failed";
            ok = false;
            break;
        }
        ::rewind(in);
        struct tm tmv;
        std::memset(&tmv, 0, sizeof(tmv));
        time_t mt = fe.st.st_mtime;
        localtime_r(&mt, &tmv);
        int year = tmv.tm_year + 1900;
        if (year < 1980) year = 1980;
        if (year > 2107) year = 2107;
        uint16_t ddate = static_cast<uint16_t>(((year - 1980) << 9) | ((tmv.tm_mon + 1) << 5) | tmv.tm_mday);
        uint16_t dtime = static_cast<uint16_t>((tmv.tm_hour << 11) | (tmv.tm_min << 5) | (tmv.tm_sec / 2));
        uint32_t local_off = static_cast<uint32_t>(offset);

        std::string hdr;
        zip_put32(hdr, 0x04034b50u);
        zip_put16(hdr, 20);
        zip_put16(hdr, 0x0800);  // UTF-8 file names
        zip_put16(hdr, 0);       // stored
        zip_put16(hdr, dtime);
        zip_put16(hdr, ddate);
        zip_put32(hdr, crc);
        zip_put32(hdr, size);
        zip_put32(hdr, size);
        zip_put16(hdr, static_cast<uint16_t>(fe.name.size()));
        zip_put16(hdr, 0);
        hdr += fe.name;
        if (!write_bytes(hdr.data(), hdr.size())) { std::fclose(in); err = "write failed"; ok = false; break; }

        count = 0;
        while ((n = std::fread(buf, 1, sizeof(buf), in)) > 0) {
            if (!write_bytes(buf, n)) { ok = false; break; }
            count += n;
        }
        std::fclose(in);
        if (!ok) { err = "write failed"; break; }
        if (count != fsize) { err = "file changed while exporting: " + fe.name; ok = false; break; }

        ZipCdEntry e;
        e.name = fe.name;
        e.crc = crc;
        e.size = size;
        e.offset = local_off;
        e.dtime = dtime;
        e.ddate = ddate;
        cd.push_back(e);
        total_bytes += static_cast<long long>(fsize);
        file_count++;
    }
    if (ok) {
        if (offset >= 0xFFFFFFFFull) {
            err = "world too large for ZIP32 export";
            ok = false;
        } else {
            uint32_t cd_offset = static_cast<uint32_t>(offset);
            std::string cdbuf;
            for (const auto& e : cd) {
                zip_put32(cdbuf, 0x02014b50u);
                zip_put16(cdbuf, (3 << 8) | 20);  // made by Unix, v2.0
                zip_put16(cdbuf, 20);
                zip_put16(cdbuf, 0x0800);
                zip_put16(cdbuf, 0);
                zip_put16(cdbuf, e.dtime);
                zip_put16(cdbuf, e.ddate);
                zip_put32(cdbuf, e.crc);
                zip_put32(cdbuf, e.size);
                zip_put32(cdbuf, e.size);
                zip_put16(cdbuf, static_cast<uint16_t>(e.name.size()));
                zip_put16(cdbuf, 0);  // extra
                zip_put16(cdbuf, 0);  // comment
                zip_put16(cdbuf, 0);  // disk
                zip_put16(cdbuf, 0);  // internal attrs
                zip_put32(cdbuf, 0100644u << 16);  // -rw-r--r--
                zip_put32(cdbuf, e.offset);
                cdbuf += e.name;
            }
            if (!write_bytes(cdbuf.data(), cdbuf.size())) {
                err = "write central directory failed";
                ok = false;
            } else if (offset >= 0xFFFFFFFFull) {
                err = "world too large for ZIP32 export";
                ok = false;
            } else {
                std::string eocd;
                zip_put32(eocd, 0x06054b50u);
                zip_put16(eocd, 0);
                zip_put16(eocd, 0);
                uint16_t cnt = static_cast<uint16_t>(cd.size());
                zip_put16(eocd, cnt);
                zip_put16(eocd, cnt);
                zip_put32(eocd, static_cast<uint32_t>(cdbuf.size()));
                zip_put32(eocd, cd_offset);
                zip_put16(eocd, 0);
                if (!write_bytes(eocd.data(), eocd.size())) {
                    err = "write end record failed";
                    ok = false;
                }
            }
        }
    }
    if (std::fflush(out) != 0 && ok) { err = "flush failed"; ok = false; }
    if (ok && ::fchmod(out_fd, final_mode) != 0) {
        err = std::string("chmod temp: ") + std::strerror(errno);
        ok = false;
    }
    if (ok && owner_uid >= 0 &&
        ::fchown(out_fd, static_cast<uid_t>(owner_uid),
                 static_cast<gid_t>(owner_gid >= 0 ? owner_gid : owner_uid)) != 0) {
        err = std::string("chown temp: ") + std::strerror(errno);
        ok = false;
    }
    if (std::fclose(out) != 0 && ok) { err = "close failed"; ok = false; }
    if (ok) {
        if (::renameat(out_dirfd, tmp.c_str(), out_dirfd, dest_name.c_str()) != 0) {
            err = std::string("rename: ") + std::strerror(errno);
            ok = false;
        }
    }
    if (!ok) ::unlinkat(out_dirfd, tmp.c_str(), 0);
    return ok;
}

// ---------------------------------------------------------------------------
// server.properties helpers (level-name lookup / temporary copy)
// ---------------------------------------------------------------------------
std::string prop_get(const std::string& text, const std::string& key) {
    size_t pos = 0;
    while (pos <= text.size()) {
        size_t nl = text.find('\n', pos);
        std::string line = text.substr(pos, nl == std::string::npos ? std::string::npos : nl - pos);
        std::string t = trim(line);
        if (!t.empty() && t[0] != '#') {
            size_t eq = t.find('=');
            if (eq != std::string::npos && trim(t.substr(0, eq)) == key) {
                return trim(t.substr(eq + 1));
            }
        }
        if (nl == std::string::npos) break;
        pos = nl + 1;
    }
    return "";
}

std::string prop_set(const std::string& text, const std::string& key, const std::string& value) {
    std::string out;
    bool replaced = false;
    size_t pos = 0;
    while (pos < text.size()) {
        size_t nl = text.find('\n', pos);
        std::string line = text.substr(pos, nl == std::string::npos ? std::string::npos : nl - pos);
        if (!line.empty() && line.back() == '\r') line.pop_back();
        std::string t = trim(line);
        bool is_target = false;
        if (!t.empty() && t[0] != '#') {
            size_t eq = t.find('=');
            if (eq != std::string::npos && trim(t.substr(0, eq)) == key) is_target = true;
        }
        if (is_target) {
            out += key + "=" + value + "\n";
            replaced = true;
        } else {
            out += line + "\n";
        }
        if (nl == std::string::npos) { pos = text.size(); break; }
        pos = nl + 1;
    }
    if (!replaced) out += key + "=" + value + "\n";
    return out;
}

// ---------------------------------------------------------------------------
// Daemon state
// ---------------------------------------------------------------------------
struct Options {
    std::string base = "/data/local/tmp/native_bds";
    std::string socket_path;     // default <base>/run/rootd.sock
    std::string token_file;      // default <base>/run/rootd.token
    std::string token_value;     // optional explicit token (also written)
    std::string mode = "helix";
    std::string cpus;
    int nice_value = 0;
    std::string pairip_policy = "warn";
    int app_uid = -1;
    int app_gid = -1;
    bool autostart = false;
    bool no_auth = false;
    bool verbose = false;
};

struct Daemon {
    Options opt;
    std::string token;
    int listen_fd = -1;
    pid_t loader_pid = -1;
    bool loader_running = false;
    int last_exit_code = -1;
    std::string loader_mode = "helix";
    int game_stdin_fd = -1;  // write end of pipe -> server stdin in mode "helix"
    std::chrono::steady_clock::time_point loader_started_steady;
    std::chrono::system_clock::time_point loader_started_wall;
    std::chrono::steady_clock::time_point daemon_started;

    std::string base() const { return opt.base; }
    std::string lib_dir() const { return opt.base + "/lib"; }
    std::string stub_dir() const { return opt.base + "/stubs"; }
    std::string data_dir() const { return opt.base + "/data"; }
    std::string worlds_dir() const { return opt.base + "/worlds"; }
    std::string packs_dir() const { return opt.base + "/packs"; }
    std::string assets_dir() const { return opt.base + "/assets"; }
    std::string logs_dir() const { return opt.base + "/data/logs"; }
    std::string loader_log() const { return logs_dir() + "/loader.log"; }
    std::string ctl_socket() const { return opt.base + "/run/bds_ctl.sock"; }
    std::string ctl_fifo() const { return opt.base + "/run/loader.fifo"; }
    std::string pid_file() const { return opt.base + "/run/loader.pid"; }
    std::string helix_dir() const { return opt.base + "/helix"; }
    std::string helix_bin() const { return helix_dir() + "/helix"; }
    std::string helix_worlds_dir() const { return helix_dir() + "/worlds"; }

    void close_game_stdin() {
        if (game_stdin_fd >= 0) {
            ::close(game_stdin_fd);
            game_stdin_fd = -1;
        }
    }

    void log(const char* fmt, ...) {
        char buf[2048];
        va_list ap;
        va_start(ap, fmt);
        vsnprintf(buf, sizeof(buf), fmt, ap);
        va_end(ap);
        struct timespec ts;
        clock_gettime(CLOCK_REALTIME, &ts);
        struct tm tmv;
        localtime_r(&ts.tv_sec, &tmv);
        std::fprintf(stdout, "[%04d-%02d-%02d %02d:%02d:%02d.%03ld][rootd] %s\n",
                     tmv.tm_year + 1900, tmv.tm_mon + 1, tmv.tm_mday,
                     tmv.tm_hour, tmv.tm_min, tmv.tm_sec,
                     static_cast<long>(ts.tv_nsec / 1000000L), buf);
        std::fflush(stdout);
    }

    void chown_to_app(const std::string& path) {
        if (opt.app_uid >= 0) {
            if (::chown(path.c_str(), opt.app_uid, opt.app_gid >= 0 ? opt.app_gid : opt.app_uid) != 0) {
                log("chown(%s, %d) failed: %s", path.c_str(), opt.app_uid, std::strerror(errno));
            }
        }
    }

    void persist_token() {
        if (opt.token_file.empty()) return;
        ensure_parent_dirs(opt.token_file);
        std::string err;
        std::string data = token + "\n";
        bool secure = path_allowed_for_host(opt.token_file);
        if (secure) {
            int dirfd = -1;
            std::string base_name, canonical_dest;
            if (!open_host_parent_dir(opt.token_file, opt.app_uid, dirfd, base_name,
                                      canonical_dest, err)) {
                log("cannot write token file %s: %s", opt.token_file.c_str(), err.c_str());
                return;
            }
            ScopedFd guard(dirfd);
            int owner = (opt.app_uid >= 0) ? opt.app_uid : -1;
            if (!write_data_to_dir(guard.fd, base_name, data, 0600, owner,
                                   opt.app_gid >= 0 ? opt.app_gid : owner, err)) {
                log("cannot write token file %s: %s", opt.token_file.c_str(), err.c_str());
            }
            return;
        }
        if (!write_file_atomic(opt.token_file, data, err, 0600)) {
            log("cannot write token file %s: %s", opt.token_file.c_str(), err.c_str());
            return;
        }
        ::chmod(opt.token_file.c_str(), 0600);
        chown_to_app(opt.token_file);
    }

    std::string load_or_create_token() {
        if (!opt.token_value.empty()) {
            token = opt.token_value;
            persist_token();
            return token;
        }
        if (!opt.token_file.empty()) {
            std::string content;
            if (read_file(opt.token_file, content, 4096)) {
                std::string t = trim(content);
                if (t.size() >= 16 && t.size() <= 256) {
                    token = t;
                    return token;
                }
            }
        }
        uint8_t rnd[24];
        bool ok = false;
        int fd = ::open("/dev/urandom", O_RDONLY | O_CLOEXEC);
        if (fd >= 0) {
            ok = ::read(fd, rnd, sizeof(rnd)) == static_cast<ssize_t>(sizeof(rnd));
            ::close(fd);
        }
        if (!ok) {
            for (size_t i = 0; i < sizeof(rnd); ++i) rnd[i] = static_cast<uint8_t>(rand() & 0xFF);
        }
        static const char hex[] = "0123456789abcdef";
        token.clear();
        for (uint8_t b : rnd) {
            token.push_back(hex[b >> 4]);
            token.push_back(hex[b & 15]);
        }
        persist_token();
        return token;
    }

    bool token_matches(const std::string& supplied) const {
        if (opt.no_auth) return true;
        if (supplied.size() != token.size()) return false;
        unsigned char diff = 0;
        for (size_t i = 0; i < token.size(); ++i) {
            diff |= static_cast<unsigned char>(token[i] ^ supplied[i]);
        }
        return diff == 0;
    }

    bool ensure_layout(std::string& err) {
        std::string dirs[] = {
            opt.base, opt.base + "/run", data_dir(), logs_dir(), worlds_dir(), packs_dir(),
            assets_dir(), helix_dir(), helix_worlds_dir(), opt.base + "/exports",
            data_dir() + "/games/com.mojang/minecraftWorlds",
            packs_dir() + "/resource_packs", packs_dir() + "/behavior_packs",
            opt.base + "/lib", stub_dir(),
        };
        for (const auto& d : dirs) {
            if (!mkdir_p(d)) { err = "mkdir " + d + ": " + std::strerror(errno); return false; }
        }
        // Seed server.properties from config/ template if missing.
        std::string cfg = data_dir() + "/server.properties";
        struct stat st;
        if (::stat(cfg.c_str(), &st) != 0) {
            std::string tmpl;
            if (read_file(opt.base + "/config/server.properties", tmpl, 1024 * 1024) ||
                read_file(opt.base + "/config.default/server.properties", tmpl, 1024 * 1024)) {
                std::string werr;
                write_file_atomic(cfg, tmpl, werr);
            } else {
                std::string werr;
                write_file_atomic(cfg,
                    "server-name=Bedrock Local Server\n"
                    "gamemode=survival\ndifficulty=easy\nmax-players=10\n"
                    "view-distance=10\ntick-distance=4\nlevel-name=Bedrock level\n"
                    "server-port=19132\nonline-mode=false\n", werr);
            }
            log("seeded %s", cfg.c_str());
        }
        return true;
    }

    void reap() {
        if (loader_pid <= 0) {
            loader_running = false;
            return;
        }
        int status = 0;
        pid_t r = ::waitpid(loader_pid, &status, WNOHANG);
        if (r == loader_pid) {
            loader_running = false;
            close_game_stdin();
            if (WIFEXITED(status)) last_exit_code = WEXITSTATUS(status);
            else if (WIFSIGNALED(status)) last_exit_code = 128 + WTERMSIG(status);
            log("loader pid=%d exited, code=%d", static_cast<int>(loader_pid), last_exit_code);
            ::unlink(pid_file().c_str());
            loader_pid = -1;
        } else if (r < 0 && errno == ECHILD) {
            loader_running = false;
            close_game_stdin();
            loader_pid = -1;
            last_exit_code = -1;
            ::unlink(pid_file().c_str());
        } else {
            // Defensive: treat missing process as exited.
            if (::kill(loader_pid, 0) != 0 && errno == ESRCH) {
                loader_running = false;
                close_game_stdin();
                last_exit_code = -1;
                log("loader pid=%d disappeared", static_cast<int>(loader_pid));
                loader_pid = -1;
                ::unlink(pid_file().c_str());
            }
        }
    }

    struct ProcStats {
        bool ok = false;
        long rss_kb = 0;
        unsigned long long utime = 0, stime = 0;
        long threads = 0;
        unsigned long long start_ticks = 0;
    };

    ProcStats read_proc_stats(pid_t pid) {
        ProcStats ps;
        std::string stat_line;
        if (!read_file("/proc/" + std::to_string(pid) + "/stat", stat_line, 8192)) return ps;
        size_t rp = stat_line.rfind(')');
        if (rp == std::string::npos) return ps;
        std::istringstream iss(stat_line.substr(rp + 2));
        std::string tok;
        int idx = 3;  // field 3 = state (first token after ')')
        unsigned long long minflt = 0;
        long page_kb = ::sysconf(_SC_PAGESIZE) / 1024;
        if (page_kb <= 0) page_kb = 4;
        while (iss >> tok) {
            if (idx == 14) ps.utime = std::strtoull(tok.c_str(), nullptr, 10);
            else if (idx == 15) ps.stime = std::strtoull(tok.c_str(), nullptr, 10);
            else if (idx == 20) ps.threads = std::strtol(tok.c_str(), nullptr, 10);
            else if (idx == 22) ps.start_ticks = std::strtoull(tok.c_str(), nullptr, 10);
            else if (idx == 24) { ps.rss_kb = static_cast<long>(std::strtoull(tok.c_str(), nullptr, 10) * static_cast<unsigned long long>(page_kb)); ps.ok = true; break; }
            (void)minflt;
            ++idx;
        }
        return ps;
    }

    long read_max_temp_mc() {
        long best = -999999;
        DIR* d = ::opendir("/sys/class/thermal");
        if (!d) return best;
        struct dirent* de;
        while ((de = ::readdir(d)) != nullptr) {
            if (std::strncmp(de->d_name, "thermal_zone", 12) != 0) continue;
            std::string p = std::string("/sys/class/thermal/") + de->d_name + "/temp";
            std::string s;
            if (read_file(p, s, 64)) {
                long v = std::strtol(trim(s).c_str(), nullptr, 10);
                if (v > best) best = v;
            }
        }
        ::closedir(d);
        return best;
    }

    std::string read_loadavg() {
        std::string s;
        if (!read_file("/proc/loadavg", s, 256)) return "";
        std::vector<std::string> parts = split_ws(s, 4);
        return parts.empty() ? "" : parts[0];
    }

    std::string state_json() {
        reap();
        auto now = std::chrono::steady_clock::now();
        long long up_ms = std::chrono::duration_cast<std::chrono::milliseconds>(now - loader_started_steady).count();
        long long daemon_up_ms = std::chrono::duration_cast<std::chrono::milliseconds>(now - daemon_started).count();
        long long started_wall = std::chrono::duration_cast<std::chrono::seconds>(
            loader_started_wall.time_since_epoch()).count();
        std::string pid_s = loader_running ? std::to_string(loader_pid) : "";
        std::string out = "{";
        out += "\"ok\":true";
        out += ",\"service\":\"bds_rootd\",\"version\":" + json_str(kVersion);
        out += ",\"daemon_pid\":" + std::to_string(::getpid());
        out += ",\"daemon_uptime_ms\":" + std::to_string(daemon_up_ms);
        out += ",\"loader_running\":" + std::string(loader_running ? "true" : "false");
        out += ",\"loader_pid\":" + (pid_s.empty() ? "0" : pid_s);
        out += ",\"loader_mode\":" + json_str(loader_mode);
        out += ",\"last_exit_code\":" + std::to_string(last_exit_code);
        out += ",\"loader_uptime_ms\":" + std::to_string(loader_running ? up_ms : 0);
        out += ",\"loader_started_epoch_s\":" + std::to_string(loader_running ? started_wall : 0);
        if (loader_running) {
            ProcStats ps = read_proc_stats(loader_pid);
            if (ps.ok) {
                out += ",\"rss_kb\":" + std::to_string(ps.rss_kb);
                out += ",\"cpu_ticks\":" + std::to_string(ps.utime + ps.stime);
                out += ",\"utime_ticks\":" + std::to_string(ps.utime);
                out += ",\"stime_ticks\":" + std::to_string(ps.stime);
                out += ",\"threads\":" + std::to_string(ps.threads);
            }
        }
        long temp = read_max_temp_mc();
        if (temp > -999999) {
            char tb[32];
            std::snprintf(tb, sizeof(tb), "%.1f", temp / 1000.0);
            out += ",\"temp_c\":" + std::string(tb);
        }
        std::string load = read_loadavg();
        if (!load.empty()) out += ",\"load1\":" + load;
        out += ",\"base\":" + json_str(opt.base);
        out += ",\"data_dir\":" + json_str(data_dir());
        out += ",\"worlds_dir\":" + json_str(worlds_dir());
        out += ",\"packs_dir\":" + json_str(packs_dir());
        out += ",\"assets_dir\":" + json_str(assets_dir());
        out += ",\"lib_dir\":" + json_str(lib_dir());
        out += ",\"ctl_socket\":" + json_str(ctl_socket());
        out += ",\"socket_path\":" + json_str(opt.socket_path);
        out += ",\"token_file\":" + json_str(opt.token_file);
        out += ",\"pairip_policy\":" + json_str(opt.pairip_policy);
        out += "}";
        return out;
    }

    bool loader_binary_ok(std::string& err) {
        std::string bin = opt.base + "/bds_android_loader";
        struct stat st;
        if (::stat(bin.c_str(), &st) != 0) { err = "loader binary missing: " + bin; return false; }
        if (!(st.st_mode & S_IXUSR)) { err = "loader binary not executable: " + bin; return false; }
        return true;
    }

    bool helix_runtime_ok(std::string& err) {
        struct stat st;
        if (::stat(helix_bin().c_str(), &st) != 0) { err = "helix binary missing: " + helix_bin(); return false; }
        if (::access(helix_bin().c_str(), X_OK) != 0) { err = "helix binary not executable: " + helix_bin(); return false; }
        if (::stat(helix_dir().c_str(), &st) != 0 || !S_ISDIR(st.st_mode)) {
            err = "helix dir missing: " + helix_dir(); return false;
        }
        if (::stat(helix_worlds_dir().c_str(), &st) != 0 || !S_ISDIR(st.st_mode)) {
            err = "helix worlds dir missing: " + helix_worlds_dir(); return false;
        }
        return true;
    }

    // Mode "helix": native ARM64 Helix 1.26.70 server (Go rewrite built from
    // decompiled BDS). Working directory <base>/helix holds worlds/, keys/,
    // permissions.json, ...; the config is the app-managed
    // <base>/data/server.properties. stdin is a pipe kept by the daemon for
    // CONSOLE / graceful "stop".
    std::string start_helix() {
        reap();
        if (loader_running) {
            return "{\"ok\":true,\"already_running\":true,\"loader_pid\":" + std::to_string(loader_pid) + "}";
        }
        std::string err;
        if (!helix_runtime_ok(err)) return json_error(err);
        const std::string cfg = data_dir() + "/server.properties";
        struct stat cfg_st;
        if (::stat(cfg.c_str(), &cfg_st) != 0 || !S_ISREG(cfg_st.st_mode)) {
            return json_error("server.properties missing: " + cfg);
        }
        int pfd[2] = {-1, -1};
        if (::pipe2(pfd, O_CLOEXEC) != 0) {
            return json_error(std::string("pipe2: ") + std::strerror(errno));
        }
        std::vector<std::string> args;
        args.push_back(helix_bin());
        args.push_back("-config"); args.push_back(cfg);
        ensure_parent_dirs(loader_log());
        pid_t pid = ::fork();
        if (pid < 0) {
            ::close(pfd[0]); ::close(pfd[1]);
            return json_error(std::string("fork: ") + std::strerror(errno));
        }
        if (pid == 0) {
            ::setsid();
            ::dup2(pfd[0], STDIN_FILENO);
            ::close(pfd[0]); ::close(pfd[1]);
            int logfd = ::open(loader_log().c_str(), O_WRONLY | O_CREAT | O_APPEND, 0644);
            if (logfd >= 0) {
                ::dup2(logfd, STDOUT_FILENO);
                ::dup2(logfd, STDERR_FILENO);
                if (logfd > STDERR_FILENO) ::close(logfd);
            }
            if (::chdir(helix_dir().c_str()) != 0) _exit(126);
            // Soft Go memory limit; an environment override from the daemon wins.
            ::setenv("GOMEMLIMIT", "1024MiB", 0);
            if (opt.nice_value != 0) {
                int nice_rc = ::nice(opt.nice_value);
                (void)nice_rc;
            }
            std::vector<char*> argv;
            for (auto& a : args) argv.push_back(const_cast<char*>(a.c_str()));
            argv.push_back(nullptr);
            ::execv(argv[0], argv.data());
            _exit(127);
        }
        ::close(pfd[0]);
        ::fcntl(pfd[1], F_SETFD, FD_CLOEXEC);
        game_stdin_fd = pfd[1];
        loader_pid = pid;
        loader_running = true;
        loader_mode = "helix";
        last_exit_code = -1;
        loader_started_steady = std::chrono::steady_clock::now();
        loader_started_wall = std::chrono::system_clock::now();
        std::string perr;
        write_file_atomic(pid_file(), std::to_string(pid) + "\n", perr);
        log("spawned helix pid=%d cwd=%s cfg=%s", static_cast<int>(pid), helix_dir().c_str(), cfg.c_str());
        return "{\"ok\":true,\"started\":true,\"loader_pid\":" + std::to_string(pid) +
               ",\"mode\":\"helix\",\"log\":" + json_str(loader_log()) + "}";
    }

    std::string start_loader(const std::string& mode) {
        reap();
        if (loader_running) {
            return "{\"ok\":true,\"already_running\":true,\"loader_pid\":" + std::to_string(loader_pid) + "}";
        }
        if (mode != "headless" && mode != "jni" && mode != "helix") {
            return json_error("unknown mode: " + mode + " (use helix, headless or jni)");
        }
        if (mode == "helix") return start_helix();
        std::string err;
        if (!loader_binary_ok(err)) return json_error(err);
        // Reset stale control endpoints.
        ::unlink(ctl_socket().c_str());
        ::unlink(ctl_fifo().c_str());

        std::vector<std::string> args;
        args.push_back(opt.base + "/bds_android_loader");
        args.push_back("--lib-dir"); args.push_back(lib_dir());
        args.push_back("--stub-dir"); args.push_back(stub_dir());
        args.push_back("--data-dir"); args.push_back(data_dir());
        args.push_back("--assets-dir"); args.push_back(assets_dir());
        args.push_back("--worlds-dir"); args.push_back(worlds_dir());
        args.push_back("--packs-dir"); args.push_back(packs_dir());
        args.push_back("--config"); args.push_back(data_dir() + "/server.properties");
        args.push_back("--offsets"); args.push_back(opt.base + "/bds_offsets.json");
        args.push_back("--serve");
        args.push_back("--ipc-socket"); args.push_back(ctl_socket());
        args.push_back("--fifo"); args.push_back(ctl_fifo());
        args.push_back("--pairip-policy"); args.push_back(opt.pairip_policy);
        if (mode == "jni") args.push_back("--jni-gameactivity");
        if (!opt.cpus.empty()) { args.push_back("--cpus"); args.push_back(opt.cpus); }
        if (opt.nice_value != 0) { args.push_back("--nice"); args.push_back(std::to_string(opt.nice_value)); }
        if (opt.verbose) args.push_back("--verbose");

        ensure_parent_dirs(loader_log());
        pid_t pid = ::fork();
        if (pid < 0) return json_error(std::string("fork: ") + std::strerror(errno));
        if (pid == 0) {
            ::setsid();
            int devnull = ::open("/dev/null", O_RDONLY);
            if (devnull >= 0) { ::dup2(devnull, STDIN_FILENO); ::close(devnull); }
            int logfd = ::open(loader_log().c_str(), O_WRONLY | O_CREAT | O_APPEND, 0644);
            if (logfd >= 0) {
                ::dup2(logfd, STDOUT_FILENO);
                ::dup2(logfd, STDERR_FILENO);
                if (logfd > STDERR_FILENO) ::close(logfd);
            }
            ::setenv("BDS_DATA_DIR", data_dir().c_str(), 1);
            ::setenv("BDS_ASSETS_DIR", assets_dir().c_str(), 1);
            ::setenv("BDS_WORLDS_DIR", worlds_dir().c_str(), 1);
            ::setenv("BDS_PACKS_DIR", packs_dir().c_str(), 1);
            ::setenv("BDS_APP_CONTEXT", "0", 1);
            std::vector<char*> argv;
            for (auto& a : args) argv.push_back(const_cast<char*>(a.c_str()));
            argv.push_back(nullptr);
            ::execv(argv[0], argv.data());
            _exit(127);
        }
        loader_pid = pid;
        loader_running = true;
        loader_mode = mode;
        last_exit_code = -1;
        loader_started_steady = std::chrono::steady_clock::now();
        loader_started_wall = std::chrono::system_clock::now();
        std::string perr;
        write_file_atomic(pid_file(), std::to_string(pid) + "\n", perr);
        log("spawned loader pid=%d mode=%s", static_cast<int>(pid), mode.c_str());
        return "{\"ok\":true,\"started\":true,\"loader_pid\":" + std::to_string(pid) +
               ",\"mode\":" + json_str(mode) + ",\"log\":" + json_str(loader_log()) + "}";
    }

    bool wait_for_exit(int timeout_ms) {
        auto deadline = std::chrono::steady_clock::now() + std::chrono::milliseconds(timeout_ms);
        while (std::chrono::steady_clock::now() < deadline) {
            reap();
            if (!loader_running) return true;
            ::usleep(50 * 1000);
        }
        reap();
        return !loader_running;
    }

    std::string stop_loader() {
        reap();
        if (!loader_running) {
            return "{\"ok\":true,\"stopped\":true,\"was_running\":false}";
        }
        bool ctl_ok = false;
        std::string ctl_resp;
        if (loader_mode == "helix") {
            // Graceful Helix shutdown: send "stop" to its console stdin and
            // wait for the world to save (normally about 1 s).
            if (game_stdin_fd >= 0) {
                const char kStop[] = "stop\n";
                ctl_ok = write_all_fd(game_stdin_fd, kStop, sizeof(kStop) - 1);
                if (ctl_ok) ctl_resp = "helix: sent 'stop' to server stdin";
            }
        } else if (::access(ctl_socket().c_str(), F_OK) == 0) {
            ctl_resp = ctl_request(ctl_socket(), "STOP", 1500);
            ctl_ok = !ctl_resp.empty();
        }
        bool exited = wait_for_exit(loader_mode == "helix" ? (ctl_ok ? 15000 : 0) : (ctl_ok ? 4000 : 0));
        bool sigterm_sent = false, sigkill_sent = false;
        if (!exited) {
            sigterm_sent = (::kill(loader_pid, SIGTERM) == 0);
            exited = wait_for_exit(3000);
        }
        if (!exited) {
            sigkill_sent = (::kill(loader_pid, SIGKILL) == 0);
            exited = wait_for_exit(1500);
        }
        log("stop_loader ctl=%d sigterm=%d sigkill=%d exited=%d", ctl_ok ? 1 : 0,
            sigterm_sent ? 1 : 0, sigkill_sent ? 1 : 0, exited ? 1 : 0);
        std::string out = "{";
        out += "\"ok\":true";
        out += ",\"stopped\":" + std::string(exited ? "true" : "false");
        out += ",\"was_running\":true";
        out += ",\"ctl_stop_sent\":" + std::string(ctl_ok ? "true" : "false");
        out += ",\"sigterm_sent\":" + std::string(sigterm_sent ? "true" : "false");
        out += ",\"sigkill_sent\":" + std::string(sigkill_sent ? "true" : "false");
        out += ",\"exit_code\":" + std::to_string(last_exit_code);
        if (!ctl_resp.empty()) out += ",\"ctl_response\":" + json_str(ctl_resp);
        out += "}";
        return out;
    }

    std::string kill_loader() {
        reap();
        if (!loader_running) return "{\"ok\":true,\"killed\":false,\"was_running\":false}";
        bool sent = ::kill(loader_pid, SIGKILL) == 0;
        bool exited = wait_for_exit(2000);
        return "{\"ok\":true,\"was_running\":true,\"sigkill_sent\":" + std::string(sent ? "true" : "false") +
               ",\"exited\":" + std::string(exited ? "true" : "false") +
               ",\"exit_code\":" + std::to_string(last_exit_code) + "}";
    }

    std::string console_cmd(const std::string& cmd) {
        reap();
        if (!loader_running) return json_error("loader is not running");
        if (loader_mode == "helix") {
            if (game_stdin_fd < 0) return json_error("helix stdin is not open");
            struct stat st0;
            off_t before = (::stat(loader_log().c_str(), &st0) == 0) ? st0.st_size : 0;
            std::string line = cmd + "\n";
            if (!write_all_fd(game_stdin_fd, line.data(), line.size())) {
                return json_error(std::string("write helix stdin: ") + std::strerror(errno));
            }
            // Helix logs command answers (slog "msg=Command ...") to stderr,
            // which the daemon redirects to loader.log. Collect ALL bytes
            // appended after the command until output stays quiet for 500 ms;
            // long outputs are returned in full (max 256 KiB / 8 s).
            const size_t kMaxCapture = 256 * 1024;
            const int kQuietMs = 500;
            const int kMaxWaitMs = 8000;
            std::string captured;
            bool got_data = false;
            int quiet = 0;
            int waited = 0;
            while (waited < kMaxWaitMs && captured.size() < kMaxCapture) {
                ::usleep(100 * 1000);
                waited += 100;
                struct stat st1;
                if (::stat(loader_log().c_str(), &st1) != 0) break;
                off_t cur = st1.st_size;
                if (cur < before) before = 0;  // log truncated/rotated
                if (cur > before) {
                    bool progressed = false;
                    FILE* f = std::fopen(loader_log().c_str(), "rb");
                    if (f) {
                        ::fseeko(f, before, SEEK_SET);
                        char buf[8192];
                        while (captured.size() < kMaxCapture) {
                            size_t want = std::min(sizeof(buf), kMaxCapture - captured.size());
                            size_t n = std::fread(buf, 1, want, f);
                            if (n == 0) break;
                            captured.append(buf, n);
                            before += static_cast<off_t>(n);
                            progressed = true;
                        }
                        ::fclose(f);
                    }
                    if (progressed) {
                        got_data = true;
                        quiet = 0;
                    } else {
                        quiet += 100;
                    }
                } else if (got_data) {
                    quiet += 100;
                }
                if (got_data && quiet >= kQuietMs) break;
            }
            captured = strip_ansi(captured);
            while (!captured.empty() &&
                   (captured.back() == '\n' || captured.back() == '\r' || captured.back() == ' ')) {
                captured.pop_back();
            }
            if (!captured.empty()) {
                return "{\"ok\":true,\"output\":" + json_str(captured) + "}";
            }
            return "{\"ok\":true,\"output\":" +
                   json_str("(da gui toi Helix stdin; khong co output moi trong log)") + "}";
        }
        if (::access(ctl_socket().c_str(), F_OK) != 0) return json_error("loader control socket not ready");
        std::string resp = ctl_request(ctl_socket(), "CMD " + cmd, 5000);
        if (resp.empty()) return json_error("no response from loader control socket");
        // Pass through loader's single-line JSON response.
        if (resp.find("\"ok\"") == std::string::npos) {
            return "{\"ok\":true,\"output\":" + json_str(resp) + "}";
        }
        return resp;
    }

    std::string log_tail(int lines) {
        if (lines <= 0) lines = 200;
        if (lines > 5000) lines = 5000;
        std::string content;
        // Only read the last 4 MiB of loader.log for tail requests: the log
        // grows forever and the app polls it every ~1.5 s for the live console.
        bool got_tail = false;
        {
            FILE* f = std::fopen(loader_log().c_str(), "rb");
            if (f) {
                if (::fseeko(f, 0, SEEK_END) == 0) {
                    off_t sz = ::ftello(f);
                    if (sz >= 0) {
                        const off_t kMaxTail = 4 * 1024 * 1024;
                        off_t start = sz > kMaxTail ? sz - kMaxTail : 0;
                        if (::fseeko(f, start, SEEK_SET) == 0) {
                            content.resize(static_cast<size_t>(sz - start));
                            size_t n = content.empty() ? 0 : std::fread(&content[0], 1, content.size(), f);
                            content.resize(n);
                            if (start > 0) {
                                size_t nl = content.find('\n');
                                if (nl != std::string::npos) content.erase(0, nl + 1);
                                else content.clear();
                            }
                            got_tail = true;
                        }
                    }
                }
                std::fclose(f);
            }
        }
        if (!got_tail) {
            return "{\"ok\":true,\"lines\":[],\"size\":0,\"path\":" + json_str(loader_log()) + "}";
        }
        std::vector<std::string> all;
        size_t start = 0;
        while (start <= content.size()) {
            size_t nl = content.find('\n', start);
            if (nl == std::string::npos) {
                if (start < content.size()) all.push_back(content.substr(start));
                break;
            }
            all.push_back(content.substr(start, nl - start));
            start = nl + 1;
        }
        size_t from = all.size() > static_cast<size_t>(lines) ? all.size() - static_cast<size_t>(lines) : 0;
        std::string out = "{\"ok\":true,\"size\":" + std::to_string(content.size()) +
                          ",\"total_lines\":" + std::to_string(all.size()) +
                          ",\"path\":" + json_str(loader_log()) + ",\"lines\":[";
        for (size_t i = from; i < all.size(); ++i) {
            if (i != from) out += ",";
            out += json_str(all[i]);
        }
        out += "]}";
        return out;
    }

    // ---- scoped file operations ----
    bool resolve_rel(const std::string& rel, std::string& abs, std::string& err) {
        std::string norm;
        if (!normalize_rel(rel, norm, err)) return false;
        abs = opt.base + "/" + norm;
        return true;
    }

    std::string op_stat(const std::string& rel) {
        std::string abs, err;
        if (!resolve_rel(rel, abs, err)) return json_error(err);
        struct stat st;
        if (::stat(abs.c_str(), &st) != 0) return json_error(std::string("stat: ") + std::strerror(errno));
        return "{\"ok\":true,\"path\":" + json_str(rel) + ",\"is_dir\":" +
               (S_ISDIR(st.st_mode) ? "true" : "false") + ",\"size\":" +
               std::to_string(static_cast<long long>(st.st_size)) + ",\"mtime\":" +
               std::to_string(static_cast<long long>(st.st_mtime)) + "}";
    }

    std::string op_read(const std::string& rel) {
        std::string abs, err;
        if (!resolve_rel(rel, abs, err)) return json_error(err);
        struct stat st;
        if (::stat(abs.c_str(), &st) != 0) return json_error(std::string("stat: ") + std::strerror(errno));
        if (S_ISDIR(st.st_mode)) return json_error("is a directory");
        if (st.st_size > static_cast<off_t>(kMaxFileBytes)) return json_error("file too large for READ (>32MB)");
        std::string data;
        if (!read_file(abs, data)) return json_error("read failed");
        return "{\"ok\":true,\"path\":" + json_str(rel) + ",\"size\":" + std::to_string(data.size()) +
               ",\"base64\":" + json_str(base64_encode(data)) + "}";
    }

    std::string op_write(const std::string& rel, const std::string& b64) {
        std::string abs, err;
        if (!resolve_rel(rel, abs, err)) return json_error(err);
        std::string data;
        if (!base64_decode(b64, data, err)) return json_error(err);
        if (data.size() > kMaxFileBytes) return json_error("payload too large for WRITE (>32MB)");
        if (!write_file_atomic(abs, data, err)) return json_error(err);
        ::chmod(abs.c_str(), 0644);
        return "{\"ok\":true,\"path\":" + json_str(rel) + ",\"size\":" + std::to_string(data.size()) + "}";
    }

    std::string op_mkdir(const std::string& rel) {
        std::string abs, err;
        if (!resolve_rel(rel, abs, err)) return json_error(err);
        if (!mkdir_p(abs)) return json_error(std::string("mkdir: ") + std::strerror(errno));
        return "{\"ok\":true,\"path\":" + json_str(rel) + "}";
    }

    std::string op_delete(const std::string& rel) {
        std::string abs, err;
        if (!resolve_rel(rel, abs, err)) return json_error(err);
        if (abs == opt.base) return json_error("refusing to delete base dir");
        struct stat st;
        if (::lstat(abs.c_str(), &st) != 0) return json_error(std::string("stat: ") + std::strerror(errno));
        if (!rm_rf(abs)) return json_error(std::string("delete failed: ") + std::strerror(errno));
        return "{\"ok\":true,\"path\":" + json_str(rel) + ",\"deleted\":true}";
    }

    std::string op_rename(const std::string& from, const std::string& to) {
        std::string a, b, err;
        if (!resolve_rel(from, a, err)) return json_error(err);
        if (!resolve_rel(to, b, err)) return json_error(err);
        if (!ensure_parent_dirs(b)) return json_error("mkdir dest parent failed");
        if (::rename(a.c_str(), b.c_str()) != 0) return json_error(std::string("rename: ") + std::strerror(errno));
        return "{\"ok\":true,\"from\":" + json_str(from) + ",\"to\":" + json_str(to) + "}";
    }

    std::string op_copy(const std::string& from, const std::string& to) {
        std::string a, b, err;
        if (!resolve_rel(from, a, err)) return json_error(err);
        if (!resolve_rel(to, b, err)) return json_error(err);
        struct stat st;
        if (::lstat(a.c_str(), &st) != 0) return json_error(std::string("stat: ") + std::strerror(errno));
        if (b.rfind(a + "/", 0) == 0) return json_error("cannot copy a directory into itself");
        if (::lstat(b.c_str(), &st) == 0) return json_error("destination already exists: " + to);
        if (!copy_tree(a, b, err)) return json_error(err);
        return "{\"ok\":true,\"from\":" + json_str(from) + ",\"to\":" + json_str(to) + "}";
    }

    std::string op_list(const std::string& rel) {
        std::string abs, err;
        if (rel.empty() || rel == ".") abs = opt.base;
        else if (!resolve_rel(rel, abs, err)) return json_error(err);
        DIR* d = ::opendir(abs.c_str());
        if (!d) return json_error(std::string("opendir: ") + std::strerror(errno));
        struct dirent* de;
        std::string out = "{\"ok\":true,\"path\":" + json_str(rel) + ",\"entries\":[";
        bool first = true;
        while ((de = ::readdir(d)) != nullptr) {
            if (std::strcmp(de->d_name, ".") == 0 || std::strcmp(de->d_name, "..") == 0) continue;
            std::string full = abs + "/" + de->d_name;
            struct stat st;
            if (::lstat(full.c_str(), &st) != 0) continue;
            if (!first) out += ",";
            first = false;
            out += "{\"name\":" + json_str(de->d_name) + ",\"is_dir\":" +
                   (S_ISDIR(st.st_mode) ? "true" : "false") + ",\"is_link\":" +
                   (S_ISLNK(st.st_mode) ? "true" : "false") + ",\"size\":" +
                   std::to_string(static_cast<long long>(st.st_size)) + ",\"mtime\":" +
                   std::to_string(static_cast<long long>(st.st_mtime)) + "}";
        }
        ::closedir(d);
        out += "]}";
        return out;
    }

    std::string op_copyin(const std::string& src_abs, const std::string& dest_rel) {
        std::string dst, err;
        if (!resolve_rel(dest_rel, dst, err)) return json_error(err);
        FILE* in = nullptr;
        struct stat st;
        if (!open_host_source_file(src_abs, opt.app_uid, in, st, err)) return json_error(err);
        ScopedFd in_guard(::fileno(in));
        bool ok = copy_stream_to_path(in, dst, 0644, err);
        std::fclose(in);
        in_guard.release();
        if (!ok) return json_error(err);
        ::chmod(dst.c_str(), 0644);
        return "{\"ok\":true,\"dest\":" + json_str(dest_rel) + ",\"size\":" +
               std::to_string(static_cast<long long>(st.st_size)) + "}";
    }

    std::string op_export(const std::string& src_rel, const std::string& dest_abs) {
        std::string src, err;
        if (!resolve_rel(src_rel, src, err)) return json_error(err);
        int dirfd = -1;
        std::string base_name, canonical_dest;
        if (!open_host_parent_dir(dest_abs, opt.app_uid, dirfd, base_name, canonical_dest, err)) {
            return json_error(err);
        }
        ScopedFd guard(dirfd);
        FILE* in = std::fopen(src.c_str(), "rb");
        if (!in) return json_error(std::string("open source: ") + std::strerror(errno));
        bool ok = copy_stream_to_dir(guard.fd, base_name, in, 0644, -1, -1, err);
        std::fclose(in);
        if (!ok) return json_error(err);
        return "{\"ok\":true,\"src\":" + json_str(src_rel) + ",\"dest\":" + json_str(dest_abs) + "}";
    }

    // ---- world export (.mcworld) ----

    void cleanup_export_tmp() {
        std::string dir = opt.base + "/exports";
        DIR* d = ::opendir(dir.c_str());
        if (!d) return;
        struct dirent* de;
        while ((de = ::readdir(d)) != nullptr) {
            std::string name = de->d_name;
            if (name.rfind(".stage-", 0) == 0 || name.rfind(".offline-", 0) == 0 ||
                name.rfind(".tmp-", 0) == 0) {
                rm_rf(dir + "/" + name);
            }
        }
        ::closedir(d);
    }

    // Active world with Helix running: send the private "__bds_export <dir>"
    // line to Helix's console stdin. cmd/helix/console.go (our patch) calls
    // Server.ExportBDS while the server keeps running and logs bds_export_ok
    // or bds_export_failed to loader.log, where we wait for it.
    bool helix_live_export(const std::string& staging, int timeout_ms, std::string& err) {
        if (game_stdin_fd < 0) { err = "helix stdin is not open"; return false; }
        struct stat st0;
        off_t read_pos = (::stat(loader_log().c_str(), &st0) == 0) ? st0.st_size : 0;
        std::string line = "__bds_export " + staging + "\n";
        if (!write_all_fd(game_stdin_fd, line.data(), line.size())) {
            err = std::string("write helix stdin: ") + std::strerror(errno);
            return false;
        }
        const std::string needle_dst = "dst=" + staging;
        std::string pending;
        auto deadline = std::chrono::steady_clock::now() + std::chrono::milliseconds(timeout_ms);
        while (std::chrono::steady_clock::now() < deadline) {
            ::usleep(150 * 1000);
            reap();
            if (!loader_running) {
                err = "helix exited during export (code " + std::to_string(last_exit_code) + ")";
                return false;
            }
            struct stat st1;
            if (::stat(loader_log().c_str(), &st1) != 0) continue;
            if (st1.st_size < read_pos) {  // log truncated/rotated
                read_pos = 0;
                pending.clear();
            }
            if (st1.st_size > read_pos) {
                FILE* f = std::fopen(loader_log().c_str(), "rb");
                if (f) {
                    ::fseeko(f, read_pos, SEEK_SET);
                    char buf[16384];
                    while (true) {
                        size_t n = std::fread(buf, 1, sizeof(buf), f);
                        if (n == 0) break;
                        pending.append(buf, n);
                        read_pos += static_cast<off_t>(n);
                        if (pending.size() > 1024 * 1024) pending.erase(0, pending.size() - 512 * 1024);
                    }
                    std::fclose(f);
                }
                size_t nl;
                while ((nl = pending.find('\n')) != std::string::npos) {
                    std::string l = pending.substr(0, nl);
                    pending.erase(0, nl + 1);
                    if (l.find("bds_export_ok") != std::string::npos &&
                        l.find(needle_dst) != std::string::npos) {
                        return true;
                    }
                    if (l.find("bds_export_failed") != std::string::npos &&
                        l.find(needle_dst) != std::string::npos) {
                        size_t e = l.find("err=");
                        err = "helix export failed" + (e != std::string::npos ? ": " + l.substr(e) : "");
                        if (err.size() > 400) err.resize(400);
                        return false;
                    }
                }
            }
        }
        err = "timed out waiting for helix export (running helix binary may lack the __bds_export hook)";
        return false;
    }

    // Stopped server or a world that is not active: run a short-lived
    // `helix -config <tmp> -export-bds <staging>` in cwd <base>/helix with a
    // copy of server.properties whose level-name is the requested folder.
    bool helix_offline_export(const std::string& folder, const std::string& staging,
                              const std::string& cfg_tmp, const std::string& log_tmp,
                              std::string& err) {
        std::string base_cfg;
        if (!read_file(data_dir() + "/server.properties", base_cfg, 1024 * 1024)) {
            err = "cannot read " + data_dir() + "/server.properties";
            return false;
        }
        std::string cfg = prop_set(base_cfg, "level-name", folder);
        if (!write_file_atomic(cfg_tmp, cfg, err)) return false;
        ::unlink(log_tmp.c_str());
        pid_t pid = ::fork();
        if (pid < 0) { err = std::string("fork: ") + std::strerror(errno); return false; }
        if (pid == 0) {
            ::setsid();
            int devnull = ::open("/dev/null", O_RDONLY);
            if (devnull >= 0) {
                ::dup2(devnull, STDIN_FILENO);
                if (devnull > 2) ::close(devnull);
            }
            int logfd = ::open(log_tmp.c_str(), O_WRONLY | O_CREAT | O_TRUNC, 0644);
            if (logfd >= 0) {
                ::dup2(logfd, STDOUT_FILENO);
                ::dup2(logfd, STDERR_FILENO);
                if (logfd > 2) ::close(logfd);
            }
            if (::chdir(helix_dir().c_str()) != 0) _exit(126);
            ::setenv("GOMEMLIMIT", "512MiB", 1);
            if (opt.nice_value != 0) {
                int nice_rc = ::nice(opt.nice_value);
                (void)nice_rc;
            }
            std::vector<std::string> args = {
                helix_bin(), "-config", cfg_tmp, "-export-bds", staging, "-memwatch-dir=",
            };
            std::vector<char*> argv;
            for (auto& a : args) argv.push_back(const_cast<char*>(a.c_str()));
            argv.push_back(nullptr);
            ::execv(argv[0], argv.data());
            _exit(127);
        }
        bool exited = false;
        bool timed_out = false;
        int status = 0;
        auto deadline = std::chrono::steady_clock::now() + std::chrono::milliseconds(240000);
        while (std::chrono::steady_clock::now() < deadline) {
            pid_t r = ::waitpid(pid, &status, WNOHANG);
            if (r == pid) { exited = true; break; }
            if (r < 0) {
                if (errno == EINTR) continue;
                err = std::string("waitpid: ") + std::strerror(errno);
                break;
            }
            ::usleep(100 * 1000);
        }
        if (!exited) {
            timed_out = true;
            ::kill(pid, SIGKILL);
            ::waitpid(pid, &status, 0);
        }
        if (timed_out) { err = "offline helix export timed out"; return false; }
        struct stat lst;
        bool have_level = (::stat((staging + "/level.dat").c_str(), &lst) == 0 && S_ISREG(lst.st_mode));
        if (have_level) return true;
        std::string lg;
        read_file(log_tmp, lg, 1024 * 1024);
        std::string detail;
        size_t p = lg.rfind("export failed");
        if (p != std::string::npos) {
            size_t eol = lg.find('\n', p);
            detail = lg.substr(p, eol == std::string::npos ? std::string::npos : eol - p);
        } else if (!lg.empty()) {
            detail = lg.substr(lg.size() > 300 ? lg.size() - 300 : 0);
        }
        err = "helix offline export failed";
        if (!WIFEXITED(status) || WEXITSTATUS(status) != 0) {
            int code = WIFEXITED(status) ? WEXITSTATUS(status)
                                         : (WIFSIGNALED(status) ? 128 + WTERMSIG(status) : -1);
            err += " (status " + std::to_string(code) + ")";
        }
        if (!detail.empty()) err += ": " + trim(detail);
        if (err.size() > 500) err.resize(500);
        return false;
    }

    std::string op_exportbds(const std::string& folder, const std::string& dest_abs) {
        if (folder.empty() || folder == "." || folder == ".." ||
            folder.find('/') != std::string::npos || folder.find('\\') != std::string::npos ||
            folder.find('\t') != std::string::npos || folder.find('\n') != std::string::npos ||
            folder.find('\r') != std::string::npos || folder.find('\0') != std::string::npos) {
            return json_error("invalid world folder name");
        }
        if (!path_allowed_for_host(dest_abs)) {
            return json_error("destination path not allowed: " + dest_abs);
        }
        if (dest_abs.size() <= 8 || dest_abs.compare(dest_abs.size() - 8, 8, ".mcworld") != 0) {
            return json_error("destination must end with .mcworld");
        }
        int dest_dirfd = -1;
        std::string dest_name, canonical_dest, err;
        if (!open_host_parent_dir(dest_abs, opt.app_uid, dest_dirfd, dest_name, canonical_dest, err)) {
            return json_error(err);
        }
        ScopedFd dest_guard(dest_dirfd);
        if (!helix_runtime_ok(err)) return json_error(err);
        std::string world_abs = helix_worlds_dir() + "/" + folder;
        struct stat wst;
        if (::lstat(world_abs.c_str(), &wst) != 0 || !S_ISDIR(wst.st_mode)) {
            return json_error("world not found: worlds/" + folder);
        }
        reap();
        auto started = std::chrono::steady_clock::now();
        long long ms = static_cast<long long>(std::chrono::duration_cast<std::chrono::milliseconds>(
            std::chrono::system_clock::now().time_since_epoch()).count());
        cleanup_export_tmp();
        std::string exports = opt.base + "/exports";
        if (!mkdir_p(exports)) return json_error("cannot create exports dir");
        std::string tag = std::to_string(::getpid()) + "-" + std::to_string(ms);
        std::string staging = exports + "/.stage-" + tag;
        std::string cfg_tmp = exports + "/.offline-" + tag + ".properties";
        std::string log_tmp = exports + "/.offline-" + tag + ".log";
        if (!mkdir_p(staging)) return json_error("cannot create export staging dir");
        auto fail = [&](const std::string& msg) -> std::string {
            rm_rf(staging);
            ::unlink(cfg_tmp.c_str());
            ::unlink(log_tmp.c_str());
            log("exportbds world=%s failed: %s", folder.c_str(), msg.c_str());
            return json_error(msg);
        };
        std::string active;
        {
            std::string cfg;
            if (read_file(data_dir() + "/server.properties", cfg, 1024 * 1024)) {
                active = prop_get(cfg, "level-name");
            }
        }
        bool live = loader_running && loader_mode == "helix" && game_stdin_fd >= 0 && active == folder;
        std::string method = live ? "live" : "offline";
        log("exportbds start world=%s method=%s dest=%s", folder.c_str(), method.c_str(), dest_abs.c_str());
        bool exported;
        if (live) {
            exported = helix_live_export(staging, 240000, err);
        } else {
            exported = helix_offline_export(folder, staging, cfg_tmp, log_tmp, err);
            ::unlink(cfg_tmp.c_str());
            ::unlink(log_tmp.c_str());
        }
        if (!exported) return fail(err);
        struct stat lst;
        if (::stat((staging + "/level.dat").c_str(), &lst) != 0 || !S_ISREG(lst.st_mode)) {
            return fail("export produced no level.dat");
        }
        long long total_bytes = 0;
        int file_count = 0;
        bool app_path = canonical_dest.rfind("/data/data/", 0) == 0 ||
                        canonical_dest.rfind("/data/user/", 0) == 0 ||
                        canonical_dest.rfind("/data/user_de/", 0) == 0;
        int owner_uid = (app_path && opt.app_uid >= 0) ? opt.app_uid : -1;
        int owner_gid = (owner_uid >= 0 && opt.app_gid >= 0) ? opt.app_gid : owner_uid;
        if (!zip_store_tree(staging, dest_guard.fd, dest_name,
                            app_path ? 0600 : 0644, owner_uid, owner_gid,
                            total_bytes, file_count, err)) {
            return fail("zip .mcworld: " + err);
        }
        struct stat zst;
        long long zbytes = 0;
        if (::stat(canonical_dest.c_str(), &zst) == 0) zbytes = static_cast<long long>(zst.st_size);
        rm_rf(staging);
        ::unlink(cfg_tmp.c_str());
        ::unlink(log_tmp.c_str());
        long long dur = std::chrono::duration_cast<std::chrono::milliseconds>(
            std::chrono::steady_clock::now() - started).count();
        log("exportbds ok world=%s method=%s files=%d bytes=%lld mcworld=%lld dest=%s duration_ms=%lld",
            folder.c_str(), method.c_str(), file_count, total_bytes, zbytes, dest_abs.c_str(), dur);
        return "{\"ok\":true,\"world\":" + json_str(folder) +
               ",\"dest\":" + json_str(dest_abs) +
               ",\"method\":" + json_str(method) +
               ",\"files\":" + std::to_string(file_count) +
               ",\"bytes\":" + std::to_string(total_bytes) +
               ",\"mcworld_bytes\":" + std::to_string(zbytes) +
               ",\"duration_ms\":" + std::to_string(dur) + "}";
    }
};

std::string dispatch(Daemon& d, const std::string& line) {
    std::string t = trim(line);
    if (t.empty()) return json_error("empty command");
    size_t sp = t.find(' ');
    std::string cmd = (sp == std::string::npos) ? t : t.substr(0, sp);
    std::string rest = (sp == std::string::npos) ? "" : trim(t.substr(sp + 1));
    // WRITE is the only command whose second argument (base64) may legitimately
    // be empty (zero-byte file), sent as "WRITE <rel>\t". Recover the raw tail
    // before trim() strips the trailing TAB.
    std::string raw_rest;
    size_t raw_pos = 0;
    while (raw_pos < line.size() && (line[raw_pos] == ' ' || line[raw_pos] == '\t')) ++raw_pos;
    size_t raw_sp = line.find(' ', raw_pos);
    if (raw_sp != std::string::npos) {
        raw_rest = line.substr(raw_sp + 1);
        while (!raw_rest.empty() && (raw_rest.back() == '\r' || raw_rest.back() == '\n')) {
            raw_rest.pop_back();
        }
    }

    if (cmd == "PING") return "{\"ok\":true,\"pong\":true,\"service\":\"bds_rootd\",\"version\":" + json_str(kVersion) +
                             ",\"pid\":" + std::to_string(::getpid()) + "}";
    if (cmd == "STATUS") return d.state_json();
    if (cmd == "START") return d.start_loader(rest.empty() ? "helix" : rest);
    if (cmd == "STOP") return d.stop_loader();
    if (cmd == "KILL") return d.kill_loader();
    if (cmd == "RESTART") {
        std::string mode = rest.empty() ? (d.loader_mode.empty() ? "helix" : d.loader_mode) : rest;
        std::string stop = d.stop_loader();
        std::string start = d.start_loader(mode);
        return "{\"ok\":true,\"restart\":true,\"stop\":" + stop + ",\"start\":" + start + "}";
    }
    if (cmd == "CONSOLE") {
        if (rest.empty()) return json_error("usage: CONSOLE <command>");
        return d.console_cmd(rest);
    }
    if (cmd == "LOGTAIL") {
        if (rest.empty()) return d.log_tail(200);
        char* end = nullptr;
        errno = 0;
        long v = std::strtol(rest.c_str(), &end, 10);
        if (errno == ERANGE || end == rest.c_str() || *end != '\0' ||
            v < INT_MIN || v > INT_MAX) {
            return json_error("invalid LOGTAIL line count: " + rest);
        }
        return d.log_tail(static_cast<int>(v));
    }
    if (cmd == "ENV") {
        return "{\"ok\":true,\"base\":" + json_str(d.opt.base) + ",\"lib_dir\":" + json_str(d.lib_dir()) +
               ",\"stub_dir\":" + json_str(d.stub_dir()) + ",\"data_dir\":" + json_str(d.data_dir()) +
               ",\"worlds_dir\":" + json_str(d.worlds_dir()) + ",\"packs_dir\":" + json_str(d.packs_dir()) +
               ",\"assets_dir\":" + json_str(d.assets_dir()) + ",\"ctl_socket\":" + json_str(d.ctl_socket()) +
               ",\"loader_log\":" + json_str(d.loader_log()) + "}";
    }
    if (cmd == "STAT") return rest.empty() ? json_error("usage: STAT <rel>") : d.op_stat(rest);
    if (cmd == "READ") return rest.empty() ? json_error("usage: READ <rel>") : d.op_read(rest);
    if (cmd == "WRITE") {
        std::string rel, b64;
        if (!split_pair(raw_rest.empty() ? rest : raw_rest, rel, b64, true)) {
            return json_error("usage: WRITE <rel> <base64>");
        }
        return d.op_write(rel, b64);
    }
    if (cmd == "MKDIR") return rest.empty() ? json_error("usage: MKDIR <rel>") : d.op_mkdir(rest);
    if (cmd == "DELETE") return rest.empty() ? json_error("usage: DELETE <rel>") : d.op_delete(rest);
    if (cmd == "RENAME") {
        std::string from, to;
        if (!split_pair(rest, from, to)) return json_error("usage: RENAME <from_rel> <to_rel>");
        return d.op_rename(from, to);
    }
    if (cmd == "LIST") return d.op_list(rest.empty() ? "" : rest);
    if (cmd == "COPY") {
        std::string src, dst;
        if (!split_pair(rest, src, dst)) return json_error("usage: COPY <src_rel> <dst_rel>");
        return d.op_copy(src, dst);
    }
    if (cmd == "COPYIN") {
        std::string src, dst;
        if (!split_pair(rest, src, dst)) return json_error("usage: COPYIN <abs_src> <dest_rel>");
        return d.op_copyin(src, dst);
    }
    if (cmd == "EXPORT") {
        std::string src, dst;
        if (!split_pair(rest, src, dst)) return json_error("usage: EXPORT <src_rel> <dest_abs>");
        return d.op_export(src, dst);
    }
    if (cmd == "EXPORTBDS") {
        size_t tab = rest.find('\t');
        if (tab == std::string::npos) {
            return json_error("usage: EXPORTBDS <world_folder>\\t<dest_abs.mcworld>");
        }
        return d.op_exportbds(trim(rest.substr(0, tab)), trim(rest.substr(tab + 1)));
    }
    return json_error("unknown command: " + cmd);
}

void handle_client(Daemon& d, int fd, uid_t peer_uid) {
    // Peer credential check: only root and the configured app uid may connect.
    if (d.opt.app_uid >= 0 && peer_uid != 0 && peer_uid != static_cast<uid_t>(d.opt.app_uid)) {
        d.log("rejecting peer uid=%d (expected 0 or %d)", static_cast<int>(peer_uid), d.opt.app_uid);
        send_line(fd, json_error("peer uid not allowed"));
        return;
    }
    std::string auth_line;
    if (!recv_line(fd, auth_line, 3000, 8192)) {
        return;
    }
    std::string auth_trim = trim(auth_line);
    if (auth_trim == "PING") {
        send_line(fd, "{\"ok\":true,\"pong\":true,\"service\":\"bds_rootd\",\"auth_required\":" +
                      std::string(d.opt.no_auth ? "false" : "true") + "}");
        return;
    }
    if (auth_trim.rfind("AUTH ", 0) == 0) {
        std::string supplied = trim(auth_trim.substr(5));
        if (!d.token_matches(supplied)) {
            d.log("authentication failure from uid=%d", static_cast<int>(peer_uid));
            send_line(fd, json_error("invalid token"));
            return;
        }
        send_line(fd, "{\"ok\":true,\"authenticated\":true,\"service\":\"bds_rootd\",\"version\":" +
                      json_str(kVersion) + ",\"pid\":" + std::to_string(::getpid()) + "}");
        std::string req;
        if (!recv_line(fd, req, 10000, kMaxRequestLineBytes)) return;
        std::string resp = dispatch(d, req);
        if (!send_line(fd, resp)) return;
        return;
    }
    send_line(fd, json_error("authentication required: send AUTH <token> first"));
}

bool parse_options(int argc, char** argv, Options& o, std::string& err) {
    for (int i = 1; i < argc; ++i) {
        std::string a = argv[i];
        auto need = [&](const char* name, std::string& out) -> bool {
            size_t eq = a.find('=');
            if (eq != std::string::npos) { out = a.substr(eq + 1); return true; }
            if (i + 1 < argc) { out = argv[++i]; return true; }
            err = std::string("missing value for ") + name;
            return false;
        };
        if (a == "--help" || a == "-h") {
            std::printf(
                "bds_rootd %s - privileged helper daemon for the Bedrock local server app\n\n"
                "Usage: bds_rootd [options]\n"
                "  --base DIR           install base dir (default /data/local/tmp/native_bds)\n"
                "  --socket PATH        Unix socket path (default <base>/run/rootd.sock)\n"
                "  --token-file PATH    token file (default <base>/run/rootd.token)\n"
                "  --token VALUE        explicit token (also written to --token-file)\n"
                "  --uid N --gid N      app uid/gid: chown socket + token, restrict peers\n"
                "  --mode MODE          default autostart mode: helix (default) | headless | jni\n"
                "  --autostart          start the loader immediately on daemon start\n"
                "  --pairip-policy P    warn (default) | strict | off\n"
                "  --cpus LIST          pin loader to CPU list (e.g. 4,5,6,7)\n"
                "  --nice N             nice value for loader (e.g. -15, needs root)\n"
                "  --no-auth            DANGEROUS: disable token authentication\n"
                "  --verbose            verbose daemon logging\n",
                kVersion);
            std::exit(0);
        } else if (a == "--base" || a.rfind("--base=", 0) == 0) { if (!need("--base", o.base)) return false; }
        else if (a == "--socket" || a.rfind("--socket=", 0) == 0) { if (!need("--socket", o.socket_path)) return false; }
        else if (a == "--token-file" || a.rfind("--token-file=", 0) == 0) { if (!need("--token-file", o.token_file)) return false; }
        else if (a == "--token" || a.rfind("--token=", 0) == 0) { if (!need("--token", o.token_value)) return false; }
        else if (a == "--mode" || a.rfind("--mode=", 0) == 0) { if (!need("--mode", o.mode)) return false; }
        else if (a == "--pairip-policy" || a.rfind("--pairip-policy=", 0) == 0) { if (!need("--pairip-policy", o.pairip_policy)) return false; }
        else if (a == "--cpus" || a.rfind("--cpus=", 0) == 0) { if (!need("--cpus", o.cpus)) return false; }
        else if (a == "--uid" || a.rfind("--uid=", 0) == 0) {
            std::string v;
            if (!need("--uid", v)) return false;
            long n = 0;
            if (!parse_int_arg(v, 0, INT_MAX, n)) { err = "invalid --uid: " + v; return false; }
            o.app_uid = static_cast<int>(n);
        } else if (a == "--gid" || a.rfind("--gid=", 0) == 0) {
            std::string v;
            if (!need("--gid", v)) return false;
            long n = 0;
            if (!parse_int_arg(v, 0, INT_MAX, n)) { err = "invalid --gid: " + v; return false; }
            o.app_gid = static_cast<int>(n);
        } else if (a == "--nice" || a.rfind("--nice=", 0) == 0) {
            std::string v;
            if (!need("--nice", v)) return false;
            long n = 0;
            if (!parse_int_arg(v, -20, 19, n)) { err = "invalid --nice: " + v; return false; }
            o.nice_value = static_cast<int>(n);
        }
        else if (a == "--autostart") o.autostart = true;
        else if (a == "--no-auth") o.no_auth = true;
        else if (a == "--verbose") o.verbose = true;
        else { err = "unknown argument: " + a; return false; }
    }
    if (o.base.empty() || o.base[0] != '/') { err = "--base must be an absolute path"; return false; }
    while (o.base.size() > 1 && o.base.back() == '/') o.base.pop_back();
    if (o.socket_path.empty()) o.socket_path = o.base + "/run/rootd.sock";
    if (o.token_file.empty() && o.token_value.empty()) o.token_file = o.base + "/run/rootd.token";
    if (o.mode != "headless" && o.mode != "jni" && o.mode != "helix") {
        err = "--mode must be helix, headless or jni";
        return false;
    }
    if (o.pairip_policy != "warn" && o.pairip_policy != "strict" && o.pairip_policy != "off") {
        err = "--pairip-policy must be warn, strict or off";
        return false;
    }
    return true;
}

} // namespace

int main(int argc, char** argv) {
    Daemon d;
    std::string err;
    if (!parse_options(argc, argv, d.opt, err)) {
        std::fprintf(stderr, "bds_rootd: %s\n", err.c_str());
        return 2;
    }
    d.daemon_started = std::chrono::steady_clock::now();
    d.loader_started_steady = d.daemon_started;
    d.loader_started_wall = std::chrono::system_clock::now();

    ::signal(SIGPIPE, SIG_IGN);
    ::signal(SIGTERM, on_term_signal);
    ::signal(SIGINT, on_term_signal);
    ::signal(SIGHUP, on_term_signal);
    if (::pipe(g_signal_pipe) == 0) {
        ::fcntl(g_signal_pipe[0], F_SETFD, FD_CLOEXEC);
        ::fcntl(g_signal_pipe[1], F_SETFD, FD_CLOEXEC);
        ::fcntl(g_signal_pipe[0], F_SETFL, O_NONBLOCK);
        ::fcntl(g_signal_pipe[1], F_SETFL, O_NONBLOCK);
    }

    if (!d.ensure_layout(err)) {
        std::fprintf(stderr, "bds_rootd: %s\n", err.c_str());
        return 1;
    }
    d.load_or_create_token();
    if (d.opt.no_auth) d.log("WARNING: --no-auth set; token authentication disabled");
    d.log("bds_rootd %s starting: base=%s socket=%s peer_uid=%d mode=%s",
          kVersion, d.opt.base.c_str(), d.opt.socket_path.c_str(), d.opt.app_uid, d.opt.mode.c_str());

    if (d.opt.socket_path.size() >= sizeof(sockaddr_un::sun_path)) {
        std::fprintf(stderr, "bds_rootd: socket path too long: %s\n", d.opt.socket_path.c_str());
        return 1;
    }
    ensure_parent_dirs(d.opt.socket_path);
    ::unlink(d.opt.socket_path.c_str());
    d.listen_fd = ::socket(AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC, 0);
    if (d.listen_fd < 0) {
        std::fprintf(stderr, "bds_rootd: socket: %s\n", std::strerror(errno));
        return 1;
    }
    struct sockaddr_un addr;
    std::memset(&addr, 0, sizeof(addr));
    addr.sun_family = AF_UNIX;
    std::strncpy(addr.sun_path, d.opt.socket_path.c_str(), sizeof(addr.sun_path) - 1);
    if (::bind(d.listen_fd, reinterpret_cast<struct sockaddr*>(&addr), sizeof(addr)) != 0) {
        std::fprintf(stderr, "bds_rootd: bind(%s): %s\n", d.opt.socket_path.c_str(), std::strerror(errno));
        return 1;
    }
    ::chmod(d.opt.socket_path.c_str(), 0600);
    d.chown_to_app(d.opt.socket_path);
    if (::listen(d.listen_fd, 16) != 0) {
        std::fprintf(stderr, "bds_rootd: listen: %s\n", std::strerror(errno));
        return 1;
    }
    {
        std::string perr;
        write_file_atomic(d.opt.base + "/run/rootd.pid", std::to_string(::getpid()) + "\n", perr);
    }
    d.log("listening on %s (token file %s)", d.opt.socket_path.c_str(), d.opt.token_file.c_str());

    if (d.opt.autostart) {
        std::string r = d.start_loader(d.opt.mode);
        d.log("autostart: %s", r.c_str());
    }

    while (!g_terminate) {
        d.reap();
        struct pollfd pfds[2];
        int nfds = 0;
        pfds[nfds].fd = d.listen_fd;
        pfds[nfds].events = POLLIN;
        pfds[nfds].revents = 0;
        ++nfds;
        int sig_idx = -1;
        if (g_signal_pipe[0] >= 0) {
            sig_idx = nfds;
            pfds[nfds].fd = g_signal_pipe[0];
            pfds[nfds].events = POLLIN;
            pfds[nfds].revents = 0;
            ++nfds;
        }
        int pr = ::poll(pfds, nfds, 500);
        if (pr < 0) {
            if (errno == EINTR) continue;
            break;
        }
        if (pr == 0) continue;
        if (sig_idx >= 0 && (pfds[sig_idx].revents & POLLIN)) break;
        if (pfds[0].revents & POLLIN) {
            struct ucred cred;
            socklen_t cl = sizeof(cred);
            uid_t peer = static_cast<uid_t>(-1);
            int cfd = ::accept4(d.listen_fd, nullptr, nullptr, SOCK_CLOEXEC);
            if (cfd < 0) continue;
            if (::getsockopt(cfd, SOL_SOCKET, SO_PEERCRED, &cred, &cl) == 0) peer = cred.uid;
            handle_client(d, cfd, peer);
            ::close(cfd);
        }
    }

    d.log("termination signal received, stopping loader ...");
    if (d.loader_running) {
        std::string r = d.stop_loader();
        d.log("stop result: %s", r.c_str());
    }
    ::close(d.listen_fd);
    ::unlink(d.opt.socket_path.c_str());
    ::unlink((d.opt.base + "/run/rootd.pid").c_str());
    d.log("bds_rootd exiting");
    return 0;
}
