# Giới hạn & rủi ro của native app (Android APK điều khiển Bedrock local server)

Tài liệu này ghi trung thực những gì **đã kiểm chứng** và những gì **chưa thể
làm an toàn** trong bộ mã nguồn này. Đọc kỹ trước khi cài APK lên máy root.

> **Cập nhật 2027-01-02 — tự động bật Off-hand Parity cho mọi world Helix.** Source Helix
> (`helix/world/open/world.go`) tự động bật `offhand_parity` cùng 2 key sentinel
> `experiments_ever_used` và `saved_with_toggled_experiments` (`uint8(1)`) trong `level.dat`
> khi mở world mới hoặc world đã có, giữ nguyên các experiment khác, lưu ngay khi mở (nếu lưu
> lỗi chỉ cảnh báo và vẫn bật cho phiên chạy hiện tại). Nhờ đó client nhận `offhand_parity`
> enabled trong StartGame/ResourcePackStack mà không cần sửa `level.dat` hay bật trong app.
> Có test cho world mới, world cũ (kể cả `offhand_parity:0`), bảo toàn experiment khác, mở lại
> idempotent, StartGame và ResourcePackStack. **Chưa build/deploy binary mới lên máy**; cần
> build lại Helix ARM64 và test client thật sau khi merge (mục offhand phía dưới là lịch sử
> kiểm tra trước thay đổi này).
>
> **Cập nhật 2027-01-01 (đợt 8) — Off-hand Parity + farm sắt + Live settings (patch 0009, 12:13–13:10 +07).**
> Binary `helix` trên máy là **patch 0001..0009** (58.523.808 B, sha256
> `21939eda...49b07d`, deploy 12:13 +07, backup `helix_patch0001_0008_lanjoin.bak`):
> `DefaultConfig()` `MobSpawning: true`; `/changesetting mob-spawning true|false` realtime;
> đọc experiment `offhand_parity` / `nether_spawning_balance` từ `level.dat`, gửi trong
> StartGame/ResourcePackStack; offhand parity (đặt block/ăn/rìu/xô/nỏ/cung/khiên/giáp từ tay
> trái, đổi main↔offhand bằng F / `PlayerActionSwapOffhand`, đánh vẫn main hand).
> `server.properties` trên máy thêm `mob-spawning=true`, `difficulty=easy`, giữ
> `tick-distance=4`. **Đã kiểm lại trên máy 13:02–13:10 +07** sau khi Wi-Fi ADB tự online
> lại (user không đụng gì, máy không reboot, helix pid 28225 chạy liên tục): console
> `gamerule doMobSpawning` = `true`, `simdistance` = 4 chunks, `gamerule` list đủ;
> `level.dat` `Difficulty=1` (easy), `domobspawning=1`, experiment đủ
> (`offhand_parity:1`, `nether_spawning_balance:1`); APK 12:30 +07 (17.765.021 B, sha256
> `c50117fc...04db84a`) **đã cài 13:03:45 +07** và test UI thật tab Settings → Live (world)
> qua ADB + uiautomator dump (refresh, difficulty, gamerule showCoordinates false→true,
> switch mob-spawning off→on + lưu server.properties, lệnh tự nhập); `RESTART helix` 13:10
> → helix pid 19600, `Experiments enabled`, `World opened SinhTon new=false`, `Server started`
> 06:10:41Z; sau restart vẫn `doMobSpawning=true`, `simdistance` 4. **Giới hạn còn lại**:
> chưa có client Bedrock thật join sau deploy 0009 để xác nhận offhand (F, HUD, đặt
> block/ăn/rìu/khiên từ tay trái) và quan sát mob/dân làng/golem spawn thực tế gần farm
> (lúc kiểm 0 player online nên chunk chưa tick); app chưa có nút đổi experiment (phải sửa
> `level.dat`); chưa test allow-cheats switch qua UI (console đã test). Chi tiết + evidence:
> `offhand_settings_device_recheck.txt`, `app_ui_live_*`, `offhand_settings_helix_*`.
>
> **Cập nhật 2027-01-01 (đợt 7) — gửi resource pack (0004), LAN discovery + sapling dark oak (0005/0006), join LAN offline (0007), pack list từ `<world>-bds` (0008).**
> Binary Helix hiện tại là **patch 0001..0008** (58.458.272 B, sha256 `decdd6f7...aa0e2e`, deploy
> 10:37 +07, `RESTART helix` 10:41 +07): (1) patch 0004 set `network.Config.Packs` + luồng gửi
> ResourcePacksInfo/Stack/Download + `server/pack/resource.go` → client thật nhận đủ 2 RP
> (`offered`/`downloaded`/`loaded packs=2`, required=true); (2) patch 0005 thay LAN discovery
> bằng subpackage `server/network/lan` có ReliablePacket + AcknowledgementPacket (client
> 1.26.70+ gửi packet ID 3, bản cũ log `decode: unknown packet ID: 3` nên server không hiện ở
> tab Worlds); probe UDP 7551 OK; (3) patch 0006 tăng `darkOakSaplingChance` 0.05 → 0.10 cho
> `minecraft:dark_oak_leaves`; (4) patch 0007 `AllowAnonymous = !OnlineMode` → join thật qua
> LAN từ tab Worlds thành công 03:18:55–03:19:06Z (`packs=2`, `Player connected`, `Player
> spawned`; trước đó bị chặn `anonymous identity not allowed [signaling with code 37]`);
> (5) patch 0008 đọc `world_{resource,behavior}_packs.json` từ `<world>-bds` khi world Helix
> không có → xoá file copy tay khỏi `worlds/SinhTon`, `RESTART helix` 03:41:36Z vẫn log
> `Resource pack` + `Behaviour pack` place=0/1 rồi `Server started` 03:41:45.330Z. APK rebuild
> 10:45 +07 (sha256 `8fafa234...bfe481`) đóng gói `root_daemon.sh` mới (sha256 `0a5c0f7d...317de381`,
> thêm symlink `helix/resource_packs`). **Giới hạn**: chưa có client thật join lại trên binary
> 0008 (lần join LAN thật gần nhất ở binary 0007); chưa xác nhận UI/hiệu ứng RP trong game và
> chưa test rơi sapling dark oak thực tế; Script API vẫn chưa có trong Helix (hiệu ứng đến từ
> plugin Go `localmods`). Chi tiết: mục 4c, `native_bds/experiments/helix_native/README.md`
> (mục 2, 2b, 8), evidence `resourcepack_helix_*`, `lan_sapling_helix_*`, `lan_join_helix_*`.
>
> **Cập nhật 2027-01-01 (đợt 6) — plugin Go `plugin/localmods` biên dịch vào Helix (patch 0003).**
> Vì 2 pack VeinMiner + ZenXveda dùng Script API mà Helix chưa có, đã viết **plugin Go**
> `plugin/localmods` port hành vi 4 file JS (`VeinMiner` 1.1.0: vein miner + tree capitator +
> leaf cleanup; `ZenRegeneration` 2.0.7: hồi máu theo saturation/hunger + actionbar HUD, tắt
> `naturalRegeneration`) và biên dịch cứng vào binary `helix` (patch 0003, 58.392.736 B, sha256
> `08423f15...6ec083`; backup bản 0001+0002 tại `backups/helix_patch0001_0002_export.bak`).
> Đã deploy 08:49 +07 và `RESTART helix`: log `Plugin enabled plugin=VeinMiner version=1.1.0`,
> `Plugin enabled plugin=ZenRegeneration version=2.0.7`, `Server started`, 0 lỗi. Test:
> `go test ./plugin/localmods` 31/31 PASS. **Giới hạn**: đây là plugin Go nhúng trong binary,
> **không phải Script API** — script JS của 2 pack vẫn không chạy; **chưa test in-game với
> client Bedrock thật sau deploy**; RP lúc đó chưa gửi cho client (đợt 7 đã gửi qua patch
> 0004/0008 — xem đợt 7 ở trên). Chi tiết: mục 4c và
> `native_bds/experiments/helix_native/README.md` (mục 2b, 8), evidence
> `native_bds/experiments/helix_native/evidence/localmods_*`.
>
> **Cập nhật 2027-01-01 (đợt 5) — sửa import `.mcaddon`/`.mcpack` + `bds_rootd` 1.4.1.**
> Fix 2 lỗi import pack: (1) `.mcaddon` dạng **thư mục** (VeinMiner: `*/manifest.json`,
> không có `.mcpack` lồng) giờ được nhận (thêm `findPackDirs`); (2) tên pack có `§` +
> khoảng trắng (ZenXveda) và world folder có khoảng trắng (`Bedrock level`) không còn bị
> lệnh rootd cắt sai — `bds_rootd` **1.4.1** thêm `split_pair` tách 2 tham số bằng TAB
> (fallback whitespace cũ) cho `WRITE/RENAME/COPY/COPYIN/EXPORT`, `BdsRootClient` gửi TAB,
> `WorldImporter`/`PackManager` bỏ `§.` khi đặt/ hiển thị tên. `root_daemon.sh` tạo symlink
> `<base>/helix/behavior_packs -> <base>/packs/behavior_packs` để Helix thấy pack. Đã kiểm
> chứng production: import VeinMiner + ZenXveda đúng file, bật 4 pack ON ghi đúng
> `world_{behavior,resource}_packs.json`, `RESTART helix` log `Behaviour pack` cả 2 BP.
> **Giới hạn**: cả 2 pack dùng Script API `@minecraft/server` — Helix không có script engine
> nên không có veinminer/regeneration thực sự (đã có từ plugin Go ở đợt 6); RP lúc đó chưa
> được gửi cho client (đã gửi được ở đợt 7 — patch 0004/0008). Chi tiết:
> `native_bds/experiments/helix_native/evidence/pack_import_test_results.txt`.
>
> **Cập nhật 2027-01-01 (đợt 4) — thêm Export `.mcworld` + `bds_rootd` 1.4.0.**
> `bds_rootd` **1.4.0** + Helix mod **2 patch** (lưu identity key + hook console
> `__bds_export` + `debug.FreeOSMemory()`) + nút **Export .mcworld** trong tab Worlds &
> Packs: world đang active được export **live** ngay lúc server đang chạy (không cần dừng
> server; ~11–13 s với world 60 MB), world khác hoặc server đã dừng export **offline**
> bằng tiến trình `helix -export-bds` ngắn; file `.mcworld` là ZIP store-only có `level.dat`
> ở gốc. Đã kiểm chứng end-to-end qua UI (SAF CreateDocument → Downloads) và test ZIP
> (`testzip() = None`, 9 entry). Chi tiết: mục 4c và
> `native_bds/experiments/helix_native/README.md` (mục 2, 6, 7, 8), evidence
> `native_bds/experiments/helix_native/evidence/export_*`.
>
> **Cập nhật 2026-12-31 (đợt 3) — đã bỏ box64, chạy Helix 1.26.70 native ARM64.**
> Đường chạy server hiện nay là **Helix 1.26.70 native ARM64** — server Go viết lại từ
> BDS decompile, game **Bedrock 26.70 "Deep Freeze"** (protocol 2259), transport
> **NetherNet** (TCP 19132 + LAN UDP 7551) — tích hợp trong `bds_rootd` 1.3.0 (nay 1.4.1)
> + app ở mode `helix` (mặc định); xem mục 4c và
> `native_bds/experiments/helix_native/README.md`. Trên RMX3235: boot ~8–9 s, RSS
> ~0,28–0,41 GB, world BDS 26.70 thật tự convert sang `.hx` (giữ bản gốc, world
> `type=vanilla`), client thật `ItsDinhmcReal` đã join + chơi được. Đường BDS chính thức
> + box64 (mục 4b, đợt 2) đã **ngừng sử dụng**: `box64` đổi tên `box64.disabled`, mode
> `box64` bị xoá khỏi rootd/script/app; tài liệu cũ giữ ở
> `native_bds/experiments/bds_box64/README.md`. Dragonfly đã tắt từ trước. Các mục 1–3
> dưới đây vẫn áp dụng cho nhánh thí nghiệm `libminecraftpe.so` (`headless_loader` /
> `jni_gameactivity_host`), vốn **chưa** chạy được server và không còn là đường chạy chính.

