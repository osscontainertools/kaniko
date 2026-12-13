//go:build linux && (amd64 || arm64 || arm || s390x || riscv64 || ppc64le)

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

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	bpfLDWABS = unix.BPF_LD | unix.BPF_W | unix.BPF_ABS
	bpfJEQK   = unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K
	bpfJGEK   = unix.BPF_JMP | unix.BPF_JGE | unix.BPF_K
	bpfRETK   = unix.BPF_RET | unix.BPF_K

	seccompDataNrOffset   = 0
	seccompDataArchOffset = 4
	seccompDataArg0Offset = 16

	// socketcall(2) call number for socket(2).
	socketcallSocket = 1

	retAllow        = unix.SECCOMP_RET_ALLOW
	retKill         = unix.SECCOMP_RET_KILL_PROCESS
	retEAFNOSUPPORT = unix.SECCOMP_RET_ERRNO | uint32(unix.EAFNOSUPPORT)
	retENOSYS       = unix.SECCOMP_RET_ERRNO | uint32(unix.ENOSYS)
	retEPERM        = unix.SECCOMP_RET_ERRNO | uint32(unix.EPERM)
)

type archConfig struct {
	auditArch uint32
	// arg0Low is the offset of the low 32 bits of the first syscall argument,
	// which moves on big-endian architectures.
	arg0Low uint32
	// socketcall is the multiplexed socket syscall, or 0 where the arch has none.
	socketcall uint32
	// x32 marks amd64, where x32 syscalls share AUDIT_ARCH_X86_64 and are
	// distinguished by bit 30 of the syscall number.
	x32 bool
}

// allowedFamilies are the socket domains that cannot reach a network.
var allowedFamilies = []uint32{unix.AF_UNIX, unix.AF_NETLINK, unix.AF_ALG}

func stmt(code uint16, k uint32) unix.SockFilter {
	return unix.SockFilter{Code: code, K: k}
}

func jump(code uint16, k uint32, jt, jf uint8) unix.SockFilter {
	return unix.SockFilter{Code: code, Jt: jt, Jf: jf, K: k}
}

func buildFilter(arch archConfig) []unix.SockFilter {
	filter := []unix.SockFilter{
		stmt(bpfLDWABS, seccompDataArchOffset),
		jump(bpfJEQK, arch.auditArch, 1, 0),
		stmt(bpfRETK, retKill),
		stmt(bpfLDWABS, seccompDataNrOffset),
	}
	if arch.x32 {
		filter = append(filter,
			jump(bpfJGEK, 0x40000000, 0, 1),
			stmt(bpfRETK, retKill),
		)
	}

	// socket(2): every domain outside allowedFamilies fails.
	n := len(allowedFamilies)
	filter = append(filter,
		jump(bpfJEQK, uint32(unix.SYS_SOCKET), 0, uint8(n+3)),
		stmt(bpfLDWABS, arch.arg0Low),
	)
	for i, family := range allowedFamilies {
		filter = append(filter, jump(bpfJEQK, family, uint8(n-i), 0))
	}
	filter = append(filter,
		stmt(bpfRETK, retEAFNOSUPPORT),
		stmt(bpfRETK, retAllow),
	)

	// socketcall(2) passes the socket arguments behind a pointer seccomp cannot
	// follow, so socket creation through it fails for every domain.
	if arch.socketcall != 0 {
		filter = append(filter,
			jump(bpfJEQK, arch.socketcall, 0, 4),
			stmt(bpfLDWABS, arch.arg0Low),
			jump(bpfJEQK, socketcallSocket, 0, 1),
			stmt(bpfRETK, retEAFNOSUPPORT),
			stmt(bpfRETK, retAllow),
		)
	}

	// IORING_OP_SOCKET creates sockets without socket(2).
	for _, nr := range []uint32{
		uint32(unix.SYS_IO_URING_SETUP),
		uint32(unix.SYS_IO_URING_ENTER),
		uint32(unix.SYS_IO_URING_REGISTER),
	} {
		filter = append(filter,
			jump(bpfJEQK, nr, 0, 1),
			stmt(bpfRETK, retENOSYS),
		)
	}

	// pidfd_getfd could copy a socket out of the executor.
	return append(filter,
		jump(bpfJEQK, uint32(unix.SYS_PIDFD_GETFD), 0, 1),
		stmt(bpfRETK, retEPERM),
		stmt(bpfRETK, retAllow),
	)
}

// InstallFilter restricts the calling thread to sockets that cannot reach a
// network. Callers must hold the thread with runtime.LockOSThread.
func InstallFilter() error {
	err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0)
	if err != nil {
		return fmt.Errorf("setting no_new_privs: %w", err)
	}
	filter := buildFilter(nativeArch)
	program := unix.SockFprog{
		Len:    uint16(len(filter)),
		Filter: &filter[0],
	}
	err = unix.Prctl(unix.PR_SET_SECCOMP, unix.SECCOMP_MODE_FILTER, uintptr(unsafe.Pointer(&program)), 0, 0)
	runtime.KeepAlive(filter)
	if err != nil {
		return fmt.Errorf("installing seccomp filter: %w", err)
	}
	return nil
}
