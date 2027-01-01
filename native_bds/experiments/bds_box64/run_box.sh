#!/system/bin/sh
# Chạy box64 (glibc aarch64) + BDS x86_64 trực tiếp trên kernel arm64, không cần chroot.
# BDSBOX_DIR mặc định là thư mục chứa script này (ví dụ
# /data/local/tmp/native_bds/bdsbox); cần có arm64/, x64/, bds/.
BASE="${BDSBOX_DIR:-$(cd "$(dirname "$0")" && pwd)}"
export BOX64_LD_LIBRARY_PATH="$BASE/x64${BOX64_LD_LIBRARY_PATH:+:$BOX64_LD_LIBRARY_PATH}"
export BOX64_NOBANNER="${BOX64_NOBANNER-1}"
export BOX64_LOG="${BOX64_LOG-0}"
exec "$BASE/arm64/ld-linux-aarch64.so.1" --library-path "$BASE/arm64" "$BASE/arm64/box64" "$@"
