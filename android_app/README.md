# BdsLocalController — Android controller cho Bedrock local server

App Android native (Kotlin + Jetpack Compose, `minSdk 26`, `targetSdk 34`, ABI
`arm64-v8a` + `armeabi-v7a`) điều khiển bộ `native_bds` (loader headless + root
daemon `bds_rootd`) trên thiết bị Android đã root.

> Thiết bị chỉ có userspace 32-bit (vd RMX3235, Android 11, `ro.product.cpu.abi=armeabi-v7a`,
> không có `linker64`): APK cài được nhờ `lib/armeabi-v7a/libbds_ctrl_jni.so`, và
> runtime dùng bản build `BDS_ABI=armeabi-v7a` (`native_bds/dist/armeabi-v7a/`).
> **Server Bedrock thật chạy được trên kiểu máy này bằng mode `helix`** (mặc định
> trong app từ 2026-12-31): `bds_rootd` **1.4.1** chạy **Helix 1.26.70 native ARM64**
> — server Go viết lại từ BDS decompile, game 26.70 **"Deep Freeze"** / protocol
> **2259**, NetherNet TCP 19132 + LAN UDP 7551, **không còn box64**. Đã kiểm chứng
> trên RMX3235: boot ~8–9 s, RSS ~0,28–0,41 GB, world BDS 26.70 thật tự convert
> (giữ bản gốc, `type=vanilla`), client thật `ItsDinhmcReal` join + chơi được, Console
> tab **Live log** hiển thị log Helix. Từ 2027-01-01: tab Worlds & Packs có nút
> **Export .mcworld** (SAF CreateDocument → Downloads; world active export **live** không
> cần dừng server, ~12 s, file 60,4 MB; world khác/server dừng export offline). Bản
> **1.4.1** + app build 07:27 sửa lỗi import pack: nhận `.mcaddon` dạng thư mục
> (VeinMiner), tên pack có `§`/khoảng trắng (ZenXveda), lệnh rootd dùng TAB cho đường
> dẫn có khoảng trắng, symlink `<base>/helix/behavior_packs` để Helix thấy pack (đã
> import + bật 4 pack + Helix nạp 2 BP; 2 pack này dùng Script API mà Helix chưa có).
> Từ **08:49 +07 cùng ngày** (đợt 6): hiệu ứng vein miner/tree capitator/leaf cleanup và
> regen theo saturation/hunger + actionbar HUD **đã có thật** nhờ **plugin Go
> `plugin/localmods` biên dịch vào binary Helix** (patch 0003, không phải Script API; 2 pack
> gốc vẫn không chạy script JS). Từ **đợt 7 (09:33–10:45 +07)**: binary Helix patch
> **0001..0008** (sha256 `decdd6f7...aa0e2e`): gửi RP cho client (0004), LAN discovery
> `server/network/lan` (0005), dark oak sapling 0.05→0.10 (0006), join LAN offline (0007),
> pack list từ `<world>-bds` (0008) → client 1.26.71 thấy server ở tab Worlds, join qua LAN,
> nhận đủ 2 RP (`packs=2`, `Player spawned`); `root_daemon.sh` mới (sha256 `0a5c0f7d...317de381`)
> thêm symlink `helix/resource_packs`; APK rebuild **10:45 +07** sha256 `8fafa234...bfe481`
> (17.765.021 B, chưa từng `adb install`; trước 13:03 máy cài bản 07:27 `a7fac7c6...ea31e8`).
> Từ **đợt 8 (12:13–13:10 +07)**: binary Helix patch **0001..0009** (sha256
> `21939eda...49b07d`) bật experiment Off-hand Parity + Nether Spawning Balance, sửa
> `mob-spawning` mặc định true + `/changesetting mob-spawning`, đổi difficulty realtime
> (world `SinhTon` từ peaceful → easy); app thêm tab **Settings → Live (world)**
> (`LiveSettingsScreen.kt`); APK rebuild **12:30 +07** sha256 `c50117fc...04db84a`
> (17.765.021 B, **đã cài lên máy lúc 13:03:45 +07** sau khi adb tự online lại 13:02 +07
> và test UI thật tab Live OK; trước đó adb offline từ 12:14 +07). Chi tiết,
> giới hạn và bằng chứng: `../native_bds/experiments/helix_native/README.md`. Đường
> box64 cũ (BDS 1.26.70.3 chính thức + box64, `bds_rootd` 1.2.0) đã ngừng dùng — chỉ còn
> tài liệu lịch sử ở `../native_bds/experiments/bds_box64/README.md`.

> Đọc `../docs/NATIVE_APP_LIMITATIONS.md` trước khi dùng. Nhánh loader
> `libminecraftpe.so` (`headless_loader` / `jni_gameactivity_host`) vẫn chỉ ở mức
> probe/IPC + thực nghiệm `--run`, **chưa** khởi động được server do PairIP
> (`libpairipcore.so`) và object graph `ServerInstance`/`StartupArguments` chưa
> dựng được; giữ lại làm thí nghiệm/công cụ. App phản ánh trung thực trạng thái
> này (cảnh báo trong Dashboard/Console/Settings), không che giấu.

## 1. Cấu trúc

```
android_app/
├─ settings.gradle.kts / build.gradle.kts / gradle.properties / local.properties
├─ gradlew / gradlew.bat / gradle/wrapper/{gradle-wrapper.jar,gradle-wrapper.properties}  (Gradle 8.7)
├─ scripts/
│  ├─ root_daemon.sh        start|stop|status|foreground cho bds_rootd (chỉ gọi qua su khi khởi động)
│  └─ install_and_run.sh    deploy APK + runtime lên thiết bị root qua adb
└─ app/
   ├─ build.gradle.kts      AGP 8.5.2, Kotlin 2.0.20 + compose plugin, CMake 3.22.1, NDK r27c
   ├─ proguard-rules.pro
   └─ src/main/
      ├─ AndroidManifest.xml
      ├─ assets/root_daemon.sh            (bản copy của scripts/root_daemon.sh)
      ├─ cpp/
      │  ├─ CMakeLists.txt                build libbds_ctrl_jni.so
      │  └─ bds_ctrl_jni.cpp              cầu nối JNI tiện ích (KHÔNG chứa logic game/PairIP)
      ├─ res/values/{strings.xml,themes.xml}
      └─ java/com/bedrock/localbds/
         ├─ MainActivity.kt
         ├─ core/
         │  ├─ Models.kt                  DaemonStatus, LogEntry, PackInfo, ...
         │  ├─ JsonExt.kt                 helper org.json
         │  └─ AppController.kt           manual DI dùng chung
         ├─ nativebridge/NativeBridge.kt  binding `libbds_ctrl_jni.so`
         ├─ root/
         │  ├─ RootLauncher.kt            NƠI DUY NHẤT gọi `su -c` (chỉ khởi động/dừng daemon)
         │  └─ BdsRootClient.kt           client Unix socket + token (AUTH)
         ├─ data/
         │  ├─ ServerPropertiesRepository.kt
         │  ├─ OffsetsRepository.kt
         │  ├─ WorldManager.kt
         │  ├─ PackManager.kt
         │  └─ WorldImporter.kt           SAF → cache → unzip an toàn → rootd COPYIN
         └─ ui/
            ├─ BdsApp.kt                  bottom navigation 4 tab
            ├─ Components.kt              StatCard, StatusPill, ...
            ├─ DashboardScreen.kt         process control + metrics + log viewer realtime
            ├─ ConsoleScreen.kt           console sender + history + quick chips
            ├─ SettingsScreen.kt          form/raw editor + backup/restore cho 2 file cấu hình + tab Live (world)
            ├─ LiveSettingsScreen.kt      gửi lệnh realtime tới Helix (difficulty, mob-spawning, gamerule, ...)
            └─ WorldsScreen.kt            world/pack manager + import
```

### JNI `libbds_ctrl_jni.so`

Chỉ là tiện ích thuần (không `dlopen` game, không PairIP):

| Hàm Kotlin (`NativeBridge`) | Chức năng |
|---|---|
| `nativeVersion()` | chuỗi phiên bản bridge |
| `nativeParseLog(raw)`, `nativeFilterLog(raw, tag, level, query, maxLines)` | parse log `[time][LEVEL][TAG] msg`, lọc theo tag/level/text (JNI C++) |
| `nativeParseProperties(raw)`, `nativeUpsertProperty(raw,key,value)`, `nativeValidateProperties(raw)` | đọc/sửa/validate `server.properties` (giữ comment, kiểm tra port/players/gamemode/difficulty) |
| `nativeReadTextFile`, `nativeWriteTextFile`, `nativeCopyFile`, `nativeFileInfo`, `nativeSha256File` | I/O file trong app sandbox + SHA-256 (`native_bds/common/sha256.h`) |
| `nativeSocketExchange(socketPath, token, command, timeoutMs)` | một lần kết nối AF_UNIX: nếu có token gửi `AUTH <token>` rồi gửi `command`; trả JSON 1 dòng |

## 2. Build

Yêu cầu:

