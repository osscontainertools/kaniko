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
	bpfLDWABS             = 0x20
	bpfJEQK               = 0x15
	bpfJGEK               = 0x35
	bpfJSETK              = 0x45
	bpfRETK               = 0x06
	seccompDataNrOffset   = 0
	seccompDataArchOffset = 4
	seccompDataArg0Offset = 16
	seccompDataArg0Hi     = 20
	seccompDataArg1Hi     = 28

	// BPF_MAXINSNS is the kernel's limit for a classic BPF program.
	maxFilterInstructions = 4096
)

type archConfig struct {
	auditArch             uint32
	syscallNumbers        map[string]uint32
	unavailable           map[string]struct{}
	cloneArgOffset        uint32
	socketDomainArgOffset uint32
	checkX32Syscalls      bool
	hasDirectSocket       bool
	hasSocketcall         bool
	socketcallUsedByGo    bool
}

var networkDeniedFamilies = []uint32{
	uint32(unix.AF_INET),
	uint32(unix.AF_INET6),
	uint32(unix.AF_PACKET),
	uint32(unix.AF_VSOCK),
}

func BuildFilter(profile FilterProfile) ([]FilterInstruction, error) {
	switch profile {
	case ProfileDefault, ProfileNetworkNone, ProfileCombined:
	default:
		return nil, fmt.Errorf("unknown seccomp profile %q", profile)
	}

	filter := []FilterInstruction{
		{Code: bpfLDWABS, K: seccompDataArchOffset},
		{Code: bpfJEQK, Jt: 1, K: nativeArch.auditArch},
		{Code: bpfRETK, K: uint32(unix.SECCOMP_RET_KILL_PROCESS)},
		{Code: bpfLDWABS, K: seccompDataNrOffset},
	}
	if nativeArch.checkX32Syscalls {
		filter = append(filter,
			FilterInstruction{Code: bpfJGEK, Jf: 1, K: 0x40000000},
			FilterInstruction{Code: bpfRETK, K: uint32(unix.SECCOMP_RET_KILL_PROCESS)},
		)
	}

	if profile == ProfileNetworkNone || profile == ProfileCombined {
		var err error
		filter, err = appendNetworkRules(filter)
		if err != nil {
			return nil, err
		}
	}

	if profile == ProfileDefault || profile == ProfileCombined {
		allowed, err := allowedSyscallNumbers()
		if err != nil {
			return nil, err
		}
		for _, n := range allowed {
			filter = append(filter,
				FilterInstruction{Code: bpfJEQK, Jf: 1, K: n},
				FilterInstruction{Code: bpfRETK, K: uint32(unix.SECCOMP_RET_ALLOW)},
			)
		}

		clone, ok := nativeArch.syscallNumbers["clone"]
		if !ok {
			return nil, fmt.Errorf("clone syscall is not defined for %s", runtime.GOARCH)
		}
		clone3, ok := nativeArch.syscallNumbers["clone3"]
		if !ok {
			return nil, fmt.Errorf("clone3 syscall is not defined for %s", runtime.GOARCH)
		}
		filter = append(filter,
			FilterInstruction{Code: bpfJEQK, Jf: 4, K: clone},
			FilterInstruction{Code: bpfLDWABS, K: nativeArch.cloneArgOffset},
			FilterInstruction{Code: bpfJSETK, Jf: 1, K: 0x7e020080},
			FilterInstruction{Code: bpfRETK, K: uint32(unix.SECCOMP_RET_KILL_PROCESS)},
			FilterInstruction{Code: bpfRETK, K: uint32(unix.SECCOMP_RET_ALLOW)},
			FilterInstruction{Code: bpfJEQK, Jf: 1, K: clone3},
			FilterInstruction{Code: bpfRETK, K: uint32(unix.SECCOMP_RET_ERRNO) | uint32(unix.ENOSYS)},
			FilterInstruction{Code: bpfRETK, K: uint32(unix.SECCOMP_RET_KILL_PROCESS)},
		)
	} else {
		filter = append(filter, FilterInstruction{Code: bpfRETK, K: uint32(unix.SECCOMP_RET_ALLOW)})
	}

	if len(filter) > maxFilterInstructions {
		return nil, fmt.Errorf("seccomp filter is too large: %d instructions (limit %d)", len(filter), maxFilterInstructions)
	}
	return filter, nil
}

func allowedSyscallNumbers() ([]uint32, error) {
	allowed := make([]uint32, 0, len(DefaultSyscalls))
	for _, name := range DefaultSyscalls {
		n, ok := nativeArch.syscallNumbers[name]
		if !ok {
			_, unavailable := nativeArch.unavailable[name]
			if unavailable {
				continue
			}
			return nil, fmt.Errorf("unknown syscall %q in default seccomp profile for %s", name, runtime.GOARCH)
		}
		allowed = append(allowed, n)
	}
	return allowed, nil
}

