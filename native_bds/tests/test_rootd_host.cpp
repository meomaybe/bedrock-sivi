// Host-side regression tests for bds_rootd + loader helper parsers.
//
// Build/run (WSL Ubuntu g++):
//   g++ -std=c++17 -O2 -Wall -Wextra -D_GNU_SOURCE -I native_bds
//     native_bds/tests/test_rootd_host.cpp
//     native_bds/loader/recon_offsets.cpp
//     native_bds/loader/server_properties.cpp -pthread -o /tmp/test_rootd_host
//   /tmp/test_rootd_host
//
// bds_rootd.cpp is included with main renamed so the tests exercise the
// exact protocol/path/base64/temp-file code compiled for Android.

#define main bds_rootd_real_main
#include "../rootd/bds_rootd.cpp"
#undef main

#include "../loader/recon_offsets.h"
#include "../loader/server_properties.h"

#include <cassert>
#include <iostream>
#include <thread>

static int g_failures = 0;

#define CHECK(cond) do { \
    if (!(cond)) { \
        std::cerr << "FAIL " << __FILE__ << ":" << __LINE__ << ": " #cond << "\n"; \
        ++g_failures; \
    } \
} while (0)

static bool contains(const std::string& s, const std::string& needle) {
    return s.find(needle) != std::string::npos;
}

static std::string make_temp_base(const char* tag) {
    char tmpl[] = "/tmp/bds_rootd_test_XXXXXX";
    char* dir = ::mkdtemp(tmpl);
    assert(dir != nullptr);
    std::string base = std::string(dir) + "/" + tag;
    assert(::mkdir(base.c_str(), 0755) == 0);
    return base;
}

static void write_text(const std::string& path, const std::string& data) {
    std::string err;
    CHECK(write_file_atomic(path, data, err));
}

static std::string read_text(const std::string& path) {
    std::string out;
    CHECK(read_file(path, out));
    return out;
}

static void test_base64() {
    std::string err, dec;
    const std::string samples[] = {"", "f", "fo", "foo", "hello world",
                                   std::string("\x00\x01\xfe\xff", 4)};
    for (const auto& s : samples) {
        std::string enc = base64_encode(s);
        CHECK(base64_decode(enc, dec, err));
        CHECK(dec == s);
    }
    CHECK(base64_decode("YWJj", dec, err) && dec == "abc");
    CHECK(base64_decode("YW Jj", dec, err) && dec == "abc");
    CHECK(base64_decode("YQ==", dec, err) && dec == "a");
    CHECK(base64_decode("YWI=", dec, err) && dec == "ab");

    CHECK(!base64_decode("A", dec, err));            // not multiple of 4
    CHECK(!base64_decode("YWJ", dec, err));          // truncated
    CHECK(!base64_decode("!!!!", dec, err));         // bad alphabet
    CHECK(!base64_decode("A===", dec, err));         // bad padding
    CHECK(!base64_decode("AA=A", dec, err));         // char after padding
    CHECK(!base64_decode("AB==", dec, err));         // non-canonical pad bits
    CHECK(!base64_decode("AAB=", dec, err));         // non-canonical pad bits
    CHECK(base64_decode("YWJj\nYQ==", dec, err) && dec == "abca"); // whitespace tolerated
}

static void test_recv_line() {
    int sv[2];
    CHECK(::socketpair(AF_UNIX, SOCK_STREAM, 0, sv) == 0);
    std::string out;
    CHECK(::send(sv[0], "hello\r\n", 7, 0) == 7);
    CHECK(recv_line(sv[1], out, 500));
    CHECK(out == "hello");

    const size_t max_len = 64;
    std::string exact(max_len, 'a');
    exact.push_back('\n');
    CHECK(::send(sv[0], exact.data(), exact.size(), 0) == static_cast<ssize_t>(exact.size()));
    CHECK(recv_line(sv[1], out, 500, max_len));
    CHECK(out.size() == max_len);

    std::string too_long(max_len + 1, 'b');
    too_long.push_back('\n');
    CHECK(::send(sv[0], too_long.data(), too_long.size(), 0) == static_cast<ssize_t>(too_long.size()));
    CHECK(!recv_line(sv[1], out, 500, max_len));

    // Truncated line without newline must not be accepted as a complete request.
    CHECK(::send(sv[0], "WRITE x\tYQ==", 12, 0) == 12);
    ::shutdown(sv[0], SHUT_WR);
    CHECK(!recv_line(sv[1], out, 500));
    ::close(sv[0]);
    ::close(sv[1]);
}

