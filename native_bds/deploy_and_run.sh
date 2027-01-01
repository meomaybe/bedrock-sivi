#!/usr/bin/env bash
# deploy_and_run.sh - host-side helper: push the loader, stubs, bundled Android
# libraries and assets to a rooted arm64-v8a or armeabi-v7a device, then start
# run_native_bds.sh.
#
# Usage (from native_bds/):
#   ./deploy_and_run.sh                # push + probe + interactive console
#   BDS_MODE=run ./deploy_and_run.sh   # push + experimental --run + console
#   SKIP_PUSH=1 ./deploy_and_run.sh    # relaunch without re-pushing files
#   BDS_DEVICE=<serial> ./deploy_and_run.sh
#
# The runtime dist is selected from the device ABI:
#   arm64-v8a   -> dist/               + lib/arm64-v8a
#   armeabi-v7a -> dist/armeabi-v7a/   + lib/armeabi-v7a (if present)
#
# Requirements: adb in PATH, rooted device with `su`.
set -euo pipefail

# Git Bash / MSYS2 on Windows: keep /data/local/tmp/... device paths intact.
if [ -n "${MSYSTEM:-}" ]; then
  export MSYS_NO_PATHCONV="${MSYS_NO_PATHCONV:-1}"
  export MSYS2_ARG_CONV_EXCL="${MSYS2_ARG_CONV_EXCL-*}"
fi

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
pkg_root="$(cd "$ROOT/.." && pwd)"
ADB_BIN="${ADB:-adb}"
REMOTE="${BDS_REMOTE:-/data/local/tmp/native_bds}"
MODE="${BDS_MODE:-probe}"

command -v "$ADB_BIN" >/dev/null 2>&1 || { echo "adb not found in PATH (set ADB=/path/to/adb)" >&2; exit 1; }
if [ -n "${BDS_DEVICE:-}" ]; then ADB=("$ADB_BIN" -s "$BDS_DEVICE"); else ADB=("$ADB_BIN"); fi
local_path() { printf '%s\n' "$1"; }
if command -v cygpath >/dev/null 2>&1; then
  local_path() { cygpath -w "$1"; }
fi
adb_push() {
  "${ADB[@]}" push "$(local_path "$1")" "$2"
}

"${ADB[@]}" get-state >/dev/null 2>&1 || { echo "no adb device (set BDS_DEVICE or run adb devices)" >&2; exit 1; }
ABI="$("${ADB[@]}" shell getprop ro.product.cpu.abi 2>/dev/null | tr -d '\r')"
echo "device abi: ${ABI:-unknown}"
case "$ABI" in
  arm64-v8a)   ABI_DIST="$ROOT/dist" ; DEFAULT_LIB_DIR="$pkg_root/lib/arm64-v8a" ;;
  armeabi-v7a) ABI_DIST="$ROOT/dist/armeabi-v7a" ; DEFAULT_LIB_DIR="$pkg_root/lib/armeabi-v7a" ;;
  *) echo "unsupported device ABI '$ABI' (supported: arm64-v8a, armeabi-v7a)" >&2; exit 1 ;;
esac
ABI_DIST="${BDS_DIST_DIR:-$ABI_DIST}"
if ! "${ADB[@]}" shell "su -c id" 2>/dev/null | grep -q "uid=0"; then
  echo "su -c id did not return uid=0; root is required (Magisk/KernelSU)." >&2
  exit 1
fi

if [ "${SKIP_PUSH:-0}" != "1" ]; then
  [ -f "$ABI_DIST/bds_android_loader" ] || { echo "missing $ABI_DIST/bds_android_loader - run ./build_loader.sh first (armeabi-v7a: BDS_ABI=armeabi-v7a ./build_loader.sh)" >&2; exit 1; }
  for so in libEGL.so libGLESv2.so libfmod.so libbdsshims.so; do
    [ -f "$ABI_DIST/stubs/$so" ] || { echo "missing $ABI_DIST/stubs/$so - run ./build_loader.sh first" >&2; exit 1; }
  done
  SRC_LIB="${BDS_SRC_LIB_DIR:-$DEFAULT_LIB_DIR}"
  SRC_ASSETS="${BDS_SRC_ASSETS_DIR:-$pkg_root/assets/assets}"
  HAVE_BUNDLED_LIBS=1
  if [ ! -f "$SRC_LIB/libminecraftpe.so" ]; then
    if [ "$ABI" = "armeabi-v7a" ] && [ -z "${BDS_SRC_LIB_DIR:-}" ]; then
      echo "note: no 32-bit libminecraftpe.so in $SRC_LIB (repo ships arm64 libs only)." >&2
      echo "      pushing loader/rootd/stubs only; the real Bedrock server will not dlopen on $ABI." >&2
      HAVE_BUNDLED_LIBS=0
    else
      echo "missing $SRC_LIB/libminecraftpe.so" >&2; exit 1
    fi
  fi
  HAVE_ASSETS=1
  if [ ! -d "$SRC_ASSETS" ]; then
    if [ "$ABI" = "armeabi-v7a" ] && [ "$HAVE_BUNDLED_LIBS" = "0" ]; then
      HAVE_ASSETS=0
    else
      echo "missing assets dir: $SRC_ASSETS" >&2; exit 1
    fi
  fi

  echo "== pushing to $REMOTE =="
  "${ADB[@]}" shell "su -c 'mkdir -p $REMOTE/lib $REMOTE/stubs $REMOTE/data $REMOTE/assets'"
  adb_push "$ABI_DIST/bds_android_loader" "$REMOTE/bds_android_loader"
  adb_push "$ABI_DIST/bds_offsets.json" "$REMOTE/bds_offsets.json"
  adb_push "$ROOT/run_native_bds.sh" "$REMOTE/run_native_bds.sh"
  for so in libEGL.so libGLESv2.so libfmod.so libbdsshims.so; do
    adb_push "$ABI_DIST/stubs/$so" "$REMOTE/stubs/$so"
  done
  if [ "$HAVE_BUNDLED_LIBS" = "1" ]; then
    echo "-- pushing bundled libraries ($(du -sh "$SRC_LIB" 2>/dev/null | cut -f1) incl. libminecraftpe.so; this takes a while)"
    adb_push "$SRC_LIB/." "$REMOTE/lib/"
  fi
  if [ "$HAVE_ASSETS" = "1" ]; then
    echo "-- pushing assets ($(du -sh "$SRC_ASSETS" 2>/dev/null | cut -f1))"
    adb_push "$SRC_ASSETS/." "$REMOTE/assets/"
  fi
  # Sample server.properties: create only if the device does not already have one.
  adb_push "$ROOT/config/server.properties" "$REMOTE/server.properties.sample"
  "${ADB[@]}" shell "su -c 'if [ ! -f $REMOTE/data/server.properties ]; then cp $REMOTE/server.properties.sample $REMOTE/data/server.properties; fi'"

  "${ADB[@]}" shell "su -c 'chmod 755 $REMOTE/bds_android_loader $REMOTE/run_native_bds.sh; chmod 644 $REMOTE/lib/*.so $REMOTE/stubs/*.so $REMOTE/bds_offsets.json; chown -R root:root $REMOTE 2>/dev/null || true'"
fi

echo "== launching on device (mode=$MODE, root) =="
# Run inside the root shell with interactive tty so the loader console works.
CMD="cd $REMOTE && BDS_BASE=$REMOTE BDS_MODE=$MODE BDS_CONSOLE=1 sh ./run_native_bds.sh"
exec "${ADB[@]}" shell -t "su -c '$CMD'"
