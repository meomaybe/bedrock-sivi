# Bootstrap graph — `libminecraftpe.so` (arm64-v8a, Play Store build)

Target SHA-256: `4c52b6c0c64726add7f84316e19f1ae771dcdf3ac3adccba091f1b77987771b2`
(343.574.896 byte, ELF64 AArch64 ET_DYN, stripped, RTTI off, RELRO/BIND_NOW/NX).

## 0. Nguồn bằng chứng & giới hạn phiên REA

- REA đã mở lại target (`tools.rea.open_binary`) và xác nhận đúng SHA-256/arch.
- REA static provider xác nhận hardening: evidence
  `ev_8a04a4c6c282f5d366d8485a9a7590e11a3a46d57520d7bedbd718922fe1e76d`.
- **Hạn chế:** phiên này không có native analysis provider (IDA/Ghidra/Hopper
  không được cài), nên `tools.rea.xrefs`, `procedure_callers`,
  `analyze_function`, `procedure_pseudo_code` trả `provider_unavailable`.
  Vì vậy bằng chứng xref/disasm dưới đây được trích xuất bằng công cụ tĩnh nội
  bộ đã kiểm chứng trước đó (`analysis/elfscan.py`, `analysis/xres.py`, capstone
  5.0.7 + pyelftools 0.33), đọc trực tiếp `.text`/`.eh_frame_hdr`/`.rela.dyn`.
- Các file disasm gốc: `analysis/func_8e7588c.asm`,
  `analysis/func_ecc88ec.asm`, `analysis/func_8e75920.asm`,
  `analysis/func_ecca1bc.asm`, `analysis/func_jnionload_annot.asm`.
  Lưu ý 4 file đầu là UTF-16LE (PowerShell redirect), `func_jnionload_annot.asm`
  là UTF-8.
- Sau khi xuất tài liệu này, REA đã được đóng (`close_binary`) và toàn bộ
  investigation records đã xoá (`reset_investigation`).

<!-- REA_EVIDENCE
open_binary: sha256 4c52b6c0c64726add7f84316e19f1ae771dcdf3ac3adccba091f1b77987771b2, arch arm64, format elf
hardening_evidence: ev_8a04a4c6c282f5d366d8485a9a7590e11a3a46d57520d7bedbd718922fe1e76d
provider_status: provider_unavailable (xrefs / procedure_callers / analyze_function)
method: static capstone/pyelftools disassembly + relocation table (.rela.dyn)
-->

## 1. Sơ đồ bootstrap quan sát được