- JDK 17 (`JAVA_HOME`)
- Android SDK: `platforms;android-34`, `build-tools;34.0.0`, `platform-tools`, `cmake;3.22.1`
- Android NDK r27c (đặt `ANDROID_NDK_HOME`; nếu không đặt, `app/build.gradle.kts` dùng
  `ndkVersion = "27.2.12479018"` để AGP tự tải)
- Gradle 8.7 (hoặc wrapper)

```bash
# Từ thư mục gốc repo
cd android_app

# Cách 1: dùng wrapper (Gradle 8.7; tự tải gradle-8.7-bin.zip nếu chưa có trong ~/.gradle/wrapper/dists)
./gradlew assembleDebug               # Windows: gradlew.bat assembleDebug

# Cách 2: dùng Gradle 8.7 đã cài sẵn
gradle assembleDebug                  # -> app/build/outputs/apk/debug/app-debug.apk

# Release (mặc định chưa ký; cần signingConfig để cài trực tiếp)
./gradlew assembleRelease             # -> app/build/outputs/apk/release/app-release-unsigned.apk
```

Kết quả build đã kiểm chứng trong repo này: `app/build/outputs/apk/debug/app-debug.apk`
(universal APK chứa `lib/arm64-v8a/libbds_ctrl_jni.so` ~444 KB và
`lib/armeabi-v7a/libbds_ctrl_jni.so` + `assets/root_daemon.sh`; package
`com.bedrock.localbds`, minSdk 26, targetSdk 34).

Biến môi trường cần thiết (Windows PowerShell ví dụ):

```powershell
$env:JAVA_HOME = "C:\path\to\jdk-17"
$env:ANDROID_HOME = "C:\path\to\android-sdk"
$env:ANDROID_NDK_HOME = "C:\path\to\android-ndk-r27c"
# local.properties: sdk.dir=C:/path/to/android-sdk (hoặc dùng ANDROID_HOME)
```

Mạng có proxy (Java không nhận proxy dạng `user:pass@host` từ biến môi trường):

```powershell
$p = "-Dhttp.proxyHost=HOST -Dhttp.proxyPort=PORT -Dhttp.proxyUser=USER -Dhttp.proxyPassword=PASS " +
     "-Dhttps.proxyHost=HOST -Dhttps.proxyPort=PORT -Dhttps.proxyUser=USER -Dhttps.proxyPassword=PASS"
$env:JAVA_TOOL_OPTIONS = $p
$env:GRADLE_OPTS = $p
Remove-Item Env:HTTP_PROXY,Env:HTTPS_PROXY,Env:ALL_PROXY -ErrorAction SilentlyContinue
gradle assembleDebug --no-daemon
```

Build native trước (để có `dist/` cho script deploy):

```bash
cd native_bds
ANDROID_NDK_HOME=/path/to/android-ndk-r27c ./build_loader.sh                  # arm64-v8a -> dist/
BDS_ABI=armeabi-v7a ANDROID_NDK_HOME=/path/to/android-ndk-r27c ./build_loader.sh  # 32-bit -> dist/armeabi-v7a/
python analysis/verify_stubs.py     # (từ repo root) phải in TOTAL strong=0 weak=0
```

Kiểm tra APK sau khi build:

```bash
unzip -l android_app/app/build/outputs/apk/debug/app-debug.apk | grep -E "libbds_ctrl_jni.so|root_daemon.sh"
# phải thấy lib/arm64-v8a/libbds_ctrl_jni.so, lib/armeabi-v7a/libbds_ctrl_jni.so và assets/root_daemon.sh
```

## 3. Kiến trúc root bridge

```
┌──────────────────────────── App (uid app, untrusted_app) ───────────────────────────┐
│ Compose screens ── AppController ── BdsRootClient ── NativeBridge.nativeSocketExchange│
│         │                                │                                            │
│         │ (chỉ khi daemon chưa chạy)     │ AF_UNIX + token (filesDir/rootd.token)     │
│         ▼                                ▼                                            │
│   RootLauncher ── su -c ──> root_daemon.sh start ──> bds_rootd (root)                 │
└───────────────────────────────────────────────────────────────────────────────────────┘
                                            │ AUTH <token> → lệnh JSON 1 dòng
                                            ▼
   bds_rootd: quản lý loader (START/STOP/KILL/RESTART), CONSOLE proxy, LOGTAIL,
              file ops scoped trong /data/local/tmp/native_bds, COPYIN/EXPORT với app sandbox,
              metrics /proc/<pid>/stat + thermal + loadavg
                                            │ fork+exec với env BDS_*
                                            ▼
   bds_android_loader --serve  (headless_loader | jni_gameactivity_host)
              ├─ IPC Unix socket <base>/run/bds_ctl.sock + FIFO <base>/run/loader.fifo
              ├─ pairip_check (audit trước dlopen, policy warn|strict|off)
              └─ dlopen(stubs + libminecraftpe.so) + console_eval
```

- **Socket/token ưu tiên trong app private dir** (`context.filesDir/rootd.sock`,
  `rootd.token`): daemon (root) tạo socket, `chown` cho app uid, `chmod 0600`,
  kiểm tra `SO_PEERCRED`. App không cần đọc/ghi `/data/local/tmp`.
- **Fallback**: `BdsRootClient` vẫn thử `/data/local/tmp/native_bds/run/rootd.sock`
  (+ token) cho các bản cài thủ công, và cho phép endpoint tùy chỉnh qua prefs.
- **`BdsRootClient.requestSync`**: lần lượt thử các cặp socket/token; lỗi
  `connect ...`/`invalid token` thì thử cặp kế tiếp; trả `JSONObject` luôn có
  `ok` và `error`.
- **`RootLauncher`** là nơi duy nhất gọi `su -c`:
  `sh /data/local/tmp/native_bds/root_daemon.sh start --base ... --socket <filesDir>/rootd.sock --token-file <filesDir>/rootd.token --uid <appUid> --gid <appGid> --mode <mode> --pairip-policy <policy> --autostart`.
  Các nút Start/Stop/Restart/Force kill, console, log, sửa file, import/backup đều
  đi qua socket + token.

### Bảo mật token/socket

- Token: 24 byte ngẫu nhiên (`SecureRandom`) → 48 ký tự hex, file `rootd.token` mode
  `0600`; daemon so sánh constant-time (`bds_rootd.cpp: token_matches`).
- Socket: mode `0600`, chown app uid; daemon từ chối peer khác `uid 0` hoặc `--uid`.
- Mọi thao tác file qua daemon bị giới hạn trong `<base>` (chặn `..`, không theo
  symlink khi COPY); `COPYIN`/`EXPORT` chỉ nhận host path trong app sandbox /
  `/data/local/tmp` / storage.
- `root_daemon.sh` chỉ đọc file `rootd.env` theo whitelist key (không `source`).

## 4. Cài đặt & chạy trên máy root

```bash
# 1) Build native + APK (xem mục 2)
# 2) Deploy (adb, thiết bị arm64-v8a hoặc armeabi-v7a đã root)
cd android_app
bash scripts/install_and_run.sh \
  --game-lib-dir /path/to/apk_extract/lib/arm64-v8a \
  --assets-dir /path/to/apk_extract/assets/assets \
  --mode headless --pairip warn
# (helper này mặc định deploy nhánh loader `headless`; server thật dùng mode `helix`
#  sau khi đặt binary Helix theo native_bds/experiments/helix_native/README.md)
# Tùy chọn: --serial SERIAL --no-install --no-start --cpus 4,5,6,7 --nice -15 --apk ... --dist ...

# Thiết bị armeabi-v7a (vd RMX3235): script tự chọn native_bds/dist/armeabi-v7a
# và bỏ qua --game-lib-dir nếu không có lib minecraftpe 32-bit (chỉ deploy controller + daemon + loader):
ADB=/path/to/adb bash scripts/install_and_run.sh --serial 192.168.1.1:36 --mode headless --pairip warn
```

Script sẽ:
1. `adb install -r -d app-debug.apk`;
2. lấy `APP_UID = stat -c %u /data/data/com.bedrock.localbds`;
3. push `bds_android_loader`, `bds_rootd`, `stubs/*.so`, `bds_offsets.json`,
   `root_daemon.sh`, `pairip_profile.json`, `pairip_probe.sh`,
   `config/server.properties` vào `/data/local/tmp/native_bds`;
4. tùy chọn push `libminecraftpe.so` + `libpairipcore.so` vào `<base>/lib` và
   assets vào `<base>/assets`;
5. tạo token trong `/data/data/com.bedrock.localbds/files/rootd.token` (owner app
   uid, `0600`) nếu chưa có;
6. `su -c "sh <base>/root_daemon.sh restart ... --socket <files>/rootd.sock --token-file <files>/rootd.token --uid <APP_UID> --gid <APP_UID> ..."`.

Chạy lại daemon thủ công trên thiết bị:

```bash
adb shell su -c 'sh /data/local/tmp/native_bds/root_daemon.sh status'
adb shell su -c 'sh /data/local/tmp/native_bds/root_daemon.sh stop'
adb shell su -c 'sh /data/local/tmp/native_bds/root_daemon.sh start \
  --socket /data/data/com.bedrock.localbds/files/rootd.sock \
  --token-file /data/data/com.bedrock.localbds/files/rootd.token \
  --uid $(stat -c %u /data/data/com.bedrock.localbds) --mode helix --pairip-policy warn'
```

