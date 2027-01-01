# Thí nghiệm: nạp `libminecraftpe.so` arm64-v8a trên thiết bị userspace 32-bit

Gói tái lập cho thí nghiệm ngày 2026-12-30 trên RMX3235 (Android 11 / SDK 30,
kernel `4.14.193 aarch64`, userspace chỉ có `armeabi-v7a`, Magisk, SELinux
Enforcing): dùng bionic 64-bit Android 11 thật + `linker64` nạp trực tiếp
`lib/arm64-v8a/libminecraftpe.so` (343.574.896 B) và chạy probe tới mức
`dlopen` + constructors + `dlsym`.

Nội dung thư mục:

- `patch_interp.py` — đổi chuỗi `PT_INTERP` của ELF sang đường dẫn khác có
  cùng/ngắn hơn độ dài cũ (không đổi kích thước segment). Cần Python 3 +
  `pyelftools` (`pip install pyelftools`). Không có đường dẫn hardcode.
- `run_probe.sh` — script chạy trên thiết bị (copy vào
  `/data/local/tmp/native_bds64/run_probe.sh`). Mặc định
  `BASE=/data/local/tmp/native_bds64`, đổi được bằng biến môi trường
  `BDS64_BASE`; `exec` loader với `--no-reexec --probe --no-ipc` và truyền
  thêm mọi tham số (`--verbose`, `--run`, `--jni-gameactivity`, ...).
- `extract_system_libs.py` — trích lib thật từ `arm64-v8a-30_r02.zip`: đọc
  stream deflate của entry `arm64-v8a/system.img` (hỗ trợ nhiều mảnh tải song
  song), bỏ header GPT `0x300000`, ghi ext4 `/system` (789.696.512 B), liệt kê
  `/system/lib64` và xuất file cần lấy kèm SHA-256. Tự parse ext4 (extent,
  inode table, htree/linear dir) nên không cần root/loop mount.
- `README.md` — tài liệu này.

## 1. Nguồn bionic 64-bit

Tải system image arm64 Android 11 (API 30) chính thức:

```
https://dl.google.com/android/repository/sys-img/android/arm64-v8a-30_r02.zip
```

Trong file zip có `system.img`. Các file cần lấy:

| File đích | Nguồn |
| --- | --- |
| `lk11` (tức `linker64`) | `/system/apex/com.android.runtime.apex` → `apex_payload.img` → `bin/linker64` |
| `sys64r11/libc.so` | `apex_payload.img` → `lib64/bionic/libc.so` |
| `sys64r11/libdl.so` | `apex_payload.img` → `lib64/bionic/libdl.so` |
| `sys64r11/libdl_android.so` | `apex_payload.img` → `lib64/bionic/libdl_android.so` |
| `sys64r11/libm.so` | `apex_payload.img` → `lib64/bionic/libm.so` |
| `sys64r11/libz.so` | `/system/lib64/libz.so` |
| `sys64r11/liblog.so` | `/system/lib64/liblog.so` (xem mục 4, 5) |
| `sys64r11/libandroid.so` | `/system/lib64/libandroid.so` (xem mục 4, 5) |

Cách trích:

1. `system.img` chứa GPT `super` tại offset `0x200000`; phân vùng `system`
   (ext4 `/system`) nằm tại `entry + 0x300000`, dài `789.696.512` B (magic ext4
   `0xEF53` ở `+0x438` trong partition).
2. Trong ext4 `/system`, `/system/apex/com.android.runtime.apex` là file zip;
   bên trong `apex_payload.img` là ext4 thứ hai chứa `bin/linker64` và
   `lib64/bionic/{libc.so,libdl.so,libdl_android.so,libm.so}` (giải nén bằng
   7z hoặc `unzip`).
3. Cũng trong ext4 `/system` lấy `/system/lib64/{libz.so,liblog.so,libandroid.so,...}`.

Script `extract_system_libs.py` làm bước 1 + 2 (phần `/system/lib64`):

```bash
# từ file zip đầy đủ 548.363.615 B:
python extract_system_libs.py --zip arm64-v8a-30_r02.zip --out-dir out_libs
# hoặc từ các mảnh tải song song (offset tuyệt đối trong zip):
python extract_system_libs.py --pieces "arm64-v8a-30_r02.zip:0,partD.bin:223355244,partD2.bin:242147692,partE.bin:335000000,partE2.bin:355471808,partF.bin:445000000,partF2.bin:460921152" --out-dir out_libs
# chỉ liệt kê / lấy thêm file từ image ext4 đã có:
python extract_system_libs.py --reuse-img --img out_libs/system_full.img --out-dir out_libs --extract "libc++.so,libz.so"
```

