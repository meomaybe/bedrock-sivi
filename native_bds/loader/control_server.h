// control_server.h - line based IPC server for the headless loader.
//
// Transports:
//   * AF_UNIX SOCK_STREAM socket (default <data_dir>/run/bds_ctl.sock)
//   * optional named pipe (FIFO) for fire-and-forget console commands
//
// Protocol on the Unix socket (one request per connection, newline-terminated):
//   PING            -> {"ok":true,"pong":true,"pid":...}
//   STATUS          -> JSON status line from callback
//   CMD <text>      -> JSON response from console command executor
//   STOP            -> {"ok":true,"stopping":true} then triggers on_stop callback
//
// FIFO protocol (lines):
//   STOP            -> triggers on_stop
//   CMD <text>      -> execute console command (output goes to stdout/log)
//   <other text>    -> execute as console command
#pragma once

#include <atomic>
#include <functional>
#include <string>
#include <thread>

namespace bds {

struct ControlCallbacks {
    // Must return a single-line JSON object.
    std::function<std::string()> status_json;
    // Receives a console command line; must return a single-line JSON object
    // of the form {"ok":true,"output":"..."}.
    std::function<std::string(const std::string&)> execute;
    // Called when a client sends STOP (from the IPC thread).
    std::function<void()> on_stop;
};

class ControlServer {
public:
    ControlServer() = default;
    ~ControlServer();
    ControlServer(const ControlServer&) = delete;
    ControlServer& operator=(const ControlServer&) = delete;

    bool start(const std::string& socket_path, const std::string& fifo_path,
               ControlCallbacks cb, std::string& err);
    void stop();
    const std::string& socket_path() const { return socket_path_; }
    const std::string& fifo_path() const { return fifo_path_; }
    bool running() const { return running_.load(); }

private:
    void loop();
    void handle_client(int fd);
    void process_fifo_line(const std::string& raw);
    std::string json_error(const std::string& msg);

    std::string socket_path_;
    std::string fifo_path_;
    int listen_fd_ = -1;
    int fifo_fd_ = -1;
    int wake_fd_[2] = {-1, -1};
    std::atomic<bool> running_{false};
    std::thread thread_;
    ControlCallbacks cb_;
};

} // namespace bds
