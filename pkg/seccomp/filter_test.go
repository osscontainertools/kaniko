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
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestMain(m *testing.M) {
	if os.Getenv("KANIKO_SECCOMP_HELPER") == "1" {
		env := removeEnv(os.Environ(), "KANIKO_SECCOMP_HELPER")
		err := RunAndExec(os.Args[0], os.Args, env)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func removeEnv(env []string, key string) []string {
	prefix := key + "="
	out := env[:0]
	for _, entry := range env {
		if !strings.HasPrefix(entry, prefix) {
			out = append(out, entry)
		}
	}
	return out
}

// evalFilter runs filter against a syscall whose argument words are keyed by
// their seccomp_data offset.
func evalFilter(filter []unix.SockFilter, arch, nr uint32, args map[uint32]uint32) uint32 {
	var accumulator uint32
	for pc := 0; pc < len(filter); {
		instruction := filter[pc]
		switch instruction.Code {
		case bpfLDWABS:
			switch instruction.K {
			case seccompDataNrOffset:
				accumulator = nr
			case seccompDataArchOffset:
				accumulator = arch
			default:
				accumulator = args[instruction.K]
			}
			pc++
		case bpfJEQK:
			if accumulator == instruction.K {
				pc += int(instruction.Jt) + 1
			} else {
				pc += int(instruction.Jf) + 1
			}
		case bpfJGEK:
			if accumulator >= instruction.K {
				pc += int(instruction.Jt) + 1
			} else {
				pc += int(instruction.Jf) + 1
			}
		case bpfRETK:
			return instruction.K
		default:
			panic(fmt.Sprintf("unsupported BPF instruction %#x", instruction.Code))
		}
	}
	panic("seccomp filter ran off the end")
}

// testArchs covers the arch-dependent branches on whichever host runs the tests.
var testArchs = map[string]archConfig{
	"native":         nativeArch,
	"x32":            {auditArch: unix.AUDIT_ARCH_X86_64, arg0Low: seccompDataArg0Offset, x32: true},
	"socketcall":     {auditArch: unix.AUDIT_ARCH_PPC64LE, arg0Low: seccompDataArg0Offset, socketcall: 102},
	"big-endian arg": {auditArch: unix.AUDIT_ARCH_S390X, arg0Low: seccompDataArg0Offset + 4, socketcall: 102},
}

func TestFilter(t *testing.T) {
	for name, arch := range testArchs {
		t.Run(name, func(t *testing.T) {
			filter := buildFilter(arch)
			eval := func(nr, arg0 uint32) uint32 {
				return evalFilter(filter, arch.auditArch, nr, map[uint32]uint32{arch.arg0Low: arg0})
			}
			expect := func(what string, got, want uint32) {
				t.Helper()
				if got != want {
					t.Errorf("%s action = %#x, want %#x", what, got, want)
				}
			}

			expect("foreign arch", evalFilter(filter, arch.auditArch^1, uint32(unix.SYS_SOCKET), nil), retKill)
			if arch.x32 {
				expect("x32 syscall", eval(0x40000000|uint32(unix.SYS_SOCKET), unix.AF_INET), retKill)
			}

			for _, family := range allowedFamilies {
				expect(fmt.Sprintf("socket(%d)", family), eval(uint32(unix.SYS_SOCKET), family), retAllow)
			}
			for _, family := range []uint32{unix.AF_INET, unix.AF_INET6, unix.AF_PACKET, unix.AF_VSOCK, unix.AF_SMC, unix.AF_RDS, unix.AF_TIPC, 0, 0xffff} {
				expect(fmt.Sprintf("socket(%d)", family), eval(uint32(unix.SYS_SOCKET), family), retEAFNOSUPPORT)
			}

			if arch.socketcall != 0 {
				expect("socketcall(SYS_SOCKET)", eval(arch.socketcall, socketcallSocket), retEAFNOSUPPORT)
				expect("socketcall(SYS_CONNECT)", eval(arch.socketcall, 3), retAllow)
				expect("socketcall(SYS_SOCKETPAIR)", eval(arch.socketcall, 8), retAllow)
			}

			for _, nr := range []uint32{uint32(unix.SYS_IO_URING_SETUP), uint32(unix.SYS_IO_URING_ENTER), uint32(unix.SYS_IO_URING_REGISTER)} {
				expect(fmt.Sprintf("io_uring syscall %d", nr), eval(nr, 0), retENOSYS)
			}
			expect("pidfd_getfd", eval(uint32(unix.SYS_PIDFD_GETFD), 0), retEPERM)
			expect("unshare", eval(uint32(unix.SYS_UNSHARE), unix.CLONE_NEWNET), retAllow)
			expect("unlisted syscall", eval(9999, 0), retAllow)
		})
	}
}

func TestNetworkNoneRuntime(t *testing.T) {
	if os.Getenv("KANIKO_SECCOMP_PROBE") == "1" {
		t.Skip("probe runs after exec")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=TestNetworkNoneProbe")
	cmd.Env = append(removeEnv(os.Environ(), "KANIKO_SECCOMP_PROBE"), "KANIKO_SECCOMP_HELPER=1", "KANIKO_SECCOMP_PROBE=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("filtered subprocess failed: %v\n%s", err, out)
	}
}

func TestNetworkNoneProbe(t *testing.T) {
	if os.Getenv("KANIKO_SECCOMP_PROBE") != "1" {
		t.Skip("only runs inside the filtered subprocess")
	}

	// PR_SET_NO_NEW_PRIVS is what stops a setuid binary from gaining
	// privileges, so assert the kernel actually recorded it.
	status, err := os.ReadFile("/proc/self/status")
	if err != nil {
		t.Fatalf("reading /proc/self/status: %v", err)
	}
	if !strings.Contains(string(status), "\nNoNewPrivs:\t1\n") {
		t.Fatalf("NoNewPrivs is not set in the filtered process:\n%s", status)
	}

	_, _, errno := unix.Syscall(unix.SYS_SOCKET, uintptr(unix.AF_INET), uintptr(unix.SOCK_STREAM), 0)
	if errno != unix.EAFNOSUPPORT {
		t.Fatalf("socket(AF_INET) error = %v, want %v", errno, unix.EAFNOSUPPORT)
	}
	direct, _, errno := unix.Syscall(unix.SYS_SOCKET, uintptr(unix.AF_UNIX), uintptr(unix.SOCK_STREAM), 0)
	if errno != 0 {
		t.Fatalf("socket(AF_UNIX) error = %v", errno)
	}
	closeFD(t, int(direct))

	// x/sys/unix creates sockets through socketcall on s390x, which fails for
	// every domain.
	fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if runtime.GOARCH == "s390x" {
		if !errors.Is(err, unix.EAFNOSUPPORT) {
			t.Fatalf("socketcall socket(AF_UNIX) error = %v, want %v", err, unix.EAFNOSUPPORT)
		}
	} else if err != nil {
		t.Fatalf("unix.Socket(AF_UNIX) error = %v", err)
	} else {
		closeFD(t, fd)
	}

	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatalf("socketpair(AF_UNIX) error = %v", err)
	}
	closeFD(t, fds[0])
	closeFD(t, fds[1])
}

func closeFD(t *testing.T, fd int) {
	t.Helper()
	err := unix.Close(fd)
	if err != nil {
		t.Errorf("close(%d): %v", fd, err)
	}
}
