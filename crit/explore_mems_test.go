package crit

import (
	"path/filepath"
	"testing"

	criu_core "github.com/checkpoint-restore/go-criu/v8/crit/images/criu-core"
	"github.com/checkpoint-restore/go-criu/v8/crit/images/fdinfo"
	"github.com/checkpoint-restore/go-criu/v8/crit/images/fown"
	"github.com/checkpoint-restore/go-criu/v8/crit/images/mm"
	"github.com/checkpoint-restore/go-criu/v8/crit/images/pstree"
	"github.com/checkpoint-restore/go-criu/v8/crit/images/regfile"
	"github.com/checkpoint-restore/go-criu/v8/crit/images/vma"
	"google.golang.org/protobuf/proto"
)

func TestExploreMemsFileMappings(t *testing.T) {
	dir := t.TempDir()
	zero, zero64 := proto.Uint32(0), proto.Uint64(0)

	fileVma := func(status uint32, pgoff uint64) *vma.VmaEntry {
		return &vma.VmaEntry{
			Start: proto.Uint64(0x1000), End: proto.Uint64(0x2000), Pgoff: proto.Uint64(pgoff), Shmid: proto.Uint64(1),
			Prot: proto.Uint32(1), Flags: zero, Status: proto.Uint32(1 | status), Fd: proto.Int64(-1),
		}
	}
	for name, image := range map[string]*CriuImage{
		"pstree.img": {Magic: "PSTREE", Entries: []*CriuEntry{{Message: &pstree.PstreeEntry{
			Pid: proto.Uint32(1), Ppid: zero, Pgid: zero, Sid: zero,
		}}}},
		"core-1.img": {Magic: "CORE", Entries: []*CriuEntry{{Message: &criu_core.CoreEntry{
			Mtype: criu_core.CoreEntry_X86_64.Enum(),
			Tc: &criu_core.TaskCoreEntry{
				TaskState: proto.Uint32(uint32(TaskAlive)), ExitCode: zero, Personality: zero, Flags: zero,
				BlkSigset: zero64, Comm: proto.String("test"),
			},
		}}}},
		"files.img": {Magic: "FILES", Entries: []*CriuEntry{{Message: &fdinfo.FileEntry{
			Id: proto.Uint32(1), Type: fdinfo.FdTypes_REG.Enum(), Reg: &regfile.RegFileEntry{
				Id: proto.Uint32(1), Flags: zero, Pos: zero64, Name: proto.String("/bin/app"),
				Fown: &fown.FownEntry{Uid: zero, Euid: zero, Signum: zero, PidType: zero, Pid: zero},
			},
		}}}},
		"mm-1.img": {Magic: "MM", Entries: []*CriuEntry{{Message: &mm.MmEntry{
			MmStartCode: zero64, MmEndCode: zero64, MmStartData: zero64, MmEndData: zero64, MmStartStack: zero64,
			MmStartBrk: zero64, MmBrk: zero64, MmArgStart: zero64, MmArgEnd: zero64, MmEnvStart: zero64, MmEnvEnd: zero64,
			ExeFileId: proto.Uint32(1),
			Vmas:      []*vma.VmaEntry{fileVma(1<<6, 0), fileVma(1<<6, 0x3000), fileVma(1<<7, 0)},
		}}}},
	} {
		writeTestImage(t, filepath.Join(dir, name), image)
	}

	memMaps, err := New(nil, nil, dir, false, false).ExploreMems()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/bin/app", "/bin/app + 0x3000", "/bin/app (s)"}
	if len(memMaps) != 1 || len(memMaps[0].Mems) != len(want) {
		t.Fatalf("want %d mappings of 1 process, got %+v", len(want), memMaps)
	}
	for i, mem := range memMaps[0].Mems {
		if mem.Resource != want[i] {
			t.Errorf("mapping %d: got resource %q, want %q", i, mem.Resource, want[i])
		}
	}
}