### Khởi động trong app

- Mở app → Dashboard. Nếu daemon chưa chạy: bấm **Start root daemon (su -c, once)**
  (cần cấp quyền root cho app trong Magisk/KernelSU manager — app chỉ gọi `su`
  đúng một lần ở bước này).
- Mode mặc định là `helix_native (Helix 1.26.70)` — server thật chạy bằng
  `<base>/helix/helix` (đặt binary theo `../native_bds/experiments/helix_native/README.md`
  nếu cài mới; script `install_and_run.sh` chỉ là helper cho nhánh loader).
  Hai mode thí nghiệm `headless_loader` / `jni_gameactivity_host` (cảnh báo đỏ,
  chưa chạy được server) vẫn chọn được trong app. Bấm **Start** để server chạy
  dưới quyền daemon.

## 5. Checklist test trên máy root

Chuẩn bị: thiết bị `arm64-v8a` hoặc `armeabi-v7a` (với `armeabi-v7a` cần thêm
`native_bds/dist/armeabi-v7a/`; các bước 4/7/9/18 liên quan lib game chỉ áp dụng
khi có `lib/armeabi-v7a/libminecraftpe.so` + `libpairipcore.so`), Android 8.0+
(API 26+), đã root (Magisk/KernelSU), `adb` hoạt động, đã build `dist/` + APK.

| # | Bước | Lệnh / hành động | Kỳ vọng |
|---|---|---|---|
| 1 | Kiểm tra root + SELinux | `adb shell su -c id`; `adb shell getenforce` | `uid=0(root)`; Enforcing hoặc Permissive (ghi lại) |
| 2 | Cài + push | `bash scripts/install_and_run.sh --no-start` rồi start như trên | `app uid=...`, files trong `$BASE` đủ, `rootd.token` 0600 owner = app uid |
| 3 | Kiểm tra quyền file | `adb shell su -c 'ls -laZ /data/local/tmp/native_bds /data/local/tmp/native_bds/stubs'` | `bds_rootd`/`bds_android_loader`/`root_daemon.sh` 0755; `.so` 0644; context ghi lại |
| 4 | Hash lib game | `adb shell su -c 'sha256sum /data/local/tmp/native_bds/lib/libminecraftpe.so /data/local/tmp/native_bds/lib/libpairipcore.so'` | `4c52b6c0...87771b2` và `816226fe...599a2` (đúng bản APK đã phân tích) |
| 5 | Daemon sống | `adb shell su -c 'sh /data/local/tmp/native_bds/root_daemon.sh status'`; `adb shell su -c 'tail -n 30 /data/local/tmp/native_bds/data/logs/rootd.log'` | `running ...`, log `listening on /data/data/com.bedrock.localbds/files/rootd.sock`; không có `chown ... failed` (nếu có → kiểm tra SELinux/context) |
| 6 | Socket/token | `adb shell su -c 'ls -laZ /data/data/com.bedrock.localbds/files/rootd.*'` | `srw-------` owner app uid; token `-rw-------` owner app uid |
| 7 | PairIP audit (strict, không dlopen) | `adb shell su -c 'sh /data/local/tmp/native_bds/pairip_probe.sh'` (hoặc push từ `native_bds/pairip/` nếu thiếu — script `install_and_run.sh` đã push) | In JSON audit (`data/logs/pairip_check.json` + log); nếu thiếu/sai libpairipcore → exit 7 rõ ràng, **không crash** |
| 8 | App kết nối daemon | Mở app → Dashboard | Pill `daemon OK` (xanh), socket hiển thị đúng; nếu offline mà daemon vẫn chạy → xem `adb logcat | grep -E 'avc|BdsRoot'` (SELinux `connectto`); thử fallback bằng cách start daemon với `--socket $BASE/run/rootd.sock --token-file $BASE/run/rootd.token` |
| 9 | Headless loader + metrics | Dashboard chọn `headless_loader` → Start | Loader RUNNING, PID/uptime/RAM/CPU/nhiệt độ/threads cập nhật ~2s; log hiện dòng `[BDSLoader]`; Stop → `exit_code` (0 bình thường / 7 nếu pairip strict chặn / 139/132 nếu crash trong `dlopen`) |
| 10 | Console | Tab Console: gửi `status`, `offsets`, `list`, `op Steve`, `gamemode creative Steve`, `time set day`, `say hi`; thử chip nhanh + history ↑/↓ | Có phản hồi JSON output; lệnh game báo "requires a live server bridge" (chưa có RPC bridge — đúng thiết kế) |
| 11 | Log viewer | Dashboard: lọc level/tag/text, Copy, Export | Copy vào clipboard; Export mở SAF `CreateDocument` ghi file `.txt`; auto refresh 2s bật/tắt được |
| 12 | Settings `server.properties` | Sửa form (vd `max-players=12`), Save, Validate, xem tab Backups → Restore | File trên `<base>/data/server.properties` đổi; backup `data/backups/server.properties.<ts>.bak` xuất hiện; validate bắt lỗi port 70000 / gamemode sai |
| 13 | Settings `bds_offsets.json` | Sửa `server_instance_initialize_server` thành hex sai → Validate báo lỗi; sửa đúng → Save; xem Backups | JSON hợp lệ mới ghi; backup `bds_offsets.json.<ts>.bak`; loader lần sau đọc offset mới |
| 14 | Import `.mcworld` | Tab Worlds & Packs → Import `.mcworld` mẫu | World xuất hiện `worlds/<tên>/level.dat`; bấm Set active → `level-name` đổi trong `data/server.properties` |
| 15 | Import `.mcpack`/`.mcaddon` | Import qua SAF | Pack nằm đúng `packs/resource_packs/<tên>` hoặc `packs/behavior_packs/<tên>`; toggle ON/OFF sửa `worlds/<active>/world_{resource,behavior}_packs.json`; bật requires restart |
| 16 | World backup/clone/rename/delete | Backup → Clone → Rename → thử Delete world đang active | Backup ở `backups/worlds/<tên>-<ts>`; Clone/Rename OK; xoá active bị chặn; Restore tạo `worlds/<tên>-restored-N` |
| 17 | Zip-slip | Import file zip có entry `../evil` (đổi đuôi `.mcworld`/không đuôi) | Báo lỗi "unsafe zip entry path"; không ghi ra ngoài cacheDir/base |
| 18 | `jni_gameactivity_host` (thực nghiệm) | Chọn mode `jni`, Start, theo dõi log | Có thể crash (SIGILL/SIGSEGV); daemon ghi `last_exit_code`; dùng `adb logcat -s BDSLoader` + `data/logs/loader.log` để xem crash guard; **không** dùng như chế độ mặc định |
| 19 | Khởi động lại daemon/app | Force-stop app rồi mở lại; `root_daemon.sh stop` rồi bấm Start root daemon trong app | Token/socket cũ được tái sử dụng; daemon restart sạch (unlink socket cũ), loader dừng graceful trước khi daemon thoát |
| 20 | Reboot | Khởi động lại máy, mở app | Daemon không tự chạy sau reboot (theo thiết kế); app báo offline → bấm Start root daemon (hoặc thêm init/Magisk service gọi `root_daemon.sh start` nếu muốn autostart) |

Ghi chú kiểm tra SELinux: nếu app không connect được socket trong `filesDir` dưới
Enforcing, xem `adb logcat -d | grep avc` (thường là `untrusted_app ... unix_stream_socket
connectto` tới domain của `su`), thêm rule Magisk hoặc chạy daemon trong domain phù
hợp; đây là giới hạn môi trường, không phải lỗi logic app.

## 6. UI features ↔ yêu cầu

| Yêu cầu | Nơi cài đặt |
|---|---|
| Start/Stop/Restart/Force-kill, PID, uptime, RAM/CPU/nhiệt độ | `DashboardScreen.kt` + `BdsRootClient.start/stop/restart/kill/status` |
| Log viewer realtime, lọc tag/level/text, Copy/Export | `DashboardScreen.kt` + `nativeFilterLog` + SAF `CreateDocument` |
| Console sender: `list/op/gamemode/time/say`, history ↑/↓, quick chips | `ConsoleScreen.kt` (history lưu SharedPreferences `bds_console`) |
| Settings Editor `server.properties` + `bds_offsets.json`: form + raw + validate + backup/restore | `SettingsScreen.kt` + 2 repository |
| Import `.mcworld/.mcpack/.mcaddon` qua SAF | `WorldImporter.kt` (copy URI → cacheDir → unzip safe → `COPYIN`) |
| Liệt kê/đổi active world; backup/clone/rename/delete world; bật-tắt pack | `WorldManager.kt`, `PackManager.kt`, `WorldsScreen.kt` |
| Root bridge socket + token, verify PID/token, fallback `su` chỉ để start daemon | `BdsRootClient.kt`, `RootLauncher.kt`, `root_daemon.sh` |
| `pairip_check` riêng + cảnh báo rủi ro + 2 chế độ có flag rõ ràng | `native_bds/loader/pairip_check.*`, `docs/NATIVE_APP_LIMITATIONS.md`, `DashboardScreen.kt` |