Chỉ cần khoảng 322,97 MB nén đầu tiên của entry là đủ tới hết `/system`
(đến offset zip ~338.145.729), không cần tải hết 548 MB zip. Ngoài ra có thể
dùng `debugfs`/`e2cp` của e2fsprogs thay script.

## 2. Patch loader

Chạy từ `native_bds/` (không ghi đè `dist/`):

```bash
python experiments/arm64_on_32bit/patch_interp.py \
  dist/bds_android_loader \
  bds_android_loader_r11 \
  /data/local/tmp/lk11
```

- `PT_INTERP` gốc là `/system/bin/linker64\0` (21 byte), nên đường dẫn mới tối
  đa 20 ký tự; `/data/local/tmp/lk11\0` dài đúng 21 byte nên vừa khít.
- Script in `old interp:` / `new interp:`, copy file rồi ghi đè chuỗi và
  `chmod 755` bản đích. Loader trong repo (`dist/bds_android_loader`) không bị
  sửa.

## 3. Layout trên thiết bị và lệnh chạy

```
/data/local/tmp/lk11                          linker64 thật (từ apex), chmod 755
/data/local/tmp/native_bds64/
  bds_android_loader_r11                      loader đã patch PT_INTERP, chmod 755
  run_probe.sh                                copy từ experiments/arm64_on_32bit/run_probe.sh
  bds_offsets.json                            copy từ native_bds/bds_offsets.json
  sys64r11/
    libc.so libdl.so libdl_android.so libm.so libz.so libc++.so liblog.so  (thật, xem mục 4)
    libandroid.so                                                          (stub NDK r27c)
    ld-android.so -> /data/local/tmp/lk11
  liblog.so.ndkstub.bak                         (backup stub liblog cũ, ngoài sys64r11)
  stubs/       4 stub: libEGL.so libGLESv2.so libfmod.so libbdsshims.so (từ dist/stubs)
  lib/         lib/arm64-v8a/*.so từ repo (11 lib, gồm libminecraftpe.so, libpairipcore.so)
  data/        data dir của loader (server.properties, tmp/, cache/, logs/, ...)
  assets/      assets/assets đã giải nén từ APK
```

Push file (host, từ `native_bds/`; thiết bị cần cho phép ghi
`/data/local/tmp`, bản gốc chạy qua Magisk `su`):

```bash
adb shell mkdir -p /data/local/tmp/native_bds64/sys64r11
adb push lk11 /data/local/tmp/lk11
adb push bds_android_loader_r11 /data/local/tmp/native_bds64/bds_android_loader_r11
adb push experiments/arm64_on_32bit/run_probe.sh /data/local/tmp/native_bds64/run_probe.sh
adb push bds_offsets.json /data/local/tmp/native_bds64/bds_offsets.json
adb push dist/stubs/. /data/local/tmp/native_bds64/stubs/
adb push <sys64r11>/. /data/local/tmp/native_bds64/sys64r11/
adb push ../lib/arm64-v8a/. /data/local/tmp/native_bds64/lib/
adb push <data>/. /data/local/tmp/native_bds64/data/
adb push <assets>/. /data/local/tmp/native_bds64/assets/
```

Quyền và symlink trên thiết bị (`adb shell`, hoặc `su -c '...'`):

```sh
chmod 755 /data/local/tmp/lk11 /data/local/tmp/native_bds64/bds_android_loader_r11
chmod 644 /data/local/tmp/native_bds64/sys64r11/*.so
ln -sf /data/local/tmp/lk11 /data/local/tmp/native_bds64/sys64r11/ld-android.so
```

Chạy probe:

```sh
sh /data/local/tmp/native_bds64/run_probe.sh            # thêm --verbose nếu cần
echo $?
```

Đổi thư mục bundle (không đổi đường dẫn interpreter `/data/local/tmp/lk11` đã
nhúng trong `bds_android_loader_r11`):

```sh
BDS64_BASE=/data/local/tmp/other_dir sh /data/local/tmp/other_dir/run_probe.sh
```

## 4. Lib thật trích từ system image (2026-12-30/31)

Đã tải đủ `arm64-v8a-30_r02.zip` (548.363.615 B, EOCD hợp lệ, 15 entry) và
trích `/system/lib64` bằng `extract_system_libs.py` (497 entry):

