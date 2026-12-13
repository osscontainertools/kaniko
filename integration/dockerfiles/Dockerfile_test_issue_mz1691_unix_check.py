# Copyright 2026 OSS Container Tools
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# Runs inside a --network=none step. AF_UNIX sockets must keep working there,
# except for the documented s390x caveat: Debian builds glibc for a 3.2 kernel,
# so its socket() goes through socketcall, where kaniko fails socket creation.
# Detect that case and assert the direct s390x syscalls still work instead.
import ctypes
import errno
import os
import platform
import socket

SOCKET_PATH = "/tmp/net_none.sock"
DIRECT_SOCKET = 359
DIRECT_SOCKETPAIR = 360
SOCKETCALL = 102
SOCKETCALL_NET_SOCKET = 1

try:
    server = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
except OSError as exc:
    if exc.errno != errno.EAFNOSUPPORT or platform.machine() != "s390x":
        raise
    libc = ctypes.CDLL(None, use_errno=True)
    socketcall_args = (ctypes.c_int * 3)(socket.AF_UNIX, socket.SOCK_STREAM, 0)
    if libc.syscall(SOCKETCALL, SOCKETCALL_NET_SOCKET, ctypes.byref(socketcall_args)) != -1:
        raise SystemExit("socketcall-based socket() unexpectedly succeeded")
    if ctypes.get_errno() != errno.EAFNOSUPPORT:
        raise SystemExit(f"socketcall errno = {ctypes.get_errno()}, want {errno.EAFNOSUPPORT}")
    fd = libc.syscall(DIRECT_SOCKET, socket.AF_UNIX, socket.SOCK_STREAM, 0)
    if fd < 0:
        raise SystemExit(f"direct socket() failed: errno {ctypes.get_errno()}")
    os.close(fd)
    fds = (ctypes.c_int * 2)()
    if libc.syscall(DIRECT_SOCKETPAIR, socket.AF_UNIX, socket.SOCK_STREAM, 0, ctypes.byref(fds)) != 0:
        raise SystemExit(f"direct socketpair() failed: errno {ctypes.get_errno()}")
    os.close(fds[0])
    os.close(fds[1])
else:
    server.bind(SOCKET_PATH)
    server.listen(1)
    client = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    client.connect(SOCKET_PATH)
    conn, _ = server.accept()
    client.sendall(b"x")
    if conn.recv(1) != b"x":
        raise SystemExit("AF_UNIX byte round-trip failed")
    conn.close()
    client.close()
    server.close()
    os.unlink(SOCKET_PATH)

with open("/tmp/unix_none", "w", encoding="utf-8") as marker:
    marker.write("ok")
