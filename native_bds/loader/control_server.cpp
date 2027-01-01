#include "control_server.h"

#include "app_platform_headless.h"
#include "bds_log.h"

#include <cerrno>
#include <cstring>
#include <fcntl.h>
#include <poll.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/types.h>
#include <sys/un.h>
#include <unistd.h>

namespace bds {

namespace {

std::string json_escape(const std::string& s) {
    std::string o;
    o.reserve(s.size() + 8);
    for (unsigned char c : s) {
        switch (c) {
            case '\\': o += "\\\\"; break;
            case '"': o += "\\\""; break;
            case '\n': o += "\\n"; break;
            case '\r': o += "\\r"; break;
            case '\t': o += "\\t"; break;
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

std::string dirname_of(const std::string& p) {
    size_t s = p.find_last_of('/');
    if (s == std::string::npos) return ".";
    if (s == 0) return "/";
    return p.substr(0, s);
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

// Reads a newline-terminated line from fd with a timeout.
bool read_line_timeout(int fd, std::string& out, int timeout_ms, size_t max_len = 128 * 1024) {
    out.clear();
    char buf[1024];
    for (;;) {
        struct pollfd pfd{fd, POLLIN, 0};
        int pr = ::poll(&pfd, 1, timeout_ms);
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

} // namespace

ControlServer::~ControlServer() { stop(); }

std::string ControlServer::json_error(const std::string& msg) {
    return std::string("{\"ok\":false,\"error\":\"") + json_escape(msg) + "\"}";
}

bool ControlServer::start(const std::string& socket_path, const std::string& fifo_path,
                          ControlCallbacks cb, std::string& err) {
    if (running_.load()) return true;
    cb_ = std::move(cb);
    socket_path_ = socket_path;
    fifo_path_ = fifo_path;

    if (!socket_path_.empty()) {
        if (socket_path_.size() >= sizeof(sockaddr_un::sun_path)) {
            err = "control socket path too long: " + socket_path_;
            return false;
        }
        std::string dir = dirname_of(socket_path_);
        std::string mkerr;
        if (!mkdir_p(dir, mkerr)) {
            err = mkerr;
            return false;
        }
        ::chmod(dir.c_str(), 0700);
        ::unlink(socket_path_.c_str());
        listen_fd_ = ::socket(AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC, 0);
        if (listen_fd_ < 0) {
            err = std::string("socket(AF_UNIX): ") + std::strerror(errno);
            return false;
        }
        struct sockaddr_un addr;
        std::memset(&addr, 0, sizeof(addr));
        addr.sun_family = AF_UNIX;
        std::strncpy(addr.sun_path, socket_path_.c_str(), sizeof(addr.sun_path) - 1);
        if (::bind(listen_fd_, reinterpret_cast<struct sockaddr*>(&addr), sizeof(addr)) != 0) {
            err = std::string("bind(") + socket_path_ + "): " + std::strerror(errno);
            ::close(listen_fd_);
            listen_fd_ = -1;
            return false;
        }
        ::chmod(socket_path_.c_str(), 0600);
        if (::listen(listen_fd_, 16) != 0) {
            err = std::string("listen: ") + std::strerror(errno);
            ::close(listen_fd_);
            listen_fd_ = -1;
            return false;
        }
    }

    if (!fifo_path_.empty()) {
        if (fifo_path_.size() >= 256) {
            err = "fifo path too long: " + fifo_path_;
            if (listen_fd_ >= 0) { ::close(listen_fd_); listen_fd_ = -1; ::unlink(socket_path_.c_str()); }
            return false;
        }
        std::string dir = dirname_of(fifo_path_);
        std::string mkerr;
        mkdir_p(dir, mkerr);
        ::unlink(fifo_path_.c_str());
        if (::mkfifo(fifo_path_.c_str(), 0600) != 0) {
            err = std::string("mkfifo(") + fifo_path_ + "): " + std::strerror(errno);
            if (listen_fd_ >= 0) { ::close(listen_fd_); listen_fd_ = -1; ::unlink(socket_path_.c_str()); }
            return false;
        }
        // O_RDWR keeps a writer open so EOF is never seen; O_NONBLOCK avoids open() blocking.
        fifo_fd_ = ::open(fifo_path_.c_str(), O_RDWR | O_NONBLOCK | O_CLOEXEC);
        if (fifo_fd_ < 0) {
            err = std::string("open fifo: ") + std::strerror(errno);
            if (listen_fd_ >= 0) { ::close(listen_fd_); listen_fd_ = -1; ::unlink(socket_path_.c_str()); }
            ::unlink(fifo_path_.c_str());
            return false;
        }
    }

    if (listen_fd_ < 0 && fifo_fd_ < 0) {
        err = "no IPC transport configured";
        return false;
    }
    if (::pipe2(wake_fd_, O_CLOEXEC | O_NONBLOCK) != 0) {
        // Fall back to plain pipe() if pipe2 is unavailable.
        if (::pipe(wake_fd_) != 0) {
            err = std::string("pipe: ") + std::strerror(errno);
            if (listen_fd_ >= 0) { ::close(listen_fd_); listen_fd_ = -1; ::unlink(socket_path_.c_str()); }
            if (fifo_fd_ >= 0) { ::close(fifo_fd_); fifo_fd_ = -1; ::unlink(fifo_path_.c_str()); }
            return false;
        }
        ::fcntl(wake_fd_[0], F_SETFD, FD_CLOEXEC);
        ::fcntl(wake_fd_[1], F_SETFD, FD_CLOEXEC);
        ::fcntl(wake_fd_[0], F_SETFL, O_NONBLOCK);
        ::fcntl(wake_fd_[1], F_SETFL, O_NONBLOCK);
    }

    running_.store(true);
    thread_ = std::thread([this]() { loop(); });
    if (!socket_path_.empty()) {
        LOGI("control IPC socket ready: %s", socket_path_.c_str());
    }
    if (!fifo_path_.empty()) {
        LOGI("control IPC fifo ready: %s", fifo_path_.c_str());
    }
    return true;
}

void ControlServer::stop() {
    if (!running_.exchange(false)) return;
    if (wake_fd_[1] >= 0) {
        char b = 1;
        ssize_t ignored = ::write(wake_fd_[1], &b, 1);
        (void)ignored;
    }
    if (thread_.joinable()) thread_.join();
    if (listen_fd_ >= 0) {
        ::close(listen_fd_);
        listen_fd_ = -1;
    }
    if (fifo_fd_ >= 0) {
        ::close(fifo_fd_);
        fifo_fd_ = -1;
    }
    if (wake_fd_[0] >= 0) { ::close(wake_fd_[0]); wake_fd_[0] = -1; }
    if (wake_fd_[1] >= 0) { ::close(wake_fd_[1]); wake_fd_[1] = -1; }
    if (!socket_path_.empty()) ::unlink(socket_path_.c_str());
    if (!fifo_path_.empty()) ::unlink(fifo_path_.c_str());
}

void ControlServer::process_fifo_line(const std::string& raw) {
    std::string line = raw;
    while (!line.empty() && (line.back() == '\r' || line.back() == '\n')) line.pop_back();
    if (line.empty()) return;
    if (line == "STOP") {
        LOGI("IPC fifo: STOP requested");
        if (cb_.on_stop) cb_.on_stop();
        return;
    }
    if (line.rfind("CMD ", 0) == 0) line = line.substr(4);
    LOGI("IPC fifo command: %s", line.c_str());
    if (cb_.execute) {
        std::string resp = cb_.execute(line);
        LOGI("IPC fifo response: %s", resp.c_str());
    }
}

void ControlServer::handle_client(int fd) {
    std::string line;
    if (!read_line_timeout(fd, line, 3000)) {
        ::close(fd);
        return;
    }
    while (!line.empty() && (line.back() == '\r' || line.back() == '\n')) line.pop_back();
    std::string resp;
    if (line == "PING") {
        resp = "{\"ok\":true,\"pong\":true,\"pid\":" + std::to_string(::getpid()) +
               ",\"service\":\"bds_control\"}";
    } else if (line == "STATUS") {
        resp = cb_.status_json ? cb_.status_json() : json_error("no status callback");
    } else if (line.rfind("CMD ", 0) == 0) {
        std::string cmd = line.substr(4);
        LOGI("IPC command: %s", cmd.c_str());
        resp = cb_.execute ? cb_.execute(cmd) : json_error("no command callback");
    } else if (line == "STOP") {
        resp = "{\"ok\":true,\"stopping\":true}";
        send_line(fd, resp);
        LOGI("IPC socket: STOP requested");
        if (cb_.on_stop) cb_.on_stop();
        ::close(fd);
        return;
    } else {
        resp = json_error("unknown request");
    }
    send_line(fd, resp);
    ::close(fd);
}

void ControlServer::loop() {
    std::string fifo_buf;
    while (running_.load()) {
        struct pollfd pfds[3];
        int nfds = 0;
        int listen_idx = -1, fifo_idx = -1, wake_idx = -1;
        if (listen_fd_ >= 0) {
            listen_idx = nfds;
            pfds[nfds].fd = listen_fd_;
            pfds[nfds].events = POLLIN;
            pfds[nfds].revents = 0;
            ++nfds;
        }
        if (fifo_fd_ >= 0) {
            fifo_idx = nfds;
            pfds[nfds].fd = fifo_fd_;
            pfds[nfds].events = POLLIN;
            pfds[nfds].revents = 0;
            ++nfds;
        }
        if (wake_fd_[0] >= 0) {
            wake_idx = nfds;
            pfds[nfds].fd = wake_fd_[0];
            pfds[nfds].events = POLLIN;
            pfds[nfds].revents = 0;
            ++nfds;
        }
        if (nfds == 0) break;
        int pr = ::poll(pfds, nfds, 200);
        if (pr < 0) {
            if (errno == EINTR) continue;
            break;
        }
        if (pr == 0) continue;
        if (wake_idx >= 0 && (pfds[wake_idx].revents & POLLIN)) {
            char drain[32];
            while (::read(wake_fd_[0], drain, sizeof(drain)) > 0) {}
            break;
        }
        if (listen_idx >= 0 && (pfds[listen_idx].revents & POLLIN)) {
            int cfd = ::accept4(listen_fd_, nullptr, nullptr, SOCK_CLOEXEC);
            if (cfd >= 0) {
                handle_client(cfd);
            }
        }
        if (fifo_idx >= 0 && (pfds[fifo_idx].revents & POLLIN)) {
            char buf[1024];
            for (;;) {
                ssize_t n = ::read(fifo_fd_, buf, sizeof(buf));
                if (n <= 0) break;
                fifo_buf.append(buf, static_cast<size_t>(n));
                if (fifo_buf.size() > 256 * 1024) fifo_buf.clear();
            }
            size_t pos;
            while ((pos = fifo_buf.find('\n')) != std::string::npos) {
                std::string ln = fifo_buf.substr(0, pos);
                fifo_buf.erase(0, pos + 1);
                process_fifo_line(ln);
            }
        }
    }
}

} // namespace bds