```
JNI_OnLoad                              0x7b9ac0c   (export, JNIEnv* x0)
  ├─ __android_log_print("Minecraft", "Entering JNI_OnLoad %p\n", pthread_self())
  ├─ 0xd9fbbdc(1)                        -> internal init
  ├─ 0xd9fbbe0(JNIEnv*)                  -> store JavaVM/JNIEnv global
  ├─ sigaction(SIGTERM=15, {handler=0x7b9ad2c, flags=SA_RESTART}, NULL)
  ├─ 0xd9fbbe4()                         -> init JavaClassLoader
  ├─ 0xd9fbbe8(env, "com/mojang/minecraftpe/MainActivity") -> FindClass/loader
  └─ return 0x10004 (JNI_VERSION_1_4)    (0 on failure, logs "Failed to initialize JavaClassLoader")

GameActivity_initializeNativeCode       0x74b1444   (export; Java_com_google_androidgamesdk_GameActivity_*)
  ├─ save x0..x7 (JNIEnv*, jobject, jstring..., ANativeActivity*...)
  ├─ bl GameActivity_register @ PLT 0xd9f2c78
  └─ tail-b 0x74b14b8                  (GameActivity glue; 1636 bytes)
        ├─ operator new(0x278) -> zeroed NativeCode object
        ├─ GetSystemPropAsInt("ro.build.version.sdk") (gamesdk PLT 0xd9f2c7c)
        ├─ __android_log_print("GameActivity", "SDK version: %d")
        ├─ ALooper_forThread (0xd9f2c80) -> [obj+0x158]; if null log
        │     "Unable to retrieve native ALooper"
        ├─ ALooper_acquire (0xd9f2c84), pipe (0xd9f1cd0), error "could not create pipe: "
        ├─ AAssetManager_fromJava (0xd9f2c90), ALooper_addFd (0xd9f2c8c)
        └─ NativeCode::~NativeCode (0xd9f2c88) on cleanup paths

Indirect vtable table @ 0x13a67df8..0x13a67e48 (.data.rel.ro, RELA R_AARCH64_RELATIVE=1027)
  slot 0x13a67df8 -> 0x8e75304
  slot 0x13a67e00 -> 0x8e753dc
  slot 0x13a67e08 -> 0x8e753e8
  slot 0x13a67e10 -> 0x8e753ec
  slot 0x13a67e28 -> 0x8e7584c
  slot 0x13a67e30 -> 0x8e7585c
  slot 0x13a67e38 -> 0x8e7588c   (factory-like thunk, sret x8)
  slot 0x13a67e40 -> 0x8e75920   (bootstrap-like thunk, sret x8)
  (0x13a67e18/0x13a67e20 are raw/non-pointer data)

ServerInstance-like object (size 0x3a0) constructed by 0x8e7588c
  0x8e7588c (148 bytes, NO direct BL callers — only data slot 0x13a67e38)
    x8  = sret out-pointer (stored at [sp,#0x10]? see below)
    x0  = owner/context object; reads x0+0x18 as embedded argument pointer
    add x8, x0, #0x18 ; str x8,[sp,#0x10]
    strb wzr,[sp,#8]                     ; stack argument wrapper {bool, void*}
    mov w0,#0x3a0 ; bl operator new (PLT 0xd9ce3e4) -> x20
    mov x0,x20 ; add x1,sp,#8 ; bl 0xecc88ec  ; constructor(obj, &wrapper)
    str x20,[x19]                        ; x19 = original x8 (sret) -> writes obj ptr
    on exception: operator delete(x20) (0xd9ce2c8) + _Unwind_Resume (0x7b95dc4)

0xecc88ec (3880 bytes; only caller 0x8e758cc; "ServerInstance Thread" @0xecc915c)
  writes temporary vtable 0x1404e378 at [x0] (0xecc8920..0xecc8928)
  then overwrites with primary vtable 0x13d92738 (0xecc896c..0xecc8978):
    [x19+0x00] = 0x13d92738                      primary vptr
    [x19+0x18] = 0x13d92738+0x90 = 0x13d927c8    subobject vptr
    [x19+0x38] = 0x13d92738+0x150 = 0x13d92888
    [x19+0x40] = 0x13d92738+0x1b8 = 0x13d928f0
  zeros [0x88..], sets fields up to 0x3a0, reads wrapper->ptr ([x23+8]) and
  accesses its members (+0x00,+0x08,+0x10), creates std::thread-like objects
  ("ServerInstance Thread"), calls 0xecc9814, 0xecc9844, 0xecc989c, 0xecee260...

Bootstrap thunk                             0x8e75920..0x8e78310 (0x29f0, NO direct callers; data slot 0x13a67e40)
  x8  = sret out-ptr (mov x25, x8)
  x0..x7 + s0(fp) = arguments (mov x21,x0; x27,x1; x20,x2; x22,x3; x26,x5; x19,x6; x28,x7; fmov s8,s0)
  prologue allocates 0x1120+0x70 bytes stack; reads globals @0x14177460.. etc.
  constructs startup/argument state at sp+0x960 (size >0x400)
  call site (0x8e77450):
    ldr x8,[sp,#8]            ; sret buffer for return value
    add x1,sp,#0x960          ; StartupArguments* (stack, >0x400 bytes)
    mov x0,x23                ; ServerInstance* (or object pointer)
    bl  0xecca1bc             ; initializeServer(this, args, sret=x8)
    add x0,sp,#0x960 ; bl 0x8e79348   ; destroy/cleanup StartupArguments
    add x0,sp,#0x50  ; bl 0x8e79658

ServerInstance::initializeServer            0xecca1bc..0xeccecc4 (0x4b08, FDE 19208 bytes)
  x0 = this, x1 = StartupArguments*, x8 = sret buffer
  prologue: str x8,[sp,#0x40]; ldr x8,[x1,#0x270]; str x8,[x0,#0x88];
            ldr x8,[x1,#0x3f8]; str x8,[x0,#0x368]
  single `ret` at 0xeccadb0 (epilogue 0xeccad90..0xeccadb0 restores sp from +0x1000+0x5d0)
  final virtual dispatch:
    0xeccacec ldr x0,[x20,#0x368]
    0xeccacf0 ldr x8,[x0]
    0xeccacf4 ldr x9,[x8,#0x48]        ; vtable slot +0x48
    0xeccacf8 ldr x8,[sp,#0x40]        ; sret buffer
    0xeccacfc blr x9                   ; virtual call(this=this->f_368, sret=x8, ...)
  profiler/checkpoint strings referenced: "initializeServer",
    "initializeServer - FinalStateCheck", "AssetExtractionCheck", "StorageStateCheck"
```

