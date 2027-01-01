#!/usr/bin/env bash
# build_loader.sh - cross-compile bds_android_loader + headless stub libraries
# for Android (arm64-v8a or armeabi-v7a) using the NDK clang wrappers directly.
#
# Requirements: Android NDK r26+ (tested with r27c).  No CMake/Ninja required.
#
# Usage:
#   ANDROID_NDK_HOME=/path/to/android-ndk-r27c ./build_loader.sh
#   ANDROID_API=34 ./build_loader.sh
#   BDS_ABI=armeabi-v7a ANDROID_NDK_HOME=/path/to/android-ndk-r27c ./build_loader.sh
#
# BDS_ABI selects the target ABI:
#   arm64-v8a   (default) -> dist/                 (kept stable for docs/scripts)
#   armeabi-v7a           -> dist/armeabi-v7a/     (does not overwrite arm64 dist)
# Override the output directory explicitly with BDS_DIST=/path.
#
# Outputs (under $DIST):
#   bds_android_loader
#   bds_rootd
#   stubs/libEGL.so        (SONAME libEGL.so)
#   stubs/libGLESv2.so     (SONAME libGLESv2.so)
#   stubs/libfmod.so       (SONAME libfmod.so)
#   stubs/libbdsshims.so   (SONAME libbdsshims.so - weak _ZTH* TLS shims)
#   bds_offsets.json, config/server.properties, run_native_bds.sh, root_daemon.sh
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
API="${ANDROID_API:-34}"
ABI="${BDS_ABI:-arm64-v8a}"

die() { echo "build_loader.sh: $*" >&2; exit 1; }

case "$ABI" in
  arm64-v8a)
    TRIPLE="aarch64-linux-android"
    DEFAULT_DIST="$ROOT/dist"
    TRAMP_SRC="$ROOT/loader/trampoline.S"
    EXTRA_CXX=(-Wl,-z,max-page-size=16384)
    ;;
  armeabi-v7a)
    TRIPLE="armv7a-linux-androideabi"
    DEFAULT_DIST="$ROOT/dist/armeabi-v7a"
    TRAMP_SRC="$ROOT/loader/trampoline_arm.cpp"
    EXTRA_CXX=(-Wl,--fix-cortex-a8)
    ;;
  *) die "unsupported BDS_ABI '$ABI' (supported: arm64-v8a, armeabi-v7a)" ;;
esac
DIST="${BDS_DIST:-$DEFAULT_DIST}"
STUB_OUT="$DIST/stubs"
OBJ="$ROOT/build/obj-$ABI"

detect_host() {
  case "$(uname -s)" in
    Linux*)                 echo "linux-x86_64" ;;
    Darwin*)                echo "darwin-x86_64" ;;
    MINGW*|MSYS*|CYGWIN*)   echo "windows-x86_64" ;;
    *)                      echo "unsupported" ;;
  esac
}

HOST_TAG="$(detect_host)"
[ "$HOST_TAG" != "unsupported" ] || die "unsupported host: $(uname -s)"

