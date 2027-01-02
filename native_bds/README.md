# native_bds — headless loader cho `libminecraftpe.so` (Android arm64-v8a + armeabi-v7a)

Bộ công cụ native C++ để nạp `libminecraftpe.so` (bản APK Play Store, arm64-v8a,
stripped) trên thiết bị Android đã root, thay các thư viện đồ họa/âm thanh bằng
stub headless, giả lập lớp `AppPlatform` tối thiểu (đường dẫn, `server.properties`,
affinity/nice) và cung cấp console tương tác.

Cùng mã nguồn build được cho **armeabi-v7a** (`BDS_ABI=armeabi-v7a ./build_loader.sh`
→ `dist/armeabi-v7a/`) để chạy controller/rootd/loader trên thiết bị chỉ có
userspace 32-bit (vd RMX3235, Android 11). Bản 32-bit chưa `dlopen` được game vì
repo không có `libminecraftpe.so` 32-bit, và offset tích hợp sẵn là của arm64-v8a.

> **Trạng thái thực tế:** `libminecraftpe.so` là mobile client build (không phải
> Bedrock Dedicated Server chính thức), lõi game bị strip + PairIP, RTTI tắt.
> Loader **probe** đã được cross-compile và kiểm chứng tĩnh (closure import = 0
> symbol thiếu), nhưng nhánh này **chưa chạy được server thật**:
> `ServerInstance::initializeServer` cần object graph `ServerInstance` (0x3a0 byte)
> + `StartupArguments` (>0x400 byte) do luồng GameActivity/UI dựng. Chế độ
> `--run` chỉ là khung thử nghiệm theo offset.
>
> **Đường chạy server thật (từ 2026-12-31, cập nhật 2027-01-01 đợt 8 — Off-hand Parity, experiment trong StartGame, mob-spawning/farm sắt, live settings):**
> `bds_rootd` **1.4.1** có mode **`helix`** (mặc định, autostart) chạy **Helix 1.26.70
> native ARM64** — server Go viết lại từ BDS decompile, game 26.70 "Deep Freeze" /
> protocol 2259, NetherNet TCP 19132 + LAN UDP 7551. Không còn box64/BDS x86_64:
> binary `helix` tĩnh hiện tại 58.523.808 B (mod **9 patch**: 0001 tự lưu identity key,
> 0002 hook console `__bds_export` gọi `ExportBDS` khi server đang chạy + `debug.FreeOSMemory()`,
> 0003 plugin Go `plugin/localmods` biên dịch cứng: `VeinMiner` 1.1.0 + `ZenRegeneration`
> 2.0.7, 0004 gửi resource pack cho client, 0005 LAN discovery mới `server/network/lan`
> (ReliablePacket + AcknowledgementPacket cho client 1.26.70+), 0006 tăng tỉ lệ sapling
> dark oak 0.05 → 0.10, 0007 `AllowAnonymous = !OnlineMode` để join LAN offline, 0008 đọc
> `world_{resource,behavior}_packs.json` từ `<world>-bds`, 0009 bật experiment **Off-hand
> Parity** + **Nether Spawning Balance** trong StartGame + offhand dùng được nhiều hành
> động + `mob-spawning` mặc định **true** (`config.go`) + `/changesetting mob-spawning
> true|false` realtime, sha256 `21939eda...49b07d`, deploy + `RESTART helix` 12:13 +07,
> log `Experiments enabled="[nether_spawning_balance offhand_parity]"` + `Server started`
> 05:14:02.835Z; các bản trước ở `backups/helix_patch0001_0008_lanjoin.bak` `decdd6f7...`,
> `helix_patch0001_0007_lanjoin.bak` `8476a849...`, `helix_patch0001_0006_lan_sapling.bak`
> `acdff257...`, `helix_patch0001_0004_rp.bak` `8990c52d...`, `helix_patch0001_0002_0003_localmod.bak`
> `08423f15...`, `helix_patch0001_0002_export.bak` `bd6d95c0...`), cwd
> `<base>/helix`, config `<base>/data/server.properties`, world BDS 26.70 cũ tự convert
> sang `.hx` (giữ bản gốc `SinhTon-bds/` + `backups/`), world mới mặc định vanilla. Đã kiểm chứng
> boot ~8–9 s, RSS ~0,28–0,41 GB, client thật `ItsDinhmcReal` join + chơi được, `CONSOLE
> list/help`, STOP/START qua stdin. **1.4.0** thêm `EXPORTBDS <world>\t<dest.mcworld>` +
> nút **Export .mcworld** trong app (live nếu world active đang chạy — không dừng server;
> offline nếu world khác/server dừng; ZIP store-only có `level.dat` ở gốc; đã test live
> 12,7 s / 11,7 s, file 60,4 MB, `testzip() = None`). **1.4.1** thêm `split_pair` (TAB-first,
> fallback whitespace) cho `WRITE/RENAME/COPY/COPYIN/EXPORT` để đường dẫn có khoảng trắng /
> `§` (world `Bedrock level`, tên pack, tên file addon) chạy đúng; `root_daemon.sh` tạo
> symlink `<base>/helix/behavior_packs -> <base>/packs/behavior_packs` và
> `<base>/helix/resource_packs -> <base>/packs/resource_packs` (bản 11.173 B sha256
> `0a5c0f7d...317de381`); app import được `.mcaddon` dạng thư mục (VeinMiner) và tên pack
> có `§` (ZenXveda), bật pack ghi đúng `world_{behavior,resource}_packs.json`; Helix đã nạp
> 2 BP + 2 RP khi restart. 2 pack gốc dùng Script API `@minecraft/server` mà Helix chưa có
> script engine, nên **hiệu ứng thật (vein miner + tree capitator + leaf cleanup, regen
> theo saturation/hunger + actionbar HUD) đến từ plugin Go `plugin/localmods` biên dịch vào
> binary Helix** (patch 0003, không phải Script API). **Đợt 7 đã kiểm chứng thật**: client
> 1.26.71 thấy server ở tab Worlds và join qua LAN (03:18:55–03:19:06Z trên bản 0007: nhận
> `packs=2`, `Player connected`, `Player spawned`); resource pack ZenXveda + VeinMiner được
> gửi cho client (patch 0004, join thật 02:42:10Z/02:53:45Z; bản 0008 đọc pack list từ
> `SinhTon-bds` sau khi xoá file copy tay); **chưa xác nhận UI/hiệu ứng RP trong game và chưa
> test rơi sapling dark oak thực tế; chưa có client thật join lại trên bản 0008 sau 03:41Z**.
> **Đợt 8 (12:13–12:30 +07)**: sửa nguyên nhân farm sắt đứng sau khi mang world từ local lên
> — `server.properties` thiếu key `mob-spawning` → Helix cũ mặc định false
> (`NoMobSpawning` → `naturalSpawning()` false) và world `SinhTon` để `difficulty=peaceful`
> (trong `level.dat`; Helix không đọc key `difficulty` của server.properties) → đã đặt
> `mob-spawning=true`, đổi `difficulty=easy` realtime, giữ `tick-distance=4`; bật
> Off-hand Parity (world `level.dat` đã có `offhand_parity:1`); app thêm tab **Settings →
> Live (world)** (difficulty, mob-spawning, allow-cheats, simdistance, gamerule, time/weather,
> lệnh console bất kỳ — gửi realtime tới Helix đang chạy và lưu key vào server.properties);
> APK build 12:30 +07 (17.765.021 B, sha256 `c50117fc...04db84a`) **đã cài** lúc 13:03:45 +07
> và test UI thật OK (refresh, difficulty, gamerule, mob-spawning + lưu server.properties,
> lệnh tự nhập). Máy tự online lại lúc 13:02 +07 (user không đụng gì, không reboot, helix
> pid 28225 vẫn chạy): console xác nhận `gamerule doMobSpawning=true`, `simdistance` 4,
> `level.dat` `Difficulty=1` (easy) + đủ experiment; `RESTART helix` 13:10 giữ nguyên
> `mob-spawning=true`/`doMobSpawning=true`/`simdistance` 4. **Còn thiếu**: client thật join
> thử offhand (F, đặt block/ăn/rìu/khiên) và quan sát mob/golem spawn gần farm (lúc kiểm
> 0 player online).
> Chi tiết, build, patch, giới hạn và bằng chứng: **`native_bds/experiments/helix_native/README.md`**.
> Đường box64 cũ đã ngừng dùng, tài liệu lịch sử ở `native_bds/experiments/bds_box64/README.md`.