## 2. Chi tiết từng hàm (địa chỉ ELF vaddr, runtime = load_base + offset)

### 2.1 `0x8e7588c` — factory-like thunk (148 byte)
- Vào: `x8` = con trỏ nhận kết quả (sret), `x0` = object bối cảnh.
- `x8 = x0 + 0x18` được đóng gói cùng `bool 0` tại stack `sp+8`; con trỏ này
  được truyền làm `x1` cho constructor `0xecc88ec`.
- Cấp phát `0x3a0` byte (`operator new` PLT `0xd9ce3e4`), gọi
  `0xecc88ec(obj, &wrapper)`, ghi `obj` vào `[sret]`.
- Có exception cleanup (`operator delete` `0xd9ce2c8`, `_Unwind_Resume` `0x7b95dc4`).
- Không có direct caller: chỉ được tham chiếu bởi data slot `0x13a67e38`.
- **Chưa xác định:** `x0` thực tế là gì (GameSession/ServerInstance.cpp owner)
  và ai gọi gián tiếp qua slot `0x13a67e38`.

### 2.2 `0xecc88ec` — ServerInstance constructor candidate (3880 byte)
- Caller duy nhất: `BL @ 0x8e758cc` trong `0x8e7588c`.
- `[x0] = 0x1404e378` (tạm) rồi `[x0] = 0x13d92738` (vtable chính); các vptr phụ
  tại `+0x18`, `+0x38`, `+0x40` (xem sơ đồ). Vtable `0x13d92738` chứa các hàm
  `0xecd1150, 0xecd2044, 0xecd2b08, 0xecd3c94, 0xece655c, 0xece6560...`; lân cận
  `0x13d92920` trỏ tới chuỗi `"ServerInstance.cpp"` và `0x13d92928` tới
  `"void ServerInstance::_update()"`.
- Log/thread string `"ServerInstance Thread"` tại `0xecc915c` (`0x21e553b`).
- Khởi tạo `std::thread`/mutex/condition-variable và các thành viên tới offset
  `0x3a0`; gọi `0xecc9814`, `0xecc9844`, `0xecc989c`, `0xecee260`.
- **Chưa xác định:** layout đầy đủ từng field của object 0x3a0 byte; wrapper
  `x1` thực chất là gì (dường như là cặp `{bool, ContextSubobject*}`).

### 2.3 `0x8e75920` — bootstrap/start-server candidate (0x29f0 byte)
- Vào: `x8` = sret, `x0..x7` + `s0` (float/double) là tham số.
- Không có direct caller; chỉ được tham chiếu bởi data slot `0x13a67e40`
  (kế tiếp slot factory `0x13a67e38`).
- Cấp phát stack frame lớn (`sub sp, sp, #0x1000; sub sp, sp, #0x120` + lưu
  `d8`), đọc nhiều global/registry tại `0x14177xxx`, dựng chuỗi/đối tượng
  (`packetlimitconfig.json` được nhắc tới trong phân tích trước).
- Tại `0x8e773c0..0x8e7744c`: sao chép dữ liệu từ `x25` (sret/context) vào
  stack, gọi `0xecc9b7c` (hàm dựng/khởi tạo StartupArguments, 6 tham số +
  x8 = x22+0x440).
- Tại `0x8e77460`: `BL 0xecca1bc` với `x0 = x23` (ServerInstance*), `x1 =
  sp+0x960` (StartupArguments*), `x8 = [sp,#8]` (sret buffer).
- Sau đó `0x8e79348(sp+0x960)` (huỷ/cleanup args), `0x8e79658(sp+0x50)`.
- **Chưa xác định:** nguồn của `x23` (ServerInstance đã tạo trước đó hay được
  nạp từ field của context), và toàn bộ layout StartupArguments > 0x400 byte.

