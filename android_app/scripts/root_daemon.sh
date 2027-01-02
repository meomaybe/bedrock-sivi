#!/system/bin/sh
# root_daemon.sh - start/stop helper for bds_rootd (privileged Bedrock server daemon).
#
# Must be executed as root (e.g. `su -c "sh /data/local/tmp/native_bds/root_daemon.sh start ..."`).
# The controller app only calls this script ONCE to launch the daemon when the
# Unix socket is not yet reachable; all later control goes through the
# token-authenticated socket handled by libbds_ctrl_jni.so.
#
# Usage:
#   root_daemon.sh <start|stop|status|foreground|restart> [options]
#
# Options (CLI overrides values from <base>/rootd.env):
#   --base DIR             install base (default /data/local/tmp/native_bds)
#   --socket PATH          Unix socket path (default <base>/run/rootd.sock)
#   --token-file PATH      token file (default <base>/run/rootd.token)
#   --uid N --gid N        app uid/gid: rootd chowns socket+token and restricts peers
#   --mode helix|headless|jni  default loader mode (default helix)
#   --pairip-policy P      warn|strict|off (default warn)
#   --cpus LIST            pin loader to CPU list (e.g. 4,5,6,7)
#   --nice N               nice value for loader (e.g. -15)
#   --autostart            start loader immediately after daemon start
#   --verbose              verbose rootd logging
#
# Optional env file <base>/rootd.env (KEY=VALUE, no shell execution):
#   ROOTD_MODE, ROOTD_PAIRIP_POLICY, ROOTD_CPUS, ROOTD_NICE,
#   ROOTD_UID, ROOTD_GID, ROOTD_SOCKET, ROOTD_TOKEN_FILE, ROOTD_AUTOSTART
set -u

CMD=""
BASE="/data/local/tmp/native_bds"
SOCKET=""
TOKEN_FILE=""
UID_V=""
GID_V=""
MODE=""
PAIRIP=""
CPUS=""
NICE=""
AUTOSTART=""
VERBOSE="0"
FROM_ENV="0"

die() { echo "root_daemon.sh: $*" >&2; exit 1; }

usage() {
  sed -n '2,32p' "$0" 2>/dev/null | sed 's/^# \{0,1\}//'
}

need_val() {
  # $1 = option name, $2 = remaining arg count
  [ "$2" -ge 2 ] || die "option $1 requires a value"
}

while [ $# -gt 0 ]; do
  case "$1" in
    start|stop|status|foreground|restart)
      CMD="$1"; shift ;;
    --base) need_val "$1" $#; BASE="$2"; shift 2 ;;
    --base=*) BASE="${1#*=}"; shift ;;
    --socket) need_val "$1" $#; SOCKET="$2"; shift 2 ;;
    --socket=*) SOCKET="${1#*=}"; shift ;;
    --token-file) need_val "$1" $#; TOKEN_FILE="$2"; shift 2 ;;
    --token-file=*) TOKEN_FILE="${1#*=}"; shift ;;
    --uid) need_val "$1" $#; UID_V="$2"; shift 2 ;;
    --uid=*) UID_V="${1#*=}"; shift ;;
    --gid) need_val "$1" $#; GID_V="$2"; shift 2 ;;
    --gid=*) GID_V="${1#*=}"; shift ;;
    --mode) need_val "$1" $#; MODE="$2"; shift 2 ;;
    --mode=*) MODE="${1#*=}"; shift ;;
    --pairip-policy) need_val "$1" $#; PAIRIP="$2"; shift 2 ;;
    --pairip-policy=*) PAIRIP="${1#*=}"; shift ;;
    --cpus) need_val "$1" $#; CPUS="$2"; shift 2 ;;
    --cpus=*) CPUS="${1#*=}"; shift ;;
    --nice) need_val "$1" $#; NICE="$2"; shift 2 ;;
    --nice=*) NICE="${1#*=}"; shift ;;
    --autostart) AUTOSTART="1"; shift ;;
    --verbose) VERBOSE="1"; shift ;;
    -h|--help) usage; exit 0 ;;
    *) die "unknown argument: $1 (use --help)" ;;
  esac
done