## 1. Cấu trúc

```
native_bds/
├─ loader/
│  ├─ bds_android_loader.cpp     loader + probe + --run + console + IPC serve + pairip audit
│  ├─ app_platform_headless.*    AppPlatform headless (paths, worlds/packs dirs, snapshot JSON)
│  ├─ control_server.*           IPC Unix socket + FIFO: PING/STATUS/CMD/STOP
│  ├─ pairip_check.*             audit libpairipcore.so TRƯỚC dlopen (presence/sha256/exports/JNIEnv)
│  ├─ jni_host.*                 harness jni_gameactivity_host (JNIEnv/JavaVM/ANativeWindow giả)
│  ├─ server_properties.*        đọc/ghi server.properties (mặc định Bedrock)
│  ├─ recon_offsets.*            bảng offset recon + parser bds_offsets.json
│  ├─ signal_guard.*             crash guard (SIGSEGV/SIGILL/SIGBUS/SIGABRT + alt stack)
│  ├─ trampoline.S               trampoline AAPCS64: sret_x8, void_this_args, void_this, generic
│  └─ bds_log.h                  log ra stdout + logcat (tag BDSLoader)
├─ rootd/
│  └─ bds_rootd.cpp              privileged daemon: AUTH token, START/STOP/KILL/RESTART,
│                                CONSOLE, LOGTAIL, STAT/READ/WRITE/MKDIR/DELETE/RENAME/
│                                COPY/LIST, COPYIN/EXPORT, proc metrics (RSS/CPU/threads/temp);
│                                v1.1.0: mode box64 (đã xoá ở 1.3.0);
│                                v1.2.0: CONSOLE gom toàn bộ output (im 500 ms / 8 s / 256 KiB,
│                                lọc ANSI), STOP chờ 30 s, LOGTAIL đọc tối đa 4 MiB cuối log;
│                                v1.3.0: mode helix (mặc định/autostart) — exec <base>/helix/helix
│                                -config <base>/data/server.properties, stdin pipe CONSOLE/STOP
│                                (chờ 15 s), RESTART; xoá hẳn mode box64
│                                v1.4.0: EXPORTBDS <world>\t<dest.mcworld> — live qua hook
│                                __bds_export (Helix patch 0002) hoặc offline `helix -export-bds`,
│                                ZIP store-only, staging <base>/exports/
│                                v1.4.1: split_pair TAB-first (fallback whitespace) cho WRITE/
│                                RENAME/COPY/COPYIN/EXPORT — đường dẫn có khoảng trắng/§
├─ experiments/
│  ├─ helix_native/              Helix 1.26.70 native ARM64 (đang dùng): README, patches/
│  │                             (10 patch; chi tiết trong experiments/helix_native/README.md), sample, evidence/
│  └─ bds_box64/                 (lịch sử/backup) BDS 1.26.70.3 + box64: README, run_box.sh,
│                                start_bds.sh, check_nethernet.py, ping_bds.py, check_ports.sh,
│                                bds_ctl_tool.c, server.properties.sample, evidence/
├─ common/
│  └─ sha256.h                   SHA-256 header-only (dùng chung pairip_check + JNI app)
├─ pairip/
│  ├─ pairip_profile.json        fingerprint PairIP + chính sách warn|strict|off
│  ├─ pairip_probe.sh            chạy loader với --pairip-policy strict --serve để audit
│  └─ README.md                  hướng dẫn kiểm chứng PairIP trên máy root
├─ stubs/                        sinh tự động bởi analysis/gen_stubs.py (không sửa tay)
│  ├─ egl_stub.c                 16 import EGL (+3 export phụ) → libEGL.so
│  ├─ gles_stub.c                82 import GLESv2 (+ helper __bds_stub_lookup) → libGLESv2.so
│  ├─ fmod_stub.c                62 import FMOD → libfmod.so
│  └─ tls_stub.c                 9 weak _ZTH* TLS-init shim → libbdsshims.so
├─ config/server.properties      cấu hình mẫu
├─ bds_offsets.json              bảng offset entry/symbol recon
├─ build_loader.sh               build trực tiếp bằng NDK clang (không cần CMake)
├─ CMakeLists.txt                build thay thế qua NDK toolchain
├─ run_native_bds.sh             chạy trên thiết bị (root): CPU hiệu năng + nice -15 + console
├─ deploy_and_run.sh             helper host: adb push + chạy
├─ VERIFY.txt                    kết quả kiểm chứng closure import/stub
└─ dist/                         output build: bds_android_loader + stubs/ + config/ + offsets
```