## 7. Giới hạn đã biết (tóm tắt)

- **Đường chạy server thật:** mode `helix` (**Helix 1.26.70 native ARM64**,
  NetherNet TCP 19132 + LAN UDP 7551, không còn box64) — đã chạy được trên
  RMX3235; client Bedrock 26.70 thật (`ItsDinhmcReal`) đã join thành công với
  `online-mode=false` (chưa test nhiều client). Giới hạn: Helix còn early dev
  (thiếu 8 lệnh gồm `/serveridentity`, plugin API chưa có, mobs đang test), console
  trả message key thô, chưa nạp resource/behavior pack, `online-mode=true` chưa
  test; boot ~8–9 s, RAM ~0,28–0,41 GB; tab Worlds & Packs đọc `<base>/worlds`
  (symlink → `helix/worlds`) còn `<base>/packs` chưa được Helix dùng. Xem
  `../native_bds/experiments/helix_native/README.md` (đường box64 ở mục dưới là
  lịch sử, đã bỏ).
- **Nhánh loader `libminecraftpe.so`** (`headless_loader`/`jni_gameactivity_host`)
  **chưa** chạy server thật: PairIP có thể crash trong `dlopen`, object graph
  `ServerInstance(0x3a0)`/`StartupArguments(>0x400)` chưa dựng được. Xem
  `../docs/NATIVE_APP_LIMITATIONS.md` và `../analysis/bootstrap_graph.md`.
- Với nhánh loader, console game commands chưa tác động game state (chưa có RPC
  bridge vào code server); với mode `helix`, Console ghi vào stdin Helix thật và
  trả về output mới trong log (vd `list`, `help` — dạng message key + params).
- `jni_gameactivity_host` là thực nghiệm, mặc định tắt.
- Đã test thực tế trên **RMX3235** (Android 11 / SDK 30, userspace 32-bit
  `armeabi-v7a`, Magisk root, SELinux Enforcing): APK universal cài đặt OK (uid
  10193), Dashboard báo `daemon OK`, Settings đọc `data/server.properties`,
  Worlds & Packs đọc active world `Bedrock level`, Console gửi lệnh qua rootd
  (`status` → `ERROR: loader is not running`), Start spawn loader 32-bit chạy
  tới bước thiếu lib game. Checklist mục 5 vẫn là quy trình kiểm chứng đầy đủ
  (các bước import world/pack, backup/restore, PairIP strict chưa chạy trên máy).
  (Kết quả kiểm chứng bản cập nhật mode `box64` 2026-12-31 ở cuối file.)
- ABI: APK chứa `arm64-v8a` + `armeabi-v7a`; loader/rootd build cho cả hai ABI
  (`dist/` và `dist/armeabi-v7a/`). Trên userspace 32-bit, server thật chạy bằng
  mode `helix`: daemon 32-bit fork/exec binary **Helix ARM64 tĩnh** (`helix` Go,
  không cần linker64/box64) trên kernel aarch64; còn nhánh `libminecraftpe.so`
  32-bit vẫn không chạy được vì repo chỉ có lib game bản `arm64-v8a`
  (`lib/arm64-v8a/`). `bds_offsets.json` cũng là offset của bản arm64-v8a. APK
  release mặc định chưa ký.
- Thử nạp lib `arm64-v8a` trên RMX3235 (userspace 32-bit) bằng bionic 64-bit
  Android 11 trích từ system image arm64 + loader `dist/` API 30: `dlopen` +
  1883 constructor + `dlsym` 4 export khớp offset thành công (`run_probe.sh`,
  exit 0). Từ 2026-12-31 `--jni-gameactivity` chạy sạch (rc=0,
  `JNI_OnLoad returned 0x0 (0)` với JNIEnv giả); `--run` vẫn SIGSEGV tại
  `+0xecca468` (cold trap, object graph zero); `--run --fake-context` (thực
  nghiệm) vượt trap đầu nhưng cần `args+0x348` + global `.bss` runtime
  `0x14177540/48/50`, hiện dừng ở cleanup `+0x8e60990`. Chi tiết ở
  `../native_bds/README.md` mục 2.1, `../analysis/bootstrap_graph.md` 2.7–2.9
  và `../docs/NATIVE_APP_LIMITATIONS.md`; runtime 32-bit/APK/daemon không đổi.

### Kết quả kiểm chứng bản deploy RMX3235 (2026-12-30)

- APK universal: `android_app/app/build/outputs/apk/debug/app-debug.apk`,
  17.314.914 B, SHA-256
  `B678C6F954D1963E6E1A304B4F12582ED417DA36C2F6F3B7355C7F51FA8D937A`;
  `aapt2`: `native-code: 'arm64-v8a' 'armeabi-v7a'`; `assets/root_daemon.sh`
  khớp SHA-256 `0a1323e4...6422d` với `scripts/root_daemon.sh`.
- Runtime `/data/local/tmp/native_bds` dùng `native_bds/dist/armeabi-v7a`
  (loader 594.216 B, rootd 534.920 B — ELF32 ARM, PIE); daemon chạy dưới root,
  socket/token trong `/data/data/com.bedrock.localbds/files/` (`srw-------` /
  `-rw-------`, owner uid 10193).
- Dashboard → Start (mode `headless_loader`): rootd spawn loader 32-bit, loader
  in `bds_android_loader 1.0.0 (armeabi-v7a headless loader, ARM (32-bit))`,
  đọc `bds_offsets.json`, dựng `Headless AppPlatform`, preload 4 stub rồi dừng
  với `target library not found: /data/local/tmp/native_bds/lib/libminecraftpe.so`
  (exit code 1) — đúng kỳ vọng do thiếu lib game 32-bit.
- Loader không còn link `-landroid`: bản đầu bị
  `CANNOT LINK EXECUTABLE ... cannot locate symbol "eglDestroySyncKHR" referenced by "/system/lib/libgui.so"`
  khi re-exec với `LD_LIBRARY_PATH` chứa `stubs/`; bỏ `-landroid` (loader không
  dùng symbol `libandroid` nào) đã hết lỗi.

### Kết quả kiểm chứng mode `box64` + server thật trên RMX3235 (2026-12-31)

- **APK**: `app-debug.apk` 17.765.021 B (build 20:15:05), SHA-256
  `6DB0E50C3E4D1FAC2172A53E9BC25B5987038F67D38B7852A512B5A8F5254CED`;
  cài đè `adb install -r -d` thành công, package `com.bedrock.localbds` uid 10193.
- **Thay đổi trong app**:
  - `DashboardScreen.kt`: mode chọn mặc định `box64` (`box64_bds (official BDS
    thật)`); `LaunchedEffect(status.loaderRunning, status.loaderMode)` đồng bộ
    lựa chọn theo loader đang chạy (vd khi BDS được start từ daemon/script);
    chip `box64` + mô tả/cảnh báo; vẫn giữ chip `headless_loader` và
    `jni_gameactivity_host`.
  - `bds_ctrl_jni.cpp`: parser log nhận thêm định dạng BDS
    `[YYYY-MM-DD HH:MM:SS:mmm LEVEL] message` → tag `BDS`, level dùng được cho
    filter; định dạng loader `[ts][LEVEL][TAG]` giữ nguyên.
  - `ConsoleScreen.kt`: ghi chú mới — mode box64 gửi lệnh vào stdin BDS và trích
    output mới từ log.
  - `root_daemon.sh` (assets + scripts + dist): nhận mode `box64`, `stop` chờ tối
    đa 45 s (450 × 0,1 s) để BDS lưu world rồi thoát.
- **Kiểm chứng UI** (uiautomator + `evidence/app_ui_*.xml` trong
  `../native_bds/experiments/bds_box64/evidence/`):
  - Dashboard: `daemon OK`, `loader RUNNING`, mode `box64_bds` được chọn, PID
    14710, RAM ~1,2 GB, `daemon pid 14655`, base `/data/local/tmp/native_bds`.
  - Console: bấm quick chip `list` → hiển thị `bds> list` +
    `[2026-12-31 13:16:57:192 INFO] There are 0/10 players online:` (BDS thật trả lời).
  - Settings: đọc `data/server.properties` (`server-name=Bedrock Android Box64`,
    `view-distance=4`, `level-name=Bedrock level`).
- **Daemon/BDS**: `bds_rootd` 1.1.0 (pid 14655) mode `box64`, BDS pid 14710
  (spawn 20:13:28 → `Server started.` 20:14:48), RakNet ping UDP 19140 từ
  Windows OK (protocol 898, MOTD `MCPE;Bedrock Android Box64;...`).
- **Chưa kiểm chứng**: client Minecraft Bedrock thật đăng nhập (mới ping),
  `online-mode=true`, đồng bộ world/pack giữa tab Worlds & Packs và
  `bdsbox/bds/`, Stop/Start trực tiếp bằng nút trong app khi BDS đang chạy
  (STOP đã test qua socket ở base test: ~7 s, exit 0, log `Quit correctly`).

### Kết quả kiểm chứng BDS 26.70 + dragonfly off + bds_rootd 1.2.0 + Console full (2026-12-31, đợt 2)

