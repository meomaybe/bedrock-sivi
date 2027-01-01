# BDS chính thức 1.26.70.3 (game 26.70) + box64 trên Android arm64 (RMX3235)

> **ĐÃ NGỪNG SỬ DỤNG từ 2026-12-31 (đợt 3):** đường chạy box64/BDS đã bị thay thế bởi
> **Helix 1.26.70 native ARM64** (không box64, khởi động ~8–9 s, RAM ~0,3–0,4 GB, world
> BDS được convert tự động) — xem **`native_bds/experiments/helix_native/README.md`**.
> Trên thiết bị: `bdsbox/arm64/box64` đã đổi tên thành `box64.disabled`; `bds_rootd`
> **1.3.0** đã xoá mode `box64`, chỉ còn `helix | headless | jni` (mặc định `helix`);
> app chỉ còn mode `helix_native`. Tài liệu dưới đây giữ lại làm **lịch sử / backup**:
> world BDS gốc, config cũ và `bdsbox/` vẫn còn trên máy nhưng không còn được khởi chạy.

Đây là đường chạy **server Bedrock thật** đã được kiểm chứng trên máy RMX3235
(Android 11, kernel `4.14.193 aarch64`, userspace 32-bit `armeabi-v7a`, Magisk root).
Thay vì reverse-engineer `libminecraftpe.so`, runtime dùng **Bedrock Dedicated Server
chính thức bản Linux x86_64** chạy bằng **box64** (glibc aarch64) trực tiếp trên kernel
arm64, không cần chroot/proot.

> **Cập nhật 2026-12-31 (đợt 2):**
> - Nâng BDS từ 1.21.130.4 lên **1.26.70.3** — đúng bản server của client **Bedrock 26.70
>   "Deep Freeze"** (protocol **2259**, Build ID `53798479`, branch `r/26_u7`).
> - BDS 1.26.50+ chuyển sang transport **NetherNet** (WebRTC): server nghe **TCP 19132**
>   (dual-stack IPv4+IPv6) và **UDP 7551** cho LAN discovery; **không còn RakNet UDP**.
> - Đã **tắt hẳn dragonfly** (server Go chiếm UDP 19132 trước đây): dừng tiến trình,
>   đổi tên boot hook `/data/adb/service.d/dragonfly.sh` → `dragonfly.sh.disabled`
>   (giữ nguyên dữ liệu `/data/adb/dragonfly/`), nên BDS dùng lại **cổng chuẩn 19132**.
> - `bds_rootd` **1.2.0**: `CONSOLE` gom **toàn bộ** output của lệnh (chờ log im 500 ms,
>   tối đa 8 s / 256 KiB, lọc ANSI escape), `STOP` chờ tới 30 s (BDS 26.70 cần ~11–12 s
>   để lưu world), `LOGTAIL` đọc tối đa 4 MiB cuối log.
> - App Console có **Live log** (mặc định): hiển thị đầy đủ log BDS/loader tối đa 2000 dòng,
>   tự làm mới 1,5 s, auto-scroll; vẫn giữ tab **Lệnh** (transcript + output lệnh).

> BDS là phần mềm độc quyền của Microsoft/Mojang: **không** đưa binary BDS, box64 hay
> thư viện Ubuntu vào repo. Repo chỉ chứa script, cấu hình mẫu và bằng chứng kiểm chứng.
> Khi tải BDS từ URL chính thức, người dùng tự chấp nhận Minecraft EULA.

## 1. Thành phần runtime (đặt tại `/data/local/tmp/native_bds/bdsbox/`)