static void test_write_all_fd() {
    int sv[2];
    CHECK(::socketpair(AF_UNIX, SOCK_STREAM, 0, sv) == 0);
    std::string payload(1024 * 1024, '\0');
    for (size_t i = 0; i < payload.size(); ++i) payload[i] = static_cast<char>(i * 131 + 7);
    std::string received;
    received.reserve(payload.size());
    std::thread reader([&]() {
        char buf[8192];
        while (received.size() < payload.size()) {
            ssize_t n = ::recv(sv[1], buf, sizeof(buf), 0);
            if (n <= 0) break;
            received.append(buf, static_cast<size_t>(n));
        }
    });
    CHECK(write_all_fd(sv[0], payload.data(), payload.size()));
    reader.join();
    CHECK(received == payload);
    ::close(sv[0]);
    ::close(sv[1]);
}

static void test_split_pair_and_paths() {
    std::string a, b;
    CHECK(split_pair("a b\tc d", a, b));
    CHECK(a == "a b" && b == "c d");
    CHECK(split_pair("only", a, b, true) == false);
    CHECK(split_pair("path\t", a, b) == false);
    CHECK(split_pair("path\t", a, b, true));
    CHECK(a == "path" && b == "");
    CHECK(split_pair("legacy payload", a, b));
    CHECK(a == "legacy" && b == "payload");

    std::string norm, err;
    CHECK(normalize_rel("worlds/Bedrock level/a.txt", norm, err));
    CHECK(norm == "worlds/Bedrock level/a.txt");
    CHECK(normalize_rel("a/../b", norm, err) && norm == "b");
    CHECK(normalize_rel("/absolute", norm, err) && norm == "absolute");
    CHECK(!normalize_rel("../escape", norm, err));
    CHECK(!normalize_rel("a/../../escape", norm, err));
    CHECK(!normalize_rel(std::string("a/./b\0c", 8), norm, err));
    CHECK(!normalize_rel(".", norm, err));

    CHECK(path_allowed_for_host("/data/local/tmp/x"));
    CHECK(path_allowed_for_host("/sdcard/Download/x.mcworld"));
    CHECK(path_allowed_for_host("/storage/emulated/0/x"));
    CHECK(path_allowed_for_host("/data/data/com.foo/files/x"));
    CHECK(path_allowed_for_host("/data/user/0/com.foo/cache/x"));
    CHECK(!path_allowed_for_host("/etc/passwd"));
    CHECK(!path_allowed_for_host("relative/x"));
    CHECK(!path_allowed_for_host("/data/local/tmp/../system/x"));
    CHECK(!path_allowed_for_host("/data/user/0/com.foo/x/../../other/y"));
    CHECK(!path_allowed_for_host(std::string("/data/local/tmp/a\0b", 20)));

    std::string pkg;
    CHECK(app_sandbox_pkg_dir("/data/data/com.foo/files/x", pkg));
    CHECK(pkg == "/data/data/com.foo");
    CHECK(app_sandbox_pkg_dir("/data/user/10/com.foo/cache/x", pkg));
    CHECK(pkg == "/data/user/10/com.foo");
    CHECK(app_sandbox_pkg_dir("/data/user_de/0/com.foo/x", pkg));
    CHECK(pkg == "/data/user_de/0/com.foo");
    CHECK(!app_sandbox_pkg_dir("/data/local/tmp/x", pkg));

    // Shared storage passes without --uid; app-private sandbox paths fail closed.
    CHECK(host_path_owner_allowed("/data/local/tmp/x", -1, err));
    CHECK(!host_path_owner_allowed("/data/data/com.foo/files/x", -1, err));
    CHECK(contains(err, "requires --uid"));
    CHECK(!host_path_owner_allowed("/data/data/com.foo/files/x", 10193, err));
    CHECK(!host_path_owner_allowed("/etc/passwd", 10193, err));
    // /data/user and /data/user_de require <user>/<pkg>/... (never a bare user path).
    CHECK(!host_path_owner_allowed("/data/user/0", 10193, err));
    CHECK(!host_path_owner_allowed("/data/user/foo", 10193, err));
    CHECK(!host_path_owner_allowed("/data/user_de/0", 10193, err));
    CHECK(contains(err, "invalid app sandbox path"));
}

