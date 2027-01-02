# Contributing

Cảm ơn bạn muốn sửa BDS Local.

## Trước khi mở pull request

1. Giữ thay đổi trong đúng phần: `helix/`, `native_bds/`, hoặc `android_app/`.
2. Không commit world, key, `local.properties`, APK, hay binary build.
3. Chạy kiểm tra của phần bạn sửa.

Helix:

```shell
cd helix
go test ./...
```

App Android:

```shell
cd android_app
./gradlew testDebugUnitTest assembleDebug
```

Runtime native: build lại bằng `native_bds/build_loader.sh` cho ABI bạn đụng tới.

## Báo lỗi

Khi mở issue, ghi:

- máy Android, bản Android, ABI, tình trạng root
- bản release hoặc commit
- mode chạy (`helix` là đường chơi được hiện tại)
- bước tái hiện, log app, và đoạn `loader.log` liên quan

Đọc [docs/NATIVE_APP_LIMITATIONS.md](docs/NATIVE_APP_LIMITATIONS.md) trước khi báo một giới hạn đã biết.