### 2.4 `0xecca1bc` — `ServerInstance::initializeServer` (19208 byte)
- Vào: `x0` = this (ServerInstance*), `x1` = StartupArguments*, `x8` = sret.
- Đọc `[x1+0x270]` → `[x0+0x88]` (xoá `[x1+0x270]`), `[x1+0x3f8]` →
  `[x0+0x368]` (xoá `[x1+0x3f8]`). Giải phóng object cũ nếu có (virtual slot +8).
- `add x19, x21, #0x390` / `add x22, x20, #0x310` → so sánh/copy vùng dữ liệu
  giữa `StartupArguments+0x390` và `this+0x310` (size khoảng 0x80?).
- Đường kết thúc: `[[this+0x368] vtable + 0x48](..., sret=x8)` tại
  `0xeccacf8..0xeccacfc`; `ret` duy nhất `0xeccadb0`.
- Guard sớm tại `0xecca2c0` đọc `this+0x120` (và `this+0x130`); với `this`
  zero-fill hai field này bằng 0 nên rơi vào cold block `0xecca460` và crash
  tại `0xecca468` — xem 2.7.
- **Chưa xác định:** vtable slot `+0x48` của `this->f_368` trỏ tới hàm nào
  (cần giải mã object graph runtime); các nhánh lỗi/return giữa hàm.

### 2.5 `0x7b9ac0c` — `JNI_OnLoad` (export, dlsym-able)
- Xem sơ đồ mục 1. Cần `JNIEnv*` hợp lệ; đăng ký handler `SIGTERM` nội bộ
  (`0x7b9ad2c`), lưu env, khởi tạo JavaClassLoader với
  `"com/mojang/minecraftpe/MainActivity"`, trả `0x10004` (JNI 1.4) khi thành
  công, `0` khi lỗi class loader, `1` khi `sigaction` lỗi.
- Đã giải mã các wrapper nội bộ bằng disasm tĩnh (`0xd9fbbdc..0xd9fbbe8` là
  các stub nhảy tới code thật, xem 2.8):
  - `0xd9fbbdc(1)` → `0x137b1ee0` (ghi cờ nội bộ tại `0x144357f8`, hằng
    `"BEDROCK!"`, đảo bit khi tham số chẵn).
  - `0xd9fbbe0(vm)` → `0x136e40a0`: `str x0, [0x14431af0]` (lưu JavaVM*).
  - `0xd9fbbe4()` → `0x136e3c80`: trả con trỏ holder tĩnh `0x14431ac0`.
  - `0xd9fbbe8(holder, vm, "com/mojang/minecraftpe/MainActivity")` →
    `0x136e3e38` (xem 2.8).
- **Chưa xác định:** toàn bộ ngữ nghĩa cờ `0x144357f8` (chỉ thấy ghi/đọc, chưa
  thấy nơi tiêu thụ).

### 2.6 `0x74b1444` — `Java_..._GameActivity_initializeNativeCode`
- Lưu `x0..x7`, gọi `GameActivity_register` (PLT `0xd9f2c78`), tail-call
  `0x74b14b8` (GameActivity glue, 1636 byte) — xem sơ đồ mục 1.
- Glue cấp phát `0x278` byte, đọc `ro.build.version.sdk`, log tag `GameActivity`
  (`"SDK version: %d"`), lấy `ALooper_forThread`, `pipe`, `ALooper_addFd`,
  `AAssetManager_fromJava`; log lỗi `"Unable to retrieve native ALooper"`,
  `"could not create pipe: "`.
- **Chưa xác định:** luồng gọi tiếp từ `NativeCode` sang `ServerInstance` /
  `initializeServer` (cần `JNIEnv*` + `ANativeActivity*` + vòng lặp ALooper).

### 2.7 `0xecca1bc` — chuỗi crash `--run` (`this+0x120` → cold block `0x1417c880/0x1417c888`)

Bằng chứng: `analysis/func_ecca1bc.asm` (UTF-8) + log probe trên thiết bị
(`pc=base+0xecca468`, `fault=0x0`, `this` zero-fill).

- Prologue (`0xecca1fc..0xecca22c`): `this+0x88 = args+0x270`,
  `this+0x368 = args+0x3f8` (đúng như 2.4).
- `0xecca288`: `mov w24,#0xc0de; movk w24,#0xdead,lsl#16` → `w24=0xdeadc0de`
  (hằng "trap" dùng chung cho các cold path của hàm).