## 1. PairIP (`libpairipcore.so`) và `.init_array`

| Hạng mục | Giá trị đã xác minh |
|---|---|
| `lib/arm64-v8a/libpairipcore.so` | 608.120 byte, SHA-256 `816226fe9006702bc85e0524be19962ed734993db1b59f178af8b6a5c89599a2` |
| `dt_needed` | `libdl.so`, `libc.so`, `libm.so`, `liblog.so` |
| Export | `JNI_OnLoad`, `JNI_OnUnload`, `ExecuteProgram` |
| `.init_array` của `libpairipcore.so` | **7 constructor** |
| `.init_array` của `libminecraftpe.so` | **1883 constructor** (vaddr `0x14058550`) |
| Chuỗi đọc được trong `libpairipcore.so` | Chỉ thấy libunwind/demangle/`JNI_OnLoad`/`__register_atfork`/`libpairipcore.so`; mã bị pack/obfuscate, **không** có chuỗi pairip/tamper rõ ràng |

Hệ quả: khi `bds_android_loader` gọi `dlopen("libminecraftpe.so")`, dynamic
linker sẽ chạy 7 constructor của `libpairipcore.so` (và 1883 constructor của
`libminecraftpe.so`) **trước khi** loader nhận được handle. Không có hook nào
của app kịp can thiệp ở thời điểm đó.

- **Chưa có bằng chứng** rằng PairIP sẽ chạy đúng hoặc sẽ chặn trong môi trường
  headless `/data/local/tmp` không có `JNIEnv*` thật/không có package signature
  hợp lệ. Rủi ro thực tế: `SIGILL`, `SIGSEGV`, `SIGABRT`, hoặc thoát im lặng
  ngay trong `dlopen()`.
- Bộ mã này **không patch/bypass PairIP**. Nó cung cấp module/profile
  `pairip_check` riêng (`native_bds/loader/pairip_check.*`,
  `native_bds/pairip/`) để audit trước `dlopen`:
  - `--pairip-policy warn` (mặc định): ghi log cảnh báo rồi vẫn `dlopen`.
  - `--pairip-policy strict`: từ chối `dlopen` (exit code 7) nếu fingerprint
    `libpairipcore.so` sai, thiếu export, hoặc process không phải app/JNI thật
    (`JNIEnv*` thật + app sandbox context).
  - `--pairip-policy off`: bỏ audit (chỉ dùng khi debug).
- Muốn chạy thật không crash, cần một trong hai hướng **ngoài phạm vi bộ mã
  này**:
  1. Chạy trong process app thật (cài đặt hợp lệ, ART `JNIEnv*` thật, domain
     SELinux `untrusted_app`) — ví dụ một APK wrapper gọi vào chính
     `libminecraftpe.so` đã ký; hoặc
  2. Patch/neutralize `libpairipcore.so` và `.init_array` (7 + 1883 entry) —
     công việc reverse engineering riêng, phụ thuộc phiên bản, có thể vi phạm
     điều khoản sử dụng.

Cách kiểm chứng trên máy root: `sh /data/local/tmp/native_bds/pairip/pairip_probe.sh`
(không có trong `dist` thì copy từ `native_bds/pairip/`); script chạy loader với
`--pairip-policy strict --serve`, ghi audit vào `data/logs/pairip_check.json`.

## 2. Object graph `ServerInstance` (0x3a0) và `StartupArguments` (>0x400)

Bằng chứng tĩnh đầy đủ (xref, disassembly, relocation) nằm trong
`analysis/bootstrap_graph.md` (kèm các file `analysis/func_*.asm`). Tóm tắt:

- Không có entry headless trong `libminecraftpe.so`. Chuỗi bootstrap đi qua
  vtable gián tiếp:
  - `0x13a67e38 -> 0x8e7588c`: factory-like thunk, `operator new(0x3a0)`, gọi
    ctor `0xecc88ec` (ghi vtable `0x13d92738` cùng các sub-vtable tại
    `+0x18/+0x38/+0x40`, thread tên `"ServerInstance Thread"`).
  - `0x13a67e40 -> 0x8e75920`: bootstrap-like thunk, dựng `StartupArguments`
    trên stack (`sp+0x960`, > `0x400` byte), gọi `0xecca1bc(this, args, sret)`
    (`ServerInstance::initializeServer`) — bên trong đọc `args+0x270`,
    `args+0x3f8`, `args+0x390` và dispatch vtable slot `+0x48` của
    `[this+0x368]`.
- **Chưa xác định** (không bịa offset): nội dung đầy đủ của `StartupArguments`
  > 0x400 byte; nguồn gốc `this` (`x23`) truyền vào `initializeServer`; ai gọi
  gián tiếp qua 2 slot vtable `0x13a67e38/0x13a67e40`; vtable slot `+0x48` của
  `this->f_368`; luồng từ `NativeCode` (GameActivity glue) sang
  `ServerInstance`. (4 wrapper nội bộ trong `JNI_OnLoad` đã giải mã tĩnh —
  `0xd9fbbdc→0x137b1ee0`, `0xd9fbbe0→0x136e40a0`, `0xd9fbbe4→0x136e3c80`,
  `0xd9fbbe8→0x136e3e38` — xem `analysis/bootstrap_graph.md` mục 2.7/2.8.)
- Vì vậy `--run` với buffer zero-fill (`--entry-mode sret_x8|void_this_args|...`,
  `--call-ctor`) chỉ là **thực nghiệm**, gần như chắc chắn fault khi dereference
  `this+0x88`/`this+0x368` hoặc `args+0x270/0x3f8`. Không có offset nào cho
  layout field được thêm vào `bds_offsets.json` ngoài các địa chỉ hàm đã có
  bằng chứng.

### Hai chế độ chạy