## 2. Build (host)

Yêu cầu: Android NDK r26+ (đã test với **r27c**, clang 18.0.3). Không cần CMake.

```bash
cd native_bds
ANDROID_NDK_HOME=/path/to/android-ndk-r27c ./build_loader.sh
# hoặc: ./build_loader.sh /path/to/android-ndk-r27c
# đổi API: ANDROID_API=27 ./build_loader.sh (mặc định 34)

# Bản 32-bit (armeabi-v7a) cho thiết bị chỉ có userspace 32-bit (vd RMX3235 Android 11):
BDS_ABI=armeabi-v7a ANDROID_NDK_HOME=/path/to/android-ndk-r27c ./build_loader.sh
# -> dist/armeabi-v7a/ (không ghi đè dist/ arm64)

# dist/ arm64 trong repo hiện được build lại với ANDROID_API=30 để khớp bionic Android 11:
ANDROID_API=30 ANDROID_NDK_HOME=/path/to/android-ndk-r27c ./build_loader.sh
```

Script dùng trực tiếp `aarch64-linux-android<API>-clang(++)` (mặc định) hoặc
`armv7a-linux-androideabi<API>-clang(++)` (`BDS_ABI=armeabi-v7a`), `llvm-strip`,
`llvm-readelf`, `llvm-nm`; loader link `-static-libstdc++` nên không phụ thuộc
`libc++_shared.so` của thiết bị. Trampoline `--run`: `loader/trampoline.S` cho
AArch64 (sret qua `x8`), `loader/trampoline_arm.cpp` cho AAPCS32 (sret là đối số
ẩn `r0`). ELF meta / PairIP audit đọc được cả ELF64 lẫn ELF32.

Output ở `dist/` (arm64-v8a) / `dist/armeabi-v7a/` (armeabi-v7a):

| File | Vai trò | SONAME | Export |
|---|---|---|---|
| `dist/bds_android_loader` | executable PIE | - | DT_NEEDED: `liblog.so libdl.so libm.so libc.so` (không link `-landroid`: trên máy 32-bit `libandroid.so` kéo theo `libgui.so` cần `eglDestroySyncKHR` mà stub `libEGL.so` không có) |
| `dist/bds_rootd` | root daemon | — | DT_NEEDED: `liblog.so libm.so libdl.so libc.so` (không cần `libc++_shared`) |
| `dist/root_daemon.sh` | script start/stop/status (copy từ `android_app/scripts/`) | — | — |
| `dist/stubs/libEGL.so` | stub EGL | `libEGL.so` | 19 |
| `dist/stubs/libGLESv2.so` | stub GLESv2 | `libGLESv2.so` | 113 |
| `dist/stubs/libfmod.so` | stub FMOD | `libfmod.so` | 62 |
| `dist/stubs/libbdsshims.so` | shim TLS | `libbdsshims.so` | 9 |

Build bằng CMake (khi có sẵn cmake + ninja):

```bash
cmake -S native_bds -B native_bds/build-cmake -G Ninja \
  -DCMAKE_TOOLCHAIN_FILE=$ANDROID_NDK_HOME/build/cmake/android.toolchain.cmake \
  -DANDROID_ABI=arm64-v8a -DANDROID_PLATFORM=android-34 -DCMAKE_BUILD_TYPE=Release
cmake --build native_bds/build-cmake -j
```

Kiểm chứng tĩnh (closure `DT_NEEDED` + symbol):

```bash
ANDROID_NDK_HOME=/path/to/ndk python analysis/verify_stubs.py
```

Kết quả hiện tại (chạy lại sau khi rebuild `dist/` API 30): **strong=0, weak=0**
— mọi import của `libminecraftpe.so`, `libpairipcore.so`, `libc++_shared.so`,
`libMallocRedirect.so`, `libPlayFabMultiplayer.so`, `libHttpClient.Android.so`,
`libmaesdk.so` đều được cung cấp bởi bundled libs + stub + system libs (script
vẫn đối chiếu sysroot NDK API 34; stub xuất không đổi giữa API 30/34). 9 weak
`_ZTH*` của `libminecraftpe.so` được `libbdsshims.so` cung cấp.

Lưu ý cho bản `armeabi-v7a`: cùng nguồn stub được biên dịch lại cho ARM32 (cùng
số export 19/113/62/9), nhưng `analysis/verify_stubs.py` mặc định kiểm tra cặp
`lib/arm64-v8a` + `dist/stubs` (bản 32-bit cần `libminecraftpe.so` 32-bit tương
ứng và sysroot `arm-linux-androideabi`). Offsets tích hợp sẵn
(`recon_offsets.cpp` / `bds_offsets.json`) là của bản arm64-v8a; trên ARM32 loader
in cảnh báo và bỏ qua cross-check offset — muốn `--run` trên 32-bit phải cung cấp
offset 32-bit qua `bds_offsets.json`.

