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

package snapshot

import (
	"debug/elf"
	"encoding/binary"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/containerd/platforms"
	specs "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/osscontainertools/kaniko/pkg/hint"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
)

func ReportForeignArch(files []string, source HintSource, from, target string) {
	target = platforms.Normalize(specs.Platform{Architecture: target}).Architecture
	switch target {
	case "386", "amd64", "arm", "arm64", "loong64", "mips", "mipsle", "mips64", "mips64le", "ppc64", "ppc64le", "riscv64", "s390x":
	default:
		return
	}
	origin := ""
	switch source {
	case SourceStage:
		origin = "copied from stage " + from + ", "
	case SourceImage:
		origin = "copied from image " + from + ", "
	case SourceRemoteAdd:
		origin = "added from a remote URL, "
	}
	byArch := map[string][]string{}
	for _, file := range files {
		fi, err := os.Lstat(file)
		if err != nil {
			logrus.Debugf("Checking %s for foreign architecture: %v", file, err)
			continue
		}
		if !fi.Mode().IsRegular() || fi.Mode().Perm()&0o111 == 0 || fi.Size() < 20 {
			continue
		}
		err = util.CheckSource(file, util.FileContext{})
		if err != nil {
			logrus.Debugf("Checking %s for foreign architecture: %v", file, err)
			continue
		}
		f, err := util.FSys.Open(file)
		if err != nil {
			logrus.Debugf("Opening %s for foreign architecture: %v", file, err)
			continue
		}
		var header [20]byte
		_, readErr := io.ReadFull(f, header[:])
		closeErr := f.Close()
		if closeErr != nil {
			logrus.Debugf("Closing %s after checking foreign architecture: %v", file, closeErr)
		}
		if readErr != nil {
			if !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
				logrus.Debugf("Reading %s for foreign architecture: %v", file, readErr)
			}
			continue
		}
		arch := elfArch(header)
		if arch != "" && arch != target {
			byArch[arch] = append(byArch[arch], file)
		}
	}
	for _, arch := range slices.Sorted(maps.Keys(byArch)) {
		foreign := byArch[arch]
		if len(foreign) == 1 {
			hint.Report(hint.ForeignArch, "%s is built for %s, but the stage targets %s, %suse TARGETARCH or cross-compile for the target platform", foreign[0], arch, target, origin)
			continue
		}
		common := filepath.Dir(foreign[0])
		for _, file := range foreign[1:] {
			for common != "/" && !strings.HasPrefix(file, common+"/") {
				common = filepath.Dir(common)
			}
		}
		hint.Report(hint.ForeignArch, "%d files under %s are built for %s, but the stage targets %s, %suse TARGETARCH or cross-compile for the target platform", len(foreign), common, arch, target, origin)
	}
}

func elfArch(h [20]byte) string {
	if string(h[:4]) != "\x7fELF" || h[elf.EI_VERSION] != byte(elf.EV_CURRENT) {
		return ""
	}
	class := elf.Class(h[elf.EI_CLASS])
	data := elf.Data(h[elf.EI_DATA])
	var order binary.ByteOrder
	switch data {
	case elf.ELFDATA2LSB:
		order = binary.LittleEndian
	case elf.ELFDATA2MSB:
		order = binary.BigEndian
	default:
		return ""
	}
	typ := elf.Type(order.Uint16(h[16:18]))
	if typ != elf.ET_EXEC && typ != elf.ET_DYN {
		return ""
	}
	machine := elf.Machine(order.Uint16(h[18:20]))
	switch {
	case machine == elf.EM_386 && class == elf.ELFCLASS32 && data == elf.ELFDATA2LSB:
		return "386"
	case machine == elf.EM_X86_64 && class == elf.ELFCLASS64 && data == elf.ELFDATA2LSB:
		return "amd64"
	case machine == elf.EM_ARM && class == elf.ELFCLASS32 && data == elf.ELFDATA2LSB:
		return "arm"
	case machine == elf.EM_AARCH64 && class == elf.ELFCLASS64 && data == elf.ELFDATA2LSB:
		return "arm64"
	case machine == elf.EM_LOONGARCH && class == elf.ELFCLASS64 && data == elf.ELFDATA2LSB:
		return "loong64"
	case machine == elf.EM_MIPS && class == elf.ELFCLASS32 && data == elf.ELFDATA2MSB:
		return "mips"
	case machine == elf.EM_MIPS && class == elf.ELFCLASS32 && data == elf.ELFDATA2LSB:
		return "mipsle"
	case machine == elf.EM_MIPS && class == elf.ELFCLASS64 && data == elf.ELFDATA2MSB:
		return "mips64"
	case machine == elf.EM_MIPS && class == elf.ELFCLASS64 && data == elf.ELFDATA2LSB:
		return "mips64le"
	case machine == elf.EM_PPC64 && class == elf.ELFCLASS64 && data == elf.ELFDATA2MSB:
		return "ppc64"
	case machine == elf.EM_PPC64 && class == elf.ELFCLASS64 && data == elf.ELFDATA2LSB:
		return "ppc64le"
	case machine == elf.EM_RISCV && class == elf.ELFCLASS64 && data == elf.ELFDATA2LSB:
		return "riscv64"
	case machine == elf.EM_S390 && class == elf.ELFCLASS64 && data == elf.ELFDATA2MSB:
		return "s390x"
	default:
		return ""
	}
}