```
bdsbox/
├── arm64/          box64 + loader/glibc aarch64 (9 file, ~31 MB)
│   ├── box64
│   ├── ld-linux-aarch64.so.1
│   └── libc.so.6, libm.so.6, libresolv.so.2, libdl.so.2, libpthread.so.0, libnss_*.so.2
├── x64/            closure glibc x86_64 (39 file, ~19.8 MB; gồm ld-linux-x86-64.so.2,
│                   libc.so.6, libcurl.so.4, libstdc++/libgcc_s, libcrypto/libssl...)
├── bds/            Bedrock Dedicated Server 1.26.70.3 giải nén (~332 MB)
│   ├── bedrock_server          (266.257.312 B, SHA-256 99974bcd...ed46d7)
│   ├── server.properties       (daemon tự đồng bộ từ data/server.properties trước mỗi lần start)
│   ├── worlds/                 (world thật đã nâng cấp format 1.26.70, vd. "Bedrock level")
│   ├── resource_packs/, behavior_packs/, definitions/, config/ ...
│   └── ...
├── bds_1.21.130.4/ bản BDS cũ giữ lại để backup (~289 MB, không chạy)
├── run_box.sh, start_bds.sh    (chạy thủ công / tham chiếu)
└── evidence/                   (log + kiểm chứng + UI dump)
```

### Nguồn gốc đã dùng

| Thành phần | Nguồn / kích thước | SHA-256 |
|---|---|---|
| **BDS 1.26.70.3 Linux** (đang dùng) | `https://www.minecraft.net/bedrockdedicatedserver/bin-linux/bedrock-server-1.26.70.3.zip` — 101.997.733 B (cần `-A "Mozilla/5.0"`; URL dạng `26.70`/`26.70.3` đều 404, phải dùng `1.26.70.3`) | `495b0440c31fe2eb721fe9a3c57144456dda202e70c464fac96dc501670560fb` |
| `bedrock_server` 1.26.70.3 | giải nén từ zip trên — 266.257.312 B | `99974bcda94f033a3b715e159a2b6b55da684a9fbe2eb9dfec1d4506f5ed46d7` |
| BDS 1.21.130.4 Linux (bản cũ, backup) | `https://www.minecraft.net/bedrockdedicatedserver/bin-linux/bedrock-server-1.21.130.4.zip` — 75.241.415 B | `96f707749e0c98d7c861c5ef740f8deaa3de5db65e166db41ba221cf76b4fd01` |
| box64 Android arm64 | `ryanfortner/box64-debs`: `box64-android_0.4.5+20261230.da7b268-1_arm64.deb` — 10.446.614 B (box64 `v0.4.5 da7b26856`, Dynarec build 2026-12-30) | `b0768dd871719577657471666cd8d0b79a767b0054337e569b7d0d026da8475b` |
| glibc/loader aarch64 | `ubuntu-base-22.04.5-base-arm64.tar.gz` (27.671.306 B) + box64 deb | — |
| glibc/loader x86_64 + libs | `ubuntu-base-22.04.5-base-amd64.tar.gz` (29.832.285 B) + 9 gói jammy `amd64`: `libcurl4`, `libnghttp2-14`, `libbrotli1`, `libpsl5`, `libldap-2.5-0`, `libsasl2-2`, `librtmp1`, `libssh-4`, `libc-ares2` | — |

`bedrock_server` 1.26.70.3 vẫn chỉ cần các thư viện cũ trong `x64/`:
`libdl.so.2`, `libm.so.6`, `libgcc_s.so.1`, `libpthread.so.0`, `libc.so.6`,
`ld-linux-x86-64.so.2`, `librt.so.1` (không thiếu lib nào; yêu cầu GLIBC tối đa 2.26,
`x64/libc.so.6` là glibc 2.35). File zip và bản giải nén staging nằm ở
`C:\Users\Dinhmc\AppData\Local\Temp\opencode\bdsbox\` trên host (không commit).

### Vì sao dùng explicit loader?

Máy RMX3235 là Android 11 userspace 32-bit: **không có `/system/bin/linker64`**, nên
binary Android arm64 thường không chạy trực tiếp được. Tuy nhiên kernel vẫn là arm64:
- `ld-linux-aarch64.so.1` (glibc) được `execve` trực tiếp (bản thân nó là interpreter,
  không cần `/system/bin/linker64`), nạp `box64` + libc aarch64;
- box64 nạp `bedrock_server` x86_64 và các thư viện trong `BOX64_LD_LIBRARY_PATH=x64`.
- Vì vậy `bds_rootd` (và app) vẫn là **32-bit `armeabi-v7a`**, còn BDS + box64 là tiến
  trình arm64 do daemon 32-bit fork/exec.

Lệnh tương đương trong `run_box.sh`:

```sh
cd .../bdsbox/bds
BOX64_LD_LIBRARY_PATH=.../bdsbox/x64 BOX64_LOG=0 BOX64_NOBANNER=1 \
  .../bdsbox/arm64/ld-linux-aarch64.so.1 --library-path .../bdsbox/arm64 \
  .../bdsbox/arm64/box64 ./bedrock_server
