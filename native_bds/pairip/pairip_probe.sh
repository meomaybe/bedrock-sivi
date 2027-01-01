#!/system/bin/sh
# pairip_probe.sh - on-device audit of libpairipcore.so / libminecraftpe.so
# before attempting dlopen() outside the real Minecraft app process.
#
# Usage (as root on the Android device):
#   sh /data/local/tmp/native_bds/pairip_probe.sh [BASE_DIR]
#
# It runs the loader with --pairip-policy strict and --serve so the audit JSON
# is captured in the log, then queries the control socket.
set -u

BASE="${1:-/data/local/tmp/native_bds}"
LOADER="$BASE/bds_android_loader"
OUT="$BASE/data/logs/pairip_check.json"

if [ ! -x "$LOADER" ]; then
  echo "pairip_probe.sh: loader not found/executable: $LOADER" >&2
  exit 1
fi

mkdir -p "$BASE/run" "$BASE/data/logs"

echo "== pairip_probe: fingerprint =="
if command -v sha256sum >/dev/null 2>&1; then
  sha256sum "$BASE/lib/libpairipcore.so" 2>/dev/null
fi

echo "== pairip_probe: strict audit + probe (warn-only process environment will block dlopen) =="
"$LOADER" \
  --lib-dir "$BASE/lib" \
  --stub-dir "$BASE/stubs" \
  --data-dir "$BASE/data" \
  --assets-dir "$BASE/assets" \
  --worlds-dir "$BASE/worlds" \
  --packs-dir "$BASE/packs" \
  --config "$BASE/data/server.properties" \
  --offsets "$BASE/bds_offsets.json" \
  --pairip-policy strict \
  --serve \
  --no-reexec \
  --verbose >"$OUT" 2>&1 &
LDR_PID=$!
sleep 2

STATUS_JSON=""
if [ -S "$BASE/run/bds_ctl.sock" ]; then
  STATUS_JSON="$(printf 'STATUS\n' | toybox nc -U "$BASE/run/bds_ctl.sock" 2>/dev/null || true)"
  printf 'STOP\n' | toybox nc -U "$BASE/run/bds_ctl.sock" 2>/dev/null || true
fi
wait "$LDR_PID" 2>/dev/null
RC=$?

echo "loader exit code: $RC"
echo "---- audit log tail ----"
tail -n 30 "$OUT" 2>/dev/null
if [ -n "$STATUS_JSON" ]; then
  echo "---- status ----"
  echo "$STATUS_JSON"
fi

echo
echo "Interpretation:"
echo "  * status=blocked + loader rc=7 => strict policy refused dlopen (expected outside app sandbox)."
echo "  * To attempt an actual dlopen in headless mode use --pairip-policy warn (accept crash/SIGILL risk)."
echo "  * For a real JNI context run the Android app which starts the loader from its app process"
echo "    or enable the experimental --jni-gameactivity harness (synthetic JNIEnv; not a real ART env)."
exit 0
