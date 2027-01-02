// bds_ctrl_jni.cpp - JNI utility bridge for BdsLocalController.
//
// This library intentionally contains NO game / PairIP logic: it only handles
// configuration files, server.properties parsing, log parsing/filtering,
// SHA-256, and one-shot AF_UNIX socket exchanges with bds_rootd / the loader
// control socket.  All functions return UTF-8 strings (mostly single-line JSON)
// so Kotlin can parse them with org.json.

#include <jni.h>

#include <algorithm>
#include <cerrno>
#include <chrono>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <fcntl.h>
#include <poll.h>
#include <string>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/time.h>
#include <sys/types.h>
#include <sys/un.h>
#include <unistd.h>
#include <vector>

#include "common/sha256.h"

namespace {

// JNI's GetStringUTFChars/NewStringUTF use "modified UTF-8" (NUL encoded as
// C0 80, supplementary characters as two 3-byte surrogate sequences), which
// corrupts non-BMP characters when data is written to files or JSON. Convert
// explicitly between UTF-16 (JNI) and standard UTF-8.
void append_utf8(std::string& out, uint32_t cp) {
    if (cp <= 0x7F) {
        out.push_back(static_cast<char>(cp));
    } else if (cp <= 0x7FF) {
        out.push_back(static_cast<char>(0xC0 | (cp >> 6)));
        out.push_back(static_cast<char>(0x80 | (cp & 0x3F)));
    } else if (cp <= 0xFFFF) {
        out.push_back(static_cast<char>(0xE0 | (cp >> 12)));
        out.push_back(static_cast<char>(0x80 | ((cp >> 6) & 0x3F)));
        out.push_back(static_cast<char>(0x80 | (cp & 0x3F)));
    } else {
        out.push_back(static_cast<char>(0xF0 | (cp >> 18)));
        out.push_back(static_cast<char>(0x80 | ((cp >> 12) & 0x3F)));
        out.push_back(static_cast<char>(0x80 | ((cp >> 6) & 0x3F)));
        out.push_back(static_cast<char>(0x80 | (cp & 0x3F)));
    }
}

std::string jstr(JNIEnv* env, jstring js) {
    if (!js) return "";
    const jsize n = env->GetStringLength(js);
    if (n <= 0) return "";
    const jchar* chars = env->GetStringChars(js, nullptr);
    if (!chars) return "";
    std::string out;
    out.reserve(static_cast<size_t>(n));
    for (jsize i = 0; i < n; ++i) {
        uint32_t c = chars[i];
        if (c >= 0xD800 && c <= 0xDBFF && i + 1 < n) {
            const uint32_t d = chars[i + 1];
            if (d >= 0xDC00 && d <= 0xDFFF) {
                c = 0x10000 + ((c - 0xD800) << 10) + (d - 0xDC00);
                ++i;
            } else {
                c = 0xFFFD;
            }
        } else if (c >= 0xDC00 && c <= 0xDFFF) {
            c = 0xFFFD;
        }
        append_utf8(out, c);
    }
    env->ReleaseStringChars(js, chars);
    return out;
}

jstring to_jstring(JNIEnv* env, const std::string& s) {
    std::vector<jchar> u16;
    u16.reserve(s.size());
    size_t i = 0;
    while (i < s.size()) {
        const unsigned char c = static_cast<unsigned char>(s[i]);
        uint32_t cp = 0;
        size_t extra = 0;
        if (c < 0x80) {
            cp = c;
            ++i;
        } else if ((c & 0xE0) == 0xC0) {
            cp = c & 0x1F;
            extra = 1;
        } else if ((c & 0xF0) == 0xE0) {
            cp = c & 0x0F;
            extra = 2;
        } else if ((c & 0xF8) == 0xF0) {
            cp = c & 0x07;
            extra = 3;
        } else {
            cp = 0xFFFD;
            ++i;
        }
        if (extra > 0) {
            bool ok = i + extra < s.size();
            if (ok) {
                for (size_t k = 1; k <= extra; ++k) {
                    const unsigned char cc = static_cast<unsigned char>(s[i + k]);
                    if ((cc & 0xC0) != 0x80) { ok = false; break; }
                    cp = (cp << 6) | (cc & 0x3F);
                }
            }
            if (!ok || cp > 0x10FFFF || (cp >= 0xD800 && cp <= 0xDFFF) ||
                (extra == 1 && cp < 0x80) || (extra == 2 && cp < 0x800) ||
                (extra == 3 && cp < 0x10000)) {
                cp = 0xFFFD;
                ++i;
            } else {
                i += extra + 1;
            }
        }
        if (cp <= 0xFFFF) {
            u16.push_back(static_cast<jchar>(cp));
        } else {
            cp -= 0x10000;
            u16.push_back(static_cast<jchar>(0xD800 + (cp >> 10)));
            u16.push_back(static_cast<jchar>(0xDC00 + (cp & 0x3FF)));
        }
    }
    static const jchar kEmpty = 0;
    return env->NewString(u16.empty() ? &kEmpty : u16.data(), static_cast<jsize>(u16.size()));
}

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

std::string json_error(const std::string& msg) {
    return "{\"ok\":false,\"error\":" + json_str(msg) + "}";
}

std::string trim(const std::string& s) {
    size_t a = 0, b = s.size();
    while (a < b && (s[a] == ' ' || s[a] == '\t' || s[a] == '\r' || s[a] == '\n')) ++a;
    while (b > a && (s[b - 1] == ' ' || s[b - 1] == '\t' || s[b - 1] == '\r' || s[b - 1] == '\n')) --b;
    return s.substr(a, b - a);
}

std::string to_lower(std::string s) {
    std::transform(s.begin(), s.end(), s.begin(), [](unsigned char c) { return static_cast<char>(std::tolower(c)); });
    return s;
}

bool read_file_all(const std::string& path, std::string& out, size_t max_bytes, std::string& err) {
    FILE* f = std::fopen(path.c_str(), "rb");
    if (!f) { err = std::strerror(errno); return false; }
    struct stat st;
    if (::fstat(fileno(f), &st) != 0 || !S_ISREG(st.st_mode)) {
        std::fclose(f);
        err = "not a regular file";
        return false;
    }
    if (static_cast<uint64_t>(st.st_size) > max_bytes) {
        std::fclose(f);
        err = "file too large";
        return false;
    }
    out.clear();
    char buf[65536];
    size_t n;
    while ((n = std::fread(buf, 1, sizeof(buf), f)) > 0) out.append(buf, n);
    bool ok = std::ferror(f) == 0;
    std::fclose(f);
    if (!ok) err = "read error";
    return ok;
}

bool write_file_atomic(const std::string& path, const std::string& data, std::string& err) {
    std::string dir;
    size_t slash = path.find_last_of('/');
    if (slash != std::string::npos && slash > 0) dir = path.substr(0, slash);
    if (!dir.empty()) {
        for (size_t i = 1; i <= dir.size(); ++i) {
            if (i == dir.size() || dir[i] == '/') {
                std::string sub = dir.substr(0, i);
                if (::mkdir(sub.c_str(), 0755) != 0 && errno != EEXIST) {
                    err = std::strerror(errno);
                    return false;
                }
            }
        }
    }
    std::string tmp = path + ".tmp." + std::to_string(::getpid());
    FILE* f = std::fopen(tmp.c_str(), "wb");
    if (!f) { err = std::strerror(errno); return false; }
    bool ok = data.empty() || std::fwrite(data.data(), 1, data.size(), f) == data.size();
    ok = (std::fflush(f) == 0) && ok;
    ok = (std::fclose(f) == 0) && ok;
    if (!ok) { ::unlink(tmp.c_str()); err = "write failed"; return false; }
    if (::rename(tmp.c_str(), path.c_str()) != 0) {
        ::unlink(tmp.c_str());
        err = std::strerror(errno);
        return false;
    }
    return true;
}

// ---------------------------------------------------------------------------
// Log parsing
// ---------------------------------------------------------------------------
struct LogLine {
    std::string timestamp;
    std::string level;
    std::string tag;
    std::string message;
    std::string raw;
};

bool slog_field(const std::string& line, const std::string& key, std::string& value, size_t* value_end = nullptr) {
    const std::string needle = key + "=";
    size_t pos = std::string::npos;
    if (line.compare(0, needle.size(), needle) == 0) {
        pos = 0;
    } else {
        const size_t f = line.find(" " + needle);
        if (f != std::string::npos) pos = f + 1;
    }
    if (pos == std::string::npos) return false;
    const size_t vs = pos + needle.size();
    if (vs >= line.size()) {
        value.clear();
        if (value_end) *value_end = vs;
        return true;
    }
    if (line[vs] == '"') {
        std::string out;
        size_t i = vs + 1;
        while (i < line.size()) {
            const char c = line[i++];
            if (c == '"') break;
            if (c == '\\' && i < line.size()) {
                const char e = line[i++];
                switch (e) {
                    case 'n': out.push_back('\n'); break;
                    case 'r': out.push_back('\r'); break;
                    case 't': out.push_back('\t'); break;
                    case '"': out.push_back('"'); break;
                    case '\\': out.push_back('\\'); break;
                    default: out.push_back(e); break;
                }
            } else {
                out.push_back(c);
            }
        }
        value = out;
        if (value_end) *value_end = i;
        return true;
    }
    size_t e = vs;
    while (e < line.size() && line[e] != ' ') ++e;
    value = line.substr(vs, e - vs);
    if (value_end) *value_end = e;
    return true;
}

LogLine parse_log_line(const std::string& line) {
    LogLine l;
    l.raw = line;
    // Helix (Go slog TextHandler) format: time=... level=INFO msg=Command ...
    if (line.compare(0, 5, "time=") == 0) {
        const size_t lp = line.find(" level=");
        const size_t mp = line.find(" msg=");
        if (lp != std::string::npos && mp != std::string::npos && mp > lp) {
            std::string ts, lvl, msg;
            size_t msg_end = 0;
            if (slog_field(line, "time", ts) && slog_field(line, "level", lvl) &&
                slog_field(line, "msg", msg, &msg_end)) {
                l.timestamp = ts;
                l.level = lvl;
                l.tag = "Helix";
                size_t rest = msg_end;
                while (rest < line.size() && line[rest] == ' ') ++rest;
                l.message = msg;
                if (rest < line.size()) l.message += " " + line.substr(rest);
                return l;
            }
        }
    }
    // Official BDS console format: [YYYY-MM-DD HH:MM:SS:mmm LEVEL] message
    // (single bracket pair; keep raw as tag "BDS" so level filters work).
    if (!line.empty() && line[0] == '[') {
        size_t p1 = line.find(']');
        if (p1 != std::string::npos && (p1 + 1 >= line.size() || line[p1 + 1] != '[')) {
            std::string inside = line.substr(1, p1 - 1);
            size_t sp = inside.rfind(' ');
            if (sp != std::string::npos && sp > 0 && sp + 1 < inside.size()) {
                l.timestamp = inside.substr(0, sp);
                l.level = inside.substr(sp + 1);
                l.tag = "BDS";
                size_t msg_start = p1 + 1;
                if (msg_start < line.size() && line[msg_start] == ' ') ++msg_start;
                l.message = line.substr(msg_start);
                return l;
            }
        }
    }
    // Loader format: [YYYY-MM-DD HH:MM:SS.mmm][LEVEL][TAG] message
    if (!line.empty() && line[0] == '[') {
        size_t p1 = line.find(']');
        if (p1 != std::string::npos && p1 + 1 < line.size() && line[p1 + 1] == '[') {
            size_t p2 = line.find(']', p1 + 2);
            if (p2 != std::string::npos && p2 + 1 < line.size() && line[p2 + 1] == '[') {
                size_t p3 = line.find(']', p2 + 2);
                if (p3 != std::string::npos) {
                    l.timestamp = line.substr(1, p1 - 1);
                    l.level = line.substr(p1 + 2, p2 - p1 - 2);
                    l.tag = line.substr(p2 + 2, p3 - p2 - 2);
                    size_t msg_start = p3 + 1;
                    if (msg_start < line.size() && line[msg_start] == ' ') ++msg_start;
                    l.message = line.substr(msg_start);
                    return l;
                }
            }
        }
    }
    l.level = "I";
    l.tag = "raw";
    l.message = line;
    return l;
}

std::string log_line_json(const LogLine& l) {
    std::string o = "{";
    o += "\"timestamp\":" + json_str(l.timestamp);
    o += ",\"level\":" + json_str(l.level);
    o += ",\"tag\":" + json_str(l.tag);
    o += ",\"message\":" + json_str(l.message);
    o += ",\"raw\":" + json_str(l.raw) + "}";
    return o;
}

int level_rank(const std::string& level) {
    if (level.empty()) return 0;
    char c = static_cast<char>(std::toupper(static_cast<unsigned char>(level[0])));
    switch (c) {
        case 'V': return 1;
        case 'D': return 2;
        case 'I': return 3;
        case 'W': return 4;
        case 'E': return 5;
        case 'F': return 6;
        default: return 0;
    }
}

std::string parse_log_impl(const std::string& raw, const std::string& tag_filter,
                           const std::string& level_filter, const std::string& query,
                           int max_lines) {
    std::vector<LogLine> lines;
    size_t start = 0;
    while (start <= raw.size()) {
        size_t nl = raw.find('\n', start);
        std::string line = (nl == std::string::npos) ? raw.substr(start) : raw.substr(start, nl - start);
        if (!line.empty() && line.back() == '\r') line.pop_back();
        if (!line.empty()) lines.push_back(parse_log_line(line));
        if (nl == std::string::npos) break;
        start = nl + 1;
    }

    std::string tag_l = to_lower(tag_filter);
    std::string query_l = to_lower(query);
    int min_rank = level_rank(level_filter);

    std::vector<const LogLine*> filtered;
    for (const auto& l : lines) {
        if (tag_l.empty() || tag_l == "all") {
            // no tag filter
        } else if (to_lower(l.tag).find(tag_l) == std::string::npos) {
            continue;
        }
        if (min_rank > 0 && level_rank(l.level) < min_rank) continue;
        if (!query_l.empty()) {
            if (to_lower(l.message).find(query_l) == std::string::npos &&
                to_lower(l.tag).find(query_l) == std::string::npos) {
                continue;
            }
        }
        filtered.push_back(&l);
    }
    size_t from = 0;
    if (max_lines > 0 && filtered.size() > static_cast<size_t>(max_lines)) {
        from = filtered.size() - static_cast<size_t>(max_lines);
    }
    std::string out = "{\"ok\":true,\"total\":" + std::to_string(lines.size()) +
                      ",\"matched\":" + std::to_string(filtered.size()) + ",\"lines\":[";
    for (size_t i = from; i < filtered.size(); ++i) {
        if (i != from) out += ",";
        out += log_line_json(*filtered[i]);
    }
    out += "]}";
    return out;
}

// ---------------------------------------------------------------------------
// Properties parsing
// ---------------------------------------------------------------------------
struct PropEntry {
    std::string key;
    std::string value;
};

std::vector<PropEntry> parse_props(const std::string& raw) {
    std::vector<PropEntry> entries;
    size_t start = 0;
    while (start <= raw.size()) {
        size_t nl = raw.find('\n', start);
        std::string line = (nl == std::string::npos) ? raw.substr(start) : raw.substr(start, nl - start);
        if (!line.empty() && line.back() == '\r') line.pop_back();
        std::string t = trim(line);
        if (!t.empty() && t[0] != '#' && t[0] != '!') {
            size_t eq = line.find('=');
            if (eq != std::string::npos) {
                PropEntry e;
                e.key = trim(line.substr(0, eq));
                // Keep trailing whitespace in the value: the form editor writes
                // keys back from this map, and trimming makes typed spaces vanish.
                size_t vs = eq + 1;
                while (vs < line.size() && (line[vs] == ' ' || line[vs] == '\t')) ++vs;
                e.value = line.substr(vs);
                if (!e.key.empty()) entries.push_back(e);
            }
        }
        if (nl == std::string::npos) break;
        start = nl + 1;
    }
    return entries;
}

std::string parse_props_json(const std::string& raw) {
    auto entries = parse_props(raw);
    std::string out = "{\"ok\":true,\"entries\":[";
    for (size_t i = 0; i < entries.size(); ++i) {
        if (i) out += ",";
        out += "{\"key\":" + json_str(entries[i].key) + ",\"value\":" + json_str(entries[i].value) + "}";
    }
    out += "],\"map\":{";
    // last occurrence wins
    std::vector<std::string> seen;
    for (size_t i = entries.size(); i-- > 0;) {
        bool dup = false;
        for (const auto& s : seen) if (s == entries[i].key) { dup = true; break; }
        if (dup) continue;
        seen.push_back(entries[i].key);
        if (seen.size() > 1) out += ",";
        out += json_str(entries[i].key) + ":" + json_str(entries[i].value);
    }
    out += "}}";
    return out;
}

std::string upsert_prop(const std::string& raw, const std::string& key, const std::string& value) {
    std::string clean_val = value;
    for (char& c : clean_val) if (c == '\n' || c == '\r') c = ' ';
    bool replaced = false;
    std::string out;
    size_t start = 0;
    std::string normalized = raw;
    if (!normalized.empty() && normalized.back() != '\n') normalized.push_back('\n');
    while (start < normalized.size()) {
        size_t nl = normalized.find('\n', start);
        std::string line = normalized.substr(start, nl - start);
        std::string no_cr = line;
        if (!no_cr.empty() && no_cr.back() == '\r') no_cr.pop_back();
        std::string t = trim(no_cr);
        bool match = false;
        if (!t.empty() && t[0] != '#' && t[0] != '!') {
            size_t eq = t.find('=');
            if (eq != std::string::npos && trim(t.substr(0, eq)) == key) {
                match = true;
                if (!replaced) {
                    out += key + "=" + clean_val + "\n";
                    replaced = true;
                }
                // Drop later duplicates: the parser is last-wins, so leaving a
                // duplicate would silently override the new value.
            }
        }
        if (!match) out += line + "\n";
        start = nl + 1;
    }
    if (!replaced) out += key + "=" + clean_val + "\n";
    return out;
}

bool parse_long(const std::string& s, long& out) {
    if (s.empty()) return false;
    char* end = nullptr;
    errno = 0;
    long v = std::strtol(s.c_str(), &end, 10);
    if (errno != 0 || end == s.c_str() || *end != '\0') return false;
    out = v;
    return true;
}

std::string validate_props_json(const std::string& raw) {
    std::vector<std::string> errors, warnings;
    std::vector<PropEntry> entries;
    size_t start = 0, line_no = 0;
    while (start <= raw.size()) {
        ++line_no;
        size_t nl = raw.find('\n', start);
        std::string line = (nl == std::string::npos) ? raw.substr(start) : raw.substr(start, nl - start);
        if (!line.empty() && line.back() == '\r') line.pop_back();
        std::string t = trim(line);
        if (!t.empty() && t[0] != '#' && t[0] != '!') {
            size_t eq = t.find('=');
            if (eq == std::string::npos || trim(t.substr(0, eq)).empty()) {
                errors.push_back("line " + std::to_string(line_no) + ": expected key=value");
            } else {
                entries.push_back({trim(t.substr(0, eq)), trim(t.substr(eq + 1))});
            }
        }
        if (nl == std::string::npos) break;
        start = nl + 1;
    }
    for (const auto& e : entries) {
        long n = 0;
        if (e.key == "server-port") {
            if (!parse_long(e.value, n) || n < 1 || n > 65535)
                errors.push_back("server-port must be 1..65535 (got '" + e.value + "')");
        } else if (e.key == "max-players") {
            if (!parse_long(e.value, n) || n < 1 || n > 1000)
                errors.push_back("max-players must be 1..1000 (got '" + e.value + "')");
        } else if (e.key == "view-distance") {
            if (!parse_long(e.value, n) || n < 4 || n > 32)
                warnings.push_back("view-distance should be 4..32 (got '" + e.value + "')");
        } else if (e.key == "tick-distance") {
            if (!parse_long(e.value, n) || n < 4 || n > 12)
                warnings.push_back("tick-distance should be 4..12 (got '" + e.value + "')");
        } else if (e.key == "gamemode") {
            if (e.value != "survival" && e.value != "creative" && e.value != "adventure" && e.value != "spectator")
                errors.push_back("gamemode must be survival|creative|adventure|spectator (got '" + e.value + "')");
        } else if (e.key == "difficulty") {
            if (e.value != "peaceful" && e.value != "easy" && e.value != "normal" && e.value != "hard")
                errors.push_back("difficulty must be peaceful|easy|normal|hard (got '" + e.value + "')");
        }
    }
    std::string out = "{\"ok\":" + std::string(errors.empty() ? "true" : "false") + ",\"errors\":[";
    for (size_t i = 0; i < errors.size(); ++i) { if (i) out += ","; out += json_str(errors[i]); }
    out += "],\"warnings\":[";
    for (size_t i = 0; i < warnings.size(); ++i) { if (i) out += ","; out += json_str(warnings[i]); }
    out += "]}";
    return out;
}

// ---------------------------------------------------------------------------
// AF_UNIX socket exchange (one-shot, bounded by timeout)
// ---------------------------------------------------------------------------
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

bool recv_line_timeout(int fd, std::string& out, int timeout_ms, size_t max_len = 64 * 1024 * 1024) {
    out.clear();
    char buf[4096];
    auto deadline = std::chrono::steady_clock::now() + std::chrono::milliseconds(timeout_ms);
    for (;;) {
        int remaining = static_cast<int>(std::chrono::duration_cast<std::chrono::milliseconds>(
            deadline - std::chrono::steady_clock::now()).count());
        if (remaining <= 0) return false;
        struct pollfd pfd{fd, POLLIN, 0};
        int pr = ::poll(&pfd, 1, remaining);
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
        if (n == 0) return !out.empty();
        for (ssize_t i = 0; i < n; ++i) {
            char c = buf[i];
            if (c == '\n') {
                if (!out.empty() && out.back() == '\r') out.pop_back();
                return true;
            }
            out.push_back(c);
            if (out.size() > max_len) return false;
        }
    }
}

int connect_unix(const std::string& path, int timeout_ms, std::string& err) {
    if (path.empty() || path.size() >= sizeof(sockaddr_un::sun_path)) {
        err = "invalid socket path (empty or too long)";
        return -1;
    }
    int fd = ::socket(AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC, 0);
    if (fd < 0) { err = std::strerror(errno); return -1; }
    struct sockaddr_un addr;
    std::memset(&addr, 0, sizeof(addr));
    addr.sun_family = AF_UNIX;
    std::strncpy(addr.sun_path, path.c_str(), sizeof(addr.sun_path) - 1);
    int flags = ::fcntl(fd, F_GETFL, 0);
    ::fcntl(fd, F_SETFL, flags | O_NONBLOCK);
    int rc = ::connect(fd, reinterpret_cast<struct sockaddr*>(&addr), sizeof(addr));
    if (rc != 0 && errno != EINPROGRESS) {
        err = std::strerror(errno);
        ::close(fd);
        return -1;
    }
    if (rc != 0) {
        struct pollfd pfd{fd, POLLOUT, 0};
        int pr = ::poll(&pfd, 1, timeout_ms);
        if (pr <= 0) { err = "connect timeout"; ::close(fd); return -1; }
        int soerr = 0;
        socklen_t sl = sizeof(soerr);
        if (::getsockopt(fd, SOL_SOCKET, SO_ERROR, &soerr, &sl) != 0 || soerr != 0) {
            err = std::strerror(soerr ? soerr : errno);
            ::close(fd);
            return -1;
        }
    }
    ::fcntl(fd, F_SETFL, flags);
    return fd;
}

std::string socket_exchange(const std::string& path, const std::string& token,
                            const std::string& command, int timeout_ms) {
    if (timeout_ms <= 0) timeout_ms = 5000;
    std::string err;
    int fd = connect_unix(path, timeout_ms, err);
    if (fd < 0) return json_error("connect " + path + ": " + err);

    auto one = [&](const std::string& line, std::string& resp) -> bool {
        std::string msg = line + "\n";
        if (!send_all(fd, msg.data(), msg.size())) return false;
        return recv_line_timeout(fd, resp, timeout_ms);
    };

    std::string result;
    if (token.empty()) {
        std::string resp;
        if (!one(command, resp)) {
            ::close(fd);
            return json_error("no response from " + path);
        }
        result = resp;
    } else {
        std::string auth_resp;
        if (!one("AUTH " + token, auth_resp)) {
            ::close(fd);
            return json_error("no auth response from " + path);
        }
        if (auth_resp.find("\"authenticated\":true") == std::string::npos) {
            ::close(fd);
            return auth_resp.empty() ? json_error("authentication failed") : auth_resp;
        }
        if (command.empty()) {
            result = auth_resp;
        } else {
            std::string resp;
            if (!one(command, resp)) {
                ::close(fd);
                return json_error("no command response from " + path);
            }
            result = resp;
        }
    }
    ::close(fd);
    return result;
}

} // namespace

