#!/system/bin/sh
# run_native_bds.sh - on-device root launcher for bds_android_loader.
#
# Intended layout (default base /data/local/tmp/native_bds, or directory of
# this script):
#   bds_android_loader        (from native_bds/dist)
#   bds_offsets.json          (offset table)
#   stubs/                    (libEGL.so libGLESv2.so libfmod.so libbdsshims.so)
#   lib/                      (libminecraftpe.so + bundled .so from the APK's matching
#                              lib/<abi> dir; armeabi-v7a needs a 32-bit game lib)
#   assets/                   (unpacked assets/assets from APK)
#   data/                     (writable: server.properties, worlds, logs, tmp)
#
# Run as root:
#   adb shell su -c 'sh /data/local/tmp/native_bds/run_native_bds.sh'
#
# Environment overrides:
#   BDS_BASE=/data/local/tmp/native_bds   install root
#   BDS_MODE=probe|run                    probe (default, safe) or experimental run
#   BDS_CONSOLE=1|0                       attach interactive console (default 1)
#   BDS_CPU_LIST=4,5,6,7                  override performance-core detection
#   BDS_NICE=-15                          negative nice requires root
#   BDS_VERBOSE=1                         debug logging

set -u

SELF_DIR="$(cd "$(dirname "$0")" 2>/dev/null && pwd)"
BASE="${BDS_BASE:-${SELF_DIR:-/data/local/tmp/native_bds}}"
LOADER="$BASE/bds_android_loader"
LIB_DIR="${BDS_LIB_DIR:-$BASE/lib}"
STUB_DIR="${BDS_STUB_DIR:-$BASE/stubs}"
DATA_DIR="${BDS_DATA_DIR:-$BASE/data}"
ASSETS_DIR="${BDS_ASSETS_DIR:-$BASE/assets}"
OFFSETS="${BDS_OFFSETS_FILE:-$BASE/bds_offsets.json}"
MODE="${BDS_MODE:-probe}"
CONSOLE="${BDS_CONSOLE:-1}"
NICE_VAL="${BDS_NICE:--15}"

if [ ! -x "$LOADER" ]; then
  echo "run_native_bds: loader not found or not executable: $LOADER" >&2
  echo "Push native_bds/dist/* to $BASE first (chmod 755 bds_android_loader)." >&2
  exit 1
fi

UID_NOW="$(id -u 2>/dev/null || echo 1)"
if [ "$UID_NOW" != "0" ]; then
  echo "run_native_bds: warning: not running as root (uid=$UID_NOW); negative nice and privileged operations may fail." >&2
fi

# --- pick high-performance CPU cores (highest max-frequency cluster) --------
detect_perf_cpus() {
  best=0
  for f in /sys/devices/system/cpu/cpu[0-9]*/cpufreq/cpuinfo_max_freq; do
    [ -r "$f" ] || continue
    v="$(cat "$f" 2>/dev/null)" || continue
    case "$v" in ''|*[!0-9]*) continue ;; esac
    [ "$v" -gt "$best" ] && best="$v"
  done
  if [ "$best" -le 0 ]; then
    # No cpufreq info: fall back to all online CPUs.
    list=""
    for d in /sys/devices/system/cpu/cpu[0-9]*; do
      n="${d##*cpu}"
      if [ -r "$d/online" ] && [ "$(cat "$d/online" 2>/dev/null)" = "0" ]; then continue; fi
      list="${list:+$list,}$n"
    done
    echo "$list"
    return
  fi
  thresh=$(( best * 85 / 100 ))
  list=""
  for f in /sys/devices/system/cpu/cpu[0-9]*/cpufreq/cpuinfo_max_freq; do
    [ -r "$f" ] || continue
    v="$(cat "$f" 2>/dev/null)" || continue
    case "$v" in ''|*[!0-9]*) continue ;; esac
    if [ "$v" -ge "$thresh" ]; then
      c="${f#/sys/devices/system/cpu/cpu}"
      c="${c%%/*}"
      list="${list:+$list,}$c"
    fi
  done
  echo "$list"
}

