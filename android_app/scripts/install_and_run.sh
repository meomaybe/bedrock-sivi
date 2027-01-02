#!/usr/bin/env bash
# install_and_run.sh - deploy the BdsLocalController app + native runtime and
# start bds_rootd on a rooted arm64-v8a or armeabi-v7a Android device (adb required).
#
# What it does:
#   1. builds nothing (run gradle assembleDebug and native_bds/build_loader.sh first);
#   2. installs android_app/app/build/outputs/apk/debug/app-debug.apk via adb;
#   3. pushes bds_android_loader, bds_rootd, stubs, bds_offsets.json, root_daemon.sh
#      and config templates into /data/local/tmp/native_bds (world-writable base
#      is chmod'ed to 0755; binaries 0755, data files 0644). The runtime dist is
#      chosen from the device ABI: arm64-v8a -> native_bds/dist,
#      armeabi-v7a -> native_bds/dist/armeabi-v7a (override with --dist);
#   4. optionally copies Bedrock game libs (libminecraftpe.so, libpairipcore.so)
#      from --game-lib-dir into <base>/lib and assets from --assets-dir into <base>/assets;
#   5. creates the per-install token inside the app's private files dir
#      (/data/data/<pkg>/files/rootd.token, 0600, owner = app uid);
#   6. launches bds_rootd through `su -c root_daemon.sh start ...` with
#      --socket/--token-file pointing into the app's private dir so the app can
#      connect over AF_UNIX (SELinux-friendly; falls back to <base>/run via the
#      app's legacy candidate if the private socket is blocked).
#
# Usage:
#   scripts/install_and_run.sh [--serial SERIAL] [--no-install] [--no-start]
#                              [--mode helix|headless|jni] [--pairip warn|strict|off]
#                              [--cpus 4,5,6,7] [--nice -15]
#                              [--game-lib-dir DIR] [--assets-dir DIR]
#                              [--apk PATH] [--dist DIR]
# Environment: ADB=/path/to/adb to override the adb binary.
set -euo pipefail

# Git Bash / MSYS2 on Windows: keep /data/local/tmp/... device paths intact when
# they are passed to the native adb.exe (otherwise they become C:/Program Files/Git/...).
if [ -n "${MSYSTEM:-}" ]; then
  export MSYS_NO_PATHCONV="${MSYS_NO_PATHCONV:-1}"
  export MSYS2_ARG_CONV_EXCL="${MSYS2_ARG_CONV_EXCL-*}"
fi

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PKG="com.bedrock.localbds"
BASE="/data/local/tmp/native_bds"
ADB="${ADB:-adb}"
SERIAL=""
DO_INSTALL=1
DO_START=1
MODE="headless"
PAIRIP="warn"
CPUS=""
NICE=""
GAME_LIB_DIR=""
ASSETS_DIR=""
APK="$ROOT/android_app/app/build/outputs/apk/debug/app-debug.apk"
DIST=""

die() { echo "install_and_run.sh: $*" >&2; exit 1; }
log() { echo "[install_and_run] $*"; }

while [ $# -gt 0 ]; do
  case "$1" in
    --serial) SERIAL="${2:-}"; shift 2 ;;
    --no-install) DO_INSTALL=0; shift ;;
    --no-start) DO_START=0; shift ;;
    --mode) MODE="${2:-}"; shift 2 ;;
    --pairip) PAIRIP="${2:-}"; shift 2 ;;
    --cpus) CPUS="${2:-}"; shift 2 ;;
    --nice) NICE="${2:-}"; shift 2 ;;
    --game-lib-dir) GAME_LIB_DIR="${2:-}"; shift 2 ;;
    --assets-dir) ASSETS_DIR="${2:-}"; shift 2 ;;
    --apk) APK="${2:-}"; shift 2 ;;
    --dist) DIST="${2:-}"; shift 2 ;;
    -h|--help) sed -n '2,30p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) die "unknown argument: $1" ;;
  esac
done
case "$MODE" in helix|headless|jni) ;; *) die "invalid --mode '$MODE' (helix|headless|jni)" ;; esac
case "$PAIRIP" in warn|strict|off) ;; *) die "invalid --pairip '$PAIRIP' (warn|strict|off)" ;; esac

