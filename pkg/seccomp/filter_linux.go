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
	"os/exec"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	bpfLDWABS = unix.BPF_LD | unix.BPF_W | unix.BPF_ABS
	bpfJEQK   = unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K
	bpfANDK   = unix.BPF_ALU | unix.BPF_AND | unix.BPF_K
	bpfRETK   = unix.BPF_RET | unix.BPF_K

	seccompDataNrOffset   = 0
	seccompDataArchOffset = 4
	seccompDataArg0Offset = 16

	socketcallSocket = 1
	x32SyscallBit    = 0x40000000

	retAllow        = unix.SECCOMP_RET_ALLOW
	retKill         = unix.SECCOMP_RET_KILL_PROCESS
	retEAFNOSUPPORT = unix.SECCOMP_RET_ERRNO | uint32(unix.EAFNOSUPPORT)
	retENOSYS       = unix.SECCOMP_RET_ERRNO | uint32(unix.ENOSYS)
	retEPERM        = unix.SECCOMP_RET_ERRNO | uint32(unix.EPERM)
)

// abi is one syscall ABI the kernel accepts, such as i386 on amd64.
type abi struct {
	auditArch uint32
	// arg0Low is the offset of the low 32 bits of the first syscall argument,
	// which moves on big-endian architectures.
	arg0Low uint32
	socket  uint32
	// socketcall is the multiplexed socket syscall, or 0 where the ABI has none.
	socketcall uint32
	// x32 syscalls share AUDIT_ARCH_X86_64 and set bit 30 of the syscall number.
	x32 bool
}

var allowedFamilies = []uint32{unix.AF_UNIX, unix.AF_NETLINK, unix.AF_ALG}

var abisByGOARCH = map[string][]abi{
	"amd64": {
		{auditArch: unix.AUDIT_ARCH_X86_64, arg0Low: seccompDataArg0Offset, socket: 41, x32: true},
		{auditArch: unix.AUDIT_ARCH_I386, arg0Low: seccompDataArg0Offset, socket: 359, socketcall: 102},
	},
	"arm64": {
		{auditArch: unix.AUDIT_ARCH_AARCH64, arg0Low: seccompDataArg0Offset, socket: 198},
		{auditArch: unix.AUDIT_ARCH_ARM, arg0Low: seccompDataArg0Offset, socket: 281, socketcall: 102},
	},
	"arm": {
		{auditArch: unix.AUDIT_ARCH_ARM, arg0Low: seccompDataArg0Offset, socket: 281, socketcall: 102},
	},
	// 32-bit tasks share the syscall table and report AUDIT_ARCH_PPC with the
	// little-endian bit.
	"ppc64le": {
		{auditArch: unix.AUDIT_ARCH_PPC64LE, arg0Low: seccompDataArg0Offset, socket: 326, socketcall: 102},
		{auditArch: unix.AUDIT_ARCH_PPC | 0x40000000, arg0Low: seccompDataArg0Offset, socket: 326, socketcall: 102},
	},
	"riscv64": {
		{auditArch: unix.AUDIT_ARCH_RISCV64, arg0Low: seccompDataArg0Offset, socket: 198},
		{auditArch: unix.AUDIT_ARCH_RISCV32, arg0Low: seccompDataArg0Offset, socket: 198},
	},
	"s390x": {
		{auditArch: unix.AUDIT_ARCH_S390X, arg0Low: seccompDataArg0Offset + 4, socket: 359, socketcall: 102},
		{auditArch: unix.AUDIT_ARCH_S390, arg0Low: seccompDataArg0Offset + 4, socket: 359, socketcall: 102},
	},
}

func stmt(code uint16, k uint32) unix.SockFilter {
	return unix.SockFilter{Code: code, K: k}
}

func jeq(k uint32, jt, jf uint8) unix.SockFilter {
	return unix.SockFilter{Code: bpfJEQK, Jt: jt, Jf: jf, K: k}
}

// buildFilter kills syscalls from any ABI not in abis.
func buildFilter(abis []abi) []unix.SockFilter {
	var filter []unix.SockFilter
	for _, a := range abis {
		rules := abiFilter(a)
		filter = append(filter,
			stmt(bpfLDWABS, seccompDataArchOffset),
			jeq(a.auditArch, 0, uint8(len(rules))),
		)
		filter = append(filter, rules...)
	}
	return append(filter, stmt(bpfRETK, retKill))
}

func abiFilter(a abi) []unix.SockFilter {
	filter := []unix.SockFilter{stmt(bpfLDWABS, seccompDataNrOffset)}
	if a.x32 {
		filter = append(filter, stmt(bpfANDK, ^uint32(x32SyscallBit)))
	}

	n := len(allowedFamilies)
	filter = append(filter,
		jeq(a.socket, 0, uint8(n+3)),
		stmt(bpfLDWABS, a.arg0Low),
	)
	for i, family := range allowedFamilies {
		filter = append(filter, jeq(family, uint8(n-i), 0))
	}
	filter = append(filter,
		stmt(bpfRETK, retEAFNOSUPPORT),
		stmt(bpfRETK, retAllow),
	)

	// socketcall(2) passes the socket arguments behind a pointer seccomp cannot
	// follow, so socket creation through it fails for every domain.
	if a.socketcall != 0 {
		filter = append(filter,
			jeq(a.socketcall, 0, 4),
			stmt(bpfLDWABS, a.arg0Low),
			jeq(socketcallSocket, 0, 1),
			stmt(bpfRETK, retEAFNOSUPPORT),
			stmt(bpfRETK, retAllow),
		)
	}

	// IORING_OP_SOCKET creates sockets without socket(2). io_uring and
	// pidfd_getfd have the same number in every ABI.
	for _, nr := range []uint32{
		uint32(unix.SYS_IO_URING_SETUP),
		uint32(unix.SYS_IO_URING_ENTER),
		uint32(unix.SYS_IO_URING_REGISTER),
	} {
		filter = append(filter,
			jeq(nr, 0, 1),
			stmt(bpfRETK, retENOSYS),
		)
	}

	// pidfd_getfd could copy a socket out of the executor.
	return append(filter,
		jeq(uint32(unix.SYS_PIDFD_GETFD), 0, 1),
		stmt(bpfRETK, retEPERM),
		stmt(bpfRETK, retAllow),
	)
}

// The thread is never unlocked, so the runtime terminates it when the
// goroutine returns instead of reusing it with the filter attached. The main
// thread would be parked rather than terminated, so it holds itself and hands
// the start to another thread.
// That exit also delivers cmd.SysProcAttr.Pdeathsig, so it must stay unset.
func Start(cmd *exec.Cmd) error {
	abis, ok := abisByGOARCH[runtime.GOARCH]
	if !ok {
		return fmt.Errorf("seccomp is not supported on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	errc := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		if unix.Gettid() == unix.Getpid() {
			errc <- Start(cmd)
			runtime.UnlockOSThread()
			return
		}
		err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0)
		if err != nil {
			errc <- fmt.Errorf("setting no_new_privs: %w", err)
			return
		}
		filter := buildFilter(abis)
		program := unix.SockFprog{
			Len:    uint16(len(filter)),
			Filter: &filter[0],
		}
		err = unix.Prctl(unix.PR_SET_SECCOMP, unix.SECCOMP_MODE_FILTER, uintptr(unsafe.Pointer(&program)), 0, 0)
		runtime.KeepAlive(filter)
		if err != nil {
			errc <- fmt.Errorf("installing seccomp filter: %w", err)
			return
		}
		errc <- cmd.Start()
	}()
	return <-errc
}