Đã kiểm chứng runtime `armeabi-v7a` trên RMX3235 (Android 11, Magisk, SELinux
Enforcing): `bds_rootd` 32-bit listen socket trong filesDir của app, controller
app báo `daemon OK` + đọc/ghi config/world qua rootd; `bds_android_loader` 32-bit
chạy tới bước tìm `lib/libminecraftpe.so` rồi báo `target library not found`
(exit 1) vì thiếu lib game 32-bit. Loader **không link `-landroid`** để tránh
`libandroid.so` kéo `libgui.so` cần `eglDestroySyncKHR` khi re-exec với `stubs/`
trong `LD_LIBRARY_PATH`.

### 2.1 Thử nạp lib arm64-v8a trên RMX3235 userspace 32-bit (2026-12-30)

Đã thử nạp chính `lib/arm64-v8a/libminecraftpe.so` trên RMX3235 (Android 11 /
SDK 30, kernel `4.14.193 aarch64`, userspace chỉ có `armeabi-v7a`, Magisk root,
SELinux Enforcing):

- Kernel chạy ELF64 tĩnh OK (binary `test64` in `hello64`, exit 0).
- Bộ bionic 64-bit Android 11 **thật** dựng từ system image arm64 đầy đủ
  (`arm64-v8a-30_r02.zip`, 548.363.615 B): `linker64`, `libc.so`, `libdl.so`,
  `libdl_android.so`, `libm.so` lấy từ `/system/apex/com.android.runtime.apex`
  (payload ext4); `/system/lib64` lấy `libz.so`, `libc++.so` (710.816 B) và
  `liblog.so` thật (72.008 B, sha256 `3f7a8660...3572cc`; thay stub NDK, log
  loader giờ hiện trong `logcat` tag `BDSLoader`). Riêng `libandroid.so` vẫn
  giữ stub NDK r27c (no-op) vì bản thật kéo 27 `DT_NEEDED` graphics stack
  (`libgui`/`libhwui`/`libandroid_runtime`/...). `dist/` arm64 được rebuild
  `ANDROID_API=30` (bản API 34 cũ backup ngoài repo) để khớp bionic Android 11.
- Layout trên máy: `/data/local/tmp/lk11` = `linker64` Android 11 thật;
  `/data/local/tmp/native_bds64/` gồm `sys64r11/` (libc/libdl/libdl_android/libm/libz/libc++
  thật + `liblog.so` thật + stub libandroid + symlink `ld-android.so -> /data/local/tmp/lk11`),
  `stubs/`, `lib/` (11 lib arm64-v8a, gồm `libminecraftpe.so` 343.574.896 B),
  `bds_offsets.json`; `bds_android_loader_r11` là loader `dist/` được patch
  `PT_INTERP` thành `/data/local/tmp/lk11` (đường dẫn ≤ 20 ký tự vì `.interp`
  gốc dài 21 byte). Chạy với `LD_LIBRARY_PATH=<sys64r11>:<stubs>:<lib>` và
  `--no-reexec` (bắt buộc: `/proc/self/exe` sẽ trỏ về linker64 nếu re-exec).
- Trên máy: `sh /data/local/tmp/native_bds64/run_probe.sh` (thêm `--verbose`
  nếu cần).
- Kết quả **probe OK** (exit 0): `dlopen(RTLD_NOW|RTLD_LOCAL)` thành công,
  constructors `.init_array` (1883 entry của `libminecraftpe.so` + 7 entry của
  `libpairipcore.so`) chạy xong ~202–218 ms không crash; 20–21 module được nạp
  (21 khi có `libc++.so` thật); mapped span 343.671.408 B; `dlsym` 4 export
  (`JNI_OnLoad`, `GameActivity_onCreate`, `GameActivity_register`,
  `Java_..._GameActivity_initializeNativeCode`) đều `MATCH` offset; preload 4
  stub + self-test stub OK. Đã chạy lại **probe OK lần nữa (2026-12-31)** sau
  khi thay `liblog.so` + `libc++.so` thật vào `sys64r11/`: rc=0, constructors
  218.4 ms, 21 module, 4 `dlsym` `MATCH`, `logcat` tag `BDSLoader` có log; thử
  `--run`/`--jni-gameactivity` khi đó vẫn crash đúng 2 offset cũ (rc=139).
- **Sửa `jni_host.cpp` (2026-12-31):** `JavaVM.GetEnv`/`AttachCurrentThread`/
  `AttachCurrentThreadAsDaemon` giờ ghi `*penv = &g_env_slot` (`JNIEnv*` giả) và
  trả `JNI_OK` thay vì trả 0 mà không ghi env. Chạy lại trên RMX3235 (19:09):
  **PROBE OK rc=0**; **`--jni-gameactivity` rc=0**, `JNI_OnLoad returned 0x0 (0)`
  (trước đây SIGSEGV `+0x136e3e70` vì env null): helper `0x136e39a8` nhận env
  giả, `FindClass` giả trả null nên `JNI_OnLoad` log
  `"Failed to initialize JavaClassLoader"` và trả 0 sạch.
