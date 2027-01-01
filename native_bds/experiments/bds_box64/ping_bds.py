"""Unconnected Ping (RakNet) tới Bedrock server. Dùng: python ping_bds.py HOST PORT

Thành công khi nhận packet 0x1C (Unconnected Pong) đúng magic; in MOTD dạng
semicolon (BDS chuẩn) hoặc JSON (nếu server trả JSON).
"""
import json
import os
import socket
import struct
import sys
import time

MAGIC = bytes.fromhex("00ffff00fefefefefdfdfdfd12345678")


def main():
    host = sys.argv[1] if len(sys.argv) > 1 else "127.0.0.1"
    port = int(sys.argv[2]) if len(sys.argv) > 2 else 19132
    ts = int(time.time() * 1000) & 0xFFFFFFFFFFFFFFFF
    guid = int.from_bytes(os.urandom(8), "big")
    pkt = b"\x01" + struct.pack(">Q", ts) + MAGIC + struct.pack(">Q", guid)
    s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    s.settimeout(3.0)
    s.sendto(pkt, (host, port))
    try:
        data, addr = s.recvfrom(4096)
    except socket.timeout:
        print(f"TIMEOUT: no UDP pong from {host}:{port}")
        return 1
    print(f"PONG from {addr[0]}:{addr[1]} len={len(data)} id=0x{data[0]:02x}")
    if data[0] != 0x1C or len(data) < 35:
        print("unexpected packet:", data[:64].hex())
        return 2
    echo_ts, srv_guid = struct.unpack(">QQ", data[1:17])
    magic = data[17:33]
    if magic != MAGIC:
        print("bad magic:", magic.hex())
        return 3
    (strlen,) = struct.unpack(">H", data[33:35])
    motd = data[35 : 35 + strlen].decode("utf-8", "replace")
    print("MOTD raw:", motd)
    if motd.startswith("{"):
        j = json.loads(motd)
        print("serverName :", j.get("serverName"))
        print("version    :", j.get("version"))
        print("protocol   :", j.get("protocol"))
        print("levelName  :", j.get("levelName"))
        print("gameType   :", j.get("gameType"))
        print("players    :", j.get("currentPlayers"), "/", j.get("maxPlayers"))
    else:
        f = motd.split(";")
        # MCPE;name;protocol;version;players;max;serverId;levelName;gameType;...
        if len(f) >= 9 and f[0] in ("MCPE", "MCEE"):
            print("edition    :", f[0])
            print("serverName :", f[1])
            print("protocol   :", f[2])
            print("version    :", f[3])
            print("players    :", f[4], "/", f[5])
            print("levelName  :", f[7])
            print("gameType   :", f[8])
            if len(f) > 10:
                print("port4/port6:", f[10], "/", f[11] if len(f) > 11 else "?")
        else:
            print("MOTD fields:", f)
    return 0


if __name__ == "__main__":
    sys.exit(main())