- **BDS 1.26.70.3** (game 26.70 "Deep Freeze", protocol 2259, Build ID 53798479,
  branch `r/26_u7`): tải từ URL chính thức `bedrock-server-1.26.70.3.zip`
  (101.997.733 B, SHA-256 `495b0440...560fb`), cài vào `bdsbox/bds/`; world cũ
  `Bedrock level` tự nâng cấp LevelDB khi mở. Bản cũ 1.21.130.4 giữ ở
  `bdsbox/bds_1.21.130.4/`.
- **Dragonfly tắt hẳn**: dừng supervisor + dragonfly, đổi tên
  `/data/adb/service.d/dragonfly.sh` → `dragonfly.sh.disabled` (dữ liệu
  `/data/adb/dragonfly/` còn nguyên); không còn tiến trình dragonfly, port
  19132/19133 free; BDS dùng lại cổng chuẩn `server-port=19132`.
- **NetherNet**: BDS 26.70 nghe TCP 19132 dual-stack (`/proc/net/tcp6 :4ABC
  LISTEN`) + UDP 7551 LAN discovery; `check_nethernet.py 192.168.1.234 19132`
  → `OK: TCP connect ... in 14.4–37.7 ms` (không có byte server trước client
  offer). RakNet UDP ping (`ping_bds.py`) không còn áp dụng.
- **APK**: `app-debug.apk` 17.765.021 B (build 20:51:50), SHA-256
  `AA074E473FEAB53FB46FF80707D0393159CFA2590ADC14251CC5C7EF1DD58E4E`, `adb install -r`
  thành công.
- **Thay đổi trong app**:
  - `ConsoleScreen.kt`: viết lại với 2 tab — **Live log** (mặc định): đọc
    `LOGTAIL 2000` mỗi 1,5 s, auto-refresh/auto-scroll (tắt được), tô màu theo mức
    log, hiển thị đủ từng dòng monospace; tab **Lệnh**: transcript + history +
    quick chips (`list`, `status`, `help`, `op`, `gamemode`, `time`, `weather`,
    `say`, `offsets`).
  - `BdsRootClient.kt`: `console()` 12 s, `stop()` 45 s, `restart()` 60 s.
  - `DashboardScreen.kt`: mô tả mode box64 cập nhật 1.26.70.3 / protocol 2259 /
    NetherNet TCP 19132 / khởi động ~6 phút.
- **Daemon 1.2.0** (`bds_rootd` armeabi-v7a 546.160 B, SHA-256 `652b85c5...0d713`;
  bản arm64 881.904 B, SHA-256 `19d281ca...71bd5`): `CONSOLE` gom toàn bộ output
  (im 500 ms / tối đa 8 s / 256 KiB, lọc ANSI), `STOP` chờ 30 s, `LOGTAIL` đọc tối
  đa 4 MiB cuối `loader.log`. Test: `CONSOLE help 2` trả đủ 10 dòng; `STOP` với BDS
  26.70: `Server stop requested` → `Quit correctly`, `exit_code=0` sau ~11,2 s.
- **Kiểm chứng UI** (uiautomator + `evidence/*_2670.xml`): Dashboard `daemon OK`,
  `loader RUNNING`, mô tả 1.26.70.3/NetherNet, `daemon pid: 32259`; Console tab
  Live log `Live log (306)`, `Loader RUNNING • mode box64`, hiển thị đủ output
  `list`/`help` nhiều dòng; tab Lệnh hiển thị `bds> list` + output.
- **Client thật join (online-mode=false)**: 21:11:39 `Player connected: ItsDinhmcReal`,
  21:12:06 `Player Spawned: ItsDinhmcReal`; `CONSOLE list` → `There are 1/10 players
  online:\nItsDinhmcReal` (`evidence/console_2670_list_onlineoff.txt`); app Live log
  hiển thị đủ các dòng player (`app_ui_console_live_2670_final.xml`); Dashboard PID
  17847, RAM 2246,7 MB, mode box64 (`app_ui_dashboard_2670_final.xml`).
- **online-mode=true thất bại**: BDS 26.70 đăng nhập được signaling service nhưng báo
  `ERROR Could not connect to Minecraft services. This is required to accept
  connections in online mode.` rồi `Server stop requested.` / `Quit correctly`, exit
  code 3 — server không nhận client. Đã trả `online-mode=false` (giữ
  `server-name=Dinhmc's Server`, `view-distance=16`), START 21:05:21 → `Server started.`
  21:10:51 (5p30s), BDS pid 17847, daemon 1.2.0 pid 32259.
- **Chưa kiểm chứng**: nhiều client cùng lúc, `online-mode=true` thành công, đồng bộ
  world/pack với tab Worlds & Packs.

### Kết quả kiểm chứng Helix 1.26.70 native ARM64 + bds_rootd 1.3.0 — bỏ box64 (2026-12-31, đợt 3)

- **Chuyển đổi**: dừng BDS 1.2.0 cũ (pid 17847) sạch; backup world BDS 26.70
  (`backups/bds2670_world_before_helix_20261231-213943.tar.gz`, 2.717.872 B) +
  config cũ (`server.properties.bds2670.20261231-213943`); đổi tên
  `bdsbox/arm64/box64` → `box64.disabled` (box64 không còn chạy được).
- **Helix**: binary tĩnh ARM64 58.327.200 B build bằng Go 1.27.5
  (`GOOS=linux GOARCH=arm64 CGO_ENABLED=0`, `-ldflags="-checklinkname=0 -s -w"`),
  commit `d750f8b9...` + patch repo `experiments/helix_native/patches/0001-save-identity-key-automatically.patch`
  (`conf.NetherNet.SaveIdentityKey = true`), sha256 `938507aa...37d9f1`; bản gốc
  chạy lúc join thử giữ ở `helix.v1`. Cài tại `/data/local/tmp/native_bds/helix/helix`;
  `<base>/worlds` → symlink `helix/worlds`; config `<base>/data/server.properties`
  (mẫu: `experiments/helix_native/server.properties.sample`, `level-type=vanilla`,
  `online-mode=false`, `server-port=19132`, `view-distance=16`, `max-players=10`).
- **World**: copy world BDS 26.70 vào `helix/worlds/Bedrock level`; Helix convert
  sang `.hx` (486 chunk, 14 MB, 1.292 block entity, 33 entity, 2 s), giữ bản BDS gốc
  (`Bedrock level-bds` → `backups/helix_bds_original/`); log
  `World opened ... new=false type=vanilla seed=4916548460936364551 spawn="[53 35]"`.
- **Daemon 1.3.0** (`native_bds/rootd/bds_rootd.cpp`, build lại cả 2 ABI):
  `--mode helix|headless|jni` (mặc định `helix`), `start_helix()` exec
  `helix -config <base>/data/server.properties` cwd `<base>/helix`, stdin pipe cho
  `CONSOLE`/`STOP` (STOP chờ 15 s), `RESTART`; đã xoá toàn bộ code/string mode
  `box64`. armeabi-v7a: 544.852 B, sha256 `261e7da4...b540`; arm64: 880.696 B.
  `root_daemon.sh` (4 bản copy giống nhau sha256 `0a25b809...8288d`): mode
  `helix|headless|jni`, default `helix`, tạo sẵn `helix/worlds`, stop chờ 45 s.
- **App**:
  - `DashboardScreen.kt`: mode mặc định `helix`; chip `helix_native (Helix 1.26.70)`,
    `headless_loader`, `jni_gameactivity_host` (bỏ chip/box64), mô tả Helix native /
    vanilla / convert / ~5–10 s / RAM thấp; `LaunchedEffect` sync mode từ
    `status.loaderMode` (`helix|headless|jni`).
  - `RootLauncher.kt`, `BdsRootClient.kt`, `Models.kt`: default `"helix"`.
  - `ConsoleScreen.kt`: hint stdin Helix.
  - APK debug universal 17.765.021 B (build 21:48),
    sha256 `49654871b4e09bd3981b5bee83b4a3923feea3503f7748570041710f01f80c3a`;
    `adb install -r` OK; UI dump: Dashboard `daemon OK`, `loader RUNNING`, mode
    `helix_native (Helix 1.26.70)` chọn sẵn, daemon pid 10751
    (`evidence/dashboard_helix.png`, `app_ui_helix_dashboard.xml`).
- **Kiểm chứng runtime**: `bds_rootd` 1.3.0 pid 10751 (`--mode helix --autostart`),
  `helix` pid 11499; TCP `[::]:19132` LISTEN + UDP `[::]:7551`; boot lần đầu
  14:44:33Z → `Server started` 14:44:42Z (~9 s, gồm convert 2 s), lần sau 14:45:29Z
  → 14:45:37Z (~8 s); RSS 283.800–410.668 kB, 16 thread, MemAvailable ~2,05–2,39 GB.
  `CONSOLE list` / `help` OK (help 46 dòng). `STOP` 14:45:23Z → exit 0 (~1 s,
  `ctl_response: "helix: sent 'stop' to server stdin"`), `START helix` 14:45:29Z mở
  lại world cũ. Sau khi client rời (14:59:06Z `Player disconnected`): `STOP` 15:00:18Z
  (exit 0) → `START helix` 15:00:23Z (pid 21387, binary mod lưu key: `server identity
  key generated and saved`, file `keys/server_identity_key.pem` 288 B mode 0600 sha256
  `a8cefb99...5d923b`) → **`RESTART helix` 15:00:39Z** (pid 21621, stop exit 0 + start,
  `World opened new=false`, `server identity key loaded` 15:00:47Z); RSS idle 78.016 kB,
  15 thread. `check_nethernet.py 192.168.1.234 19132` → TCP connect OK 236 ms.