```

Các dòng log kiểu `[BOX64] Error initializing native lib...` là **vô hại**: box64 không
tìm thấy bản native aarch64 của lib đó nên fallback sang emulate lib x86_64 trong `x64/`.

## 2. Tích hợp vào daemon + app (`bds_rootd` 1.2.0)

- Mode `box64` (`START box64`, `RESTART box64`, hoặc `--mode box64`). Hai mode cũ
  `headless` / `jni` giữ nguyên, không bị thay đổi.
- `START box64`:
  1. Kiểm tra đủ `bdsbox/arm64/{ld-linux-aarch64.so.1,box64}`, `x64/libc.so.6`,
     `bds/{bedrock_server,server.properties}`.
  2. **Đồng bộ cấu hình**: copy `<base>/data/server.properties` (file app Settings sửa)
     sang `bdsbox/bds/server.properties` trước mỗi lần start. Nhờ vậy đổi tên/port/rule
     trong Settings chỉ cần Restart server.
  3. Fork/exec như mục 1, `cwd=bdsbox/bds`, `stdin` là pipe do daemon giữ, `stdout/stderr`
     ghi append vào `<base>/data/logs/loader.log` (log app đọc qua `LOGTAIL`).
  4. `STATUS` báo `loader_running`, `loader_pid`, `loader_mode="box64"`, RSS, CPU ticks,
     threads... của tiến trình box64/BDS.
- `CONSOLE <lệnh>` (mode box64, **mới ở 1.2.0**): ghi lệnh vào stdin BDS, sau đó **gom
  toàn bộ** các byte mới ghi vào `loader.log` cho tới khi log im liên tục **500 ms**
  (tối đa **8 s**, tối đa **256 KiB**), lọc ANSI escape (`\x1b[...]`) rồi trả về trong
  `output`. Output nhiều dòng/nhiều chunk (vd. `help 2` → 10 dòng, `help 4`) không bị cắt;
  bản 1.1.0 chỉ đọc 1 chunk đầu tiên nên có thể mất phần sau. Lệnh không in gì sẽ báo
  không có output mới.
- `LOGTAIL <n>` (**mới ở 1.2.0**): chỉ đọc tối đa **4 MiB cuối** `loader.log` (log tăng vô
  hạn theo thời gian, app poll ~1,5 s/lần cho Live log) rồi tách tối đa `n` dòng cuối
  (giới hạn 5000 dòng).
- `STOP` (và SIGTERM daemon): gửi `stop\n` vào stdin BDS, chờ tối đa **30 s** để BDS lưu
  world và thoát; chỉ SIGTERM/SIGKILL nếu quá hạn. Thực đo với BDS 26.70: `Server stop
  requested` → thoát sau **~11–12 s**, `exit_code=0`, log `Quit correctly` (cửa sổ 12 s
  cũ bị sát nút nên đôi khi SIGTERM → exit 143; nâng lên 30 s cho exit 0 ổn định).
- `root_daemon.sh stop` chờ tới 45 s để daemon kịp tắt BDS êm.
- App Android (APK 17.765.021 B, SHA-256 `aa074e47...d58e4e`):
  - Dashboard mặc định chọn `box64_bds (official BDS thật)`, tự cập nhật mode theo loader
    đang chạy;
  - Settings hiển thị/sửa `data/server.properties` (có backup vào `data/backups/` trước khi ghi);
  - **Console** có 2 tab: **Live log** (mặc định) đọc `LOGTAIL 2000` mỗi **1,5 s**, hiển thị
    đủ từng dòng monospace (kể cả banner/help nhiều dòng), tô màu theo level, auto-scroll
    (tắt được), nút Refresh log, trạng thái daemon/loader; tab **Lệnh** giữ transcript lệnh
    + output + history + quick chips (`list`, `status`, `help`, ...). `BdsRootClient.console()`
    chờ tối đa 12 s, `stop()` 45 s, `restart()` 60 s;
  - log parser nhận cả định dạng `[YYYY-MM-DD HH:MM:SS:mmm LEVEL]` của BDS.

### Cổng mạng trên máy test (sau khi tắt dragonfly)

- **Dragonfly đã tắt hẳn** (2026-12-31 20:28):
  - dừng supervisor pid 16464 + tiến trình `dragonfly` pid 16465 (TERM → KILL),
    xoá `supervisor.pid`;
  - đổi tên boot hook `/data/adb/service.d/dragonfly.sh` → `dragonfly.sh.disabled`
    (không tự chạy lại sau reboot; các script khác trong `service.d` giữ nguyên);
  - **không xoá** `/data/adb/dragonfly/` (binary, config, keys, players, log vẫn còn để
    khôi phục nếu muốn: đổi tên `.disabled` lại và chạy `start.sh`).
- Cổng chuẩn **19132** (cấu hình `server-port=19132` trong `data/server.properties`).
  BDS 1.26.70 dùng **NetherNet**:
  - **TCP 19132** dual-stack (`[::]:19132`, thấy trong `/proc/net/tcp6` tại `:4ABC`,
    socket của tiến trình `ld-linux-aarch64.so.1`/`bedrock_server`);
  - **UDP 7551** (`:1D7F`) cho LAN discovery (`enable-lan-visibility=true`);
  - Khi chưa có client: chỉ có TCP 19132 + UDP 7551. Sau khi client NetherNet kết nối
    thành công, BDS còn bind thêm **UDP 19132** trên các địa chỉ local (LAN IPv4,
    Tailscale IPv4/IPv6 — thấy trong `/proc/net/udp{,6}`, cùng pid BDS), phục vụ
    ICE/WebRTC của NetherNet;
  - BDS 26.70 **không còn** option `server-portv6`; sample đã bỏ `server-portv6`.
    `online-mode=false` trong sample (LAN/offline). `online-mode=true` đã thử: BDS báo
    `Could not connect to Minecraft services` rồi tự dừng (xem phần giới hạn).
- Kết nối LAN: `192.168.1.234:19132` (IP có thể đổi theo DHCP). Kiểm tra nhanh bằng
  `python check_nethernet.py 192.168.1.234 19132` (TCP connect OK ~14–38 ms).
  **`ping_bds.py` (RakNet UDP unconnected ping) không còn dùng được với BDS 1.26.50+**,
  chỉ dùng cho BDS cũ (đã để lại trong repo làm tham chiếu/lịch sử).

## 3. Cài đặt / tái tạo trên device

1. Chuẩn bị `bdsbox/` trên host: giải nén `bedrock-server-1.26.70.3.zip` vào
   `bdsbox/bds/` (hoặc thay `bds/` cũ, giữ lại `bds_1.21.130.4/` làm backup), gom box64 +
   glibc như mục 1. Có thể tận dụng `worlds/` cũ: BDS 26.70 tự nâng cấp LevelDB khi mở
   world lần đầu (đã kiểm chứng với `Bedrock level` 35 KB từ 1.21.130.4).
2. Push vào device (zip staging → giải nén trên device để đỡ push từng file):
   ```sh
   adb push bds26_staging /data/local/tmp/bds26_stage
   # trên device (root): backup bds cũ, copy bds26_stage -> bdsbox/bds, giữ worlds + server.properties
   ```
   Script đã dùng: `deploy_bds26.sh`, `deploy_rootd_v120.sh` (trong
   `C:\Users\Dinhmc\AppData\Local\Temp\opencode\bdsbox\`).
3. Tắt dragonfly (một lần, cần root):
   ```sh
   sh /data/local/tmp/bds_test_bin/stop_dragonfly.sh
   # dừng supervisor + dragonfly, mv /data/adb/service.d/dragonfly.sh -> dragonfly.sh.disabled
   ```
4. Build daemon 32-bit (đúng ABI với userspace máy):
   ```sh
   cd native_bds
   ANDROID_API=30 BDS_ABI=armeabi-v7a ANDROID_NDK_HOME=/path/to/ndk/r27c ./build_loader.sh
   ```
   → `dist/armeabi-v7a/bds_rootd` (546.160 B, SHA-256 `652b85c5...0d713`) +
   `root_daemon.sh`; push đè lên `/data/local/tmp/native_bds/` (backup bản 1.1.0 ở
   `/data/local/tmp/native_bds_backup_20261231/bds_rootd.1.1.0`). Bản arm64 `dist/bds_rootd`
   (881.904 B, SHA-256 `19d281ca...71bd5`) build cùng nguồn.
5. Copy `server.properties.sample` vào `/data/local/tmp/native_bds/data/server.properties`
   (hoặc sửa trong app Settings), rồi khởi động daemon:
   ```sh
   sh /data/local/tmp/native_bds/root_daemon.sh stop
   sh /data/local/tmp/native_bds/root_daemon.sh start \
     --base /data/local/tmp/native_bds \
     --socket /data/data/com.bedrock.localbds/files/rootd.sock \
     --token-file /data/data/com.bedrock.localbds/files/rootd.token \
     --uid 10193 --gid 10193 --mode box64
   ```
   (Hoặc bấm **Start root daemon** trong app; app tự truyền đúng socket/token/uid.)

## 4. Kiểm chứng (2026-12-31)

Bằng chứng chi tiết ở `evidence/`:

### 4a. BDS 1.26.70.3 + box64 + bds_rootd 1.2.0 (đợt 2)

| Kiểm chứng | Kết quả |
|---|---|
| Nguồn BDS 26.70 | Wiki xác nhận Bedrock 26.70 "Deep Freeze" (12/2026) dùng server version **1.26.70.3**, protocol **2259**; tải `bedrock-server-1.26.70.3.zip` (101.997.733 B) từ URL chính thức, `bedrock_server` 266.257.312 B chạy được dưới box64 hiện có (không thiếu lib) |
| Tắt dragonfly | `sh stop_dragonfly.sh`: `(no dragonfly process)`, `/data/adb/service.d/dragonfly.sh.disabled`, port 19132/19133 free; dữ liệu `/data/adb/dragonfly/` còn nguyên (`final_device_state_2670.txt`) |
| Boot BDS 26.70 (lần 1, dưới daemon 1.1.0) | spawn 20:30:19 → `Server started.` **20:36:10** (5 phút 51 s); log `Version: 1.26.70.3`, `Build ID: 53798479`, `Branch: r/26_u7`, `Accepting clients on [::]:19132`; world 1.21.130.4 được nâng cấp tự động |
| Boot BDS 26.70 (lần 2, daemon 1.2.0, pid 32305) | spawn 20:40:09 → `Pack Stack - None` 20:40:37 → `Server started.` **20:47:20** (7 phút 11 s); RSS ~2,0–2,3 GB, ~28 thread; MemAvailable ~0,86–0,94 GB (có zram/swap) |
| Listener NetherNet | `/proc/net/tcp6: :4ABC LISTEN` (`[::]:19132`, dual-stack) + `/proc/net/udp6: :1D7F` (LAN 7551), đúng socket của pid BDS (`final_device_state_2670.txt`) |
| TCP reachability | `check_nethernet.py 192.168.1.234 19132` → `OK: TCP connect ... in 14.4–37.7 ms`, không có byte server trước client offer (đúng NetherNet/WebRTC) (`nethernet_tcp_19132.txt`); ping ICMP OK |
| **Client Bedrock thật join** (online-mode=false) | 21:11:39 `Player connected: ItsDinhmcReal, xuid:` → 21:12:06 `Player Spawned: ItsDinhmcReal`; `CONSOLE list` → `There are 1/10 players online:\nItsDinhmcReal` (`console_2670_list_onlineoff.txt`); app Live log hiển thị đủ các dòng này (`app_ui_console_live_2670_final.xml`); sau khi join `/proc/net/udp{,6}` có thêm UDP 19132 trên LAN/Tailscale (`final_device_state_2670_onlineoff.txt`) |
| online-mode=true (thất bại) | 21:02:47 `Signed in to signaling service successfully` → 21:03:16 `Waiting for Minecraft services...` → 21:04:23 `ERROR Could not connect to Minecraft services. This is required to accept connections in online mode.` → `Server stop requested.` / `Quit correctly`, exit code 3; đã chuyển lại `online-mode=false` (giữ `server-name=Dinhmc's Server`, `view-distance=16`) |
| Boot cuối (online-mode=false, pid 17847) | spawn 21:05:21 → `Server started.` 21:10:51 (5 phút 30 s); RSS ~2.25–2.40 GB, 26 thread; TCP 19132 LISTEN; `check_nethernet.py` OK 18.2–33.1 ms (`final_device_state_2670_onlineoff.txt`, `status_2670_onlineoff_daemon_1.2.0.txt`) |
| Console full output | Daemon 1.2.0: `CONSOLE list` → `[13:47:40:903 INFO] There are 0/10 players online:` (`console_2670_list.txt`); `CONSOLE help 2` trả đủ 10 dòng `... Showing help page 2 of 4 ...` → `Tip...` (`console_2670_help2.txt`); `CONSOLE help 4` đủ 6 dòng |
| App Console Live log | Dump UI: "Live log (306)" / "Loader RUNNING • mode box64" / "cập nhật 20:52:33", hiển thị đủ các dòng BDS kể cả output `list`, `help 1`, `help 4` nhiều dòng (`app_ui_console_live_2670.xml`, `app_ui_console_list_2670.xml`, `app_ui_console_cmd_2670.xml`) |
| App UI Dashboard | `daemon OK`, `loader RUNNING`, `daemon pid: 32259`, `PID 32305`, `RAM 2109,1 MB`, `CPU 6,6%`, mô tả mode mới 1.26.70.3/NetherNet (`app_ui_dashboard_2670.xml`) |
| STOP BDS 26.70 | Lần đầu (cửa sổ 12 s): `Server stop requested` 13:37:59.425 → daemon SIGTERM 20:38:11 (exit 143; log vẫn `Quit correctly`). Bản 1.2.0 (cửa sổ 30 s): `Server stop requested` 13:53:19.154 → exit **code=0** lúc 20:53:30.373 (~11,2 s) |
| APK | 17.765.021 B, SHA-256 `aa074e473feab53fb46ff80707d0393159cfa2590adc14251cc5c7ef1dd58e4e`, cài đặt OK; chuỗi hướng dẫn hiển thị "làm mới 1.5 giây" |
| Stubs | `python analysis/verify_stubs.py` → `TOTAL strong=0 weak=0` (không đổi stubs trong đợt này) |

