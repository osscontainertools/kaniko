//go:build linux && ppc64le

/*
Copyright 2026 OSS Container Tools

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package seccomp

import "golang.org/x/sys/unix"

// 32-bit tasks share the syscall table and report AUDIT_ARCH_PPC with the
// little-endian bit.
var abis = []abi{
	{auditArch: unix.AUDIT_ARCH_PPC64LE, arg0Low: seccompDataArg0Offset, socket: unix.SYS_SOCKET, socketcall: unix.SYS_SOCKETCALL},
	{auditArch: unix.AUDIT_ARCH_PPC | 0x40000000, arg0Low: seccompDataArg0Offset, socket: unix.SYS_SOCKET, socketcall: unix.SYS_SOCKETCALL},
}