| Chế độ | Flag | Trạng thái | Ghi chú |
|---|---|---|---|
| `headless_loader` | mặc định (`--probe`, `--serve`, `--console`) | Hoạt động tới mức stub/loader | `dlopen(libminecraftpe.so)` + kiểm tra dependency/stub/offset + IPC socket/FIFO + console; **không** gọi code game; console `list/op/gamemode/...` chỉ log cục bộ vì chưa có RPC bridge tới game. |
| `jni_gameactivity_host` | `--jni-gameactivity` (bật thêm `--jni-gameactivity-call-init` cho lời gọi nguy hiểm) | Thực nghiệm, **mặc định TẮT** | Dựng `JNIEnv*`/`JavaVM*` giả (bảng JNIEnv toàn entry trả 0, `GetVersion`→1.6, `GetJavaVM`→con trỏ giả; `JavaVM.GetEnv`/`AttachCurrentThread`/`AttachCurrentThreadAsDaemon` ghi `*penv` = `JNIEnv*` giả và trả `JNI_OK`, `DetachCurrentThread`/`DestroyJavaVM` trả `JNI_OK`), `ANativeWindow` giả 256 byte; gọi `JNI_OnLoad` qua `dlsym`; nếu bật cờ 2 thì gọi `Java_..._initializeNativeCode` với Activity/String/Surface = NULL. Không phải ART `JNIEnv` thật → `FindClass` trả null, `JNI_OnLoad` trả 0 sạch; các bước GameActivity sau vẫn không thể hoàn tất. |

Lưu ý: `JNI_OnLoad` thật của `libminecraftpe.so` cần `JNIEnv*` hợp lệ và
`FindClass("com/mojang/minecraftpe/MainActivity")`. Từ 2026-12-31,
`jni_host.cpp` trả `JNIEnv*` giả từ `GetEnv`/`AttachCurrentThread` (trước đó trả
0 mà không ghi `*penv` → crash `0x136e3e70` vì null vtable deref); với bảng hàm
giả, `FindClass` trả null nên code đi vào nhánh lỗi
(`"Failed to initialize JavaClassLoader"`) và `JNI_OnLoad` trả 0 — đã kiểm
chứng trên RMX3235 (`JNI_OnLoad returned 0x0 (0)`, rc=0).
`GameActivity_initializeNativeCode` cần `ANativeActivity`/`ANativeWindow` thật
(ALooper, AAssetManager, pipe) — gọi với NULL gần như chắc chắn crash.

## 3. Root bridge, SELinux và `/data/local/tmp`

- UI **không** gọi `su` trực tiếp. `BdsRootClient` nói chuyện với daemon
  `bds_rootd` qua Unix socket + token. Chỉ khi không kết nối được (daemon chưa
  chạy) app mới dùng `su -c` để khởi động `root_daemon.sh` (một lần).
- Trên Android hiện đại, app (`untrusted_app`) thường **không** đọc/ghi được
  `/data/local/tmp` (`shell_data_file`) và không connect được socket ở đó.
  Vì vậy daemon có thể được khởi chạy với `--uid <app_uid> --gid <app_gid>
  --socket <app_filesDir>/rootd.sock --token-file <app_filesDir>/rootd.token`:
  `bds_rootd` (root) tạo socket/token trong thư mục app rồi `chown` cho app và
  kiểm tra `SO_PEERCRED` (chỉ nhận root hoặc đúng app uid). Khi đó app đọc/ghi
  config, offsets, worlds, packs, log **qua daemon** (READ/WRITE/LIST/COPYIN/
  EXPORT...), không cần quyền trực tiếp lên `/data/local/tmp`.
- Nếu SELinux (Magisk policy) vẫn chặn, cần rule cho phép `untrusted_app`
  `unix_stream_socket connectto` tới domain của `su`/daemon hoặc chạy daemon với
  ngữ cảnh phù hợp; `install_and_run.sh` sẽ in gợi ý kiểm tra
  `adb shell dmesg | grep avc` / `adb logcat | grep avc`.
- Binary (`bds_android_loader`, `bds_rootd`, `libminecraftpe.so`...) nằm ở
  `/data/local/tmp/native_bds` (không nằm trong thư mục app) vì Android 10+ chặn
  `execve` file trong app home (W^X); app chỉ bundle/copy cấu hình & helper qua
  daemon.
- `root_daemon.sh` chạy nền, ghi PID/log; dừng bằng `sh root_daemon.sh stop`
  (gửi SIGTERM → daemon dừng loader graceful trước khi thoát).
- Token: sinh từ `/dev/urandom` (48 ký tự hex), so sánh constant-time; file
  `0600`; mọi request sau `AUTH <token>` mới được xử lý.
- `COPYIN`/`EXPORT` chỉ chấp nhận đường dẫn trong `/data/data/`, `/data/user/`,
  `/sdcard/`, `/storage/emulated/`, `/mnt/user/`, `/mnt/pass_through/`,
  `/data/local/tmp/`; mọi thao tác READ/WRITE/LIST/DELETE khác bị giới hạn trong
  base dir và chặn `..`.

## 4. Giới hạn kiểm thử & môi trường

- Bộ mã này được build cross-compile bằng NDK r27c (clang 18; script mặc định
  `ANDROID_API=34`, riêng `dist/` arm64 trong repo đã rebuild `ANDROID_API=30`
  để khớp bionic Android 11) cho hai ABI:
  - `arm64-v8a` (mặc định, `dist/`): `-Wl,-z,max-page-size=16384` để tương
    thích page 16 KB; kiểm tra tĩnh (`llvm-readelf`, `verify_stubs.py` →
    `strong=0 weak=0`, chạy lại sau rebuild API 30). `bds_android_loader`
    945.808 B `03d7a761...945ff0` (bản trước khi sửa `jni_host.cpp`; bản
    2026-12-31 sau sửa `GetEnv`/`AttachCurrentThread` là 946.000 B
    `570104be...f78bac`; bản cuối sau khi thêm `--fake-context` là 947.408 B
    `129246b9...e0bff`), `bds_rootd` 870.944 B `6a6dc936...c8c544` (không đổi).
  - `armeabi-v7a` (`BDS_ABI=armeabi-v7a ./build_loader.sh` → `dist/armeabi-v7a/`):
    dùng cho thiết bị chỉ có userspace 32-bit (vd RMX3235, Android 11, không có
    `linker64`). `signal_guard` có nhánh `__arm__`, `trampoline_arm.cpp` thay
    `trampoline.S`, ELF meta/PairIP audit đọc được ELF32; APK chứa cả
    `lib/arm64-v8a/libbds_ctrl_jni.so` và `lib/armeabi-v7a/libbds_ctrl_jni.so`.
    Cùng nguồn stub biên dịch lại cho ARM32 (cùng số export 19/113/62/9).
    Loader không link `-landroid`: khi re-exec với `LD_LIBRARY_PATH` chứa
    `stubs/`, system `libandroid.so` kéo theo `libgui.so` cần
    `eglDestroySyncKHR` (stub `libEGL.so` không có) → `CANNOT LINK EXECUTABLE`;
    loader không dùng symbol `libandroid` nào nên bỏ `-landroid` là đủ.
- **Kiểm chứng trên RMX3235** (Android 11, `armeabi-v7a`, Magisk, SELinux
  Enforcing): app/daemon/loader 32-bit cài và chạy được; daemon OK, Settings
  đọc `data/server.properties`, Worlds đọc active world, Console gửi `status`
  nhận `ERROR: loader is not running`, Start spawn loader → log
  `[BDSLoader] bds_android_loader 1.0.0 (armeabi-v7a headless loader, ARM (32-bit))`
  ... `target library not found: /data/local/tmp/native_bds/lib/libminecraftpe.so`,
  exit code 1 (thiếu lib game 32-bit, không phải lỗi loader/daemon).
- **Chưa có `libminecraftpe.so` / `libpairipcore.so` bản 32-bit trong repo**
  (`lib/arm64-v8a/` là duy nhất). Vì vậy trên thiết bị `armeabi-v7a`, phần chạy
  được là **controller app + `bds_rootd` + `bds_android_loader` 32-bit** (IPC,
  console, quản lý world/pack/settings/log), còn `dlopen(libminecraftpe.so)`
  sẽ báo thiếu lib / ABI mismatch — **không thể chạy server Bedrock thật** cho
  tới khi có bộ lib game 32-bit tương ứng. `bds_offsets.json` và
  `recon_offsets.cpp` vẫn là offset của bản arm64-v8a; loader ARM32 in cảnh báo
  và bỏ qua cross-check offset, muốn `--run` cần bảng offset 32-bit riêng.