ADB_CMD=("$ADB")
if [ -n "$SERIAL" ]; then ADB_CMD+=(-s "$SERIAL"); fi
adb_shell() { "${ADB_CMD[@]}" shell "$@"; }
adb_root() { "${ADB_CMD[@]}" shell "su -c \"$1\""; }
# Local paths must be Windows-style when handed to adb.exe (MSYS path conversion
# is disabled so remote /data/local/tmp/... arguments survive intact).
local_path() { printf '%s\n' "$1"; }
if command -v cygpath >/dev/null 2>&1; then
  local_path() { cygpath -w "$1"; }
fi
adb_push() {
  local src dst
  src="$(local_path "$1")"; dst="$2"
  "${ADB_CMD[@]}" push "$src" "$dst" >/dev/null
}

log "checking device ..."
"${ADB_CMD[@]}" get-state >/dev/null || die "no adb device (set --serial or start adb)"
ABI="$(adb_shell getprop ro.product.cpu.abi | tr -d '\r')"
log "device ABI: $ABI"
case "$ABI" in
  arm64-v8a)   [ -n "$DIST" ] || DIST="$ROOT/native_bds/dist" ;;
  armeabi-v7a) [ -n "$DIST" ] || DIST="$ROOT/native_bds/dist/armeabi-v7a" ;;
  *) die "unsupported device ABI '$ABI' (supported: arm64-v8a, armeabi-v7a)" ;;
esac
log "runtime dist: $DIST"
[ -f "$DIST/bds_android_loader" ] || die "missing $DIST/bds_android_loader (run native_bds/build_loader.sh; for armeabi-v7a: BDS_ABI=armeabi-v7a ./build_loader.sh)"
[ -f "$DIST/bds_rootd" ] || die "missing $DIST/bds_rootd (run native_bds/build_loader.sh)"
[ -d "$DIST/stubs" ] || die "missing $DIST/stubs"
[ -f "$ROOT/native_bds/bds_offsets.json" ] || die "missing native_bds/bds_offsets.json"
[ -f "$ROOT/android_app/scripts/root_daemon.sh" ] || die "missing android_app/scripts/root_daemon.sh"

# ELF class check: 1 = ELF32, 2 = ELF64 (byte 4 of the file).
elf_class() {
  local b
  b="$(od -An -tu1 -j4 -N1 "$1" 2>/dev/null | tr -d ' \r\n')"
  case "$b" in 1) echo "ELF32" ;; 2) echo "ELF64" ;; *) echo "unknown" ;; esac
}
case "$ABI" in
  arm64-v8a)   WANT_ELF="ELF64" ;;
  armeabi-v7a) WANT_ELF="ELF32" ;;
esac
GOT_ELF="$(elf_class "$DIST/bds_android_loader")"
[ "$GOT_ELF" = "$WANT_ELF" ] || die "$DIST/bds_android_loader is $GOT_ELF but device ABI $ABI needs $WANT_ELF (use --dist or rebuild with the matching BDS_ABI)"
log "runtime loader ELF class: $GOT_ELF (matches $ABI)"
SDK_INT="$(adb_shell getprop ro.build.version.sdk | tr -d '\r')"
log "Android SDK: $SDK_INT (min 26)"
adb_shell "su -c id" >/dev/null 2>&1 || die "root (su) not available on device"

# ---- 1. install APK ---------------------------------------------------------
if [ "$DO_INSTALL" = "1" ]; then
  [ -f "$APK" ] || die "APK not found: $APK (run: cd android_app && gradle assembleDebug)"
  log "installing $APK ..."
  "${ADB_CMD[@]}" install -r -d "$(local_path "$APK")" >/dev/null || die "adb install failed"
else
  log "skipping APK install (--no-install)"
fi

# Resolve app uid and private files dir from the installed package.
adb_shell "pm path $PKG" | grep -q "package:" || die "$PKG is not installed"
APP_UID="$(adb_shell "stat -c %u /data/data/$PKG" | tr -d '\r')"
case "$APP_UID" in ''|*[!0-9]*) die "cannot resolve uid for $PKG (got '$APP_UID')" ;; esac
APP_DIR="/data/data/$PKG/files"
log "app uid=$APP_UID filesDir=$APP_DIR"

