// Tiny Unix-socket client for bds_rootd. Usage:
//   bds_ctl_tool <socket> <token|-> <command line...>
// Sends optional "AUTH <token>\n", then the command line + "\n", prints the
// single-line JSON response.
#include <errno.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/un.h>
#include <unistd.h>

static int send_line(int fd, const char* s) {
    size_t n = strlen(s);
    while (n > 0) {
        ssize_t w = write(fd, s, n);
        if (w < 0) {
            if (errno == EINTR) continue;
            return -1;
        }
        s += w;
        n -= (size_t)w;
    }
    return 0;
}

int main(int argc, char** argv) {
    if (argc < 4) {
        fprintf(stderr, "usage: %s <socket> <token|-> <command...>\n", argv[0]);
        return 2;
    }
    const char* path = argv[1];
    const char* token = argv[2];
    struct sockaddr_un addr;
    memset(&addr, 0, sizeof(addr));
    addr.sun_family = AF_UNIX;
    if (strlen(path) >= sizeof(addr.sun_path)) {
        fprintf(stderr, "socket path too long\n");
        return 2;
    }
    strcpy(addr.sun_path, path);
    int fd = socket(AF_UNIX, SOCK_STREAM, 0);
    if (fd < 0) { perror("socket"); return 1; }
    if (connect(fd, (struct sockaddr*)&addr, sizeof(addr)) != 0) {
        perror("connect");
        return 1;
    }
    char buf[8192];
    if (strcmp(token, "-") != 0) {
        snprintf(buf, sizeof(buf), "AUTH %s\n", token);
        if (send_line(fd, buf) != 0) { perror("write auth"); return 1; }
        // read auth response line
        size_t used = 0;
        while (used + 1 < sizeof(buf)) {
            ssize_t r = read(fd, buf + used, 1);
            if (r <= 0) break;
            if (buf[used] == '\n') break;
            used++;
        }
        buf[used] = 0;
        if (getenv("BDS_CTL_VERBOSE")) fprintf(stderr, "auth: %s\n", buf);
    }
    size_t cmdlen = 0;
    for (int i = 3; i < argc; i++) cmdlen += strlen(argv[i]) + 1;
    char* cmd = (char*)malloc(cmdlen + 2);
    if (!cmd) return 1;
    cmd[0] = 0;
    for (int i = 3; i < argc; i++) {
        if (i > 3) strcat(cmd, " ");
        strcat(cmd, argv[i]);
    }
    strcat(cmd, "\n");
    if (send_line(fd, cmd) != 0) { perror("write cmd"); return 1; }
    size_t used = 0;
    while (used + 1 < sizeof(buf)) {
        ssize_t r = read(fd, buf + used, 1);
        if (r <= 0) break;
        if (buf[used] == '\n') break;
        used++;
    }
    buf[used] = 0;
    printf("%s\n", buf);
    free(cmd);
    close(fd);
    return 0;
}