- **Thử nạp lib arm64-v8a trên RMX3235 userspace 32-bit (2026-12-30):**
  - Kernel RMX3235 (`4.14.193 aarch64`) chạy được ELF64 tĩnh (`test64` →
    `hello64`, exit 0), nhưng userspace chỉ có bionic 32-bit (không có
    `linker64`/`/system/lib64`); Magisk `su` bị drop capability (`CapEff=0`)
    nên không chroot/mount được.
  - Dùng bionic 64-bit Android 11 **thật** trích từ system image arm64 chính
    thức `arm64-v8a-30_r02.zip`: `linker64`, `libc.so`, `libdl.so`, `libm.so`
    từ `/system/apex/com.android.runtime.apex`, `libz.so` từ `/system/lib64`.
    Ban đầu `liblog.so`/`libandroid.so` dùng stub NDK r27c (no-op); sau đó
    `liblog.so` + `libc++.so` được thay bằng bản thật (xem dưới).
  - Thiết bị: `/data/local/tmp/lk11` = `linker64` thật;
    `/data/local/tmp/native_bds64/sys64r11/` = libc/libdl/libdl_android/libm/libz
    thật + liblog/libc++ thật + stub libandroid + symlink `ld-android.so`; `bds_android_loader_r11` =
    loader `dist/` API 30 patch `PT_INTERP` sang `/data/local/tmp/lk11`; chạy
    `--no-reexec` với `LD_LIBRARY_PATH` gồm `sys64r11:stubs:lib`. Lệnh:
    `sh /data/local/tmp/native_bds64/run_probe.sh`.
  - **Kết quả probe OK (exit 0):** `dlopen(RTLD_NOW|RTLD_LOCAL)` thành công,
    1883 constructor của `libminecraftpe.so` + 7 constructor của
    `libpairipcore.so` chạy xong ~202 ms không crash, 20 module được nạp,
    343.671.408 B mapped, `dlsym` 4 export đều `MATCH` offset, preload/self-test
    4 stub OK. Cùng kết quả với linker64/libc/libdl Android 8 (qiling rootfs,
    ~309 ms) trước đó.
  - **Thử nghiệm âm tính:** `--run` với `this/args` zero → SIGSEGV tại
    `libminecraftpe.so+0xecca468` (entry `0xecca1bc` + 0x2ac), fault `0x0`
    (cold trap `str w24=0xdeadc0de` qua `[0x1417c880]=0` khi `this+0x120==0`,
    xem `analysis/bootstrap_graph.md` 2.7). Trước khi sửa `jni_host.cpp`,
    `--jni-gameactivity` gọi `JNI_OnLoad` bằng `JNIEnv*/JavaVM*` giả → SIGSEGV
    tại `libminecraftpe.so+0x136e3e70` (null vtable deref `ldr x8,[x19]`) do
    `GetEnv` giả không ghi `*penv`; **sau khi sửa 2026-12-31, `--jni-gameactivity`
    rc=0, `JNI_OnLoad returned 0x0 (0)`** (`FindClass` giả trả null, nhánh lỗi
    "Failed to initialize JavaClassLoader"). Đây là hệ quả của object graph
    rỗng + JNI giả, không phải PairIP crash.
  - **Bản thật từ system image đầy đủ (2026-12-31):** tải đủ `arm64-v8a-30_r02.zip`
    (548.363.615 B) và trích `/system/lib64`: `liblog.so` 72.008 B
    (`3f7a8660...`) + `libc++.so` 710.816 B (`e9215107...`) đủ closure offline
    (90 undefined: 12 do `libc++.so`, 78 do `libc.so`, 0 unresolved). Đã đẩy
    `liblog.so` + `libc++.so` thật lên `sys64r11/` và chạy lại probe trên
    RMX3235 (2026-12-31, qua wireless debugging): **PROBE OK (rc=0)**, 21 module
    nạp, constructors 218.4 ms, 4/4 `dlsym` `MATCH`, log trong `logcat` tag
    `BDSLoader`; khi đó `--run`/`--jni-gameactivity` vẫn SIGSEGV đúng offset cũ
    (`0xecca468` / `0x136e3e70`, rc=139). Sau khi sửa `jni_host.cpp` và rebuild
    loader API 30 (`570104be...f78bac`, patch `PT_INTERP` → `bds_android_loader_r11`
    sha256 `68d3b139...7aa6e51`), probe lại 2026-12-31 19:09: PROBE OK rc=0,
    `--jni-gameactivity` rc=0 (`JNI_OnLoad returned 0x0 (0)`), `--run` vẫn rc=139
    tại `+0xecca468` (đúng trap).
  - **Thực nghiệm `--run --fake-context` (2026-12-31, loader cuối 947.408 B
    `129246b9...e0bff`, device `bds_android_loader_r11` sha256
    `06908e08...d50ff`):** điền `this+0x120` (byte0=1), `this+0x130` (zero
    0x100 B) và `args+0x348` (wrapper `{[0]=mask 0, [+0x18]=mask 0}`).
    Kết quả: vượt cold trap `0xecca468`; chỉ có `this+0x120/+0x130` → crash
    `+0x11a7ccb8` (`args+0x348 == 0`, trong `0x11a7cc98`); thiếu `[+0x18]` →
    crash `+0x11a7cf80` (global experiment list `0x14361498` không rỗng lúc
    runtime); đủ wrapper → tới `0xecca42c` với `x23=[0x14177540]=0` (loader
    log runtime `[0x14177540]=0 [0x14177548]=0 [0x14177550]=0`) → nhánh cleanup
    `0xeccdfe4` → fault tại `+0x8e60990` (`lr=+0xecceb70`, destructor
    `0x8e60944` trên stack chưa khởi tạo). Chi tiết: `analysis/bootstrap_graph.md`
    2.9. `libandroid.so` thật 146.984 B
    (`57d7f114...`) kéo 27 `DT_NEEDED` (libgui/libhwui/libandroid_runtime/
    libharfbuzz_ng/libEGL/libGLESv2/...) nên không thay vào probe (đụng stub
    EGL/GLES của dự án); tiếp tục dùng stub NDK r27c cho `libandroid.so`.
    Script trích lib và cách chạy nằm ở
    `native_bds/experiments/arm64_on_32bit/`.
  - **Giới hạn:** mới chứng minh load + constructors + `dlsym` + `JNI_OnLoad`
    trả 0 sạch với JNIEnv giả; `initializeServer` vượt guard đầu với
    `--fake-context` nhưng cần `args+0x348` và các global `.bss` runtime
    `0x14177540/48/50` được khởi tạo. Chưa phải server chạy được vì không có
    JavaVM/Activity/ART JNIEnv thật và chưa dựng object graph
    `ServerInstance`/`StartupArguments` (và `libandroid` vẫn là stub).
    Runtime/controller 32-bit trong `/data/local/tmp/native_bds` giữ nguyên.
- Không có REA native provider (IDA/Ghidra/Hopper) trên máy: mọi xref/disasm
  bootstrap lấy từ capstone + pyelftools (`analysis/elfscan.py`, `xres.py`) —
  xem mục nguồn trong `analysis/bootstrap_graph.md`.
- Không hỗ trợ x86/x86_64.
- Chưa có RPC bridge sống giữa console app và code server trong
  `libminecraftpe.so`: các lệnh `list/op/gamemode/time/say/...` hiện được ghi
  nhận và trả lời ở mức loader/IPC, chưa tác động vào game state.
- `server.properties` được đồng bộ vào `AppPlatformHeadless` và runtime
  snapshot; việc game có đọc lại đúng giá trị hay không chỉ kiểm chứng được
  khi bootstrap server thành công.

## 4b. (LỊCH SỬ — đã ngừng dùng) BDS chính thức 1.26.70.3 + box64 (2026-12-31, đợt 2)

> **Đã thay thế bởi mục 4c (Helix native) từ 2026-12-31 đợt 3.** Mục này chỉ còn giá
> trị tham khảo/backup: `bdsbox/arm64/box64` đã đổi tên `box64.disabled`, `bds_rootd`
> 1.3.0 không còn mode `box64`, app không còn chip box64. World BDS gốc và config cũ
> vẫn được giữ trong `backups/` và `bdsbox/bds/`.