static void test_temp_symlink_and_ops() {
    std::string base = make_temp_base("base");
    Daemon d;
    d.opt.base = base;
    std::string err;
    CHECK(d.ensure_layout(err));

    CHECK(contains(dispatch(d, "MKDIR worlds/Bedrock level"), "\"ok\":true"));
    std::string target = base + "/worlds/Bedrock level/test.txt";
    CHECK(contains(d.op_write("worlds/Bedrock level/test.txt", base64_encode("abc")), "\"ok\":true"));
    CHECK(read_text(target) == "abc");
    CHECK(contains(d.op_read("worlds/Bedrock level/test.txt"), "\"size\":3"));
    CHECK(contains(d.op_stat("worlds/Bedrock level/test.txt"), "\"size\":3"));

    // Invalid base64 must be rejected without overwriting the existing file.
    CHECK(contains(d.op_write("worlds/Bedrock level/test.txt", "YWJ"), "\"ok\":false"));
    CHECK(read_text(target) == "abc");

    // Predictable legacy temp names are pre-created as symlinks to a victim:
    // atomic writes/copies must not follow them.
    std::string victim = base + "/victim.txt";
    write_text(victim, "untouched");
    std::string old_tmp = target + ".part." + std::to_string(::getpid());
    CHECK(::symlink(victim.c_str(), old_tmp.c_str()) == 0);
    CHECK(contains(d.op_write("worlds/Bedrock level/test.txt", base64_encode("def")), "\"ok\":true"));
    CHECK(read_text(target) == "def");
    CHECK(read_text(victim) == "untouched");
    struct stat lst;
    CHECK(::lstat(old_tmp.c_str(), &lst) == 0 && S_ISLNK(lst.st_mode)); // predictable name never followed

    std::string src = base + "/src.txt";
    write_text(src, "source-data");
    std::string copy_dst = base + "/copy.txt";
    std::string copy_tmp = copy_dst + ".part." + std::to_string(::getpid());
    CHECK(::symlink(victim.c_str(), copy_tmp.c_str()) == 0);
    CHECK(copy_file_stream(src, copy_dst, err));
    CHECK(read_text(copy_dst) == "source-data");
    CHECK(read_text(victim) == "untouched");
    CHECK(::lstat(copy_tmp.c_str(), &lst) == 0 && S_ISLNK(lst.st_mode));

    CHECK(contains(d.op_copy("src.txt", "copied.txt"), "\"ok\":true"));
    CHECK(read_text(base + "/copied.txt") == "source-data");
    CHECK(contains(d.op_rename("copied.txt", "renamed.txt"), "\"ok\":true"));
    CHECK(contains(d.op_list(""), "\"name\":\"renamed.txt\""));
    CHECK(contains(d.op_delete("renamed.txt"), "\"ok\":true"));

    // Relative-file escapes and host-path escapes.
    CHECK(contains(d.op_read("../etc/passwd"), "\"ok\":false"));
    CHECK(contains(d.op_write("../escape", "YQ=="), "\"ok\":false"));
    CHECK(contains(d.op_copyin("/etc/passwd", "leak.txt"), "\"ok\":false"));
    CHECK(contains(d.op_export("src.txt", "/etc/evil"), "\"ok\":false"));
    CHECK(contains(d.op_exportbds("world", "/tmp/evil.mcworld"), "\"ok\":false"));
    CHECK(contains(d.op_exportbds("../world", "/data/local/tmp/evil.mcworld"), "\"ok\":false"));

    CHECK(contains(dispatch(d, "PING"), "\"pong\":true"));
    CHECK(contains(dispatch(d, "LOGTAIL nope"), "\"ok\":false"));
    CHECK(contains(dispatch(d, "LOGTAIL 999999999999999999999"), "\"ok\":false"));
    CHECK(contains(dispatch(d, "STAT ../x"), "\"ok\":false"));
    CHECK(contains(dispatch(d, "WRITE src.txt\t" + base64_encode("tab data")), "\"ok\":true"));
    CHECK(read_text(src) == "tab data");
    // Zero-byte WRITE: client sends "WRITE <rel>\t" with an empty payload.
    CHECK(contains(dispatch(d, "WRITE empty.txt\t"), "\"ok\":true"));
    CHECK(read_text(base + "/empty.txt").empty());
    CHECK(contains(d.op_write("empty2.txt", ""), "\"ok\":true"));

    rm_rf(base);
}