[ -n "$CMD" ] || { usage >&2; exit 2; }
case "$BASE" in /*) ;; *) die "--base must be an absolute path" ;; esac

# ---- optional env file (parsed, never sourced) -----------------------------
# Only reads a small whitelist of keys and validates the values, because the
# base directory lives under /data/local/tmp (world-writable).
load_env_file() {
  f="$BASE/rootd.env"
  [ -f "$f" ] || return 0
  while IFS='=' read -r k v || [ -n "$k" ]; do
    # strip CR and surrounding whitespace/quotes
    v=$(printf '%s' "$v" | tr -d '\r' | sed 's/^[[:space:]]*//; s/[[:space:]]*$//')
    case "$v" in \"*\") v="${v#\"}"; v="${v%\"}" ;; \'*\') v="${v#\'}"; v="${v%\'}" ;; esac
    case "$k" in
      ROOTD_MODE) [ -n "$MODE" ] || MODE="$v" ;;
      ROOTD_PAIRIP_POLICY) [ -n "$PAIRIP" ] || PAIRIP="$v" ;;
      ROOTD_CPUS) [ -n "$CPUS" ] || CPUS="$v" ;;
      ROOTD_NICE) [ -n "$NICE" ] || NICE="$v" ;;
      ROOTD_UID) [ -n "$UID_V" ] || UID_V="$v" ;;
      ROOTD_GID) [ -n "$GID_V" ] || GID_V="$v" ;;
      ROOTD_SOCKET) [ -n "$SOCKET" ] || SOCKET="$v" ;;
      ROOTD_TOKEN_FILE) [ -n "$TOKEN_FILE" ] || TOKEN_FILE="$v" ;;
      ROOTD_AUTOSTART) [ -n "$AUTOSTART" ] || AUTOSTART="$v" ;;
    esac
  done < "$f"
}
FROM_ENV=1
load_env_file
FROM_ENV=0

# ---- defaults + validation --------------------------------------------------
[ -n "$SOCKET" ] || SOCKET="$BASE/run/rootd.sock"
[ -n "$TOKEN_FILE" ] || TOKEN_FILE="$BASE/run/rootd.token"
[ -n "$MODE" ] || MODE="helix"
[ -n "$PAIRIP" ] || PAIRIP="warn"
[ -n "$AUTOSTART" ] || AUTOSTART="0"

case "$MODE" in helix|headless|jni) ;; *) die "invalid mode '$MODE' (helix|headless|jni)" ;; esac
case "$PAIRIP" in warn|strict|off) ;; *) die "invalid pairip policy '$PAIRIP' (warn|strict|off)" ;; esac
case "$UID_V" in ''|*[!0-9]*) [ -z "$UID_V" ] || die "invalid --uid '$UID_V'" ;; esac
case "$GID_V" in ''|*[!0-9]*) [ -z "$GID_V" ] || die "invalid --gid '$GID_V'" ;; esac
if [ -n "$NICE" ]; then
  case "$NICE" in -|[!-]*|*[!0-9-]*) die "invalid --nice '$NICE'" ;; esac
fi
if [ -n "$CPUS" ]; then
  case "$CPUS" in *[!0-9,-]*) die "invalid --cpus '$CPUS'" ;; esac