| File | Size | SHA-256 |
| --- | --- | --- |
| `liblog.so` | 72.008 B | `3f7a866098c04e8f215e43d9e662c7333a05d3ba607e76cbb62d8eb0a53572cc` |
| `libandroid.so` | 146.984 B | `57d7f1149904d904e14c79135f3d6ef8282b098dec497e9337dda59ee786f60c` |
| `libnativewindow.so` | 28.448 B | `32a1fe78a54e24cf0ec0edebf47687ea0f308edfb6510279f8d0283436c439da` |
| `libvulkan.so` | 173.816 B | `0e078f65111c3d763b064fddbb40d1eebc63526b8598fafe0d50afc7cc21eef2` |
| `libz.so` | 90.712 B | `846789c3f8bcbe1a472c44ff28b5a63891c7f825fde552d42122cb881b8d64d2` |
| `libc++.so` | 710.816 B | `e9215107e52e11c3471f4c8ebfc8807bb7d4c6769ea3782d65fdc829c0cfdbf6` |

Tất cả là ELF64 `ET_DYN` AArch64, Android 11 (`NT_ANDROID_TYPE_IDENT`).

- **`liblog.so` thật:** `DT_NEEDED = libc++.so, libc.so, libm.so, libdl.so`;
  xuất đủ symbol cần cho game (version `@@LIBLOG`, `@@LIBLOG_Q`, ...):
  `__android_log_print/vprint/write/assert`, `android_set_abort_message`...
  Kiểm tra offline 90 undefined symbol: 12 do `libc++.so` thật cấp, 78 do
  `libc.so` thật cấp, **0 unresolved**. **Đã đẩy lên RMX3235 (2026-12-31,
  qua wireless debugging) và chạy lại probe OK (rc=0):** `sys64r11/` có
  `liblog.so` + `libc++.so` thật (stub cũ backup ở
  `/data/local/tmp/native_bds64/liblog.so.ndkstub.bak`), 21 module nạp,
  constructors 218.4 ms, 4 `dlsym` `MATCH`, log loader hiện trong `logcat` tag
  `BDSLoader`; khi đó `--run`/`--jni-gameactivity` vẫn SIGSEGV đúng offset cũ
  (rc=139; xem mục 5 cho bản sửa `jni_host.cpp` sau đó).
- **`libandroid.so` thật:** monolith của Android 11, có **27 `DT_NEEDED`**:
  `liblog, libhidlbase, libcutils, libandroidfw, libinput, libutils, libbinder,
  libui, libgui, libharfbuzz_ng, libsensor, libandroid_runtime, libminikin,
  libnetd_client, libhwui, libxml2, libEGL, libGLESv2, libpowermanager,
  android.hardware.configstore@1.0, android.hardware.configstore-utils,
  libnativedisplay, libc++, libc, libm, libdl`. Không nên thay vào probe: kéo
  theo cả graphics stack (`libgui`/`libhwui`/`libandroid_runtime`...) và đụng
  độ với stub `libEGL.so`/`libGLESv2.so` của dự án trong `stubs/` (stub chỉ có
  19/113 symbol). **Giữ stub NDK r27c cho `libandroid.so`** trong thí nghiệm
  (đủ 38 symbol game cần, xem `native_bds/VERIFY.txt`).
- `libnativewindow.so`/`libvulkan.so` thật cũng kéo closure HIDL/graphics lớn,
  không dùng trong probe.

## 5. Kết quả mong đợi và caveat

Đã kiểm chứng trên RMX3235 (2026-12-30, cấu hình stub ở dưới): exit code `0`,
log có dòng:

```
... [I][BDSLoader] PROBE OK: libminecraftpe.so is loaded, dependencies + stubs resolved, base=0x...
```

kèm `pairip_check ... sha_match=1 exports_ok=1 init_array=7`, 4 stub preload +
self-test OK, `dlopen(RTLD_NOW|RTLD_LOCAL)` OK, constructors `.init_array` chạy
xong (~202 ms; 1883 entry của `libminecraftpe.so` + 7 entry của
`libpairipcore.so`), 20 module được nạp, mapped span ~343.671.408 B, `dlsym`
4 export (`JNI_OnLoad`, `GameActivity_onCreate`, `GameActivity_register`,
`Java_..._GameActivity_initializeNativeCode`) đều `MATCH` offset, và dòng
`warn policy: dlopen() allowed with PairIP risks` của `pairip_check`.

Caveat:

- **`--no-reexec` là bắt buộc** (đã có sẵn trong `run_probe.sh`): loader được
  chạy qua `lk11`, nên `/proc/self/exe` trỏ về linker64; nếu loader tự re-exec
  thì sẽ chạy lại linker64 thay vì loader.