| Hạng mục | Kết quả đã kiểm chứng trên RMX3235 (Android 11, userspace 32-bit, Magisk root) |
|---|---|
| Runtime | BDS Linux x86_64 **1.26.70.3** (server của Bedrock 26.70 "Deep Freeze", protocol 2259, Build ID 53798479) + box64 `v0.4.5 da7b26856` (arm64 glibc), chạy bằng `ld-linux-aarch64.so.1 --library-path arm64 box64`, `BOX64_LD_LIBRARY_PATH=x64`; không chroot/proot; backup bản cũ 1.21.130.4 ở `bdsbox/bds_1.21.130.4/` |
| Daemon | `bds_rootd` **1.2.0** (armeabi-v7a, 546.160 B, SHA-256 `652b85c5...0d713`), mode `box64`; trước mỗi lần start copy `data/server.properties` → `bdsbox/bds/server.properties`; `CONSOLE` gom toàn bộ output (im 500 ms / tối đa 8 s / 256 KiB, lọc ANSI); `STOP` chờ tới 30 s; `LOGTAIL` đọc tối đa 4 MiB cuối log |
| Khởi động | fork/exec box64+BDS; `Server started.` sau **5p51s–7p11s**; RSS ~2.0–2.3 GB, ~28 thread; MemAvailable ~0.86–0.94 GB (zram/swap) |
| Dragonfly | **Đã tắt hẳn**: dừng supervisor + dragonfly, đổi tên `/data/adb/service.d/dragonfly.sh` → `dragonfly.sh.disabled` (dữ liệu `/data/adb/dragonfly/` giữ nguyên); không còn tiến trình dragonfly, port 19132/19133 free |
| Mạng | BDS 26.70 dùng **NetherNet**: TCP **19132** dual-stack (`[::]:19132`, `/proc/net/tcp6 :4ABC LISTEN`) + UDP **7551** LAN discovery (`/proc/net/udp6 :1D7F`); `check_nethernet.py` → TCP connect OK (14–38 ms), không có byte server trước client offer. RakNet UDP ping không còn áp dụng |
| Console | `CONSOLE list` → `There are 0/10 players online:`; `CONSOLE help 2` trả đủ 10 dòng; `help 4` đủ 6 dòng; app Console có tab **Live log** (mặc định, `LOGTAIL 2000` dòng, tự làm mới 1,5 s, auto-scroll, tô màu level) + tab **Lệnh** |
| Stop | `STOP` gửi `stop\n` vào stdin, chờ tối đa 30 s: `Server stop requested` → `Quit correctly`, `exit_code=0` sau ~11–12 s; `root_daemon.sh stop` chờ 45 s |
| App | APK universal 17.765.021 B, SHA-256 `aa074e473feab53fb46ff80707d0393159cfa2590adc14251cc5c7ef1dd58e4e`; Dashboard mặc định `box64_bds (official BDS thật)` + mô tả 1.26.70.3/NetherNet; `BdsRootClient`: console 12 s, stop 45 s, restart 60 s |
| Bằng chứng | `native_bds/experiments/bds_box64/evidence/` (`bds_2670_loader.log`, `rootd_1.2.0.log`, `final_device_state_2670.txt`, `nethernet_tcp_19132.txt`, `console_2670_*.txt`, `status_2670_daemon_1.2.0.txt`, `app_ui_*_2670.xml`) |

Giới hạn còn lại của đường chạy này:

- **Đã test client Minecraft Bedrock 26.70 thật join** với `online-mode=false`: player
  `ItsDinhmcReal` kết nối 21:11:39, spawn 21:12:06, `CONSOLE list` báo
  `There are 1/10 players online: ItsDinhmcReal`; app Live log hiển thị đầy đủ các dòng
  này. Sau khi client join, BDS còn bind UDP 19132 trên các interface local (ICE/WebRTC).
  Chưa test nhiều client cùng lúc.
- `online-mode=true`: đã thử trên RMX3235 — BDS 26.70 đăng nhập được signaling service
  nhưng báo `Could not connect to Minecraft services. This is required to accept
  connections in online mode.` rồi tự dừng (`Quit correctly`, exit code 3), không nhận
  client. Vì vậy cấu hình đang chạy để `online-mode=false`. Sample repo để
  `online-mode=false`.
- Khởi động ~6–7 phút dưới box64, RAM ~2.0–2.3 GB trên máy 4 GB — nên đóng app nặng
  khác; có thể giảm `view-distance` (người dùng đang để 16) để tiết kiệm RAM.
- Lệnh console `save` trần báo syntax error; `version` không phải lệnh console.
- Tab **Worlds & Packs** của app vẫn trỏ `<base>/worlds` và `<base>/packs`; BDS thật
  dùng `bdsbox/bds/worlds` và `bdsbox/bds/{resource,behavior}_packs` → chưa đồng bộ.
- Bản `bds_android_loader` trên máy vẫn là bản 32-bit cũ (không dùng khi chạy box64);
  nhánh `libminecraftpe.so` vẫn dừng ở mức thí nghiệm (mục 1–3).

## 4c. Đường chạy server hiện tại: Helix 1.26.70 native ARM64 — không box64 (2026-12-31, đợt 3)