- Guard tại `0xecca2c0..0xecca2d8`:
  ```
  0xecca2c0: ldr  x8,[x20,#0x120]
  0xecca2c4: cbz  x8,#0xecca460        ; this+0x120 == 0 -> cold block 1
  0xecca2c8: ldrb w8,[x8]              ; đọc byte đầu của object
  0xecca2cc: tbz  w8,#0,#0xecca474     ; bit0 == 0 -> cold block 2
  0xecca2d0: ldr  x8,[x20,#0x130]
  0xecca2d4: ldrb w9,[x8,#0x60]
  0xecca2d8: tbz  w9,#0,#0xecca48c     ; bit0 == 0 -> ghi 1 vào [x8+0x60] rồi đi tiếp
  ```
- Cold block 1 (`0xecca460..0xecca470`):
  ```
  0xecca460: adrp x9,#0x1417c000
  0xecca464: ldr  x9,[x9,#0x880]       ; global .bss 0x1417c880 = 0
  0xecca468: str  w24,[x9]             ; <-- SIGSEGV addr=0 (đúng PC crash)
  0xecca46c: ldrb w8,[x8]
  0xecca470: tbnz w8,#0,#0xecca2d0
  ```
- Cold block 2 (`0xecca474..0xecca480`):
  ```
  0xecca474: adrp x8,#0x1417c000
  0xecca478: ldr  x8,[x8,#0x888]       ; global .bss 0x1417c888 = 0
  0xecca47c: str  w24,[x8]             ; trap nếu [obj+0] bit0 == 0
  ```
- Cùng pattern trap `str w24` xuất hiện 7 lần trong hàm: `0xecca468`,
  `0xecca47c`, `0xecca4c4`, `0xecca624`, `0xecca638`, `0xecca6b8`,
  `0xecca6cc` (các guard `this+0x120`/`this+0x130` lặp lại ở `0xecca588..`
  và `0xecca6xx`).
- `0x1417c880`/`0x1417c888` nằm trong `.bss` (segment `0x140cfb20..0x14435d70`,
  `memsz > filesz`), không có relocation `R_AARCH64_RELATIVE` tới chúng, không
  có lệnh `STR` trực tiếp trong `.text`; chỉ thấy 26 tham chiếu `ADRP`/`LDR`
  từ nhiều hàm (`0x80ac8ac`, `0x80cebc4`, `0x8e829c0`, `0xecca1bc`, `0xecd1150`,
  `0xecd2288`, `0xecd3ef8`, `0xecf10f0`, `0xecf3ecc`, `0xecf42ac`, `0xecf5004`…).
  → Nhiều khả năng là ô "null trap marker" được ghi bởi code khởi tạo runtime
  (chưa tìm thấy nơi ghi); **không đủ bằng chứng** khẳng định nó là con trỏ hợp lệ.
- `this+0x120/+0x128/+0x130` được constructor `0xecc88ec` nạp từ context:
  ```
  0xecc89d8: ldr x20,[x23,#8]      ; x23 = &wrapper {bool, void*}; [x23+8] = context (x0+0x18 từ factory)
  0xecc89e0: ldr x8,[x20]      ; str x8,[x19,#0x120]
  0xecc89e8: ldr x8,[x20,#8]   ; str x8,[x19,#0x128] (+ atomic refcount +8 nếu non-null)
  0xecc8a04: ldr x8,[x20,#0x10]; str x8,[x19,#0x130]
  ```
  Như vậy `this+0x120` là một đối tượng trong context graph (có byte cờ ở +0);
  `this+0x130` là đối tượng có byte cờ ở +0x60. `this` zero-fill không có 2 con
  trỏ này nên chắc chắn rơi vào cold trap — **không phải bug của loader** mà là
  thiếu object graph runtime.

### 2.8 `0x136e3e38` — JavaClassLoader bootstrap + crash `--jni-gameactivity` (`0x136e3e70`)

Bằng chứng: disasm tĩnh `0x136e3e38..0x136e408c`, `0x136e39a8..0x136e3b70`,
`0x7b9ac0c..0x7b9ad2c`; log probe trước/sau khi sửa `jni_host.cpp`.