static void test_write_file_atomic_mode_and_zip() {
    std::string base = make_temp_base("zip");
    std::string err;
    std::string secret = base + "/secret.txt";
    write_text(secret, "secret");
    struct stat st;
    CHECK(::stat(secret.c_str(), &st) == 0 && (st.st_mode & 0777) == 0644);
    std::string token = base + "/token";
    CHECK(write_file_atomic(token, "abcdef0123456789\n", err, 0600));
    CHECK(::stat(token.c_str(), &st) == 0 && (st.st_mode & 0777) == 0600);
    // Replacing a symlink target path must replace the link, not write through it.
    std::string victim = base + "/victim";
    write_text(victim, "untouched");
    std::string link_path = base + "/target-link";
    CHECK(::symlink(victim.c_str(), link_path.c_str()) == 0);
    CHECK(write_file_atomic(link_path, "new", err, 0600));
    CHECK(read_text(victim) == "untouched");
    CHECK(::lstat(link_path.c_str(), &st) == 0 && S_ISREG(st.st_mode) && (st.st_mode & 0777) == 0600);
    CHECK(read_text(link_path) == "new");

    std::string staging = base + "/staging";
    CHECK(::mkdir(staging.c_str(), 0755) == 0);
    CHECK(::mkdir((staging + "/region").c_str(), 0755) == 0);
    write_text(staging + "/level.dat", std::string("\x08\x00\x00\x00", 4) + "level");
    write_text(staging + "/region/r.0.0.mca", "region-data");
    int dirfd = ::open(base.c_str(), O_RDONLY | O_DIRECTORY | O_CLOEXEC);
    CHECK(dirfd >= 0);
    std::string zip_old_tmp = base + "/out.mcworld.part." + std::to_string(::getpid());
    CHECK(::symlink(victim.c_str(), zip_old_tmp.c_str()) == 0);
    long long total = 0;
    int count = 0;
    CHECK(zip_store_tree(staging, dirfd, "out.mcworld", 0600, -1, -1, total, count, err));
    ::close(dirfd);
    CHECK(total == 20 && count == 2);
    CHECK(read_text(victim) == "untouched");
    std::string zip = read_text(base + "/out.mcworld");
    CHECK(zip.size() > 100);
    CHECK(zip.compare(0, 4, "PK\x03\x04") == 0);
    CHECK(zip.find("level.dat") != std::string::npos);
    CHECK(zip.find("region/r.0.0.mca") != std::string::npos);
    CHECK(::stat((base + "/out.mcworld").c_str(), &st) == 0 && (st.st_mode & 0777) == 0600);
    CHECK(::lstat(zip_old_tmp.c_str(), &st) == 0 && S_ISLNK(st.st_mode));

    // Symlinks inside the source tree must still be rejected.
    CHECK(::symlink(victim.c_str(), (staging + "/evil").c_str()) == 0);
    dirfd = ::open(base.c_str(), O_RDONLY | O_DIRECTORY | O_CLOEXEC);
    CHECK(dirfd >= 0);
    CHECK(!zip_store_tree(staging, dirfd, "bad.mcworld", 0600, -1, -1, total, count, err));
    ::close(dirfd);
    CHECK(contains(err, "symlink"));
    rm_rf(base);
}