### 4b. BDS 1.21.130.4 + box64 + bds_rootd 1.1.0 (đợt 1, lịch sử)

| Kiểm chứng | Kết quả |
|---|---|
| Chạy thủ công BDS 1.21.130.4 | `Starting Server` → `Server started.` lúc 12:50:13; log `bds_run_19140.log` |
| Ping RakNet từ Windows | `PONG ... len=139 id=0x1c`, MOTD `MCPE;Bedrock Android Box64;898;1.21.130;0;10;...;Bedrock level;Survival;1;19140;19141;0;` (`ping_19140.txt`) |
| Daemon 1.1.0 (pid 9413 → 14655) | spawn 20:13:28 → `Server started.` 20:14:48 (~80 s); RSS ~1.30–1.33 GB, 20 threads; ping UDP 19140 OK (`ping_19140_final.txt`) |
| Đồng bộ `server.properties` | SHA-256 của `data/server.properties` và `bdsbox/bds/server.properties` giống nhau thời điểm đó (`e2e4ef7a...`) |
| Console 1.1.0 | `CONSOLE list` → `There are 0/10 players online:`; app chip `list` hiển thị output (`app_ui_console_list.xml`) |
| App UI | Dashboard `daemon OK` / `loader RUNNING` / mode `box64_bds` / PID 14710 / RAM ~1,2 GB (`app_ui_dashboard.xml`); Settings đọc `Bedrock Android Box64`, `view-distance=4` (`app_ui_settings.xml`) |
| Stop êm | Test base: `STOP` 7,0 s, `exit_code=0`; log `Server stop requested` / `Stopping server...` / `Quit correctly` |
| Runtime 32-bit & mode cũ | `bds_rootd` 545.232 B (ARM32) chạy tốt trên userspace 32-bit; loader/headless/jni giữ nguyên; `verify_stubs.py`: `TOTAL strong=0 weak=0` |
| Cổng 19140/19141 | Khi đó dragonfly (pid 16465) giữ UDP 19132 mọi interface (`udp_19132_holder.txt`) nên BDS tạm dùng 19140/19141; **đã bỏ từ đợt 2** sau khi tắt dragonfly |

