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
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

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
		case bpfANDK:
			accumulator &= instruction.K
			pc++
		case bpfRETK:
			return instruction.K
		default:
			panic(fmt.Sprintf("unsupported BPF instruction %#x", instruction.Code))
		}
	}
	panic("seccomp filter ran off the end")
}

// testABIs covers the ABI-dependent branches on whichever host runs the tests.
var testABIs = map[string][]abi{
	"host": abis,
	"amd64": {
		{auditArch: unix.AUDIT_ARCH_X86_64, arg0Low: seccompDataArg0Offset, socket: 41, x32: true},
		{auditArch: unix.AUDIT_ARCH_I386, arg0Low: seccompDataArg0Offset, socket: 359, socketcall: 102},
	},
	"s390x": {
		{auditArch: unix.AUDIT_ARCH_S390X, arg0Low: seccompDataArg0Offset + 4, socket: 359, socketcall: 102},
		{auditArch: unix.AUDIT_ARCH_S390, arg0Low: seccompDataArg0Offset + 4, socket: 359, socketcall: 102},
	},
}

func TestFilter(t *testing.T) {
	for name, abis := range testABIs {
		filter := buildFilter(abis)
		t.Run(name+"/foreign arch", func(t *testing.T) {
			got := evalFilter(filter, unix.AUDIT_ARCH_MIPS, 0, nil)
			if got != retKill {
				t.Errorf("action = %#x, want %#x", got, uint32(retKill))
			}
		})
		for _, a := range abis {
			t.Run(fmt.Sprintf("%s/%#x", name, a.auditArch), func(t *testing.T) {
				testABI(t, filter, a, 0)
			})
			if a.x32 {
				t.Run(fmt.Sprintf("%s/x32", name), func(t *testing.T) {
					testABI(t, filter, a, x32SyscallBit)
				})
			}
		}
	}
}

func testABI(t *testing.T, filter []unix.SockFilter, a abi, nrBits uint32) {
	eval := func(nr, arg0 uint32) uint32 {
		return evalFilter(filter, a.auditArch, nr|nrBits, map[uint32]uint32{a.arg0Low: arg0})
	}
	expect := func(what string, got, want uint32) {
		t.Helper()
		if got != want {
			t.Errorf("%s action = %#x, want %#x", what, got, want)
		}
	}

	for _, family := range allowedFamilies {
		expect(fmt.Sprintf("socket(%d)", family), eval(a.socket, family), retAllow)
	}
	for _, family := range []uint32{unix.AF_INET, unix.AF_INET6, unix.AF_PACKET, unix.AF_VSOCK, unix.AF_SMC, unix.AF_RDS, unix.AF_TIPC, 0, 0xffff} {
		expect(fmt.Sprintf("socket(%d)", family), eval(a.socket, family), retEAFNOSUPPORT)
	}

	if a.socketcall != 0 {
		expect("socketcall(SYS_SOCKET)", eval(a.socketcall, socketcallSocket), retEAFNOSUPPORT)
		expect("socketcall(SYS_CONNECT)", eval(a.socketcall, 3), retAllow)
		expect("socketcall(SYS_SOCKETPAIR)", eval(a.socketcall, 8), retAllow)
	}

	for _, nr := range []uint32{425, 426, 427} {
		expect(fmt.Sprintf("io_uring syscall %d", nr), eval(nr, 0), retENOSYS)
	}
	expect("pidfd_getfd", eval(438, 0), retEPERM)
	expect("unlisted syscall", eval(9999, unix.AF_INET), retAllow)
}

func TestNetworkNoneRuntime(t *testing.T) {
	if os.Getenv("KANIKO_SECCOMP_PROBE") == "1" {
		t.Skip("only runs in the parent")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	self, err := os.ReadFile("/proc/thread-self/status")
	if err != nil {
		t.Fatal(err)
	}
	baseline, ok := seccompFilters(self)
	if !ok {
		t.Skip("kernel does not report Seccomp_filters")
	}

	cmd := exec.Command(exe, "-test.run=^TestNetworkNoneProbe$")
	cmd.Env = append(os.Environ(), "KANIKO_SECCOMP_PROBE=1")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err = Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	err = cmd.Wait()
	if err != nil {
		t.Fatalf("filtered subprocess failed: %v\n%s", err, out.String())
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		var filtered []string
		tasks, err := os.ReadDir("/proc/self/task")
		if err != nil {
			t.Fatal(err)
		}
		for _, task := range tasks {
			status, err := os.ReadFile(filepath.Join("/proc/self/task", task.Name(), "status"))
			if err != nil {
				continue
			}
			count, _ := seccompFilters(status)
			if count != baseline {
				filtered = append(filtered, task.Name())
			}
		}
		if len(filtered) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("threads %v of the parent %d still carry the filter", filtered, os.Getpid())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func seccompFilters(status []byte) (string, bool) {
	for line := range strings.Lines(string(status)) {
		value, ok := strings.CutPrefix(line, "Seccomp_filters:")
		if ok {
			return strings.TrimSpace(value), true
		}
	}
	return "", false
}

func TestNetworkNoneProbe(t *testing.T) {
	if os.Getenv("KANIKO_SECCOMP_PROBE") != "1" {
		t.Skip("only runs inside the filtered subprocess")
	}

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
