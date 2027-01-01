#!/usr/bin/env python3
"""TCP reachability check for BDS 1.26.x NetherNet transport.

Since Bedrock Dedicated Server 1.26.50 the default transport is NetherNet
(WebRTC-based): the server listens on one dual-stack TCP socket on
`server-port` (19132 by default) and uses UDP 7551 for LAN discovery.
A RakNet UDP unconnected ping (ping_bds.py) no longer gets a reply; a TCP
connect to 19132 is the right reachability test.

Usage: python check_nethernet.py <host> [port]
"""
import socket
import sys
import time

def main() -> int:
    host = sys.argv[1] if len(sys.argv) > 1 else "192.168.1.234"
    port = int(sys.argv[2]) if len(sys.argv) > 2 else 19132
    t0 = time.time()
    try:
        s = socket.create_connection((host, port), timeout=5)
    except OSError as e:
        print(f"FAIL: TCP connect {host}:{port}: {e}")
        return 1
    dt = (time.time() - t0) * 1000.0
    peer = s.getpeername()
    print(f"OK: TCP connect {host}:{port} in {dt:.1f} ms (peer={peer[0]}:{peer[1]})")
    # NetherNet is server-speaks-first only after a client offer; a read timeout
    # with no data is expected and confirms the listener accepts connections.
    s.settimeout(1.0)
    try:
        data = s.recv(64)
        print(f"server sent {len(data)} bytes before client offer (unexpected for NetherNet): {data[:16].hex()}")
    except socket.timeout:
        print("no server bytes before client offer (expected for NetherNet WebRTC/TCP)")
    s.close()
    return 0

if __name__ == "__main__":
    sys.exit(main())