- Luồng `JNI_OnLoad` (`0x7b9ac0c`):
  ```
  0x7b9ac4c: mov w0,#1;      bl 0xd9fbbdc  -> 0x137b1ee0 (ghi cờ 0x144357f8)
  0x7b9ac54: mov x0,x19;     bl 0xd9fbbe0  -> 0x136e40a0: str x0,[0x14431af0] (lưu JavaVM*)
  0x7b9ac64..84: sigaction(SIGTERM=15, handler=0x7b9ad2c, SA_RESTART=4)
  0x7b9ac8c: bl 0xd9fbbe4                 -> 0x136e3c80: trả holder tĩnh 0x14431ac0
  0x7b9ac90: x2="com/mojang/minecraftpe/MainActivity"; x1=x19 (env)
  0x7b9ac9c: bl 0xd9fbbe8 -> 0x136e3e38(holder=0x14431ac0, env, class_name)
  ```
- `0x136e3e38(holder, env, class_name)`:
  - `0x136e3e58: add x0,sp,#8; bl 0x136e39a8` (x1 = JavaVM* gốc truyền vào): helper
    ghi JavaVM* tại `[sp+8]` và `JNIEnv*` tại `[sp+0x10]` (`str x8,[x19,#8]`).
  - `0x136e3e6c: ldr x19,[sp,#0x10]` → `0x136e3e70: ldr x8,[x19]` → nếu
    `x19 == NULL` thì SIGSEGV đúng tại `0x136e3e70` (crash cũ).
  - `x8=[env]` (JNINativeInterface*), gọi slot `+0x30` = `FindClass(env, name)`.
  - Nếu null → nhảy `0x136e3fd0` (cleanup) → trả 0.
  - Nếu có class: slot `+0xf8` = `GetObjectClass`, `FindClass("java/lang/ClassLoader")`,
    slot `+0x108` = `GetMethodID(cls, "getClassLoader", "()Ljava/lang/ClassLoader;")`,
    helper `0xda005f0` (trampoline tới `0x7baa460`, gọi slot `+0x118` của
    interface để `CallObjectMethod`), slot `+0xa8` = `NewGlobalRef`…
- Helper `0x136e39a8(&out, env/vm)`:
  ```
  0x136e3a00: x8=[x20]              ; x20 = JavaVM*
  0x136e3a18: ldr x8,[x8,#0x30]     ; JNIInvokeInterface.GetEnv
  0x136e3a04: w2=0x10004            ; JNI_VERSION_1_4
  0x136e3a28: blr x8                ; GetEnv(vm, &env, 0x10004)
  0x136e3a2c: cbz w0, ok
  0x136e3a30: cmn w0,#2             ; -2 = JNI_EDETACHED?
  0x136e3a38: ... gọi [x8+0x20] AttachCurrentThread(vm, &env, args)
  ```
  Sau khi có env (`0x136e3a80..0x136e3aa4`): slot `+0x98` =
  `PushLocalFrame(env, 0x80)`; nếu trả 0 thì ghi `JNIEnv*` vào `[x19+8]`
  (`[sp+0x10]`), ngược lại ghi 0. Helper không ghi đè `x8` rõ ràng trước khi
  `ret`; caller chỉ đọc `[sp+0x10]`.
- **Trước khi sửa loader** (`jni_host.cpp` cũ: mọi slot JavaVM trỏ stub trả 0,
  không ghi `*penv`): GetEnv trả 0 nhưng `env` vẫn null → `x19=0` → crash
  `ldr x8,[x19]` tại `0x136e3e70` (đúng log `--jni-gameactivity` cũ).
- **Sau khi sửa** (`g_vm_table.GetEnv/AttachCurrentThread/AttachCurrentThreadAsDaemon`
  ghi `*penv = &g_env_slot` và trả `JNI_OK`): `FindClass` của env giả trả 0 →
  `0x136e3fd0` → helper trả 0 → `JNI_OnLoad` log
  `"Failed to initialize JavaClassLoader"` (`0x7b9acb8`) và trả `0` (không còn
  crash). Kiểm chứng trên máy 2026-12-31 19:09: `JNI_OnLoad returned 0x0 (0)`,
  `run_probe.sh --jni-gameactivity` rc=0.

### 2.9 Kiểm chứng động `--run --fake-context` (2026-12-31)

Flag thực nghiệm mới của loader (`--fake-context`, chỉ dùng với `--run`) cấp phát
các object giả theo đúng layout tĩnh ở 2.7 và đọc thử vài global `.bss`:

