#!/system/bin/sh
# Cách chạy BDS thủ công (không qua app/daemon) để kiểm chứng nhanh.
# Khuyến nghị dùng bds_rootd mode "box64" / app cho vận hành bình thường.
#   sh start_bds.sh            -> chạy nền, log bdsbox/manual.log, pid bdsbox/manual.pid
#   sh start_bds.sh --fg       -> chạy foreground
BASE="${BDSBOX_DIR:-$(cd "$(dirname "$0")" && pwd)}"
cd "$BASE/bds" || exit 1
if [ "${1:-}" = "--fg" ]; then
  exec env BOX64_LD_LIBRARY_PATH="$BASE/x64" BOX64_LOG=0 sh "$BASE/run_box.sh" ./bedrock_server
fi
if [ -f "$BASE/manual.pid" ]; then
  OLD=$(cat "$BASE/manual.pid" 2>/dev/null)
  if [ -n "$OLD" ]; then kill "$OLD" 2>/dev/null; sleep 2; fi
fi
nohup env BOX64_LD_LIBRARY_PATH="$BASE/x64" BOX64_LOG=0 \
  sh "$BASE/run_box.sh" ./bedrock_server </dev/null >"$BASE/manual.log" 2>&1 &
echo $! > "$BASE/manual.pid"
echo "launched pid $! (log $BASE/manual.log)"