fi
case "$AUTOSTART" in 0|1|true|false|yes|no|on|off) ;; *) die "invalid ROOTD_AUTOSTART '$AUTOSTART'" ;; esac
case "$AUTOSTART" in 1|true|yes|on) AUTOSTART="1" ;; *) AUTOSTART="0" ;; esac
if [ -n "$SOCKET" ]; then
  case "$SOCKET" in /*) ;; *) die "--socket must be an absolute path" ;; esac
fi
case "$TOKEN_FILE" in /*) ;; *) die "--token-file must be an absolute path" ;; esac

BIN="$BASE/bds_rootd"
PIDFILE="$BASE/run/rootd.pid"
LOGDIR="$BASE/data/logs"
LOG="$LOGDIR/rootd.log"

ensure_layout() {
  for d in \
    "$BASE" "$BASE/run" "$BASE/data" "$LOGDIR" "$BASE/data/backups" \
    "$BASE/data/games/com.mojang/minecraftWorlds" \
    "$BASE/packs" "$BASE/packs/resource_packs" "$BASE/packs/behavior_packs" \
    "$BASE/assets" "$BASE/lib" "$BASE/stubs" "$BASE/helix" "$BASE/helix/worlds"
  do
    mkdir -p "$d" 2>/dev/null || die "cannot create directory: $d"
  done
  # Helix uses <base>/helix/worlds (cwd=<base>/helix), while the app and
  # rootd file API use <base>/worlds. In helix mode make <base>/worlds a
  # symlink to the same directory; headless/jni keep a real directory.
  if [ "$MODE" = "helix" ]; then
    if [ ! -e "$BASE/worlds" ] && [ ! -L "$BASE/worlds" ]; then
      ln -s "$BASE/helix/worlds" "$BASE/worlds" 2>/dev/null || mkdir -p "$BASE/worlds"
    elif [ -d "$BASE/worlds" ] && [ ! -L "$BASE/worlds" ]; then
      # An older/fresh install created a real directory; replace it only if empty.
      if rmdir "$BASE/worlds" 2>/dev/null; then
        ln -s "$BASE/helix/worlds" "$BASE/worlds" 2>/dev/null || mkdir -p "$BASE/worlds"
      fi
    fi
  else
    mkdir -p "$BASE/worlds" 2>/dev/null || die "cannot create directory: $BASE/worlds"
  fi
  # Helix looks for server behavior and resource packs in
  # <base>/helix/behavior_packs and <base>/helix/resource_packs; point both at
  # the app's packs folders so packs enabled for the world are found.
  if [ "$MODE" = "helix" ] && [ ! -e "$BASE/helix/behavior_packs" ] && [ ! -L "$BASE/helix/behavior_packs" ]; then
    ln -s "$BASE/packs/behavior_packs" "$BASE/helix/behavior_packs" 2>/dev/null || true
  fi
  if [ "$MODE" = "helix" ] && [ ! -e "$BASE/helix/resource_packs" ] && [ ! -L "$BASE/helix/resource_packs" ]; then
    ln -s "$BASE/packs/resource_packs" "$BASE/helix/resource_packs" 2>/dev/null || true
  fi
  # Make sure the socket/token parent directories exist (e.g. app files dir).
  case "$SOCKET" in */*) mkdir -p "${SOCKET%/*}" 2>/dev/null || true ;; esac
  case "$TOKEN_FILE" in */*) mkdir -p "${TOKEN_FILE%/*}" 2>/dev/null || true ;; esac
  # Seed server.properties from the shipped template if missing.
  if [ ! -f "$BASE/data/server.properties" ]; then
    if [ -f "$BASE/config/server.properties" ]; then
      cp "$BASE/config/server.properties" "$BASE/data/server.properties" 2>/dev/null || true
      chmod 644 "$BASE/data/server.properties" 2>/dev/null || true
    elif [ -f "$BASE/config.default/server.properties" ]; then
      cp "$BASE/config.default/server.properties" "$BASE/data/server.properties" 2>/dev/null || true
      chmod 644 "$BASE/data/server.properties" 2>/dev/null || true
    fi
  fi
}

ensure_bin() {
  [ -f "$BIN" ] || die "bds_rootd binary not found: $BIN (run install_and_run.sh or push dist/bds_rootd)"
  [ -x "$BIN" ] || chmod 755 "$BIN" 2>/dev/null || true
  [ -x "$BIN" ] || die "bds_rootd is not executable: $BIN"
}

# Launch the daemon.  $1 = bg (background via nohup/&) | fg (exec).
# NOTE: `set --` only affects the *current* function's positional parameters in
# POSIX sh (mksh/dash/bash), so the argv is built and consumed in this function
# instead of a separate helper (which left "$@" empty in the caller).
launch_daemon() {
  _mode="$1"
  set -- "$BIN" --base "$BASE" --socket "$SOCKET" --token-file "$TOKEN_FILE" \
    --mode "$MODE" --pairip-policy "$PAIRIP"
  [ -n "$UID_V" ] && set -- "$@" --uid "$UID_V"
  [ -n "$GID_V" ] && set -- "$@" --gid "$GID_V"
  [ -n "$CPUS" ] && set -- "$@" --cpus "$CPUS"
  [ -n "$NICE" ] && set -- "$@" --nice "$NICE"
  [ "$AUTOSTART" = "1" ] && set -- "$@" --autostart
  [ "$VERBOSE" = "1" ] && set -- "$@" --verbose
  if [ "$_mode" = "fg" ]; then
    exec "$@"
  fi
  if command -v nohup >/dev/null 2>&1; then
    nohup "$@" >>"$LOG" 2>&1 </dev/null &
  else
    "$@" >>"$LOG" 2>&1 </dev/null &
  fi
}

read_pid() {
  [ -f "$PIDFILE" ] || return 1
  p=$(cat "$PIDFILE" 2>/dev/null | tr -d ' \r\n')
  case "$p" in ''|*[!0-9]*) return 1 ;; esac
  printf '%s' "$p"
}

is_running() {
  p=$(read_pid) || return 1
  kill -0 "$p" 2>/dev/null
}

sleep_short() {
  sleep "${1:-0.1}" 2>/dev/null || sleep 1
}

cmd_start() {
  ensure_layout
  ensure_bin
  if is_running; then
    echo "bds_rootd already running (pid $(read_pid)) socket=$SOCKET"
    exit 0
  fi
  rm -f "$PIDFILE"
  # Stale socket from a crashed daemon is removed by rootd itself before bind;
  # remove here too in case the new process cannot reach bind yet.
  [ -S "$SOCKET" ] && rm -f "$SOCKET" 2>/dev/null
  touch "$LOG" 2>/dev/null || true
  launch_daemon bg
  i=0
  while [ "$i" -lt 40 ]; do
    if [ -S "$SOCKET" ]; then break; fi
    if [ -f "$PIDFILE" ] && ! is_running; then break; fi
    i=$((i + 1))
    sleep_short 0.1
  done
  if [ -S "$SOCKET" ]; then
    echo "bds_rootd started: pid $(read_pid 2>/dev/null) socket=$SOCKET log=$LOG"
    exit 0
  fi
  echo "bds_rootd failed to start (socket $SOCKET not created). Last log lines:" >&2
  tail -n 20 "$LOG" 2>/dev/null >&2 || true
  exit 1
}

cmd_stop() {
  if ! is_running; then
    echo "bds_rootd not running"
    rm -f "$PIDFILE"
    exit 0
  fi
  p=$(read_pid)
  kill -TERM "$p" 2>/dev/null || true
  # Allow enough time for a graceful Helix shutdown (world save normally ~1 s;
  # SIGKILL only as a last resort).
  i=0
  while [ "$i" -lt 450 ]; do
    kill -0 "$p" 2>/dev/null || break
    i=$((i + 1))
    sleep_short 0.1
  done
  if kill -0 "$p" 2>/dev/null; then
    echo "bds_rootd did not exit after SIGTERM, sending SIGKILL to pid $p" >&2
    kill -KILL "$p" 2>/dev/null || true
    sleep_short 0.3
  fi
  rm -f "$PIDFILE"
  echo "bds_rootd stopped (pid $p)"
  exit 0
}

cmd_status() {
  if is_running; then
    p=$(read_pid)
    echo "bds_rootd running: pid=$p base=$BASE socket=$SOCKET token_file=$TOKEN_FILE mode=$MODE pairip=$PAIRIP"
    [ -S "$SOCKET" ] && echo "socket: present" || echo "socket: MISSING"
    [ -f "$TOKEN_FILE" ] && echo "token: present" || echo "token: MISSING"
    [ -x "$BIN" ] && echo "binary: $BIN" || echo "binary: MISSING ($BIN)"
    exit 0
  fi
  echo "bds_rootd not running (base=$BASE pidfile=$PIDFILE)"
  exit 3
}

cmd_foreground() {
  ensure_layout
  ensure_bin
  launch_daemon fg
}

case "$CMD" in
  start) cmd_start ;;
  stop) cmd_stop ;;
  status) cmd_status ;;
  foreground) cmd_foreground ;;
  # Subshell so cmd_stop's `exit 0` does not terminate the script before start.
  restart) ( cmd_stop ) ; cmd_start ;;
esac