| Bước | Dữ liệu giả | Kết quả trên RMX3235 |
| --- | --- | --- |
| 0 | không fake (`--run`) | SIGSEGV `+0xecca468` (cold trap, `this+0x120==0`) |
| A | `this+0x120` → 0x80 B (byte0=1); `this+0x130` → 0x100 B zero | Qua guard `0xecca2c0..2d8`; crash `+0x11a7ccb8` (`ldr x8,[x0]` trong `0x11a7cc98`, `x0=args+0x348=0`, `lr=+0xecca378`) |
| B | thêm `args+0x348` → wrapper `{[0]=mask0, [+0x18]=maskB}` (mask 0 hết) | Qua `0x11a7cc98`; crash `+0x8e60990` (`lr=+0xecceb70`) |

Chi tiết bằng chứng:

- `0xecca36c..0xecca378`: `add x8,sp,#0x288; ldr x0,[x21,#0x348]; bl 0x11a7cc98`.
- `0x11a7cc98(x0=args+0x348, sret=x8=sp+0x288)`:
  - `0x11a7ccb4: stp xzr,xzr,[x8]; str xzr,[x8,#0x10]` (vector kết quả rỗng).
  - `0x11a7ccb8: ldr x8,[x0]` → `0x11a7ccc4: ldr x8,[x8]` → test bit 0..6
    (`tbnz w8,#0..#6`) để thêm tên experiment (`0x25ab440, 0x25ab458, ...`) vào
    vector; các chuỗi format `", "` (`0x1f81cfd`) và
    `"Experiment(s) active: {}"` (`0x1f553fb`) xuất hiện ngay sau đó tại
    `0xecca388..0xecca404` (log kết quả).
  - `0x11a7cce8`: đọc global vector entry 24 B tại `0x14361498` (begin/end);
    vòng lặp `0x11a7cf74..0x11a7cf88` đọc mask tại `[x20+0x18]`
    (`x20 = args+0x348`) → `[x11 + ...]`; nếu entry không rỗng thì kiểm tra
    bit. Bước B (thiếu `[x20+0x18]`) crash tại `+0x11a7cf80` chứng tỏ global
    vector này **không rỗng** lúc runtime; thêm `fake_mask_b` zero → vòng lặp
    bỏ qua hết, trả vector rỗng.
- Khi vector rỗng, `0xecca384 b.eq 0xecca418`:
  - `0xecca418..0xecca424`: lock mutex `0x14177460`.
  - `0xecca42c: ldr x23,[0x14177540]`; `0xecca430: cbz x23,#0xeccdfe4`.
  - Loader đọc trực tiếp lúc runtime (sau khi dlopen + constructors):
    `[base+0x14177540]=0`, `[base+0x14177548]=0`, `[base+0x14177550]=0`.
    Cả 3 là `.bss` không có relocation, không được constructor nào set trong
    probe này → `cbz` nhảy `0xeccdfe4`.
- `0xeccdfe4..0xecce03c`: nhánh dọn dẹp (gọi `0x13626830` trên `x22+8/+0x10`,
  `sp+0x208/0x210`, `0x137b41d0`, rồi `b 0xecceb68`).
- `0xecceb68: add x0,sp,#0xa00; bl 0x8e60944` (destructor container trên stack
  chưa được khởi tạo đúng) → `0x8e60990: ldur x20,[x22,#-8]` fault `0x0`,
  `lr=+0xecceb70`. Đây là crash trong cleanup, không phải trap `0xdeadc0de`.

Kết luận 2.9: giả thuyết 2.7 được kiểm chứng động — chỉ cần `this+0x120` (bit0=1)
và `this+0x130` là `initializeServer` vượt qua guard đầu và đi sâu vào thân hàm;
nhưng để đi tiếp cần thêm `args+0x348` (wrapper cờ experiment) và các global
`.bss` runtime (`0x14177540/48/50`, mutex/registry `0x14177460`) được khởi tạo
bởi bootstrap thật. Với `--fake-context` hiện tại, hàm đi tới nhánh cleanup
`0xeccdfe4` rồi fault trong destructor `0x8e60944` tại `+0x8e60990`.

## 3. Kết luận cho app Android