- **Flag thực nghiệm `--fake-context` (2026-12-31, chỉ dùng với `--run`):**
  điền `this+0x120` (object 0x80 B, byte0 bit0=1), `this+0x130` (object 0x100 B
  zero, có byte cờ `+0x60`/scratch `+0x58`) và `args+0x348` (wrapper
  `{[0]=mask 0, [+0x18]=mask 0}` theo giả thuyết cho `0x11a7cc98`). Kết quả
  trên RMX3235: guard `0xecca2c0..2d8` đi qua (không còn trap `0xecca468`);
  nếu chỉ có `this+0x120/+0x130` → crash `+0x11a7ccb8` (`args+0x348 == 0`);
  thêm wrapper nhưng thiếu `+0x18` → crash `+0x11a7cf80` (global experiment
  list `0x14361498` không rỗng lúc runtime); đủ wrapper → chạy tới nhánh
  `0xecca42c: x23=[0x14177540]=0` → cleanup `0xeccdfe4` → crash `+0x8e60990`
  (`lr=+0xecceb70`, destructor `0x8e60944` trên stack chưa khởi tạo). Loader
  log thêm `[0x14177540]=0 [0x14177548]=0 [0x14177550]=0` tại runtime. Chi tiết:
  `analysis/bootstrap_graph.md` 2.9.
- Thử nghiệm âm tính: `--run` (buffer zero, không fake) → SIGSEGV tại
  `libminecraftpe.so+0xecca468` (entry `0xecca1bc` + 0x2ac), fault `0x0`:
  cold trap `str w24=0xdeadc0de` qua `[0x1417c880]=0` khi `this+0x120 == 0`
  (xem `analysis/bootstrap_graph.md` 2.7); không phải lỗi loader mà thiếu
  context graph thật. Trước khi có bionic Android 11 thật, cùng loader cũng
  probe OK với `linker64`/`libc`/`libdl` Android 8 (qiling rootfs,
  constructors ~309 ms).
- Ý nghĩa: kernel + `linker64` + bionic 64-bit Android 11 chạy được lib game
  arm64 trên máy userspace 32-bit, tới mức load + constructors + `dlsym` +
  gọi `JNI_OnLoad` sạch với JNIEnv giả; `initializeServer` vượt guard đầu khi
  có fake context nhưng cần thêm `args+0x348` + global runtime
  (`0x14177540/48/50`) được khởi tạo. **Chưa phải server chạy được**:
  `libandroid` vẫn là stub no-op, không có JavaVM/Activity/ART `JNIEnv` thật,
  chưa dựng object graph/startup args thật. Runtime/controller 32-bit trong
  `/data/local/tmp/native_bds` giữ nguyên, không bị ảnh hưởng.
- Build cuối 2026-12-31: `dist/bds_android_loader` 947.408 B sha256
  `129246b9...e0bff` (bản trước khi thêm `--fake-context`: 946.000 B
  `570104be...f78bac`), `dist/bds_rootd` 870.944 B `6a6dc936...c8c544` (không
  đổi), stubs không đổi; `verify_stubs.py` vẫn `strong=0 weak=0`. Bản device
  `bds_android_loader_r11` (patch `PT_INTERP`) sha256 `06908e08...d50ff`.
- Gói tái lập thí nghiệm (patch `PT_INTERP`, `run_probe.sh`, hướng dẫn trích
  bionic + layout thiết bị): `experiments/arm64_on_32bit/README.md`.

## 3. Deploy & chạy trên thiết bị (root, arm64-v8a)

Cách nhanh (host có `adb`):

```bash
cd native_bds
./deploy_and_run.sh                 # push + probe + console
BDS_MODE=run ./deploy_and_run.sh    # push + thử --run + console
SKIP_PUSH=1 ./deploy_and_run.sh     # chạy lại không push lại
```

Layout trên thiết bị (mặc định `/data/local/tmp/native_bds`):

```
bds_android_loader  bds_offsets.json  run_native_bds.sh  server.properties.sample
stubs/  libEGL.so libGLESv2.so libfmod.so libbdsshims.so
lib/    libminecraftpe.so + toàn bộ lib/arm64-v8a/*.so từ APK
assets/ nội dung assets/assets đã giải nén
data/   server.properties, worlds/, tmp/, logs/
```

Chạy tay:

```bash
adb shell su -c 'sh /data/local/tmp/native_bds/run_native_bds.sh'
```

`run_native_bds.sh` sẽ:
1. Dò nhóm nhân hiệu năng cao nhất qua
   `/sys/devices/system/cpu/cpu*/cpufreq/cpuinfo_max_freq` (ngưỡng ≥85% xung max;
   fallback: mọi nhân online).
2. Set `LD_LIBRARY_PATH=<base>/stubs:<base>/lib`, `BDS_LD_ENV_READY=1`, tạo
   `data/tmp`, `data/logs`.
3. Chạy `taskset -c <cpus> nice -n -15 bds_android_loader --probe --console ...`
   (fallback bỏ qua nice/taskset nếu không đủ quyền; loader tự gọi
   `sched_setaffinity`/`setpriority` qua `--cpus/--nice`).

Biến môi trường: `BDS_MODE=probe|run`, `BDS_CONSOLE=1|0`,
`BDS_CPU_LIST=4,5,6,7`, `BDS_NICE=-15`, `BDS_VERBOSE=1`, `BDS_BASE`,
`BDS_LIB_DIR`, `BDS_STUB_DIR`, `BDS_DATA_DIR`, `BDS_ASSETS_DIR`, `BDS_OFFSETS_FILE`.

## 4. Loader CLI

```
bds_android_loader [--probe] [--run] [--console] [--serve] [--no-ipc]
  --lib-dir DIR --stub-dir DIR --data-dir DIR --assets-dir DIR
  --worlds-dir DIR --packs-dir DIR
  --config FILE --offsets FILE --world NAME --entry NAME --entry-offset HEX
  --entry-mode sret_x8|void_this_args|void_this|generic
  --this-size HEX --args-size HEX --ret-size HEX --call-ctor --fake-context
  --ipc-socket PATH --fifo PATH
  --pairip-policy warn|strict|off
  --jni-gameactivity [--jni-gameactivity-call-init]
  --cpus LIST --nice N --no-stubs --no-reexec --list-offsets --verbose
```

- **`--serve` / IPC:** mở Unix socket (mặc định `<data_dir>/run/bds_ctl.sock`,
  `--ipc-socket`) và FIFO (`--fifo`), phục vụ `PING`, `STATUS`, `CMD <line>`,
  `STOP` cho tới khi nhận `STOP`/SIGTERM. `--no-ipc` tắt IPC. Loader cũng đọc
  stdin nếu chạy console tương tác.
