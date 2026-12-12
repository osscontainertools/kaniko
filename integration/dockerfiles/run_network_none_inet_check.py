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

# Runs inside a --network=none step. Only the two errors isolation produces
# count: kaniko's seccomp profile fails socket(AF_INET) with EAFNOSUPPORT,
# Docker's empty network namespace has no route and fails connect with
# ENETUNREACH. With networking, 203.0.113.1 (TEST-NET-3) is routed and the
# connect times out or is refused, which fails the build.
import errno
import socket

try:
    sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
except OSError as exc:
    if exc.errno != errno.EAFNOSUPPORT:
        raise
else:
    sock.settimeout(5)
    try:
        sock.connect(("203.0.113.1", 9))
    except OSError as exc:
        if exc.errno != errno.ENETUNREACH:
            raise SystemExit(f"connect to 203.0.113.1 failed with {exc!r}, want ENETUNREACH")
    else:
        raise SystemExit("connect to 203.0.113.1 unexpectedly succeeded")
    finally:
        sock.close()