1. **Không có entry headless** trong `libminecraftpe.so`; toàn bộ chuỗi server đi
   qua vtable indirect (`0x13a67e38` → factory tạo object 0x3a0; `0x13a67e40` →
   bootstrap dựng `StartupArguments` → `initializeServer`), nên **không thể gọi
   an toàn** nếu chưa dựng được object graph và `JNIEnv*`.
2. Vì vậy app cung cấp 2 chế độ:
   - `headless_loader`: dùng `bds_android_loader` (probe + console + IPC) để
     test/debug hạ tầng stub, log, config, world/pack manager; không kỳ vọng
     server logic chạy.
   - `jni_gameactivity_host`: khung thử nghiệm tạo `JNIEnv*` giả (JavaVM/JNI
     function table tối thiểu; từ 2026-12-31 `GetEnv`/`AttachCurrentThread`
     trả `JNIEnv*` giả thay vì null) + `ANativeWindow`/`AAssetManager` stub, nạp
     `libminecraftpe.so`, gọi `JNI_OnLoad(env, NULL)` và
     `GameActivity_initializeNativeCode` (nếu người dùng bật cờ
     `--jni-gameactivity`); mặc định **tắt** vì rủi ro crash/PairIP. Với
     `FindClass` stub trả null, `JNI_OnLoad` hiện kết thúc sạch (return 0, log
     "Failed to initialize JavaClassLoader") thay vì crash `0x136e3e70`.
3. Các offset trong `bds_offsets.json` chỉ là **giả thuyết có bằng chứng tĩnh**
   (`factory`, `ctor`, `bootstrap`, `initialize_server`), không bịa thêm offset
   nào cho `this->f_368` hoặc layout `StartupArguments`.
4. `--run` với `this` zero-fill crash tại `0xecca468` là **đúng theo thiết kế
   trap** của `initializeServer` (2.7): cần context graph thật (`this+0x120`,
   `this+0x130`, …) do constructor `0xecc88ec` nạp từ `x0+0x18` của factory; chỉ
   cấp phát thêm bộ nhớ zero không thể đi qua guard. Flag thực nghiệm
   `--fake-context` (2.9) xác nhận điều này: vượt guard → cần `args+0x348` →
   gặp global `.bss` `0x14177540/48/50` chưa khởi tạo → cleanup → fault tại
   `0x8e60990` (destructor `0x8e60944`).
5. **Đường chạy server thật (2026-12-31, cập nhật đợt 3 — Helix native, đã bỏ
   box64):** không đi qua `libminecraftpe.so` và cũng không còn dùng BDS+box64;
   server là **Helix 1.26.70 native ARM64** (server Go viết lại từ BDS
   decompile, game 26.70 "Deep Freeze", protocol 2259, NetherNet TCP 19132 +
   LAN UDP 7551) — mode `helix` (mặc định) của `bds_rootd` 1.4.1 (1.4.0 thêm
   `EXPORTBDS` + app nút Export `.mcworld`, Helix patch 0002 `__bds_export`;
   1.4.1 thêm `split_pair` TAB cho `WRITE/RENAME/COPY/COPYIN/EXPORT` + symlink
   `<base>/helix/behavior_packs` và app sửa import pack: `.mcaddon` dạng thư mục,
   tên có `§`/khoảng trắng; đã import VeinMiner + ZenXveda, bật 4 pack, Helix nạp
   cả 2 BP — 2 pack này dùng Script API nên không có hiệu ứng trong game). Đã kiểm chứng
   trên RMX3235: boot ~8–9 s, RSS ~0,28–0,41 GB, world BDS 26.70 thật tự convert
   sang `.hx` (giữ bản gốc; `type=vanilla`), client thật `ItsDinhmcReal` join +
   spawn + vào nether, `CONSOLE list/help`, STOP/START giữ world, live export
   `.mcworld` 60,4 MB `testzip None` (12,7 s / 11,7 s, RSS sau export 120 MB). Chi tiết,
   patch, giới hạn và bằng chứng: `native_bds/experiments/helix_native/README.md`.
   Đường BDS+box64 cũ (đợt 2) đã ngừng dùng: `box64` → `box64.disabled`, mode
   `box64` bị xoá khỏi rootd/script/app; tài liệu lịch sử ở
   `native_bds/experiments/bds_box64/README.md`. Nhánh `libminecraftpe.so` trong
   tài liệu này giữ vai trò thí nghiệm/reverse engineering, không phải đường
   khởi động server.