extern "C" {

JNIEXPORT jstring JNICALL
Java_com_bedrock_localbds_nativebridge_NativeBridge_nativeVersion(JNIEnv* env, jobject) {
    return to_jstring(env, "bds_ctrl_jni 1.0.0 (utility bridge; no game/PairIP code)");
}

JNIEXPORT jstring JNICALL
Java_com_bedrock_localbds_nativebridge_NativeBridge_nativeParseLog(JNIEnv* env, jobject, jstring raw) {
    return to_jstring(env, parse_log_impl(jstr(env, raw), "", "", "", 0));
}

JNIEXPORT jstring JNICALL
Java_com_bedrock_localbds_nativebridge_NativeBridge_nativeFilterLog(
        JNIEnv* env, jobject, jstring raw, jstring tag, jstring level, jstring query, jint max_lines) {
    return to_jstring(env, parse_log_impl(jstr(env, raw), jstr(env, tag), jstr(env, level),
                                          jstr(env, query), static_cast<int>(max_lines)));
}

JNIEXPORT jstring JNICALL
Java_com_bedrock_localbds_nativebridge_NativeBridge_nativeParseProperties(JNIEnv* env, jobject, jstring raw) {
    return to_jstring(env, parse_props_json(jstr(env, raw)));
}

JNIEXPORT jstring JNICALL
Java_com_bedrock_localbds_nativebridge_NativeBridge_nativeUpsertProperty(
        JNIEnv* env, jobject, jstring raw, jstring key, jstring value) {
    return to_jstring(env, upsert_prop(jstr(env, raw), jstr(env, key), jstr(env, value)));
}

JNIEXPORT jstring JNICALL
Java_com_bedrock_localbds_nativebridge_NativeBridge_nativeValidateProperties(JNIEnv* env, jobject, jstring raw) {
    return to_jstring(env, validate_props_json(jstr(env, raw)));
}

JNIEXPORT jstring JNICALL
Java_com_bedrock_localbds_nativebridge_NativeBridge_nativeSha256File(JNIEnv* env, jobject, jstring path) {
    std::string p = jstr(env, path);
    bool ok = false;
    std::string h = bds_common::sha256_file(p, &ok);
    if (!ok) return to_jstring(env, json_error("cannot hash file: " + p));
    struct stat st;
    long long size = (::stat(p.c_str(), &st) == 0) ? static_cast<long long>(st.st_size) : -1;
    return to_jstring(env, "{\"ok\":true,\"sha256\":\"" + h + "\",\"size\":" +
                               std::to_string(size) + "}");
}

JNIEXPORT jstring JNICALL
Java_com_bedrock_localbds_nativebridge_NativeBridge_nativeReadTextFile(JNIEnv* env, jobject, jstring path) {
    std::string p = jstr(env, path);
    std::string data, err;
    if (!read_file_all(p, data, 16 * 1024 * 1024, err)) return to_jstring(env, json_error(err + ": " + p));
    return to_jstring(env, "{\"ok\":true,\"path\":" + json_str(p) + ",\"content\":" + json_str(data) + "}");
}

JNIEXPORT jstring JNICALL
Java_com_bedrock_localbds_nativebridge_NativeBridge_nativeWriteTextFile(
        JNIEnv* env, jobject, jstring path, jstring content) {
    std::string p = jstr(env, path);
    std::string data = jstr(env, content);
    std::string err;
    if (!write_file_atomic(p, data, err)) return to_jstring(env, json_error(err + ": " + p));
    return to_jstring(env, "{\"ok\":true,\"path\":" + json_str(p) + ",\"size\":" + std::to_string(data.size()) + "}");
}

JNIEXPORT jstring JNICALL
Java_com_bedrock_localbds_nativebridge_NativeBridge_nativeCopyFile(
        JNIEnv* env, jobject, jstring src, jstring dst) {
    std::string s = jstr(env, src), d = jstr(env, dst);
    std::string data, err;
    if (!read_file_all(s, data, 256 * 1024 * 1024, err)) return to_jstring(env, json_error("read " + s + ": " + err));
    if (!write_file_atomic(d, data, err)) return to_jstring(env, json_error("write " + d + ": " + err));
    return to_jstring(env, "{\"ok\":true,\"dest\":" + json_str(d) + ",\"size\":" + std::to_string(data.size()) + "}");
}

JNIEXPORT jstring JNICALL
Java_com_bedrock_localbds_nativebridge_NativeBridge_nativeFileInfo(JNIEnv* env, jobject, jstring path) {
    std::string p = jstr(env, path);
    struct stat st;
    if (::stat(p.c_str(), &st) != 0) return to_jstring(env, json_error(std::string("stat: ") + std::strerror(errno)));
    std::string out = "{\"ok\":true,\"path\":" + json_str(p) +
                      ",\"is_dir\":" + (S_ISDIR(st.st_mode) ? "true" : "false") +
                      ",\"size\":" + std::to_string(static_cast<long long>(st.st_size)) +
                      ",\"mtime\":" + std::to_string(static_cast<long long>(st.st_mtime)) + "}";
    return to_jstring(env, out);
}

JNIEXPORT jstring JNICALL
Java_com_bedrock_localbds_nativebridge_NativeBridge_nativeSocketExchange(
        JNIEnv* env, jobject, jstring socket_path, jstring token, jstring command, jint timeout_ms) {
    return to_jstring(env, socket_exchange(jstr(env, socket_path), jstr(env, token),
                                           jstr(env, command), static_cast<int>(timeout_ms)));
}

} // extern "C"