- **Client thật**: `Player connected name=ItsDinhmcReal xuid=2535459810351338`
  14:46:03Z, `Player spawned` 14:46:14Z, vào `dimension=nether` 14:48:15Z;
  `CONSOLE list` → 1/10 (`ItsDinhmcReal`). World BDS 26.70 convert chơi được bằng
  client Bedrock 26.70 thật.
- **Bằng chứng**: `../native_bds/experiments/helix_native/evidence/`
  (`device_state.txt`, `status.json`, `console_list.json`, `loader.log`,
  `rootd_tail.log`, `helix_build_info.txt`, `dashboard_helix.png`,
  `app_ui_helix_dashboard.xml`, `app_ui_helix_dashboard_texts.txt`).
- **Chưa kiểm chứng / giới hạn**: chưa test STOP lúc đang có player (lần STOP
  15:00:18Z làm sau khi client đã tự rời), chưa test `online-mode=true`, nhiều client,
  pack/resource pack (Helix chỉ đọc function + NPC dialogue từ behavior pack; resource
  pack chưa gửi; app chưa nối `<base>/packs` vào Helix — xem đợt 4), các lệnh còn thiếu
  của Helix (8 lệnh gồm `/serveridentity`), so sánh mobs/redstone/farming với BDS.

### Kết quả kiểm chứng Export `.mcworld` + bds_rootd 1.4.0 + Helix patch 0002 (2027-01-01, đợt 4)

- **Helix patch 0002** (`../native_bds/experiments/helix_native/patches/0002-console-export-bds-command.patch`,
  `cmd/helix/console.go`): lệnh console nội bộ `__bds_export <dst>` → `bds_export_start` →
  `srv.ExportBDS(dst, nil)` (server vẫn chạy) → `bds_export_ok/failed` → `debug.FreeOSMemory()`.
  Binary `helix-arm64-export` (patch 0001 + 0002) 58.327.200 B, sha256
  `bd6d95c0...f016f21c`, đã deploy lên `/data/local/tmp/native_bds/helix/helix` (bản chỉ
  0001 giữ ở `helix.v2-identity` sha256 `938507aa...37d9f1`).
- **Daemon 1.4.0**: lệnh `EXPORTBDS <world_folder>\t<dest_abs.mcworld>`; live (world active
  + server chạy) gửi `__bds_export <staging>` qua stdin, poll `loader.log` tìm
  `bds_export_ok/failed` (timeout 240 s); offline (world khác/server dừng) chạy
  `helix -config <tmp> -export-bds <staging> -memwatch-dir=`; ZIP store-only tự viết
  (CRC32, `level.dat` ở gốc, tên UTF-8 `/`, từ chối symlink, ZIP32 < 4 GiB), chown app
  uid/gid + chmod 0600 cho file trong app sandbox; staging `<base>/exports/.stage-*` tự dọn.
  armeabi-v7a 587.384 B sha256 `97db36c9...7b0f9` (deploy), arm64 923.456 B sha256
  `66e4e0c0...da0ce`.
- **App**:
  - `BdsRootClient.exportBds(worldFolder, destAbsPath)` → `requestSync("EXPORTBDS <folder>\t<dest>", 300000)`.
  - `WorldManager.exportMcWorld(folder, destFile)` → gọi `exportBds`, trả JSON + `cache_file`.
  - `WorldsScreen.kt`: nút **Export .mcworld** mỗi world → `CreateDocument("application/octet-stream")`
    gợi ý `<folder>-<yyyyMMdd-HHmmss>.mcworld` → `exportMcWorld` ghi `cacheDir/exports/<tên>`
    → copy 256 KiB sang SAF Uri → xoá file cache; trạng thái `exporting`/`exportingFolder`
    (đổi nút `Exporting…`, disable Import/Refresh/Backup/Clone/Rename/Delete/pack toggle),
    dòng trạng thái + Toast kết quả; ghi chú live/offline trong màn hình.
  - APK debug universal 17.765.021 B (build 2027-01-01 06:57), sha256
    `e07931ec45cb5efad504da7bc3bd0ffa8e1d074152151a4d16cb9916e2ec7cbf`; cài đặt OK.
- **Kiểm chứng production** (0 player, rootd 1.4.0 pid 31677 + helix pid 6019):
  - Live export 1 (06:59:53→07:00:06): rootd `duration_ms=12747`, loader `bds_export_ok
    time=12.011s`, file `/sdcard/Download/Bedrock level-20270101-065937.mcworld` 60.389.908 B
    sha256 `598a148b...7bfb0b`; `testzip() = None`, 9 entry (level.dat ở gốc, db/ LevelDB,
    levelname.txt), `levelname.txt = 'Bedrock level'`. RSS sau export 577.832 kB.
  - Thêm `debug.FreeOSMemory()` → build/deploy/RESTART → live export 2 (07:06:56→07:07:08):
    loader `time=10.94s`, rootd `duration_ms=11723`, file `Bedrock level-20270101-070644.mcworld`
    60.389.908 B sha256 `7e33d5b0...48a5d5`, `testzip() = None`; **RSS sau export 120.016 kB**
    (10 s và 3 phút sau vẫn 120.016 kB), server vẫn chạy pid 6019.
  - UI: `Export .mcworld` → SAF picker (Downloads, tên gợi ý đúng) → `Exporting…` → dòng
    `Đã export 'Bedrock level' → .mcworld (57.6 MB, live, server vẫn chạy, 12.7s, 9 file)`;
    cache app + staging rỗng sau export.
  - Test cô lập trước đó: live 10,1 s; world không tồn tại / đuôi sai → JSON lỗi đúng; STOP
    rồi export offline 9,8 s; export world khác khi server đang chạy 10,7 s.
- **Bằng chứng**: `../native_bds/experiments/helix_native/evidence/` (`device_state_export.txt`,
  `rootd_1.4.0_build_info.txt`, `helix_export_build_info.txt`, `export_test_results.txt`,
  `export_zip_listing.txt`, `loader_export.log`, `rootd_export.log`, `export_ui_{picker,exporting,done}.png`,
  `app_ui_export_{worlds,picker,exporting,done}.xml`, `app_ui_export_texts.txt`).
- **Chưa kiểm chứng / giới hạn**: export lúc đang có player online (mới test 0 player), world
  > ~2 GB (ZIP32 4 GiB), đĩa đích đầy, hủy giữa lúc export, mở lại `.mcworld` trực tiếp bằng
  client Bedrock; rootd đơn luồng nên STATUS/CONSOLE bị chờ ~10–15 s trong lúc export.
  Custom plugin: Helix **chưa có** plugin runtime/WASM/Script API (chỉ Go plugin compile cứng
  vào binary; `builtins()` hiện chỉ `chat`); behavior pack chỉ nạp function + NPC dialogue
  theo `world_behavior_packs.json` từ `<world>/behavior_packs` / `<cwd>/behavior_packs` /
  `development_behavior_packs` (cwd `<base>/helix`) — từ đợt 5 đã nối symlink
  `<base>/helix/behavior_packs -> <base>/packs/behavior_packs` và đã test Helix nạp 2 BP;
  resource pack (`network.Config.Packs`) không được `cmd/helix` set.

### Kết quả kiểm chứng sửa import pack + bds_rootd 1.4.1 (2027-01-01, đợt 5)

- **Nguyên nhân lỗi import** (`/sdcard/Download/Quick Share/`):
  - VeinMiner `...Collected_PoplarFixed.mcaddon` (314.379 B) là ZIP dạng **thư mục**
    (`VeinMiner_BP/manifest.json`, `VeinMiner_RP/manifest.json`), không có `.mcpack` lồng;
    `WorldImporter.importMcAddon` cũ chỉ tìm `.mcpack` → `No .mcpack entries found in .mcaddon`.
  - ZenXveda `...Pro_v2.0.7.mcaddon` (32.996 B) có 2 `.mcpack` lồng (BP + RP) nhưng
    `header.name` chứa `§` + khoảng trắng (`§l§bZenXveda §aJava Regeneration §6Pro BP/RP`);
    rootd 1.4.0 `COPYIN` tách tham số theo khoảng trắng → dest bị cắt tại khoảng trắng đầu,
    mọi file dồn vào file rác `packs/behavior_packs/§l§bZenXveda` (944 B) /
    `packs/resource_packs/§l§bZenXveda` (11.363 B), thư mục pack rỗng.
  - Cùng lỗi tiềm ẩn ở `WRITE`/`RENAME`/`COPY`/`EXPORT` (vd. `worlds/Bedrock level/...`).