func appendNetworkRules(filter []FilterInstruction) ([]FilterInstruction, error) {
	socket, ok := nativeArch.syscallNumbers["socket"]
	if !ok || !nativeArch.hasDirectSocket {
		return nil, fmt.Errorf("socket syscall is not defined for %s", runtime.GOARCH)
	}

	// socket(AF_INET|AF_INET6|AF_PACKET|AF_VSOCK) fails without trying the network;
	// every other domain, including AF_UNIX/AF_NETLINK/AF_ALG, stays available.
	filter = append(filter,
		FilterInstruction{Code: bpfJEQK, Jf: uint8(2 + 2*len(networkDeniedFamilies)), K: socket},
		FilterInstruction{Code: bpfLDWABS, K: nativeArch.socketDomainArgOffset},
	)
	for _, family := range networkDeniedFamilies {
		filter = append(filter,
			FilterInstruction{Code: bpfJEQK, Jf: 1, K: family},
			FilterInstruction{Code: bpfRETK, K: uint32(unix.SECCOMP_RET_ERRNO) | uint32(unix.EAFNOSUPPORT)},
		)
	}
	filter = append(filter, FilterInstruction{Code: bpfRETK, K: uint32(unix.SECCOMP_RET_ALLOW)})

	if nativeArch.hasSocketcall {
		nr, ok := nativeArch.syscallNumbers["socketcall"]
		if !ok {
			return nil, fmt.Errorf("socketcall syscall is not defined for %s", runtime.GOARCH)
		}
		errno := uint32(unix.ENOSYS)
		if nativeArch.socketcallUsedByGo {
			errno = uint32(unix.EAFNOSUPPORT)
		}
		filter = append(filter,
			FilterInstruction{Code: bpfJEQK, Jf: 1, K: nr},
			FilterInstruction{Code: bpfRETK, K: uint32(unix.SECCOMP_RET_ERRNO) | errno},
		)
	}

	// Force callers to fall back to syscalls the filter can inspect. io_uring performs
	// connect/send inside the kernel without issuing them from the process.
	for _, nr := range []uint32{
		uint32(unix.SYS_IO_URING_SETUP),
		uint32(unix.SYS_IO_URING_ENTER),
		uint32(unix.SYS_IO_URING_REGISTER),
	} {
		filter = append(filter,
			FilterInstruction{Code: bpfJEQK, Jf: 1, K: nr},
			FilterInstruction{Code: bpfRETK, K: uint32(unix.SECCOMP_RET_ERRNO) | uint32(unix.ENOSYS)},
		)
	}

	// pidfd_getfd could steal an inet socket fd from the executor; setns/unshare are not
	// needed to enforce network-none and would only widen the trust boundary.
	for _, nr := range []uint32{
		uint32(unix.SYS_PIDFD_GETFD),
		uint32(unix.SYS_SETNS),
		uint32(unix.SYS_UNSHARE),
	} {
		filter = append(filter,
			FilterInstruction{Code: bpfJEQK, Jf: 1, K: nr},
			FilterInstruction{Code: bpfRETK, K: uint32(unix.SECCOMP_RET_ERRNO) | uint32(unix.EPERM)},
		)
	}

	return filter, nil
}

func installFilter(filter []FilterInstruction) error {
	if len(filter) == 0 {
		return fmt.Errorf("seccomp filter is empty")
	}
	err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0)
	if err != nil {
		return fmt.Errorf("setting no_new_privs: %w", err)
	}
	sockFilter := make([]unix.SockFilter, len(filter))
	for i, instruction := range filter {
		sockFilter[i] = unix.SockFilter{
			Code: instruction.Code,
			Jt:   instruction.Jt,
			Jf:   instruction.Jf,
			K:    instruction.K,
		}
	}
	program := unix.SockFprog{
		Len:    uint16(len(sockFilter)),
		Filter: &sockFilter[0],
	}
	err = unix.Prctl(unix.PR_SET_SECCOMP, unix.SECCOMP_MODE_FILTER, uintptr(unsafe.Pointer(&program)), 0, 0)
	if err != nil {
		return fmt.Errorf("installing seccomp filter: %w", err)
	}
	runtime.KeepAlive(sockFilter)
	runtime.KeepAlive(&program)
	return nil
}

func InstallFilter(profile FilterProfile) error {
	filter, err := BuildFilter(profile)
	if err != nil {
		return err
	}
	return installFilter(filter)
}

func InstallDefaultFilter() error {
	return InstallFilter(ProfileDefault)
}