- **`--worlds-dir` / `--packs-dir`:** đặt `BDS_WORLDS_DIR`, `BDS_PACKS_DIR` và
  các biến `BDS_RESOURCE_PACKS_DIR`/`BDS_BEHAVIOR_PACKS_DIR` cho
  `AppPlatformHeadless`; rootd truyền `<base>/worlds` và `<base>/packs`.
- **`--pairip-policy`:** audit `libpairipcore.so` trước `dlopen`; `strict` trả
  exit code 7 nếu fingerprint/export/JNI context không đạt.
- **`--jni-gameactivity`:** chế độ `jni_gameactivity_host` (mặc định TẮT, thực
  nghiệm): dùng `jni_host.*` để dựng JNIEnv/JavaVM/ANativeWindow giả, gọi
  `JNI_OnLoad`; thêm `--jni-gameactivity-call-init` mới gọi
  `initializeNativeCode` (rất dễ crash). Xem `docs/NATIVE_APP_LIMITATIONS.md`.
- **Exit code mới:** `7` = PairIP strict chặn `dlopen` (không chạy code game).

### 4.1 `bds_rootd` — privileged daemon (protocol 1 dòng JSON/lệnh)

Phiên bản hiện tại: **`bds_rootd` 1.4.1** (mode `helix` thay cho `box64` từ 2026-12-31;
thêm `EXPORTBDS` từ 1.4.0; 1.4.1 thêm `split_pair` TAB cho các lệnh 2 tham số; hai mode
`headless`/`jni` giữ nguyên làm thử nghiệm loader `libminecraftpe.so`).

```bash
bds_rootd --base /data/local/tmp/native_bds \
  --socket <filesDir>/rootd.sock --token-file <filesDir>/rootd.token \
  --uid <app_uid> --gid <app_gid> --mode helix --pairip-policy warn --autostart
```

- Kết nối: gửi `AUTH <token>\n` → nhận `{"ok":true,"authenticated":true,...}`;
  sau đó mỗi request là 1 dòng, nhận 1 dòng JSON. `PING` không cần token.
- Token sinh từ `/dev/urandom` (nếu file chưa có), so sánh constant-time; file
  `0600`; `SO_PEERCRED` chỉ nhận `uid 0` hoặc `--uid`; socket/token được
  `chown` cho app để app kết nối trong môi trường SELinux hạn chế.
- Lệnh: `STATUS`, `START [helix|headless|jni]` (mặc định `helix`), `STOP` (mode helix:
  gửi `stop\n` vào stdin Helix, chờ tối đa **15 s** rồi mới SIGTERM/SIGKILL; mode khác:
  ctl STOP → SIGTERM → SIGKILL), `KILL`, `RESTART [mode]`, `CONSOLE <line>` (mode helix:
  ghi stdin Helix và gom toàn bộ output mới trong `loader.log` cho tới khi im 500 ms,
  tối đa 8 s / 256 KiB, lọc ANSI escape), `LOGTAIL <n>` (đọc tối đa 4 MiB cuối log), `ENV`,
  `STAT <rel>`, `READ <rel>`, `WRITE <rel>\t<base64>`, `MKDIR <rel>`,
  `DELETE <rel>`, `RENAME <a>\t<b>`, `COPY <src_rel>\t<dst_rel>` (đệ quy),
  `LIST <rel>`, `COPYIN <abs_src>\t<dest_rel>`, `EXPORT <src_rel>\t<abs_dst>`
  (1.4.1: `WRITE/RENAME/COPY/COPYIN/EXPORT` tách bằng TAB để đường dẫn có khoảng trắng;
  không có TAB thì fallback tách theo khoảng trắng như cũ),
  `EXPORTBDS <world_folder>\t<dest_abs.mcworld>` (chuyển world Helix → BDS LevelDB rồi ZIP
  store-only thành `.mcworld`: world đang active + helix đang chạy → gửi `__bds_export
  <staging>` qua stdin, poll `loader.log` tìm `bds_export_ok/failed` (timeout 240 s);
  world khác hoặc server dừng → chạy `helix -config <tmp> -export-bds <staging>
  -memwatch-dir=` (timeout 240 s); staging dưới `<base>/exports/`, tự dọn; file đích trong
  `/data/data|/data/user|/data/user_de` được chown app uid/gid + chmod 0600. Lưu ý daemon
  đơn luồng: lệnh chạy ~10–15 s sẽ chặn tạm STATUS/CONSOLE khác).
- Mọi đường dẫn tương đối bị giới hạn trong `--base` (chặn `..`); `COPYIN`/
  `EXPORT` chỉ chấp nhận host path trong `/data/data`, `/data/user`,
  `/data/local/tmp`, `/sdcard`, `/storage/emulated`, `/mnt/user`,
  `/mnt/pass_through`.
- Layout: `<base>/lib`, `<base>/stubs`, `<base>/data` (server.properties,
  backups, logs/loader.log, logs/rootd.log), `<base>/helix` (`helix` sha256 `decdd6f7...`,
  `worlds/SinhTon/` + `worlds/SinhTon-bds/` giữ pack list BDS, `behavior_packs ->` và
  `resource_packs ->` symlink vào `<base>/packs/`, `keys/`, ...), `<base>/exports` (staging
  tạm của EXPORTBDS, rỗng khi không export), `<base>/worlds` (trên RMX3235 là symlink →
  `<base>/helix/worlds` để app Worlds & Packs đọc cùng world của Helix), `<base>/packs/
  {resource_packs,behavior_packs}`, `<base>/assets`, `<base>/run`.