### Chưa làm / giới hạn

- **Đã test client Minecraft Bedrock 26.70 thật join** với `online-mode=false`: player
  `ItsDinhmcReal` kết nối lúc 21:11:39, spawn lúc 21:12:06, `list` báo 1/10. Chưa test
  nhiều client, chưa test đăng nhập với `online-mode=true` thành công (xem dưới).
- `online-mode=true`: đã thử trên RMX3235 (21:04 2026-12-31): BDS 26.70 đăng nhập được
  signaling service (`Signed in to signaling service successfully` 21:02:47) nhưng sau
  `Waiting for Minecraft services...` báo `ERROR Could not connect to Minecraft services.
  This is required to accept connections in online mode.`, `Server stop requested.`,
  `Quit correctly`, exit code 3 — **server tự dừng, không nhận client**. Vì vậy cấu hình
  đang chạy để `online-mode=false`; muốn bật online mode cần mạng/DNS trên máy truy cập
  được dịch vụ Minecraft (chưa xác định endpoint bị chặn). Sample repo để `online-mode=false`.
- Khởi động BDS 26.70 chậm **~6–7 phút** dưới box64 (1.21.130.4 chỉ ~80–110 s); RSS
  **~2,0–2,3 GB** trên máy 4 GB RAM (MemAvailable ~0,86–0,94 GB nhờ zram ~0,5 GB đã nén).
  Nên đóng app nặng khác. Có thể cân nhắc `view-distance=4` để giảm RAM.