| Hạng mục | Kết quả đã kiểm chứng trên RMX3235 (Android 11, userspace 32-bit, Magisk root) |
|---|---|
| Runtime | **Helix 1.26.70** native ARM64 (Go static, `CGO_ENABLED=0`; server viết lại từ BDS decompile, commit `d750f8b9...`), binary hiện tại 58.523.808 B, sha256 `21939eda572c4d775319166cb46fe82ca5e7d7fab94dde328bf2f186e049b07d` (deploy + `RESTART helix` 12:13 +07, log `Experiments enabled="[nether_spawning_balance offhand_parity]"` + `Server started` 05:14:02.835Z) — bản mod **9 patch**: 0001 `SaveIdentityKey=true`, 0002 hook console `__bds_export` gọi `ExportBDS` khi server đang chạy rồi `debug.FreeOSMemory()`, 0003 `plugin/localmods` (`VeinMiner` 1.1.0 + `ZenRegeneration` 2.0.7), 0004 gửi resource pack cho client, 0005 LAN discovery `server/network/lan` (ReliablePacket + AcknowledgementPacket), 0006 `darkOakSaplingChance=0.1` (vanilla 0.05), 0007 `AllowAnonymous = !OnlineMode` trong `cmd/helix/main.go`, 0008 đọc `world_{resource,behavior}_packs.json` fallback từ `<world>-bds`, 0009 bật experiment **Off-hand Parity** + **Nether Spawning Balance** trong StartGame/ResourcePackStack + offhand dùng được (đặt block, ăn/uống, rìu, xô, nỏ/cung/trident/khiên, giáp...) + đổi main ↔ offhand + `mob-spawning` mặc định **true** (`config.go`) + `/changesetting mob-spawning true|false`; các bản trước giữ ở `backups/`: `helix_patch0001_0008_lanjoin.bak` (`decdd6f7...aa0e2e`, patch 0001..0008), `helix_patch0001_0007_lanjoin.bak` (`8476a849...6eaa80`), `helix_patch0001_0006_lan_sapling.bak` (`acdff257...070a80`), `helix_patch0001_0004_rp.bak` (`8990c52d...1214b`), `helix_patch0001_0002_0003_localmod.bak` (`08423f15...6ec083`), `helix_patch0001_0002_export.bak` (58.327.200 B, sha256 `bd6d95c0...f016f21c`); `helix.v2-identity` là bản chỉ patch 0001 (sha256 `938507aa...37d9f1`), `helix.v1` là bản gốc chạy lúc join thử (sha256 `a1d939ff...e2c36950`); giấy phép PolyForm Noncommercial 1.0.0 |
| Daemon | `bds_rootd` **1.4.1** (armeabi-v7a 587.992 B, sha256 `08fa5a0b901e0815cbfb635e738a83bc72259a03bbef50b1902bf19a1b96c68b`, deploy 2027-01-01 07:26 + backup `backups/bds_rootd_1.4.0.bak` sha256 `97db36c9...7b0f9`; arm64 `dist/bds_rootd` 924.096 B, sha256 `62d5da08...5c96e05`; 1.3.0 backup `backups/bds_rootd_1.3.0.bak`), mode **`helix`** (mặc định/autostart; chỉ còn `helix|headless|jni`, mode `box64` đã xoá); `CONSOLE` gom toàn bộ output (im 500 ms / 8 s / 256 KiB), `STOP` gửi `stop\n` vào stdin Helix chờ tối đa 15 s, `LOGTAIL` tối đa 4 MiB; `EXPORTBDS <world_folder>\t<dest.mcworld>` (live/offline, ZIP store-only, chown file đích cho app); **1.4.1** thêm `split_pair` TAB-first (fallback whitespace) cho `WRITE/RENAME/COPY/COPYIN/EXPORT` |
| Khởi động | exec `<base>/helix/helix -config <base>/data/server.properties`, `cwd=<base>/helix`, `GOMEMLIMIT=1024MiB`; `Server started` sau **~8–9 s** (lần đầu có convert world 2 s); RSS **283.800–410.668 kB**, 16 thread; MemAvailable ~2,05–2,39 GB (tổng RAM 3.975.152 kB) |
| World | Copy world BDS 1.26.70 `Bedrock level` (2,7 MB) sang `helix/worlds/`; Helix tự convert sang `.hx`: **486 chunk, 14 MB, 1.292 block entity, 33 entity, 2 s**; giữ bản BDS gốc (`Bedrock level-bds` → đã đưa vào `backups/helix_bds_original/`); log `World opened ... new=false type=vanilla seed=4916548460936364551 spawn="[53 35]"`; restart mở lại world cũ, không convert lại |
| Mạng | NetherNet: TCP **19132** dual-stack (`[::]:19132` LISTEN) + UDP **7551** LAN discovery (`/proc/net/udp6 :1D7F`); `check_nethernet.py 192.168.1.234 19132` → TCP connect OK 236 ms; `online-mode=false` |
| Client thật | `Player connected name=ItsDinhmcReal xuid=2535459810351338` (14:46:03Z, IPv6 `2402:800:...`), `Player spawned` 14:46:14Z, vào `dimension=nether` 14:48:15Z; `CONSOLE list` → `commands.players.list params="[1 10]"` + `names params=[ItsDinhmcReal]` — client Bedrock 26.70 thật join + chơi được trên world BDS đã convert |
| Console | `CONSOLE list` / `help` trả trong ~0,7 s; `help` liệt kê 46 dòng lệnh. Lưu ý: Helix log đáp án dạng message key + params (`commands.players.list`), chưa dịch ra câu tiếng Anh như BDS console |
| Stop/Restart | `STOP` lúc 14:45:23Z → `ctl_stop_sent=true`, exit code 0 (~1 s); `START helix` 14:45:29Z → `Server started` 14:45:37Z, world `new=false`; client join lại OK. Sau khi client rời (14:59:06Z `Player disconnected`): `STOP` 15:00:18Z (exit 0) → `START helix` 15:00:23Z (pid 21387) → `RESTART helix` 15:00:39Z (pid 21621, stop exit 0 + start, `World opened new=false`); RSS idle 78.016 kB, 15 thread |
| Identity key | `keys/server_identity_key.pem` 288 B mode 0600 sha256 `a8cefb99...5d923b`; log `server identity key generated and saved` 15:00:31.614Z, `server identity key loaded` 15:00:47.383Z sau RESTART (bản mod `SaveIdentityKey=true`; bản gốc chạy lúc join thử là `helix.v1`) |
| App | APK universal 17.765.021 B, sha256 `c50117fc8b876c405883cb2f35beb6d6c441eb5906734780b7839c47604db84a` (build 2027-01-01 12:30 +07, thêm tab **Settings → Live (world)**; **đã cài lên máy lúc 13:03:45 +07**, test UI thật ở mục đợt 8 / evidence `offhand_settings_device_recheck.txt`; trước đó adb offline từ 12:14 +07). Bản 10:45 +07 `8fafa234...bfe481` (đóng gói `root_daemon.sh` mới, chưa từng cài); bản cài trước 13:03 là 07:27 `a7fac7c6...ea31e8` (sửa import pack); các bản trước `e07931ec...ec7cbf` thêm nút Export, `49654871...0f80c3a`; Dashboard mặc định `helix_native (Helix 1.26.70)` (bỏ chip box64), mô tả Helix native/vanilla/convert; `RootLauncher`/`BdsRootClient`/`Models` mặc định `helix`; `root_daemon.sh` (4 bản copy, 11.173 B, sha256 `0a5c0f7d...317de381`) mặc định `helix`, tạo symlink `<base>/helix/behavior_packs -> <base>/packs/behavior_packs` + `<base>/helix/resource_packs -> <base>/packs/resource_packs`; tab Settings thứ 3 **Live (world)** (`LiveSettingsScreen.kt`, chỉ có trong bản 12:30) gửi `/difficulty`, `/changesetting mob-spawning|allow-cheats`, `/simdistance`, `/gamerule`, `time set`, `weather`, lệnh console bất kỳ và lưu key `difficulty`/`mob-spawning`/`tick-distance`/`allow-cheats` vào server.properties (bản cài 07:27 chưa có tab này); Dashboard mặc định `helix_native (Helix 1.26.70)` (bỏ chip box64), mô tả Helix native/vanilla/convert; `RootLauncher`/`BdsRootClient`/`Models` mặc định `helix`; `root_daemon.sh` (4 bản copy, 11.173 B, sha256 `0a5c0f7d...317de381`) mặc định `helix`, tạo symlink `<base>/helix/behavior_packs -> <base>/packs/behavior_packs` + `<base>/helix/resource_packs -> <base>/packs/resource_packs` |
| Import pack (đợt 5) | `WorldImporter`: nhận `.mcaddon` dạng thư mục (`findPackDirs`, vd. VeinMiner) lẫn `.mcpack` lồng (ZenXveda), `cleanPackName` bỏ `§.`/control chars, strip BOM; `BdsRootClient` gửi TAB + chặn newline; `PackManager` bỏ `§.` khi hiển thị. Production (rootd 1.4.1 pid 20154, 0 player): VeinMiner → `packs/behavior_packs/Vein Miner + Tree Capitator` (4 file: manifest, pack_icon, scripts/main.js, scripts/logic.js) + RP (19 file); ZenXveda → `ZenXveda Java Regeneration Pro BP` (4 file) + `ZenXveda Java Regeneration Pro RP` (13 file), tên sạch không còn `§`, không còn file rác `§l§bZenXveda`; bật 4 pack ON → `worlds/Bedrock level/world_behavior_packs.json` + `world_resource_packs.json` ghi đúng (qua `WRITE` TAB); `RESTART helix` 07:38 → loader.log `Behaviour pack place=0 name="Vein Miner + Tree Capitator"` + `place=1 name="§l§bZenXveda §aJava Regeneration §6Pro BP" path="behavior_packs/..."`, `World opened new=false`, `Server started`, không lỗi. **Hai pack này dùng Script API `@minecraft/server` (1.14.0 / 2.1.0) → Helix không chạy script nên không có veinminer/regen thực sự trong game; RP chưa được gửi cho client** |
| Plugin Go `localmods` (đợt 6) | Build `helix-arm64-localmod` 58.392.736 B, sha256 `08423f15d041ee438002e64202bc755345455329578d5148f3a61fbe746ec083` (patch 0003: `plugin/localmods` 8 file `.go` + đăng ký 2 plugin ở `cmd/helix/main.go`; test 31/31 PASS, `go vet` sạch, `gofmt` sạch; `localmods_helix_build_info.txt`, `localmods_helix_test_results.txt`). Deploy 08:49 +07: backup `backups/helix_patch0001_0002_export.bak`, cài binary mới, `RESTART helix` → loader.log `Plugin enabled plugin=VeinMiner version=1.1.0` + `chain mining active plugin=VeinMiner features="vein miner, tree capitator, leaf cleanup"` + `Plugin enabled plugin=ZenRegeneration version=2.0.7` + `regeneration active plugin=ZenRegeneration cooldown_ticks=12 natural_regeneration=false` + `Server started`, 0 dòng WARN/ERROR, 0 player, helix pid 6602 ổn định (uptime 161 s, RSS 96.864 kB lúc 08:52); `localmods_helix_deploy_evidence.txt`. **Chưa test in-game với client Bedrock thật sau deploy**; đây là plugin Go biên dịch cứng vào binary, **không phải Script API** |
| RP gửi client (đợt 7a, patch 0004) | Patch 0004 (28.887 B, sha256 `9ae83342...012b76`): set `network.Config.Packs` + ResourcePacksInfo/Stack/Download + `server/pack/resource.go`; 29 top-level test PASS (`resourcepack_helix_test_results.txt`); binary 58.458.272 B `8990c52d...1214b` deploy 09:33–09:37 +07; `root_daemon.sh` thêm symlink `helix/resource_packs -> packs/resource_packs` (bản 11.173 B sha `0a5c0f7d...317de381`); `RESTART helix` `Server started` 02:37:51.105Z; client thật join 02:42:10Z và 02:53:45Z: `resource packs offered packs=2 required=true` → `downloaded packs=2` → `loaded packs=2` → `Player connected` → `Player spawned` (`resourcepack_helix_deploy_evidence.txt`) |
| LAN discovery + sapling dark oak (đợt 7b, patch 0005+0006) | Nguyên nhân không hiện tab Worlds: client 1.26.70+ gửi discovery packet ID 3 → Helix cũ log `decode: unknown packet ID: 3 from=192.168.1.83:7551`. Patch 0005 thêm `server/network/lan` (Request/Response/Message/ReliablePacket + AcknowledgementPacket, retransmit, local-only hardening) + dùng ở `transport.go`/`inside.go`; patch 0006 `darkOakSaplingChance = 0.1` cho `minecraft:dark_oak_leaves` (giữ `apple: true`; loài khác giữ nguyên, jungle 0.025). Test `./server/network/lan` + `./test/server/network` + `./plugin/localmods`: 64 top-level PASS, 47 subtest PASS, vet/build/gofmt sạch (`lan_sapling_helix_*`); binary `acdff257...070a80` deploy 10:12 +07; live probe UDP 7551 trên bản mới: `ResponsePacket` 192 B (ServerData `Dinhmc's Server`/2259/`1.26.70`/`SinhTon`/0-10/`AcceptsOnlineAuth=false`/`AcceptsSelfSignedAuth=true`/Nonce `ea09ab6cf64b92ef`/ConnectionType 4), `MessagePacket Ping` không reply, `ReliablePacket` seq 1 → `AcknowledgementPacket` match=true |
| Join LAN thật (đợt 7c, patch 0007) | Client thấy server ở tab Worlds nhưng offer bị chặn: `rejecting anonymous identity because AllowAnonymous is false` + `anonymous identity not allowed [signaling with code 37]` (03:13:37/44Z). Patch 0007 `conf.NetherNet.AllowAnonymous = !conf.OnlineMode` (905 B, sha256 `43c3f67b...ea1909`), binary `8476a849...6eaa80` deploy 10:18 +07, `RESTART helix` → `Server started` 03:18:34.635Z. Join thật qua LAN: 03:18:55.290Z offered packs=2 required=true → 03:18:58.617Z requested `[4b1e2871-..._1.1.0 6504f45a-..._2.0.7]` → 03:18:59.542Z downloaded packs=2 → 03:19:00.299Z loaded packs=2 → 03:19:00.308Z `Player connected name=ItsDinhmcReal` → 03:19:06.815Z `Player spawned`; 03:28:14.707Z disconnected (`lan_join_helix_deploy_evidence.txt`) |
| Pack list từ `<world>-bds` (đợt 7d, patch 0008) | Sau convert list pack nằm ở `worlds/SinhTon-bds/`, world Helix `SinhTon` không có → join 03:14:14Z chỉ `packs=0` nếu không copy tay. Patch 0008: `server/pack/pack.go` `bdsSuffix="-bds"` + `readList` fallback `<world>-bds`; `resource.go` dùng `readList` (5.542 B, sha256 `0189cd6d...a83d8e`); `./test/server/pack` 8/8 PASS; binary `decdd6f7...aa0e2e` deploy 10:37 +07; xoá 2 file copy tay khỏi `worlds/SinhTon`, `RESTART helix` 03:41:36Z → log 03:41:39.116Z `Resource pack place=0/1` + 03:41:39.315Z `Behaviour pack place=0/1` (đọc từ `SinhTon-bds`), `World opened new=false` 03:41:44.062Z, `Server started` 03:41:45.330Z; probe LAN bản 0008 OK; **chưa có client thật join lại sau 03:41Z** (`lan_join_helix_deploy_evidence.txt`) |
| Off-hand Parity + farm sắt + live settings (đợt 8, patch 0009) | Nguyên nhân farm sắt đứng sau khi mang world từ local lên: `server.properties` thiếu key `mob-spawning` → Helix trước 0009 mặc định `Config.MobSpawning=false` → `level.NoMobSpawning=true` → `naturalSpawning()` false (không mob spawn tự nhiên); cộng với world `SinhTon` để `difficulty=peaceful` trong `level.dat` (Helix không đọc key `difficulty` của server.properties). Sửa: `config.go` `DefaultConfig()` `MobSpawning: true`; `Host.MobSpawning()/SetMobSpawning()` + `/changesetting mob-spawning true|false` (realtime đến restart; `command/vanilla/server.go` thêm `mob-spawning` vào `BoolSettingName`); trên máy thêm `mob-spawning=true`, `difficulty=easy` (backup `server.properties.before_0009`), giữ `tick-distance=4`; `RESTART helix` → loader_pid 28225, log `Experiments enabled="[nether_spawning_balance offhand_parity]" previously_toggled=true`, `Server started` 05:14:02.835Z; console `changesetting mob-spawning false/true`, `changesetting difficulty easy`, `changesetting allow-cheats true` đều success. Offhand: `offhand_parity.go` + `heldSlot()`/`enterHand`/`leaveHand` cho transaction tay trái (đặt block, ăn/uống, rìu, xô, nỏ/cung/trident/khiên, giáp, armor stand...) và `swapOffhand()` từ `InputFlagSwapOffhand`/`PlayerActionSwapOffhand` (main ↔ offhand, gộp 2 tín hiệu trong 2 tick); đánh/jab vẫn main hand. Experiment đọc từ `level.dat` (world `SinhTon` đã có `offhand_parity:1`, `nether_spawning_balance:1`) và gửi trong StartGame/ResourcePackStack. Test `TestActingHand`, `TestUsingStackOffhand`, `TestMobSpawningLive`, `TestServerCommands` PASS; `gofmt`/`go vet` sạch (`offhand_settings_helix_{build_info,test_results,deploy_evidence}.txt`). **Kiểm lại 13:02–13:10 +07** (máy tự online lại; trước đó adb offline từ 12:14 +07): `gamerule doMobSpawning` = `true`, `gamerule` list đủ, `simdistance` = 4 chunks, `changesetting mob-spawning false/true` + `changesetting allow-cheats true` OK; `difficulty` không có dạng query (báo syntax), `difficulty easy` → `commands.difficulty.success [EASY]`; `level.dat` `Difficulty=1` (easy), `domobspawning=1`, `showcoordinates=1`, `serverChunkTickRange=4`, experiments đủ 4 key; APK 12:30 **đã cài 13:03:45 +07**, test UI thật tab Live (refresh gọi `gamerule`+`simdistance`; difficulty chip OK; gamerule `showCoordinates` false→true OK; switch mob-spawning off→on OK + lưu server.properties + backup; lệnh tự nhập `simdistance` OK; lệnh gõ sai hiện đúng `Lỗi`); `RESTART helix` 13:10:32 → helix pid 19600, `Experiments enabled`, `World opened SinhTon new=false`, `Server started` 06:10:41Z; sau restart `list` 0/10, `doMobSpawning=true`, `simdistance` 4. **Chưa xác minh**: client Bedrock thật join thử offhand (F, HUD, đặt block/ăn/rìu/khiên từ tay trái) và quan sát mob/golem/dân làng spawn thực tế quanh farm (0 player online lúc kiểm); chưa audit offhand drop (Q). Evidence: `offhand_settings_device_recheck.txt`, `app_ui_live_*` |
| Export `.mcworld` | Nút `Export .mcworld` trong card world → SAF `CreateDocument` (ứng viên `<folder>-<yyyyMMdd-HHmmss>.mcworld`) → `BdsRootClient.exportBds` (`EXPORTBDS`, timeout 300 s) → rootd ghi `cacheDir/exports/*.mcworld` → app copy sang SAF Uri → xoá cache. Production (0 player, server chạy): live export 2 lần 12,7 s / 11,7 s, file 60.389.908 B, `testzip() = None`, 9 entry (level.dat ở gốc, db/ LevelDB, levelname.txt), sha256 `598a148b...7bfb0b` / `7e33d5b0...48a5d5`; RSS helix sau export 577.832 kB (chưa có FreeOSMemory) → **120.016 kB** (có `debug.FreeOSMemory()`). Test cô lập: live 10,1 s, offline (STOP rồi export) 9,8 s, world khác 10,7 s, lỗi world/đuôi trả JSON lỗi; staging `exports/` + cache rỗng sau khi xong |
| Box64 đã kill | `bdsbox/arm64/box64` → `box64.disabled`; 0 tiến trình box64/ld-linux/bedrock_server/dragonfly; `verify_stubs.py` chạy lại sau rebuild: `TOTAL strong=0 weak=0` |
| Bằng chứng | `native_bds/experiments/helix_native/evidence/` (`device_state.txt`, `device_state_export.txt`, `device_state_packs.txt`, `status.json`, `console_list.json`, `loader.log`, `loader_export.log`, `rootd_tail.log`, `rootd_export.log`, `helix_build_info.txt`, `helix_export_build_info.txt`, `rootd_1.4.0_build_info.txt`, `rootd_1.4.1_build_info.txt`, `export_test_results.txt`, `export_zip_listing.txt`, `pack_import_test_results.txt`, `pack_import_rootd_parse_test.txt`, `pack_import_*_ui.png`, `app_ui_packs_enabled.{xml,txt}`, `localmods_helix_build_info.txt`, `localmods_helix_test_results.txt`, `localmods_helix_deploy_evidence.txt`, `dashboard_helix.png`, `export_ui_*.png`, `app_ui_helix_dashboard*.{xml,txt}`, `app_ui_export*.{xml,txt}`, `resourcepack_helix_{build_info,test_results,deploy_evidence}.txt`, `lan_sapling_helix_{build_info,test_results}.txt`, `lan_join_helix_{build_info,test_results,deploy_evidence}.txt`, `offhand_settings_helix_{build_info,test_results,deploy_evidence}.txt`, `offhand_settings_apk_build_info.txt`, `offhand_settings_device_recheck.txt`, `app_ui_live_{tab,mobspawning_on,custom_ok}.xml`, `app_ui_live_texts.txt`) |