- Mode `helix` (mặc định, từ 1.3.0 — **đường chạy server thật, không còn box64**):
  exec `<base>/helix/helix -config <base>/data/server.properties`, `cwd=<base>/helix`,
  stdin là pipe (daemon giữ cho CONSOLE/STOP), stdout/stderr append vào
  `<base>/data/logs/loader.log`, `GOMEMLIMIT` mặc định `1024MiB`. Helix là server Go
  native ARM64 (1.26.70 / protocol 2259, NetherNet TCP 19132 + LAN UDP 7551), khởi
  động ~8–9 s, RSS ~0,3–0,4 GB; world BDS 26.70 cũ tự convert sang `.hx` (giữ bản
  gốc), world mới vanilla. Xem **`experiments/helix_native/README.md`**.
- Mode `box64` **đã bị xoá** khỏi `bds_rootd` 1.3.0 và `root_daemon.sh`; trên thiết
  bị `bdsbox/arm64/box64` đã đổi tên `box64.disabled`, BDS cũ chỉ còn là backup
  (`experiments/bds_box64/README.md` giữ vai trò tài liệu lịch sử).

- **`--probe` (mặc định, an toàn):** set/reexec `LD_LIBRARY_PATH`, preload
  `libGLESv2.so` → `libEGL.so` → `libfmod.so` → `libbdsshims.so` bằng
  `dlopen(RTLD_NOW|RTLD_GLOBAL)` (RTLD_LOCAL khi không preload), `dlopen`
  `libminecraftpe.so` (`RTLD_NOW`, fallback `RTLD_LAZY`), đọc metadata ELF,
  tìm load base qua `dl_iterate_phdr`, đối chiếu offset export (`JNI_OnLoad`,
  `Java_com_google_androidgamesdk_GameActivity_initializeNativeCode`,
  `GameActivity_register`, `GameActivity_onCreate`), in bảng recon offset,
  kiểm tra stub (`eglGetDisplay`, `eglGetProcAddress`→`glGetString`, `glGetString`,
  `glGetIntegerv`, `FMOD_System_Create`) và self-test stub.
- **`--run` (thử nghiệm):** cấp phát `this/args/ret` zero-filled theo kích thước
  trong `bds_offsets.json`, gọi entry qua trampoline theo `entry_mode`
  (`sret_x8`: x8=ret, x0=this, x1=args; `void_this_args`: x0,x1; `void_this`: x0;
  `generic`: x0..x7 từ buffer). Có `--call-ctor` để gọi
  `server_instance_ctor(this,args)` trước. `--fake-context` (thực nghiệm) điền
  tối thiểu `this+0x120`, `this+0x130`, `args+0x348` để thử đi qua guard của
  `initializeServer`; kết quả hiện tại: vượt trap đầu, dừng ở cleanup do global
  `.bss` `0x14177540/48/50` chưa khởi tạo (xem mục 2.1 và
  `analysis/bootstrap_graph.md` 2.9).
- **`--console`:** shell nhập liệu: `help`, `status`, `offsets`, `version`,
  `list`, `op/deop`, `gamemode`, `difficulty`, `save [flush]`, `say`, `kick`,
  `ban/pardon/whitelist/allowlist/tell/tp/time/weather`, `stop|quit|exit`.
  Các lệnh quản trị cần bridge server sống; khi chưa có server, console báo rõ
  "requires a live server bridge" và ghi log vào `data/logs/console.log`.

## 5. Kết quả phân tích dẫn tới thiết kế

### 5.1 ELF & symbol
- `lib/arm64-v8a/libminecraftpe.so`: ELF64 AArch64 `ET_DYN`, stripped, SHA-256
  `4c52b6c0c64726add7f84316e19f1ae771dcdf3ac3adccba091f1b77987771b2`.
- 93.530 defined export (96 `Java_*`, 45 `*GameActivity*`), 1.017 import;
  `ServerInstance`, `DedicatedServer`, `RakNet`, `AppPlatform`, `Bedrock`,
  `ServerLevel`, `Minecraft`, `nativeStart` **đều không export** (0 kết quả).
- Export API: `JNI_OnLoad` @ `0x7b9ac0c`,
  `Java_com_google_androidgamesdk_GameActivity_initializeNativeCode` @ `0x74b1444`,
  `GameActivity_register` @ `0x74b037c`, `GameActivity_onCreate` @ `0x74b4938`.
- `DT_NEEDED` (14): `libpairipcore.so`, `libMallocRedirect.so`, `libGLESv2.so`,
  `libPlayFabMultiplayer.so`, `libEGL.so`, `libfmod.so`, `liblog.so`,
  `libHttpClient.Android.so`, `libmaesdk.so`, `libdl.so`, `libandroid.so`,
  `libc++_shared.so`, `libm.so`, `libc.so`. Không có OpenSLES.

### 5.2 Hàm server ứng viên
- `ServerInstance::initializeServer` @ `0xecca1bc` (FDE 19208 byte, `ret` duy
  nhất @ `0xeccadb0`, caller duy nhất `BL 0x8e77460` trong func
  `0x8e75920..0x8e78310`), tham chiếu checkpoint `"initializeServer"`,
  `"initializeServer - FinalStateCheck"`, `"AssetExtractionCheck"`,
  `"StorageStateCheck"`.
- ABI: **sret gián tiếp qua `x8`** (`str x8,[sp,#0x40]` ở prologue; cuối hàm
  `ldr x8,[sp,#0x40]` rồi `blr` vào `[ [this+0x368] vtable + 0x48 ]`); `x0`=this
  (đọc `[x0+0x88]`, `[x0+0x368]`), `x1`=con trỏ startup args (>0x400 byte, đọc
  `[x1+0x270]`, `[x1+0x3f8]`). Caller đặt buffer sret tại `sp+0x960`.
- Ứng viên liên quan: factory `0x8e7588c` (cấp phát 0x3a0 qua `operator new`,
  gọi `0xecc88ec(obj,&arg)`), constructor `0xecc88ec` (ghi vtable
  `0x1404e378`, refs `"ServerInstance Thread"`), bootstrap `0x8e75920`
  (refs `packetlimitconfig.json`, gọi `initializeServer`).