static void test_parse_options() {
    auto parse = [](std::vector<std::string> args, Options& o, std::string& err) {
        std::vector<char*> argv;
        for (auto& a : args) argv.push_back(a.data());
        return parse_options(static_cast<int>(argv.size()), argv.data(), o, err);
    };
    Options o;
    std::string err;
    std::vector<std::string> base = {"bds_rootd", "--base", "/data/local/tmp/native_bds"};
    CHECK(parse(base, o, err));
    CHECK(o.base == "/data/local/tmp/native_bds");
    CHECK(o.socket_path == "/data/local/tmp/native_bds/run/rootd.sock");
    CHECK(o.token_file == "/data/local/tmp/native_bds/run/rootd.token");

    Options o2;
    CHECK(!parse({"bds_rootd", "--uid", "abc"}, o2, err));
    CHECK(!parse({"bds_rootd", "--uid", "-1"}, o2, err));
    CHECK(!parse({"bds_rootd", "--gid", "12x"}, o2, err));
    CHECK(!parse({"bds_rootd", "--nice", "20"}, o2, err));
    CHECK(!parse({"bds_rootd", "--nice", "-21"}, o2, err));
    CHECK(!parse({"bds_rootd", "--nice", "abc"}, o2, err));
    CHECK(!parse({"bds_rootd", "--nice", " 5"}, o2, err));
    CHECK(!parse({"bds_rootd", "--base", "relative"}, o2, err));
    CHECK(!parse({"bds_rootd", "--mode", "box64"}, o2, err));
    CHECK(!parse({"bds_rootd", "--pairip-policy", "bogus"}, o2, err));
    CHECK(!parse({"bds_rootd", "--unknown"}, o2, err));
    Options o3;
    CHECK(parse({"bds_rootd", "--uid", "10193", "--gid=10193", "--nice=-15",
                 "--base=/data/local/tmp/native_bds/"}, o3, err));
    CHECK(o3.app_uid == 10193 && o3.app_gid == 10193 && o3.nice_value == -15);
    CHECK(o3.base == "/data/local/tmp/native_bds");
}

static void test_loader_parsers() {
    // recon_offsets: strict unsigned parsing / no negative wrap-around.
    std::string dir = make_temp_base("parsers");
    std::string offsets = dir + "/offsets.json";
    write_text(offsets,
        "{\n"
        "  \"entry\": \"jni_onload\",\n"
        "  \"entry_mode\": \"void_this\",\n"
        "  \"this_size\": \"0x123\",\n"
        "  \"args_size\": \"-1\",\n"
        "  \"ret_size\": \"18446744073709551616\",\n"
        "  \"jni_onload\": \"0x1234\",\n"
        "  \"server_instance_ctor\": \"-5\"\n"
        "}\n");
    bds::OffsetsConfig cfg;
    std::string err;
    CHECK(bds::load_offsets_file(offsets, cfg, err));
    CHECK(cfg.entry == "jni_onload");
    CHECK(cfg.entry_mode == "void_this");
    CHECK(cfg.this_size == 0x123);
    CHECK(cfg.args_size == 0x800);   // invalid "-1" keeps default
    CHECK(cfg.ret_size == 0x400);    // overflow keeps default
    uint64_t off = 0;
    CHECK(bds::resolve_symbol_offset(cfg, "jni_onload", off) && off == 0x1234);
    CHECK(bds::resolve_symbol_offset(cfg, "server_instance_ctor", off) && off == 0xecc88ec);

    // server_properties: strict int parser (overflow/trailing garbage -> default).
    std::string props_path = dir + "/server.properties";
    write_text(props_path,
        "server-port=999999999999999999999\n"
        "max-players=12\n"
        "view-distance=8abc\n"
        "tick-distance=2147483648\n"
        "difficulty=easy\n");
    bds::ServerProperties props = bds::ServerProperties::load_or_create(props_path);
    CHECK(props.get_int("server-port", 19132) == 19132);
    CHECK(props.get_int("max-players", 10) == 12);
    CHECK(props.get_int("view-distance", 32) == 32);
    CHECK(props.get_int("tick-distance", 4) == 4);
    props.set("negative", "-5");
    props.set("hex", "0x10");
    CHECK(props.get_int("negative", 0) == -5);
    CHECK(props.get_int("hex", 0) == 16);
    rm_rf(dir);
}

int main() {
    test_base64();
    test_recv_line();
    test_write_all_fd();
    test_split_pair_and_paths();
    test_temp_symlink_and_ops();
    test_write_file_atomic_mode_and_zip();
    test_parse_options();
    test_loader_parsers();
    if (g_failures == 0) {
        std::cout << "ALL HOST TESTS PASSED\n";
        return 0;
    }
    std::cout << g_failures << " HOST TEST(S) FAILED\n";
    return 1;
}