- **Đã sửa**:
  - `native_bds/rootd/bds_rootd.cpp` → **1.4.1**: `split_pair` ưu tiên TAB (`\t`), fallback
    whitespace cũ, cho `WRITE/RENAME/COPY/COPYIN/EXPORT` (`EXPORTBDS` vốn đã TAB).
    armeabi-v7a 587.992 B sha256 `08fa5a0b...b96c68b` (deploy + backup
    `backups/bds_rootd_1.4.0.bak` sha256 `97db36c9...7b0f9`), arm64 924.096 B sha256
    `62d5da08...5c96e05`.
  - `BdsRootClient.kt`: chặn `\n`/`\r`; gửi TAB cho 5 lệnh trên.
  - `WorldImporter.kt`: `importMcAddon` nhận cả `.mcpack` lồng lẫn pack dạng thư mục
    (`findPackDirs` tìm thư mục có `manifest.json`); `importPackDir`; `cleanPackName` bỏ
    `§.`/control chars + gộp khoảng trắng; `sanitizeEntryName`; strip BOM manifest.
    `JsonExt.parseJsonObject` strip BOM; `PackManager` bỏ `§.` khi hiển thị tên.
  - `root_daemon.sh` (4 bản copy, sha256 `6a6806a8...f91eeda`): `ensure_layout` khi
    `MODE=helix` tạo symlink `<base>/helix/behavior_packs -> <base>/packs/behavior_packs`.
  - APK debug universal 17.765.021 B (build 2027-01-01 07:27:22), sha256
    `a7fac7c60068d2769277fdb53d8d0da07eadce9df376eb337215e94190ea31e8`; `adb install -r` OK;
    `assets/root_daemon.sh` trong APK sha256 `6a6806a8...f91eeda`.
- **Kiểm chứng**:
  - Cô lập rootd 1.4.1: PING → `1.4.1`; MKDIR/COPYIN/LIST/READ với `§l§bVein Miner BP`
    bằng TAB OK; COPYIN legacy OK; WRITE TAB `worlds/Bedrock level/test.txt` + legacy OK;
    RENAME/COPY/EXPORT TAB cho path có khoảng trắng OK (`out file.txt`).
  - Production (rootd 1.4.1 pid 20154, helix pid 29947, 0 player): xoá 4 mục pack hỏng;
    UI import VeinMiner → BP `Vein Miner + Tree Capitator` (4 file) + RP (19 file); UI
    import ZenXveda → BP `ZenXveda Java Regeneration Pro BP` (4 file, tên sạch) + RP (13
    file); không còn file rác `§l§bZenXveda`. Bật 4 pack ON → `world_behavior_packs.json`
    (`58f06f71...` [1,1,0] + `3f0dbd1d...` [2,0,7]) + `world_resource_packs.json`
    (`4b1e2871...` [1,1,0] + `6504f45a...` [2,0,7]) ghi đúng trong `worlds/Bedrock level/`.
  - `RESTART helix` (07:38, 0 player) → `loader.log`: `Behaviour pack` place=0
    `Vein Miner + Tree Capitator` id `58f06f71-ea71-423d-a6cc-1b40fdf015f9` v1.1.0 path
    `behavior_packs/Vein Miner + Tree Capitator`; place=1 `§l§bZenXveda §aJava Regeneration
    §6Pro BP` id `3f0dbd1d-4698-4d86-98d0-1c7820e47ff9` v2.0.7 path
    `behavior_packs/ZenXveda Java Regeneration Pro BP`; `World opened` (`new=false`,
    `type=vanilla`), `Server started`, không cảnh báo; `CONSOLE list` 0 player.
- **Giới hạn**: VeinMiner + ZenXveda đều dùng Script API `@minecraft/server` (1.14.0 /
  2.1.0, module `script`) — Helix chưa có script engine nên **không có hiệu ứng
  veinminer/regeneration thực sự trong game**; pack chỉ hiện/toggle/được nạp metadata.
  Resource pack chưa được gửi cho client. Pack chỉ gồm functions + NPC dialogue mới có
  tác dụng thật.
- **Bằng chứng**: `../native_bds/experiments/helix_native/evidence/` (`pack_import_test_results.txt`,
  `rootd_1.4.1_build_info.txt`, `pack_import_rootd_parse_test.txt`, `device_state_packs.txt`,
  `pack_import_{vein,zen,enabled}_ui.png`, `app_ui_packs_enabled.{xml,txt}`).

### Kết quả kiểm chứng plugin Go `localmods` + Helix patch 0003 (2027-01-01, đợt 6)

- **Vì sao**: 2 behavior pack VeinMiner + ZenXveda cần Script API `@minecraft/server`
  nhưng Helix d750f8b9 chưa có script engine. Đã viết plugin Go `plugin/localmods` (8 file
  `.go` gồm test) port trung thực hành vi 4 file JS (`VeinMiner` 1.1.0: sneak + đúng tool,
  giới hạn 128 quặng/đất, 640 cây, 96 cây trồng, 768 leaf, drops/XP/Fortune/Silk Touch/
  durability/Unbreaking, actionbar + sound, tree capitator + leaf cleanup theo đợt;
  `ZenRegeneration` 2.0.7: heal theo saturation/hunger giống JS, actionbar `!zxsat.<sat>` +
  flash mã màu, heartbeat 20 tick, tắt `NaturalRegeneration`) và đăng ký trong
  `cmd/helix/main.go` → **plugin Go biên dịch cứng vào binary**, không phải Script API,
  không phải plugin nạp động/WASM.
- **Patch/build**: `../native_bds/experiments/helix_native/patches/0003-compiled-localmods-plugins.patch`
  (3.539 dòng, áp sạch trên nền 0001+0002). Binary `helix-arm64-localmod` 58.392.736 B,
  sha256 `08423f15d041ee438002e64202bc755345455329578d5148f3a61fbe746ec083`, cùng flag
  build như bản trước (`CGO_ENABLED=0 GOOS=linux GOARCH=arm64 -ldflags="-checklinkname=0 -s -w"`).
- **Test**: `go test ./plugin/localmods` **31/31 test PASS** (unit bảng/logic, playertest
  cho veinminer/crops/soils/durability/enchant/tree/leaf cleanup và regen, servertest cho
  2 plugin trên server thật: `PluginOn`, `NaturalRegeneration=false` kể cả khi bị bật lại,
  disable/enable), `go vet` sạch, `gofmt -l` rỗng.
- **Deploy production** (RMX3235, 08:49 +07): backup bản 2 patch cũ
  `backups/helix_patch0001_0002_export.bak` (`bd6d95c0...f016f21c`), cài binary mới vào
  `/data/local/tmp/native_bds/helix/helix`, `RESTART helix` qua rootd 1.4.1 (pid 20154) →
  helix pid 6602. Loader.log: `Plugin enabled plugin=VeinMiner version=1.1.0`,
  `chain mining active plugin=VeinMiner features="vein miner, tree capitator, leaf cleanup"`,
  `Plugin enabled plugin=ZenRegeneration version=2.0.7`, `regeneration active
  plugin=ZenRegeneration cooldown_ticks=12 natural_regeneration=false`, `Server started`;
  0 dòng WARN/ERROR; 0 player; RSS ~96.864 kB sau 161 s.
- **Giới hạn**: **chưa test in-game với client Bedrock thật sau deploy** (chưa có player
  vào từ 08:49); đây là hiệu ứng từ plugin Go nhúng trong binary Helix, **không phải Script
  API** — 2 pack gốc vẫn chỉ nạp metadata, script JS không chạy; resource pack vẫn chưa gửi
  cho client; chưa test disable/enable plugin trên production, nhiều player, hay hiệu năng
  chuỗi lớn. App/APK không đổi (vẫn bản build 07:27 sha256 `a7fac7c6...ea31e8`).
- **Bằng chứng**: `../native_bds/experiments/helix_native/evidence/`
  (`localmods_helix_build_info.txt`, `localmods_helix_test_results.txt`,
  `localmods_helix_deploy_evidence.txt`).

### Kết quả kiểm chứng đợt 7 — RP gửi client, LAN discovery/join, sapling dark oak, pack list `-bds` (2027-01-01)

- **Patch Helix mới** (đều LF, không BOM; 0001 vẫn có BOM+CRLF như cũ):
  `0004-send-resource-packs-to-clients.patch` (28.887 B, `9ae83342...012b76`),
  `0005-lan-discovery-reliable-signals.patch` (70.954 B, `98a1edc2...6be896c`),
  `0006-dark-oak-sapling-chance.patch` (2.662 B, `1c676d7f...02c33b00`),
  `0007-allow-anonymous-offline-lan-offers.patch` (905 B, `43c3f67b...ea1909`),
  `0008-read-pack-lists-from-kept-bds-world.patch` (5.542 B, `0189cd6d...a83d8e`).
  Tất cả áp sạch tuần tự 0001 → 0008 trên worktree sạch HEAD `d750f8b9`.