- Chuỗi `"Dedicated Server is not enabled for this tenant."` refs
  `0x8d2f7ac`/`0x9e00fbc`; `DedicatedServerUtils` @ `0xed3e150`;
  `isDedicatedServer` @ `0xb5cfbe8`.
- Hệ quả: không thể `dlsym` tên server → loader dùng offset trong
  `bds_offsets.json`, có thể ghi đè bằng `--entry-offset`/`--entry`.

### 5.3 Stub đồ họa/âm thanh (sinh từ import thật)
| Nhóm | Số import | Ghi chú |
|---|---|---|
| GLESv2 | 82 | mọi hàm trả giá trị "hợp lệ tối thiểu" (`glGetString`→`"OpenGL ES 3.0..."`, `glGetIntegerv`→0, `glCreateShader`→handle giả, `glCheckFramebufferStatus`→`GL_FRAMEBUFFER_COMPLETE`) |
| EGL | 16 | `eglGetDisplay`/`eglInitialize`=true, `eglGetProcAddress` tra bảng `__bds_stub_lookup` của GLESv2, `eglCreateContext`→handle giả |
| FMOD | 62 | 2 hàm C (`FMOD_System_Create`, `FMOD_Memory_GetStats`) + 60 method C++ (`FMOD::*`); tất cả trả `FMOD_OK`/0, không dereference `this` |
| TLS weak | 9 | `_ZTH*` của ChunkSource, v8 trap_handler, cohtml, renoir → no-op trong `libbdsshims.so` |
| System | — | `AAsset*`, `ALooper*`, `ANative*`, `AConfiguration*`, `APerformanceHint*`, `__android_log*`, `getentropy` do API 34 system libs cung cấp |

## 6. Giới hạn & rủi ro đã biết

- **Nhánh `libminecraftpe.so` chưa chạy được server thật** (kể cả trên RMX3235):
  server thật hiện chạy bằng **Helix 1.26.70 native ARM64** (mode `helix` của
  `bds_rootd` 1.4.1, xem đầu file và `experiments/helix_native/README.md`). Với nhánh loader: đã probe OK và nạp được
  lib arm64-v8a bằng bionic 64-bit dựng ngoài (mục 2.1), nhưng còn thiếu
  `libandroid` thật (đang stub), JavaVM/Activity/ART `JNIEnv`, object graph
  `ServerInstance`/`StartupArguments`; bản 32-bit chỉ chạy tới bước thiếu lib
  game 32-bit.
- `dlopen(libminecraftpe.so)` chạy `.init_array` (1883 entry) và 7 constructor
  của PairIP cùng constructor PlayFab/maesdk. Trên RMX3235 (probe, mục 2.1) các
  constructor này chạy xong ~202 ms không crash, nhưng vẫn có thể crash/abort
  khi gọi `JNI_OnLoad`/`GameActivity` hoặc trên bản APK/thiết bị khác.
  `signal_guard` in backtrace/registers và thoát sạch thay vì treo.
- `--run` với buffer zero sẽ fault tại cold trap `0xecca468` (`this+0x120 == 0`
  → `str 0xdeadc0de` qua `[0x1417c880] = 0`) — dự kiến, không phải bug của
  loader. Với `--fake-context`, hàm vượt trap đầu nhưng cần thêm `args+0x348`
  và các global `.bss` runtime `0x14177540/48/50` (hiện đều 0) rồi fault trong
  cleanup tại `+0x8e60990` (xem `analysis/bootstrap_graph.md` 2.9). Muốn tiến
  xa hơn phải dựng object graph `ServerInstance`/`StartupArguments` thật
  (context tại `x0+0x18` có 3 con trỏ → `this+0x120/+0x128/+0x130`) hoặc gọi
  qua luồng `GameActivity` + JNI (`JNI_OnLoad` cần `JNIEnv*` hợp lệ; env giả
  hiện khiến `JNI_OnLoad` trả 0 sạch).
- Không có sẵn entry point headless trong lib; mọi hoạt động server thật phụ
  thuộc việc đảo ngược thêm các constructor/state machine chưa giải mã.
- Offset gắn với đúng bản build APK (SHA-256 ở trên); bản khác cần phân tích lại.
- PairIP: `pairip_check` chỉ audit tĩnh trước `dlopen`; **không** patch/bypass
  `libpairipcore.so`. 7 constructor của nó vẫn chạy bên trong `dlopen` — có thể
  SIGILL/SIGSEGV/SIGABRT. Chạy `pairip/pairip_probe.sh` trên máy root để xem
  audit thực tế. Chi tiết: `docs/NATIVE_APP_LIMITATIONS.md`.
- Hai chế độ: `headless_loader` (mặc định, `--serve`) và `jni_gameactivity_host`
  (`--jni-gameactivity`, thực nghiệm, mặc định tắt; `--jni-gameactivity-call-init`
  cho lời gọi nguy hiểm). Không có offset object-graph nào được bịa thêm.
- App Android (`android_app/`) chỉ gọi `su` một lần trong `RootLauncher` để chạy
  `root_daemon.sh start`; sau đó mọi thao tác đi qua socket + token.

## 7. Script phân tích liên quan
- `analysis/xres.py`: resolver PLT/GOT + FDE + disasm chú thích.
- `analysis/elfscan.py`: scanner disasm/xref/callers/func.
- `analysis/gen_stubs.py`: sinh `stubs/*.c` từ đúng import list của lib.
- `analysis/verify_stubs.py`: kiểm chứng closure symbol stub/bundled/system.
- `analysis/imports_v1.json`: phân loại 602 import v1 + lib cung cấp.
- Disassembly: `analysis/func_ecca1bc.asm`, `func_ecc88ec.asm`,
  `func_8e75920.asm`, `func_jnionload_annot.asm`.