Giới hạn / khác biệt so với "100% BDS" (trung thực):

- Helix **early development**, README gốc: *"not ready for real servers yet"*; `STATUS.md`
  (2026-12-29): 8 lệnh còn thiếu (`/editor-allowlist`, `/gametest`, `/reload`, `/script`,
  `/scriptevent`, `/sendshowstoreoffer`, `/serveridentity`, `/wsserver`), **plugin API chưa
  bắt đầu** (WASM plugin, custom content), mobs đang được so sánh từng con với BDS, redstone
  còn vài quirk nhỏ. Không thể cam kết "100% hành vi BDS" ở thời điểm hiện tại.
- **Behavior pack (giới hạn)**: Helix ở commit này có đọc behavior pack nhưng chỉ để nạp
  **function** (`/function`) và **NPC dialogue** (`server/pack/pack.go` tìm pack theo UUID
  trong `world_behavior_packs.json` ở `<world>/behavior_packs`, `<cwd>/development_behavior_packs`,
  `<cwd>/behavior_packs`; cwd là `<base>/helix`; nhận thư mục hoặc `.mcpack`); không có
  entity behavior, loot table, recipe hay Script API. Từ đợt 5, `root_daemon.sh` tạo symlink
  `<base>/helix/behavior_packs -> <base>/packs/behavior_packs` nên Helix **đã thấy** pack
  app quản lý (kiểm chứng: VeinMiner + ZenXveda BP được log `Behaviour pack` khi restart).
  **Nhưng** VeinMiner và ZenXveda là pack Script API (`@minecraft/server` 1.14.0 / 2.1.0,
  module `script`) → Helix không chạy script của pack; chúng chỉ hiện trong danh sách, bật ON
  và ghi đúng `world_behavior_packs.json`. Từ 08:49 +07 (patch 0003), hiệu ứng veinminer/
  tree capitator/leaf cleanup và regen **thực sự có trong binary** nhờ plugin Go
  `plugin/localmods` (mục 4c, đợt 6) — không phải nhờ Script API.
  Resource pack: từ patch 0004 (deploy 09:37 +07) + patch 0008, server **đã gửi** 2 resource
  pack cho client (`offered`/`downloaded`/`loaded packs=2`, required=true); list đọc từ
  `worlds/SinhTon-bds/` khi world Helix không có. Pack chỉ gồm functions + NPC dialogues mới
  thực sự có tác dụng cho behavior pack.