CPUS="${BDS_CPU_LIST:-$(detect_perf_cpus)}"

# --- environment for the loader and libminecraftpe.so -----------------------
export LD_LIBRARY_PATH="$STUB_DIR:$LIB_DIR${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
export BDS_BASE="$BASE"
export BDS_LIB_DIR="$LIB_DIR"
export BDS_STUB_DIR="$STUB_DIR"
export BDS_DATA_DIR="$DATA_DIR"
export BDS_ASSETS_DIR="$ASSETS_DIR"
export BDS_OFFSETS_FILE="$OFFSETS"
# LD_LIBRARY_PATH is already set by this launcher; skip the loader's re-exec.
export BDS_LD_ENV_READY=1
mkdir -p "$DATA_DIR/tmp" "$DATA_DIR/logs" 2>/dev/null || true

echo "== native BDS launcher =="
echo "  base     : $BASE"
echo "  mode     : $MODE"
echo "  cpus     : ${CPUS:-(none)}  (max-freq cluster; override with BDS_CPU_LIST)"
echo "  nice     : $NICE_VAL"
echo "  ld_path  : $LD_LIBRARY_PATH"
echo "  data     : $DATA_DIR"

set -- "$LOADER" \
  --lib-dir "$LIB_DIR" \
  --stub-dir "$STUB_DIR" \
  --data-dir "$DATA_DIR" \
  --assets-dir "$ASSETS_DIR" \
  --offsets "$OFFSETS"
if [ -n "$CPUS" ]; then set -- "$@" --cpus "$CPUS"; fi
if [ -n "$NICE_VAL" ]; then set -- "$@" --nice "$NICE_VAL"; fi
if [ "$CONSOLE" = "1" ]; then set -- "$@" --console; fi
if [ "$MODE" = "run" ]; then set -- "$@" --run; else set -- "$@" --probe; fi
if [ "${BDS_VERBOSE:-0}" = "1" ]; then set -- "$@" --verbose; fi
# Note: CLI flags are controlled through the BDS_* environment variables above;
# extra arguments passed to this script are intentionally ignored.

# Record launcher parameters for post-mortem analysis.
{
  echo "time=$(date 2>/dev/null)"
  echo "uid=$UID_NOW"
  echo "mode=$MODE cpus=$CPUS nice=$NICE_VAL console=$CONSOLE"
  echo "loader=$LOADER lib_dir=$LIB_DIR stub_dir=$STUB_DIR data_dir=$DATA_DIR"
} > "$DATA_DIR/logs/launcher.env" 2>/dev/null || true

# Prefer taskset (toybox); the loader also applies sched_setaffinity itself.
# Test each wrapper before the final exec: `exec` replaces the shell (a failed
# exec exits it), so `exec cmd || fallback` never reaches the fallback.  Do not
# redirect stderr on the final exec either: the loader's crash diagnostics go
# to fd 2 and must stay visible.
HAVE_TASKSET=0
if command -v taskset >/dev/null 2>&1 && [ -n "$CPUS" ] &&
   taskset -c "$CPUS" true >/dev/null 2>&1; then
  HAVE_TASKSET=1
fi
HAVE_NICE=0
if [ -n "$NICE_VAL" ] && nice -n "$NICE_VAL" true >/dev/null 2>&1; then
  HAVE_NICE=1
fi
if [ "$HAVE_TASKSET" = "1" ] && [ "$HAVE_NICE" = "1" ]; then
  exec taskset -c "$CPUS" nice -n "$NICE_VAL" "$@"
fi
if [ "$HAVE_TASKSET" = "1" ]; then
  exec taskset -c "$CPUS" "$@"
fi
if [ "$HAVE_NICE" = "1" ]; then
  exec nice -n "$NICE_VAL" "$@"
fi
exec "$@"