# ---- 2. push native runtime into /data/local/tmp/native_bds ----------------
log "creating $BASE layout ..."
adb_root "mkdir -p $BASE/run $BASE/lib $BASE/stubs $BASE/assets $BASE/data/logs $BASE/data/backups $BASE/data/games/com.mojang/minecraftWorlds $BASE/packs/resource_packs $BASE/packs/behavior_packs $BASE/config $BASE/config.default $BASE/helix $BASE/helix/worlds"
if [ "$MODE" = "helix" ]; then
  # Helix stores worlds under <base>/helix/worlds; the app/rootd use <base>/worlds.
  adb_root "if [ ! -e $BASE/worlds ] && [ ! -L $BASE/worlds ]; then ln -s $BASE/helix/worlds $BASE/worlds; elif [ -d $BASE/worlds ] && [ ! -L $BASE/worlds ]; then rmdir $BASE/worlds 2>/dev/null && ln -s $BASE/helix/worlds $BASE/worlds || mkdir -p $BASE/worlds; fi"
else
  adb_root "mkdir -p $BASE/worlds"
fi

TMP_PUSH="/data/local/tmp/bds_push.$$"
adb_shell "mkdir -p $TMP_PUSH"
log "pushing runtime files ..."
adb_push "$DIST/bds_android_loader" "$TMP_PUSH/bds_android_loader"
adb_push "$DIST/bds_rootd" "$TMP_PUSH/bds_rootd"
for f in "$DIST"/stubs/*.so; do
  [ -f "$f" ] && adb_push "$f" "$TMP_PUSH/$(basename "$f")"
done
adb_push "$ROOT/native_bds/bds_offsets.json" "$TMP_PUSH/bds_offsets.json"
adb_push "$ROOT/android_app/scripts/root_daemon.sh" "$TMP_PUSH/root_daemon.sh"
adb_push "$ROOT/native_bds/pairip/pairip_profile.json" "$TMP_PUSH/pairip_profile.json"
if [ -f "$ROOT/native_bds/config/server.properties" ]; then
  adb_push "$ROOT/native_bds/config/server.properties" "$TMP_PUSH/server.properties"
fi
if [ -f "$ROOT/native_bds/pairip/pairip_probe.sh" ]; then
  adb_push "$ROOT/native_bds/pairip/pairip_probe.sh" "$TMP_PUSH/pairip_probe.sh"
fi

adb_root "set -e; \
  mv -f $TMP_PUSH/bds_android_loader $BASE/bds_android_loader; \
  mv -f $TMP_PUSH/bds_rootd $BASE/bds_rootd; \
  chmod 755 $BASE/bds_android_loader $BASE/bds_rootd; \
  mv -f $TMP_PUSH/*.so $BASE/stubs/; chmod 644 $BASE/stubs/*.so; \
  mv -f $TMP_PUSH/bds_offsets.json $BASE/bds_offsets.json; chmod 644 $BASE/bds_offsets.json; \
  mv -f $TMP_PUSH/root_daemon.sh $BASE/root_daemon.sh; chmod 755 $BASE/root_daemon.sh; \
  mv -f $TMP_PUSH/pairip_profile.json $BASE/pairip_profile.json; chmod 644 $BASE/pairip_profile.json; \
  [ -f $TMP_PUSH/pairip_probe.sh ] && { mv -f $TMP_PUSH/pairip_probe.sh $BASE/pairip_probe.sh; chmod 755 $BASE/pairip_probe.sh; } || true; \
  [ -f $TMP_PUSH/server.properties ] && { cp -f $TMP_PUSH/server.properties $BASE/config/server.properties; chmod 644 $BASE/config/server.properties; } || true; \
  rmdir $TMP_PUSH 2>/dev/null || rm -rf $TMP_PUSH"

# ---- 3. optional game libs + assets ----------------------------------------
if [ -n "$GAME_LIB_DIR" ]; then
  [ -d "$GAME_LIB_DIR" ] || die "--game-lib-dir not found: $GAME_LIB_DIR"
  log "pushing game libs from $GAME_LIB_DIR ..."
  adb_shell "mkdir -p $TMP_PUSH"
  for lib in libminecraftpe.so libpairipcore.so; do
    if [ ! -f "$GAME_LIB_DIR/$lib" ]; then
      log "WARNING: $GAME_LIB_DIR/$lib not found (copy it manually to $BASE/lib/)"
      continue
    fi
    LIB_ELF="$(elf_class "$GAME_LIB_DIR/$lib")"
    if [ "$LIB_ELF" != "$WANT_ELF" ]; then
      log "WARNING: skipping $lib: it is $LIB_ELF but device ABI $ABI needs $WANT_ELF (cannot dlopen)"
      continue
    fi
    adb_push "$GAME_LIB_DIR/$lib" "$TMP_PUSH/$lib"
    adb_root "mv -f $TMP_PUSH/$lib $BASE/lib/$lib && chmod 644 $BASE/lib/$lib"
  done
  adb_shell "rm -rf $TMP_PUSH"
elif [ "$ABI" = "armeabi-v7a" ]; then
  log "note: no --game-lib-dir given; on armeabi-v7a the real Bedrock server also needs"
  log "      32-bit (ELF32 ARM) libminecraftpe.so + libpairipcore.so in $BASE/lib (not shipped in this repo)."
fi

if [ -n "$ASSETS_DIR" ]; then
  [ -d "$ASSETS_DIR" ] || die "--assets-dir not found: $ASSETS_DIR"
  log "pushing assets from $ASSETS_DIR ..."
  adb_shell "mkdir -p $TMP_PUSH/assets"
  adb_push "$ASSETS_DIR/." "$TMP_PUSH/assets/"
  adb_root "cp -a $TMP_PUSH/assets/. $BASE/assets/ && chmod -R a+rX $BASE/assets"
  adb_shell "rm -rf $TMP_PUSH"
fi
# ---- 4. token + socket inside the app's private files dir ------------------
# The app creates the token itself on first launch (RootLauncher.ensureLocalToken);
# if the app was never launched, create it here with the same format (48 hex chars).
log "preparing app-private socket/token dir ..."
adb_root "mkdir -p $APP_DIR && chown $APP_UID:$APP_UID $APP_DIR && chmod 700 $APP_DIR"
TOKEN_LEN="$(adb_root "cat $APP_DIR/rootd.token 2>/dev/null | tr -d ' \\r\\n' | wc -c" | tr -d '\r ')"
if [ "${TOKEN_LEN:-0}" -lt 16 ]; then
  adb_root "head -c 24 /dev/urandom | od -An -tx1 | tr -d ' \\n' > $APP_DIR/rootd.token && chown $APP_UID:$APP_UID $APP_DIR/rootd.token && chmod 600 $APP_DIR/rootd.token"
  log "created new token $APP_DIR/rootd.token (owner uid $APP_UID)"
else
  log "reusing existing token $APP_DIR/rootd.token"
fi

if [ "$DO_START" = "0" ]; then
  log "not starting daemon (--no-start). Manual start:"
  echo "  adb shell su -c \"sh $BASE/root_daemon.sh start --base $BASE --socket $APP_DIR/rootd.sock --token-file $APP_DIR/rootd.token --uid $APP_UID --gid $APP_UID --mode $MODE --pairip-policy $PAIRIP\""
  exit 0
fi

# ---- 5. start bds_rootd via su (single privileged call) --------------------
EXTRA=""
[ -n "$CPUS" ] && EXTRA="$EXTRA --cpus $CPUS"
[ -n "$NICE" ] && EXTRA="$EXTRA --nice $NICE"
log "starting bds_rootd (mode=$MODE pairip=$PAIRIP) ..."
adb_root "sh $BASE/root_daemon.sh restart --base $BASE --socket $APP_DIR/rootd.sock --token-file $APP_DIR/rootd.token --uid $APP_UID --gid $APP_UID --mode $MODE --pairip-policy $PAIRIP $EXTRA"
adb_root "sh $BASE/root_daemon.sh status --base $BASE --socket $APP_DIR/rootd.sock --token-file $APP_DIR/rootd.token" || true

log "done. Verify on device:"
echo "  adb shell su -c 'ls -laZ $BASE $BASE/run $APP_DIR | head -40'"
echo "  adb shell su -c 'tail -n 50 $BASE/data/logs/rootd.log'"
echo "  adb logcat -s BdsRootLauncher BdsRootClient"
echo "Then open the app: Dashboard should show 'daemon OK'; press Start (mode $MODE)."