- `server.properties.sample` đã bỏ các key BDS 26.70 không còn đọc (`server-portv6`,
  `emit-server-telemetry`, ...); BDS tự bỏ qua key lạ. App Settings vẫn hiển thị được
  file do BDS ghi/đọc.
- Lệnh console `save` trần bị BDS báo syntax error (dùng cơ chế save của BDS 26.x khác —
  chưa thử `save hold/query/resume` bản 26.70); `version` không phải lệnh console.
- App quản lý world/pack (tab Worlds & Packs) vẫn trỏ vào `<base>/worlds` và `<base>/packs`;
  BDS box64 dùng world/pack thật trong `bdsbox/bds/worlds` và `bdsbox/bds/{resource,behavior}_packs`.
  Muốn dùng world có sẵn của BDS, thao tác trực tiếp trong `bdsbox/bds/` hoặc copy vào đó.
- Nhánh `libminecraftpe.so` arm64 (JNI/GameActivity) vẫn ở mức thí nghiệm, không phải
  đường chạy server chính; xem `analysis/bootstrap_graph.md` và `docs/NATIVE_APP_LIMITATIONS.md`.

## 5. Công cụ test nhanh

- `check_nethernet.py HOST [PORT]`: kiểm tra TCP connect tới NetherNet listener (19132)
  — dùng cho BDS 26.50+.
- `ping_bds.py HOST PORT`: gửi RakNet Unconnected Ping (chỉ dùng cho BDS ≤ 26.4x /
  transport RakNet; BDS 26.70 NetherNet không trả lời UDP ping).
- `check_ports.sh`: đọc `/proc/net/udp{,6}` và `/proc/<pid>/fd` để tìm tiến trình giữ
  cổng 19132/19133/19140/19141 (cần root) — script lịch sử từ đợt điều tra dragonfly.
- `bds_ctl_tool.c`: client Unix socket nhỏ (`bds_ctl_tool <socket> <token|-> <lệnh...>`);
  compile static bằng NDK:
  ```sh
  armv7a-linux-androideabi30-clang -static -O2 -o bds_ctl_tool32 bds_ctl_tool.c
  ```
- `start_bds.sh` / `run_box.sh`: chạy BDS thủ công không qua daemon.
