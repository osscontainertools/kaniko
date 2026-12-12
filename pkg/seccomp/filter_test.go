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
	"unsafe"

	"golang.org/x/sys/unix"
)

func TestMain(m *testing.M) {
	if os.Getenv("KANIKO_SECCOMP_HELPER") == "1" {
		env := removeEnv(os.Environ(), "KANIKO_SECCOMP_HELPER")
		err := RunAndExec(string(ProfileNetworkNone), os.Args[0], os.Args, env)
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

func evalFilter(filter []FilterInstruction, arch, nr uint32, args map[uint32]uint32) uint32 {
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
		case bpfJSETK:
			if accumulator&instruction.K != 0 {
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

func mustBuildFilter(t *testing.T, profile FilterProfile) []FilterInstruction {
	t.Helper()
	filter, err := BuildFilter(profile)
	if err != nil {
		t.Fatal(err)
	}
	if len(filter) == 0 {
		t.Fatal("empty filter")
	}
	return filter
}

func errnoAction(errno unix.Errno) uint32 {
	return uint32(unix.SECCOMP_RET_ERRNO) | uint32(errno)
}

func TestBuildFilterProfiles(t *testing.T) {
	for _, profile := range []FilterProfile{ProfileDefault, ProfileNetworkNone, ProfileCombined} {
		t.Run(string(profile), func(t *testing.T) {
			filter := mustBuildFilter(t, profile)
			if len(filter) > maxFilterInstructions {
				t.Fatalf("filter has %d instructions, limit is %d", len(filter), maxFilterInstructions)
			}
		})
	}
}

func TestBuildFilterRejectsUnknownProfile(t *testing.T) {
	_, err := BuildFilter("custom.json")
	if err == nil {
		t.Fatal("expected unknown profile to be rejected")
	}
	_, err = ParseProfile("bogus")
	if err == nil {
		t.Fatal("expected unknown profile token to be rejected")
	}
}

func TestArchFacts(t *testing.T) {
	wantSocketOffset := uint32(seccompDataArg0Offset)
	wantCloneOffset := uint32(seccompDataArg0Offset)
	wantSocketcall := false
	wantSocketcallUsedByGo := false
	if runtime.GOARCH == "s390x" {
		wantSocketOffset = seccompDataArg0Hi
		wantCloneOffset = seccompDataArg1Hi
		wantSocketcall = true
		wantSocketcallUsedByGo = true
	}
	if runtime.GOARCH == "arm" || runtime.GOARCH == "ppc64le" {
		wantSocketcall = true
	}

	if got := nativeArch.socketDomainArgOffset; got != wantSocketOffset {
		t.Errorf("socketDomainArgOffset = %d, want %d", got, wantSocketOffset)
	}
	if got := nativeArch.cloneArgOffset; got != wantCloneOffset {
		t.Errorf("cloneArgOffset = %d, want %d", got, wantCloneOffset)
	}
	if !nativeArch.hasDirectSocket {
		t.Error("hasDirectSocket = false, want true for a shipped Linux arch")
	}
	if got := nativeArch.hasSocketcall; got != wantSocketcall {
		t.Errorf("hasSocketcall = %v, want %v", got, wantSocketcall)
	}
	if got := nativeArch.socketcallUsedByGo; got != wantSocketcallUsedByGo {
		t.Errorf("socketcallUsedByGo = %v, want %v", got, wantSocketcallUsedByGo)
	}
	if got, want := nativeArch.checkX32Syscalls, runtime.GOARCH == "amd64"; got != want {
		t.Errorf("checkX32Syscalls = %v, want %v", got, want)
	}
}

func TestFilterRejectsForeignArchAndX32(t *testing.T) {
	filter := mustBuildFilter(t, ProfileNetworkNone)
	arch := nativeArch.auditArch

	if got, want := evalFilter(filter, arch^1, nativeArch.syscallNumbers["socket"], nil), uint32(unix.SECCOMP_RET_KILL_PROCESS); got != want {
		t.Errorf("foreign arch action = %#x, want %#x", got, want)
	}
	if nativeArch.checkX32Syscalls {
		if got, want := evalFilter(filter, arch, 0x40000000, nil), uint32(unix.SECCOMP_RET_KILL_PROCESS); got != want {
			t.Errorf("x32 syscall action = %#x, want %#x", got, want)
		}
	}
}

func TestRunAndExecRejectsUnknownProfile(t *testing.T) {
	err := RunAndExec("bogus", "/bin/true", []string{"/bin/true"}, os.Environ())
	if err == nil {
		t.Fatal("expected unknown profile to fail before exec")
	}
}

func TestNetworkNoneFilter(t *testing.T) {
	filter := mustBuildFilter(t, ProfileNetworkNone)
	arch := nativeArch.auditArch
	socket := nativeArch.syscallNumbers["socket"]

	for _, family := range []uint32{uint32(unix.AF_UNIX), uint32(unix.AF_NETLINK), uint32(unix.AF_ALG)} {
		got := evalFilter(filter, arch, socket, map[uint32]uint32{nativeArch.socketDomainArgOffset: family})
		if got != uint32(unix.SECCOMP_RET_ALLOW) {
			t.Errorf("socket family %d action = %#x, want allow", family, got)
		}
	}
	for _, family := range networkDeniedFamilies {
		got := evalFilter(filter, arch, socket, map[uint32]uint32{nativeArch.socketDomainArgOffset: family})
		if want := errnoAction(unix.EAFNOSUPPORT); got != want {
			t.Errorf("socket family %d action = %#x, want %#x", family, got, want)
		}
	}

	for _, nr := range []uint32{
		uint32(unix.SYS_IO_URING_SETUP),
		uint32(unix.SYS_IO_URING_ENTER),
		uint32(unix.SYS_IO_URING_REGISTER),
	} {
		if got, want := evalFilter(filter, arch, nr, nil), errnoAction(unix.ENOSYS); got != want {
			t.Errorf("syscall %d action = %#x, want %#x", nr, got, want)
		}
	}
	for _, nr := range []uint32{
		uint32(unix.SYS_PIDFD_GETFD),
		uint32(unix.SYS_SETNS),
		uint32(unix.SYS_UNSHARE),
	} {
		if got, want := evalFilter(filter, arch, nr, nil), errnoAction(unix.EPERM); got != want {
			t.Errorf("syscall %d action = %#x, want %#x", nr, got, want)
		}
	}

	if nativeArch.hasSocketcall {
		wantErrno := unix.ENOSYS
		if nativeArch.socketcallUsedByGo {
			wantErrno = unix.EAFNOSUPPORT
		}
		nr := nativeArch.syscallNumbers["socketcall"]
		if got, want := evalFilter(filter, arch, nr, nil), errnoAction(wantErrno); got != want {
			t.Errorf("socketcall action = %#x, want %#x", got, want)
		}
	}

	// The network-only profile leaves clone/clone3 and unlisted syscalls alone.
	if got, want := evalFilter(filter, arch, nativeArch.syscallNumbers["clone"], map[uint32]uint32{nativeArch.cloneArgOffset: 0x7e020080}), uint32(unix.SECCOMP_RET_ALLOW); got != want {
		t.Errorf("clone with namespace flags action = %#x, want %#x", got, want)
	}
	if got, want := evalFilter(filter, arch, nativeArch.syscallNumbers["clone3"], nil), uint32(unix.SECCOMP_RET_ALLOW); got != want {
		t.Errorf("clone3 action = %#x, want %#x", got, want)
	}
	if got, want := evalFilter(filter, arch, 9999, nil), uint32(unix.SECCOMP_RET_ALLOW); got != want {
		t.Errorf("unlisted syscall action = %#x, want %#x", got, want)
	}
}

func TestDefaultFilterRestrictsCloneNamespaces(t *testing.T) {
	filter := mustBuildFilter(t, ProfileDefault)
	arch := nativeArch.auditArch
	clone := nativeArch.syscallNumbers["clone"]

	if got, want := evalFilter(filter, arch, clone, map[uint32]uint32{nativeArch.cloneArgOffset: 0}), uint32(unix.SECCOMP_RET_ALLOW); got != want {
		t.Errorf("clone without namespace flags action = %#x, want %#x", got, want)
	}
	if got, want := evalFilter(filter, arch, clone, map[uint32]uint32{nativeArch.cloneArgOffset: 0x7e020080}), uint32(unix.SECCOMP_RET_KILL_PROCESS); got != want {
		t.Errorf("clone with namespace flags action = %#x, want %#x", got, want)
	}
	if got, want := evalFilter(filter, arch, nativeArch.syscallNumbers["clone3"], nil), errnoAction(unix.ENOSYS); got != want {
		t.Errorf("clone3 action = %#x, want %#x", got, want)
	}
	if got, want := evalFilter(filter, arch, 9999, nil), uint32(unix.SECCOMP_RET_KILL_PROCESS); got != want {
		t.Errorf("unlisted syscall action = %#x, want %#x", got, want)
	}
}

func TestCombinedFilterDeniesNetworkBeforeAllowlist(t *testing.T) {
	filter := mustBuildFilter(t, ProfileCombined)
	arch := nativeArch.auditArch
	socket := nativeArch.syscallNumbers["socket"]

	if got, want := evalFilter(filter, arch, socket, map[uint32]uint32{nativeArch.socketDomainArgOffset: uint32(unix.AF_INET)}), errnoAction(unix.EAFNOSUPPORT); got != want {
		t.Errorf("AF_INET socket action = %#x, want %#x", got, want)
	}
	if got, want := evalFilter(filter, arch, socket, map[uint32]uint32{nativeArch.socketDomainArgOffset: uint32(unix.AF_UNIX)}), uint32(unix.SECCOMP_RET_ALLOW); got != want {
		t.Errorf("AF_UNIX socket action = %#x, want %#x", got, want)
	}
	if got, want := evalFilter(filter, arch, nativeArch.syscallNumbers["clone"], map[uint32]uint32{nativeArch.cloneArgOffset: 0x7e020080}), uint32(unix.SECCOMP_RET_KILL_PROCESS); got != want {
		t.Errorf("combined clone with namespace flags action = %#x, want %#x", got, want)
	}
	if got, want := evalFilter(filter, arch, 9999, nil), uint32(unix.SECCOMP_RET_KILL_PROCESS); got != want {
		t.Errorf("combined unlisted syscall action = %#x, want %#x", got, want)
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

	// The setuid caveat: PR_SET_NO_NEW_PRIVS is what stops a setuid binary from
	// gaining privileges, so assert the kernel actually recorded it.
	status, err := os.ReadFile("/proc/self/status")
	if err != nil {
		t.Fatalf("reading /proc/self/status: %v", err)
	}
	if !strings.Contains(string(status), "\nNoNewPrivs:\t1\n") {
		t.Fatalf("NoNewPrivs is not set in the filtered process:\n%s", status)
	}

	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_STREAM, 0)
	if err == nil {
		closeFD(t, fd)
		t.Fatal("socket(AF_INET) unexpectedly succeeded")
	}
	if !errors.Is(err, unix.EAFNOSUPPORT) {
		t.Fatalf("socket(AF_INET) error = %v, want %v", err, unix.EAFNOSUPPORT)
	}

	if runtime.GOARCH == "s390x" {
		// x/sys/unix routes socket() through socketcall on s390x, which the profile
		// denies; only the direct syscall keeps AF_UNIX available.
		fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM, 0)
		if err == nil {
			closeFD(t, fd)
			t.Fatal("socketcall-based socket(AF_UNIX) unexpectedly succeeded")
		}
		// The direct syscall still has to read the big-endian domain argument at offset 20.
		_, _, errno := unix.Syscall(unix.SYS_SOCKET, uintptr(unix.AF_INET), uintptr(unix.SOCK_STREAM), 0)
		if errno != unix.EAFNOSUPPORT {
			t.Fatalf("direct socket(AF_INET) error = %v, want %v", errno, unix.EAFNOSUPPORT)
		}
		direct, _, errno := unix.Syscall(unix.SYS_SOCKET, uintptr(unix.AF_UNIX), uintptr(unix.SOCK_STREAM), 0)
		if errno != 0 {
			t.Fatalf("direct socket(AF_UNIX) error = %v", errno)
		}
		closeFD(t, int(direct))

		var fds [2]int32
		_, _, errno = unix.Syscall6(unix.SYS_SOCKETPAIR, uintptr(unix.AF_UNIX), uintptr(unix.SOCK_STREAM), 0, uintptr(unsafe.Pointer(&fds[0])), 0, 0)
		if errno != 0 {
			t.Fatalf("direct socketpair(AF_UNIX) error = %v", errno)
		}
		closeFD(t, int(fds[0]))
		closeFD(t, int(fds[1]))
		return
	}

	fd, err = unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatalf("socket(AF_UNIX) error = %v", err)
	}
	closeFD(t, fd)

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