- **`liblog.so` / `libandroid.so`:** kết quả probe ban đầu dùng stub NDK r27c
  (no-op) cho hai lib này. Sau đó (mục 4) `liblog.so` + `libc++.so` thật đã
  được thay vào `sys64r11/` và probe lại OK (exit 0); `libandroid.so` thật kéo
  27 `DT_NEEDED` (graphics stack) nên **không** thay, vẫn giữ stub NDK. Loader
  có thể in cảnh báo linker kiểu
  `Warning: ".../libandroid.so" unused DT entry ... (ignoring)` — vô hại.
- **`--run` dự kiến SIGSEGV (exit 139):** không phải mục tiêu của probe và
  không phải lỗi PairIP.
  - `sh run_probe.sh --run` (buffer `this/args` zero): SIGSEGV `fault=0x0` tại
    `libminecraftpe.so+0xecca468` (entry `0xecca1bc` + `0x2ac`). Đây là cold
    trap `str w24=0xdeadc0de` qua `[0x1417c880] = 0` khi `this+0x120 == 0`
    (xem `analysis/bootstrap_graph.md` 2.7); cần context graph thật
    (`this+0x120/+0x130` do ctor `0xecc88ec` nạp từ `x0+0x18` của factory)
    mới đi tiếp được.
  - **`sh run_probe.sh --run --fake-context` (thực nghiệm, 2026-12-31):** loader
    điền `this+0x120` (0x80 B, byte0=1), `this+0x130` (0x100 B zero) và
    `args+0x348` (wrapper `{[0]=mask 0, [+0x18]=mask 0}`), đồng thời log
    `[0x14177540]=0 [0x14177548]=0 [0x14177550]=0` lúc runtime. Kết quả:
    - chỉ `this+0x120/+0x130` → vượt guard `0xecca2c0..2d8`, crash `+0x11a7ccb8`
      (`ldr x8,[x0]`, `x0=args+0x348=0`, trong `0x11a7cc98`);
    - thêm wrapper thiếu `+0x18` → crash `+0x11a7cf80` (đọc mask global
      experiment list `0x14361498` không rỗng lúc runtime);
    - đủ wrapper → chạy tới `0xecca42c`: `x23=[0x14177540]=0` → nhánh cleanup
      `0xeccdfe4` → SIGSEGV `+0x8e60990` (`lr=+0xecceb70`, destructor
      `0x8e60944` trên stack chưa khởi tạo). Chi tiết:
      `analysis/bootstrap_graph.md` 2.9.
- **`--jni-gameactivity` (bản loader 2026-12-31):** chạy sạch, rc=0.
  `jni_host.cpp` được sửa để `JavaVM.GetEnv`/`AttachCurrentThread` ghi
  `*penv = &g_env_slot` và trả `JNI_OK` (trước đây mọi slot JavaVM trỏ stub trả
  0, không ghi env → helper `0x136e39a8` để env null → SIGSEGV `fault=0x0`
  tại `libminecraftpe.so+0x136e3e70`, `ldr x8,[x19]`). Với env giả,
  `FindClass` giả trả null → `JNI_OnLoad` log `"Failed to initialize
  JavaClassLoader"` và trả `0` (`JNI_OnLoad returned 0x0 (0)`), không còn crash.
- **Loader cuối (2026-12-31, sau khi thêm `--fake-context`):**
  `dist/bds_android_loader` 947.408 B sha256
  `129246b968e03c25746f28f8230b26fb467c256d3eca0ce7bf76253a960e0bff`;
  bản patch `PT_INTERP` `bds_android_loader_r11` sha256
  `06908e08378b09f121fa7ddaedea8903c4699bce5e9ed805a9ea98543c7d50ff`.
  (Bản chỉ sửa `jni_host.cpp`: 946.000 B sha256 `570104be...f78bac`, patch
  `PT_INTERP` `68d3b139...7aa6e51`; `bds_rootd` 870.944 B `6a6dc936...c8c544`
  không đổi; `verify_stubs.py` vẫn `strong=0 weak=0`.)
- **Chưa phải server chạy được:** thí nghiệm mới chứng minh kernel + linker64 +
  bionic 64-bit Android 11 nạp được lib arm64 trên máy userspace 32-bit tới
  mức load + constructors + `dlsym` + gọi `JNI_OnLoad` sạch với JNIEnv giả;
  `initializeServer` vượt guard đầu với `--fake-context` nhưng cần
  `args+0x348` + global `.bss` runtime `0x14177540/48/50` được khởi tạo.
  Chưa có JavaVM/Activity/ART `JNIEnv` thật, chưa dựng object graph
  `ServerInstance`/`StartupArguments`; runtime và controller 32-bit trong
  `/data/local/tmp/native_bds` giữ nguyên, không bị ảnh hưởng.