# --- locate NDK -------------------------------------------------------------
NDK="${ANDROID_NDK_HOME:-${ANDROID_NDK_ROOT:-${ANDROID_NDK:-}}}"
if [ -z "$NDK" ] && [ $# -ge 1 ] && [ -d "${1:-}" ]; then NDK="$1"; fi
if [ -z "$NDK" ]; then
  for cand in \
    "$ROOT/../android-ndk-r27c" \
    "$ROOT/../../android-ndk-r27c" \
    "$HOME/android-ndk-r27c" \
    "$HOME/Android/Sdk/ndk/"* \
    "/c/Android/android-ndk-r27c" \
    "/c/Android/Sdk/ndk/"* \
    "/opt/android-ndk-r27c" \
    "/opt/android-sdk/ndk/"*
  do
    if [ -d "$cand/toolchains/llvm/prebuilt/$HOST_TAG/bin" ]; then NDK="$cand"; break; fi
  done
fi
[ -n "$NDK" ] || die "Android NDK not found. Set ANDROID_NDK_HOME or pass the NDK path as the first argument."
BIN="$NDK/toolchains/llvm/prebuilt/$HOST_TAG/bin"
[ -d "$BIN" ] || die "NDK toolchain dir not found: $BIN"

pick_tool() {
  if [ -x "$BIN/$1" ]; then echo "$BIN/$1"
  elif [ -x "$BIN/$1.exe" ]; then echo "$BIN/$1.exe"
  else die "tool not found in NDK: $1"; fi
}

CXX="$(pick_tool "${TRIPLE}${API}-clang++")"
CC="$(pick_tool "${TRIPLE}${API}-clang")"
AR="$(pick_tool llvm-ar)"
READELF="$(pick_tool llvm-readelf)"
NM="$(pick_tool llvm-nm)"
STRIP="$(pick_tool llvm-strip)"

echo "== bds_android_loader build ($ABI) =="
echo "  NDK       : $NDK"
echo "  host tag  : $HOST_TAG"
echo "  API level : $API"
echo "  ABI       : $ABI"
"$CXX" --version | head -n 1

# Only clear our own outputs: for arm64 DIST contains dist/armeabi-v7a, keep it.
rm -rf "$OBJ" "$STUB_OUT"
rm -f "$DIST/bds_android_loader" "$DIST/bds_rootd"
mkdir -p "$STUB_OUT" "$OBJ" "$DIST"

COMMON_CXX=(-std=c++17 -O2 -Wall -Wextra -D_GNU_SOURCE -fPIC -fPIE
            -DBDS_TARGET_ABI="\"$ABI\"" "${EXTRA_CXX[@]}"
            -I"$ROOT/loader" -I"$ROOT")
LOADER_SRCS=(
  "$ROOT/loader/bds_android_loader.cpp"
  "$ROOT/loader/app_platform_headless.cpp"
  "$ROOT/loader/server_properties.cpp"
  "$ROOT/loader/recon_offsets.cpp"
  "$ROOT/loader/signal_guard.cpp"
  "$ROOT/loader/control_server.cpp"
  "$ROOT/loader/pairip_check.cpp"
  "$ROOT/loader/jni_host.cpp"
  "$TRAMP_SRC"
)

echo "-- compiling loader"
# NOTE: do NOT link -landroid: the loader uses no libandroid symbol, and on
# device the system libandroid.so pulls libgui.so which resolves egl* against
# our stub libEGL.so (in LD_LIBRARY_PATH) and fails to link (missing
# eglDestroySyncKHR) after the loader re-execs itself with the stub dir.
"$CXX" "${COMMON_CXX[@]}" -pie "${LOADER_SRCS[@]}" \
  -static-libstdc++ -o "$DIST/bds_android_loader" -llog -ldl
"$STRIP" --strip-unneeded "$DIST/bds_android_loader"

echo "-- compiling root daemon (bds_rootd)"
"$CXX" "${COMMON_CXX[@]}" -pie "$ROOT/rootd/bds_rootd.cpp" \
  -static-libstdc++ -o "$DIST/bds_rootd" -llog
"$STRIP" --strip-unneeded "$DIST/bds_rootd"

build_stub() {
  local out="$1" src="$2" soname="$3"; shift 3
  echo "-- compiling stub $soname <- $(basename "$src")"
  "$CC" -O2 -Wall -Wextra -D_GNU_SOURCE -fPIC -fvisibility=hidden \
    "${EXTRA_CXX[@]}" -shared "$src" \
    -Wl,-soname,"$soname" -Wl,--allow-shlib-undefined "$@" \
    -o "$STUB_OUT/$soname"
  "$STRIP" --strip-unneeded "$STUB_OUT/$soname"
}

echo "-- compiling headless stubs"
build_stub EGL      "$ROOT/stubs/egl_stub.c"  libEGL.so
build_stub GLESv2   "$ROOT/stubs/gles_stub.c" libGLESv2.so
build_stub fmod     "$ROOT/stubs/fmod_stub.c" libfmod.so
build_stub bdsshims "$ROOT/stubs/tls_stub.c"  libbdsshims.so

cp "$ROOT/bds_offsets.json" "$DIST/bds_offsets.json"
mkdir -p "$DIST/config"
cp "$ROOT/config/server.properties" "$DIST/config/server.properties"
cp "$ROOT/run_native_bds.sh" "$DIST/run_native_bds.sh"
if [ -f "$ROOT/../android_app/scripts/root_daemon.sh" ]; then
  cp "$ROOT/../android_app/scripts/root_daemon.sh" "$DIST/root_daemon.sh"
  chmod +x "$DIST/root_daemon.sh" 2>/dev/null || true
fi
chmod +x "$DIST/bds_android_loader" "$DIST/bds_rootd" "$DIST/run_native_bds.sh" 2>/dev/null || true

echo
echo "== verification =="
for so in libEGL.so libGLESv2.so libfmod.so libbdsshims.so; do
  soname="$("$READELF" -d "$STUB_OUT/$so" | sed -n 's/.*SONAME.*\[\(.*\)\].*/\1/p')"
  exports="$("$NM" -D --defined-only "$STUB_OUT/$so" | wc -l | tr -d ' ')"
  imports="$("$NM" -D --undefined-only "$STUB_OUT/$so" | wc -l | tr -d ' ')"
  printf "  %-18s SONAME=%-16s exports=%-4s undefined=%s\n" "$so" "${soname:-<none>}" "$exports" "$imports"
done
echo "  loader:"
"$READELF" -h "$DIST/bds_android_loader" | grep -E 'Class:|Machine:' | sed 's/^/    /'
"$READELF" -d "$DIST/bds_android_loader" | grep -E 'NEEDED' | sed 's/^/    /'
echo "  loader size: $(wc -c < "$DIST/bds_android_loader" | tr -d ' ') bytes"
echo "  rootd size : $(wc -c < "$DIST/bds_rootd" | tr -d ' ') bytes"
echo "  rootd class: $("$READELF" -h "$DIST/bds_rootd" | sed -n 's/.*Class: *//p' | head -n 1) / $("$READELF" -h "$DIST/bds_rootd" | sed -n 's/.*Machine: *//p' | head -n 1)"

echo
echo "Build OK ($ABI). Dist directory: $DIST"
echo "Next: ./deploy_and_run.sh   (host helper) or push dist/ + lib/ + assets/ to /data/local/tmp/native_bds and run run_native_bds.sh as root."
