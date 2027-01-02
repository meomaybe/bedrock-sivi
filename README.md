# BDS Local

Chạy máy chủ Minecraft Bedrock **1.26.70** ngay trên điện thoại Android đã root, rồi điều khiển bằng app **BDS Local Controller**.

English: a rooted Android phone hosts a local Bedrock server. The controller app starts the server, edits settings, and manages worlds and packs.

[![Release](https://img.shields.io/github/v/release/meomaybe/bedrock-sivi)](https://github.com/meomaybe/bedrock-sivi/releases/latest)
[![Minecraft](https://img.shields.io/badge/Minecraft-1.26.70-3C8527)](https://www.minecraft.net/)
[![Protocol](https://img.shields.io/badge/protocol-2259-blue)](https://github.com/meomaybe/bedrock-sivi)
[![Android](https://img.shields.io/badge/Android-8.0%2B-3DDC84)](https://developer.android.com/)

Đây không phải sản phẩm chính thức của Minecraft. Dự án không liên kết với Mojang hay Microsoft.

## Dự án làm gì

Máy chủ thật trên máy là **Helix**: bản viết lại bằng Go của Bedrock Dedicated Server, protocol 2259. App Android không chạy game. App nói chuyện với daemon root `bds_rootd`, daemon này bật Helix, gửi lệnh console, và quản lý file world/pack.

Ba phần trong repo:

| Thư mục | Vai trò |
|---|---|
| [`helix/`](helix/) | Engine máy chủ Go, protocol 2259 / game 1.26.70 |
| [`native_bds/`](native_bds/) | Daemon root `bds_rootd` và loader native |
| [`android_app/`](android_app/) | App điều khiển Kotlin + Jetpack Compose |

Luồng chạy mặc định là mode `helix`:

```text
Minecraft client  --TCP 19132-->  Helix
App BDS Local     --Unix socket-->  bds_rootd  -->  helix
LAN discovery     --UDP 7551-->  Helix
```

## Tính năng

- Bật, dừng, restart máy chủ từ điện thoại
- Console trực tiếp, log theo thời gian thực
- Sửa `server.properties` và đổi setting khi world đang chạy
- Import / export world `.mcworld`, backup, clone
- Import pack `.mcpack` / `.mcaddon`
- Client Bedrock vào được qua LAN, cổng TCP `19132`
- Tự bật experiment Off-hand Parity khi Helix mở world
- Plugin Go `localmods` cho VeinMiner và ZenRegeneration

Release mới nhất: [v1.0.1](https://github.com/meomaybe/bedrock-sivi/releases/tag/v1.0.1).

## Yêu cầu

- Điện thoại Android đã root, Android 8.0 trở lên
- `adb` trên máy tính nếu cài từ release hoặc từ source
- Client Minecraft Bedrock **1.26.70** trở lên, cùng mạng LAN với điện thoại
- Để build từ source: Go theo `helix/go.mod`, JDK 17, Android SDK 34, NDK r27c

Helix trong release Android là binary ARM64 tĩnh. Máy userspace 32-bit vẫn chạy được Helix nếu kernel là ARM64. Daemon và app dùng ABI của userspace: `arm64-v8a` hoặc `armeabi-v7a`.

## Cài từ release

Tải asset tại [Releases](https://github.com/meomaybe/bedrock-sivi/releases/latest):

| File | Dùng để |
|---|---|
| `app-debug.apk` | App điều khiển, ký debug |
| `helix-arm64` | Binary máy chủ Helix |
| `native_bds-arm64-v8a.zip` | Runtime cho máy userspace 64-bit |
| `native_bds-armeabi-v7a.zip` | Runtime cho máy userspace 32-bit |

1. Bật USB debugging hoặc wireless debugging, rồi kết nối `adb`.
2. Cài app:

```shell
adb install -r app-debug.apk
```

3. Giải nén đúng file `native_bds-*.zip` theo ABI của máy, rồi đẩy runtime vào `/data/local/tmp/native_bds`.
4. Đẩy `helix-arm64` thành `/data/local/tmp/native_bds/helix/helix` và cấp quyền chạy.
5. Mở **BDS Local Controller**, cấp quyền root, rồi Start.

World, pack và cấu hình nằm dưới `/data/local/tmp/native_bds`. Giữ thư mục này khi cập nhật binary.

APK release hiện ký bằng debug key, dùng để thử local.

## Vào server

Trên client Minecraft:

1. Mở **Play** → **Servers** → **Add Server**
2. Address: IP LAN của điện thoại, ví dụ `192.168.1.234`
3. Port: `19132`

Cùng Wi-Fi thì tab LAN cũng có thể thấy server nhờ discovery UDP `7551`. Nếu chơi từ ngoài mạng, cần một đường TCP tới cổng `19132` của máy chủ.

Lần đầu chưa ai là operator. Thêm tên trong `permissions.json` trên máy chủ, hoặc gõ `op <tên>` trên console của app.

## Build từ source

### Helix

```shell
cd helix
go test ./...
go build -o helix ./cmd/helix
```

Bản Android ARM64:

```shell
cd helix
set GOOS=linux
set GOARCH=arm64
set CGO_ENABLED=0
go build -ldflags="-checklinkname=0 -s -w" -o helix-arm64 ./cmd/helix
```

Trên macOS/Linux dùng `export` thay cho `set`.

### Runtime native

```shell
cd native_bds
ANDROID_NDK_HOME=/path/to/android-ndk-r27c ./build_loader.sh
BDS_ABI=armeabi-v7a ANDROID_NDK_HOME=/path/to/android-ndk-r27c ./build_loader.sh
```

### App Android

```shell
cd android_app
./gradlew assembleDebug
```

Trên Windows dùng `gradlew.bat`. APK ra ở `android_app/app/build/outputs/apk/debug/app-debug.apk`.

Cài app + runtime lên máy root:

```shell
android_app/scripts/install_and_run.sh --mode helix
```

Chi tiết build nằm trong README của từng thư mục.

## Tài liệu

- [Giới hạn và rủi ro](docs/NATIVE_APP_LIMITATIONS.md)
- [App Android](android_app/README.md)
- [Runtime native](native_bds/README.md)
- [Helix trên Android](native_bds/experiments/helix_native/README.md)
- [Helix engine](helix/README.md)
- [Helix status](helix/STATUS.md)
- [Đóng góp](CONTRIBUTING.md)

## Giới hạn hiện tại

- Máy phải root. App cần `su` để khởi động daemon.
- Đường loader `libminecraftpe.so` vẫn là thử nghiệm. Server chơi được hiện tại là Helix.
- Pack Script API `@minecraft/server` chưa chạy JavaScript. Hiệu ứng VeinMiner và ZenRegeneration đến từ plugin Go gắn trong Helix.
- Helix vẫn đang phát triển. Một số hành vi mob và lệnh có thể khác BDS.
- Công tắc invisible armor trên client chưa xong.

Đọc [docs/NATIVE_APP_LIMITATIONS.md](docs/NATIVE_APP_LIMITATIONS.md) trước khi cài lên máy thật.

## Giấy phép

Phần Helix theo giấy phép của Helix: [PolyForm Noncommercial 1.0.0](helix/LICENSE), kèm [NOTICE](helix/NOTICE.md). Không bán Helix hay mã của Helix.

Không commit world, key máy chủ, `local.properties`, APK hay binary build vào git. Xem [NOTICE.md](NOTICE.md).