- **Binary `helix` hiện tại**: 58.458.272 B, sha256
  `decdd6f722577e0a7e20f16e8b08f1d724370cdd6f4db82d5c7f4019bbaa0e2e` (patch 0001..0008,
  deploy 10:37 +07, `RESTART helix` → `Server started` 03:41:45.330Z); server 1.26.70 thật
  đã **hiện trên tab Worlds** của client 1.26.71 và **join qua LAN được** (03:18:55–03:19:06Z
  trên bản 0007: `offered packs=2 required=true` → `downloaded packs=2` → `loaded packs=2`
  → `Player connected` → `Player spawned`), nhận đủ RP ZenXveda 2.0.7 + VeinMiner 1.1.0
  (join thật 02:42:10Z/02:53:45Z trên bản 0004; bản 0008 đọc `world_*_packs.json` từ
  `worlds/SinhTon-bds/` sau khi xoá 2 file copy tay khỏi `worlds/SinhTon`); sapling dark oak
  tăng 0.05 → 0.10 (patch 0006).
- **`root_daemon.sh` mới**: 4 bản copy (`scripts/`, `app/src/main/assets/`, `native_bds/dist/`,
  `native_bds/dist/armeabi-v7a/`), 11.173 B, sha256
  `0a5c0f7d0642cd4c8d503c3801cb804f67324b3b3f78be2a47f4442c317de381` — thêm symlink
  `<base>/helix/resource_packs -> <base>/packs/resource_packs` cạnh symlink `behavior_packs`.
- **APK build lại 10:45 +07** (`assembleDebug --no-daemon --offline`, NDK
  `...\Temp\opencode\ndk\android-ndk-r27c`): 17.765.021 B, sha256
  `8fafa234285427f0a34466d4dd5394c661a0844d4aaf289319573a564dbfe481`; trong APK có
  `assets/root_daemon.sh` 11.173 B sha `0a5c0f7d...`, `lib/arm64-v8a/libbds_ctrl_jni.so`
  445.744 B, `lib/armeabi-v7a/libbds_ctrl_jni.so` 270.376 B, `testzip() = None`. Chưa
  `adb install` bản mới này; bản đang cài trên máy vẫn là build 07:27 `a7fac7c6...ea31e8`.
- **Giới hạn**: chưa có client thật join lại sau 03:41:45Z trên binary 0008; chưa xác nhận
  trong game UI ZenXveda (saturation HUD `!zxsat.*`, heart flash), nút VeinMiner (quick swap/
  craft/trade/stonecutter), vein miner/regen thực tế và rơi sapling dark oak; Script API vẫn
  chưa có trong Helix (hiệu ứng đến từ plugin Go `localmods`, không phải script JS).
- **Bằng chứng**: `../native_bds/experiments/helix_native/evidence/`
  (`resourcepack_helix_{build_info,test_results,deploy_evidence}.txt`,
  `lan_sapling_helix_{build_info,test_results}.txt`,
  `lan_join_helix_{build_info,test_results,deploy_evidence}.txt`).

### Kết quả kiểm chứng đợt 8 — Off-hand Parity, experiment trong StartGame, mob-spawning/farm sắt, Live (world) (2027-01-01 12:13–13:10 +07)

- **Patch Helix 0009**: `0009-offhand-parity-experiments-live-settings.patch` (58.747 B,
  sha256 `e3fb0dc1949f6a3bb82b74c68006f5376ccfff4104a81fd3fdbf62aa6b3053f8`, LF no BOM, 49
  file +536/−99, áp sạch trên nền 0001..0008). Nội dung: experiment Off-hand Parity +
  Nether Spawning Balance gửi trong StartGame/ResourcePackStack, offhand dùng được (đặt
  block, ăn/uống, rìu, xô, nỏ/cung/trident/khiên, giáp, armor stand...), đổi main ↔ offhand
  (F / nút mặt trái), `mob-spawning` mặc định true (`config.go`), `/changesetting
  mob-spawning true|false` realtime.
- **Binary `helix` hiện tại**: 58.523.808 B, sha256
  `21939eda572c4d775319166cb46fe82ca5e7d7fab94dde328bf2f186e049b07d`, deploy + `RESTART
  helix` 12:13 +07 → loader_pid 28225, log `Experiments enabled="[nether_spawning_balance
  offhand_parity]" previously_toggled=true`, `Server started` 05:14:02.835Z.
- **Farm sắt**: nguyên nhân `server.properties` thiếu key `mob-spawning` (Helix cũ mặc định
  false → `NoMobSpawning` → không mob spawn tự nhiên) + world `SinhTon` để
  `difficulty=peaceful` trong `level.dat`. Đã thêm `mob-spawning=true`, đổi `difficulty=easy`
  realtime (giữ `tick-distance=4`), backup `server.properties.before_0009`.
- **App tab Settings → Live (world)** (`LiveSettingsScreen.kt`, tab thứ 3 trong
  `SettingsScreen.kt`, hàng chip cuộn ngang): gửi lệnh console thật qua `BdsRootClient.console`
  — Difficulty (`/difficulty <d>` + lưu `difficulty`), Natural mob spawning
  (`/changesetting mob-spawning` + lưu `mob-spawning`), Simulation distance 4–12
  (`/simdistance N` + lưu `tick-distance`), Allow cheats (`/changesetting allow-cheats` +
  lưu `allow-cheats`), 10 gamerule (đọc `/gamerule` list, đổi `/gamerule <rule> true|false`),
  nút time/weather, lệnh console bất kỳ, nút Làm mới (STATUS + server.properties + gamerule +
  simdistance), log OK/Lỗi + tóm tắt output. `ServerPropertiesRepository` thêm `mob-spawning`
  vào `COMMON_KEYS` + `DEFAULT_TEMPLATE`, nhãn difficulty ghi rõ live ở tab Live.
- **APK build lại 12:30:11 +07** (`gradle 8.7 --no-daemon --offline assembleDebug`): 17.765.021 B,
  sha256 `c50117fc8b876c405883cb2f35beb6d6c441eb5906734780b7839c47604db84a`; `classes7.dex`
  656.864 B chứa `"Live (world)"`, `"changesetting mob-spawning"`, `"overrides"`;
  `assets/root_daemon.sh` 11.173 B sha `0a5c0f7d...`, native libs không đổi. **Đã cài lên
  máy lúc 13:03:45 +07** (`adb install -r -d`, `lastUpdateTime=2027-01-01 13:03:45`; trước
  đó adb `192.168.1.234:37245` offline từ 12:14 +07); bản cài trước là 07:27
  `a7fac7c6...ea31e8`.
- **Kiểm lại trên máy 13:02–13:10 +07** (máy tự online lại, user không đụng gì, không
  reboot, helix pid 28225 vẫn chạy từ 12:13): console `gamerule doMobSpawning` = `true`,
  `gamerule` list đủ, `simdistance` = 4 chunks, `changesetting mob-spawning false/true` +
  `changesetting allow-cheats true` OK, `difficulty easy` → `commands.difficulty.success
  [EASY]` (`difficulty` không có dạng query — báo syntax, bình thường); `level.dat`
  `Difficulty=1` (easy), `domobspawning=1`, `showcoordinates=1`, `serverChunkTickRange=4`,
  experiments đủ 4 key. **Test UI thật tab Live** (ADB tap + `uiautomator dump`): mở tab →
  "Helix đang chạy" + "props đã tải", refresh gọi `/gamerule` + `/simdistance` (log
  06:04:55Z), difficulty chip `easy` OK (log 06:06:17Z), gamerule `showCoordinates`
  false→true OK (log 06:05:46Z/06:05:59Z, trả lại true), switch mob-spawning off→on OK + tự
  lưu `mob-spawning=false/true` vào server.properties (log 06:06:28Z/06:07:20Z, backup
  `server.properties.20270101-130629.bak`/`...130721.bak`), lệnh tự nhập `simdistance` OK
  (log 06:09:31Z), lệnh gõ sai hiện đúng `Lỗi` + `commands.generic.syntax`. `RESTART
  helix` 13:10:32 → helix pid 19600, log `Experiments enabled="[nether_spawning_balance
  offhand_parity]"`, `World opened ... name=SinhTon new=false`, `Server started`
  06:10:41Z; sau restart `list` 0/10, `doMobSpawning=true`, `simdistance` 4.
- **Giới hạn**: chưa có client Bedrock thật join sau deploy 0009 để thử offhand (F / nút
  mặt trái, HUD, đặt block/ăn/rìu/khiên từ tay trái — mới unit test) và chưa quan sát
  mob/golem/dân làng spawn thực tế quanh farm (lúc kiểm 0 player online nên chunk chưa
  tick); chưa test allow-cheats switch qua UI (console đã test); chưa có ảnh chụp màn hình
  (chỉ dump XML); app không có nút đổi experiment (đọc từ `level.dat`); `/difficulty` không
  có query trong Helix nên difficulty hiển thị lấy từ key `difficulty` trong
  server.properties do app đồng bộ.
- **Bằng chứng**: `../native_bds/experiments/helix_native/evidence/`
  (`offhand_settings_helix_build_info.txt`, `offhand_settings_helix_test_results.txt`,
  `offhand_settings_helix_deploy_evidence.txt`, `offhand_settings_apk_build_info.txt`,
  `offhand_settings_device_recheck.txt`, `app_ui_live_tab.xml`,
  `app_ui_live_mobspawning_on.xml`, `app_ui_live_custom_ok.xml`, `app_ui_live_texts.txt`).
