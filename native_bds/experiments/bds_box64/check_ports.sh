#!/system/bin/sh
# Kiểm tra trạng thái cổng BDS 1.26.70.3 (NetherNet) + dragonfly đã tắt.
# Chạy bằng root:  su -c "sh /path/check_ports.sh"
# Mã hex: 19132=0x4ABC, 19133=0x4ABD, 19140=0x4AC4, 19141=0x4AC5, 7551=0x1D7F.
echo "== TCP/TCP6/UDP/UDP6 lines for 19132/19133/19140/19141 =="
grep -iE ':(4ABC|4ABD|4AC4|4AC5) ' /proc/net/tcp /proc/net/tcp6 /proc/net/udp /proc/net/udp6 2>/dev/null || echo "(none)"
echo "== UDP 7551 (LAN discovery, 0x1D7F) =="
grep -iE ':1D7F ' /proc/net/udp /proc/net/udp6 2>/dev/null || echo "(none)"
echo "== BDS / rootd processes =="
ps -A -o PID,PPID,USER,RSS,NAME 2>/dev/null | grep -E 'bds_rootd|ld-linux-aarch64|bedrock_server' | grep -v grep || echo "(none)"
echo "== dragonfly processes (expected: none) =="
ps -A -o PID,PPID,USER,NAME 2>/dev/null | grep -i dragonfly | grep -v grep || echo "(no dragonfly process)"
echo "== /data/adb/service.d (expected: dragonfly.sh.disabled) =="
ls -la /data/adb/service.d 2>/dev/null
echo "== /data/adb/dragonfly (data kept, not running) =="
ls -la /data/adb/dragonfly 2>/dev/null | head -n 15
echo "== listeners :4ABC owner (fd socket inodes) =="
for p in $(ps -A -o PID,NAME 2>/dev/null | awk '$2=="ld-linux-aarch64.so.1" || $2=="bds_rootd" {print $1}'); do
  echo "pid=$p ($(cat /proc/$p/comm 2>/dev/null))"
  ls -l /proc/$p/fd 2>/dev/null | grep socket | head -n 12
done