- **Binary patch 0001..0008 (10:41 +07)**: log chứng minh pack list đọc từ `SinhTon-bds`
  (`Resource pack` + `Behaviour pack` place=0/1) và `Server started` 03:41:45.330Z; live probe
  LAN OK; **chưa có client thật join lại sau 03:41:45Z** trên bản 0008 (lần join LAN thật gần
  nhất là 03:18:55–03:19:06Z trên bản 0007).
- **Patch 0009 — Off-hand Parity / farm sắt / Live settings (12:13–13:10 +07)**: đã kiểm
  bằng unit/servertest, log `Experiments enabled`, và kiểm lại trên máy lúc 13:02–13:10 +07
  (sau khi Wi-Fi ADB tự online lại, user không đụng gì): console `gamerule doMobSpawning` =
  `true`, `/gamerule` list đủ, `/simdistance` = 4 chunks; `level.dat` `Difficulty=1` (easy),
  `domobspawning=1`, `serverChunkTickRange=4`, experiments đủ; `RESTART helix` 13:10 giữ
  nguyên `doMobSpawning=true` / `simdistance` 4 / `list` 0-10. **App Live (world)**: APK
  12:30 đã cài 13:03:45 +07 và test UI thật qua ADB + uiautomator dump (refresh, difficulty
  chip, gamerule `showCoordinates` false→true, switch mob-spawning off↔on + lưu
  server.properties + backup, lệnh tự nhập `simdistance`, lệnh gõ sai hiện `Lỗi`); chưa
  test allow-cheats switch qua UI (console đã test), chưa có ảnh chụp màn hình (chỉ dump
  XML). **Còn thiếu**: chưa có client Bedrock thật join sau deploy 0009 để xác nhận đổi tay
  trái (F / nút mặt trái), HUD offhand, đặt block/ăn/rìu/xô/nỏ/cung/khiên từ offhand (mới
  unit test); chưa quan sát mob / golem / dân làng spawn thực tế trong game — spawn tự nhiên
  cần player online đủ gần để chunk tick (`tick-distance`/simulation distance hiện 4; lúc
  kiểm 0 player online). Chưa audit offhand drop (Q) và vài tương tác ít gặp. App chưa có
  nút bật/tắt experiment (đọc từ `level.dat`); `/difficulty` không có dạng query trong
  Helix nên giá trị difficulty hiển thị lấy từ key `difficulty` trong server.properties do
  app đồng bộ khi bấm chip. Gamerule/allow-cheats/difficulty/mob-spawning phụ thuộc quyền
  console owner (rootd `CONSOLE`) nên lệnh chạy được kể cả khi world tắt cheats.
- **Custom plugin**: Helix **chưa có plugin runtime** (`STATUS.md`: plugin API "not
  started"; không WASM plugin, custom content, Script API `@minecraft/server`). `plugin.go`
  chỉ có Go plugin biên dịch cứng vào binary (`Config.Plugins`; `builtins()` chỉ có `chat`,
  patch 0003 thêm `VeinMiner` + `ZenRegeneration`); muốn thêm plugin phải viết Go trong source
  Helix rồi build lại binary — không thể thả file plugin kiểu BDS/Script API.
- **Localmods (patch 0003 + 0006)**: kiểm bằng unit/playertest/servertest + log production.
  Client Bedrock thật đã join sau khi có plugin (02:42:10Z, 02:53:45Z và qua LAN
  03:18:55–03:19:06Z trên binary 0007: `packs=2`, `Player connected`, `Player spawned`) nhưng
  **chưa xác nhận trực tiếp hiệu ứng trong game** (vein miner khi sneak, tree capitator, leaf
  cleanup, actionbar `!zxsat.*`, heart flash, quick swap/craft/trade/stonecutter UI của RP) —
  cần Content Log/ảnh từ client nếu lệch. Tăng sapling dark oak 0.05 → 0.10 (patch 0006) mới
  kiểm bằng unit test bảng drop, chưa test rơi thật trong game. Chưa test nhiều player,
  disable/enable plugin trên production, hay hiệu năng khi phá chuỗi lớn (giới hạn 128
  quặng/đất, 640 cây, 96 cây trồng, 768 leaf). Khác JS nhỏ: `formatSaturation` float32 thay
  vì double, gọi thêm `UpdateNeighbours` sau khi đặt block, bỏ qua item không có trong
  registry khi spawn drop.
- **Export `.mcworld`**: chưa test lúc có player đang online (các lần test đều 0 player),
  chưa test world > 2 GB (ZIP32 < 4 GiB), đĩa đích đầy, hủy giữa lúc export; rootd đơn
  luồng nên STATUS/CONSOLE bị chờ ~10–15 s trong lúc export; chưa mở lại file export trực
  tiếp bằng client Minecraft Bedrock (đã kiểm ZIP/CRC + cấu trúc entry).
- **Console**: đáp án lệnh hiện là message key + params thô (xem trên).
- **`online-mode=true`**: chưa test với Helix (BDS cũng không chạy được trên mạng này);
  đang dùng `online-mode=false` (patch 0007 `AllowAnonymous = !OnlineMode`: offline nhận
  offer LAN anonymous, online vẫn bắt identity).
- **STOP khi đang có người chơi** (lần STOP 15:00:18Z thực hiện sau khi client đã tự rời
  14:59:06Z), nhiều client cùng lúc, redstone/farming/mobs so với BDS: chưa test. Có cảnh
  báo `region tick over budget` 60–280 ms lúc client vào world / đổi chiều.
- **Rollback box64**: chỉ còn dữ liệu backup (`backups/bds2670_world_before_helix_*.tar.gz`,
  `bdsbox/bds`, `box64.disabled`); `bds_rootd` 1.3.0/1.4.0 đã xoá mode `box64`, bản rootd
  1.2.0 không còn trong repo. Xuất world ngược sang BDS đã tích hợp vào rootd 1.4.0
  (`EXPORTBDS`) + app (nút Export .mcworld) + Helix patch 0002 (hook live export).

## 5. Tóm tắt an toàn

1. Đường chạy server thật là mode `helix` (**Helix 1.26.70 native ARM64**, không còn
   box64; mặc định trong app/rootd; dragonfly đã tắt và vô hiệu hoá boot hook). Với nhánh
   thí nghiệm `libminecraftpe.so`: mặc định giữ `headless_loader`
   (`--pairip-policy warn`) và **không** bật `--jni-gameactivity`.
2. Chỉ dùng `--jni-gameactivity` / `--run` trên máy test, chấp nhận crash; log
   crash guard (`signal_guard`) sẽ in tín hiệu + backtrace nếu có.
3. Bảo vệ token/socket bằng quyền `0600` + `SO_PEERCRED`; không nhét `su` vào
   UI, chỉ dùng ở bước khởi động daemon.
4. Mọi giới hạn ở trên được phản ánh trong app (cảnh báo PairIP, chế độ chạy,
   trạng thái daemon/loader) chứ không che giấu.
5. Helix là phần mềm bên thứ ba (giấy phép **PolyForm Noncommercial 1.0.0**, không bán
   lại binary) **không** đưa binary 58 MB vào repo — chỉ chứa patch, hướng dẫn build và
   bằng chứng. BDS/box64 cũ (Mojang/Microsoft + box64) chỉ còn là backup không chạy,
   cũng không chứa binary trong repo. Daemon chỉ chạy những gì có trong
   `/data/local/tmp/native_bds/` (`helix/helix` hoặc nhánh loader thí nghiệm).
