package crit

import (
	"path/filepath"
	"reflect"
	"testing"

	criu_core "github.com/checkpoint-restore/go-criu/v8/crit/images/criu-core"
	"github.com/checkpoint-restore/go-criu/v8/crit/images/mm"
	"github.com/checkpoint-restore/go-criu/v8/crit/images/pagemap"
	"github.com/checkpoint-restore/go-criu/v8/crit/images/pstree"
	"github.com/checkpoint-restore/go-criu/v8/crit/images/vma"
	"google.golang.org/protobuf/proto"
)

// CRIU < 4.2 records the page count only in compat_nr_pages (field 2).
func TestExploreRssCompatNrPages(t *testing.T) {
	dir := t.TempDir()
	zero, zero64 := proto.Uint32(0), proto.Uint64(0)
	testVma := func(start, end uint64) *vma.VmaEntry {
		return &vma.VmaEntry{
			Start: proto.Uint64(start), End: proto.Uint64(end), Pgoff: zero64, Shmid: zero64,
			Prot: zero, Flags: zero, Status: zero, Fd: proto.Int64(-1),
		}
	}

	writeTestImage(t, filepath.Join(dir, "pstree.img"), testImage("PSTREE",
		&pstree.PstreeEntry{Pid: proto.Uint32(1), Ppid: zero, Pgid: zero, Sid: zero}))
	writeTestImage(t, filepath.Join(dir, "core-1.img"), testImage("CORE", &criu_core.CoreEntry{
		Mtype: criu_core.CoreEntry_X86_64.Enum(),
		Tc: &criu_core.TaskCoreEntry{
			TaskState: proto.Uint32(uint32(TaskAlive)), ExitCode: zero, Personality: zero, Flags: zero,
			BlkSigset: zero64, Comm: proto.String("test"),
		},
	}))
	writeTestImage(t, filepath.Join(dir, "mm-1.img"), testImage("MM", &mm.MmEntry{
		MmStartCode: zero64, MmEndCode: zero64, MmStartData: zero64, MmEndData: zero64,
		MmStartStack: zero64, MmStartBrk: zero64, MmBrk: zero64, MmArgStart: zero64,
		MmArgEnd: zero64, MmEnvStart: zero64, MmEnvEnd: zero64, ExeFileId: zero,
		// The second VMA lies past the pagemap entry and must not be reported.
		Vmas: []*vma.VmaEntry{testVma(0x1000, 0x4000), testVma(0x10000, 0x11000)},
	}))
	writeTestPagemap(t, dir, 1, 1, &pagemap.PagemapEntry{
		Vaddr: proto.Uint64(0x1000), CompatNrPages: proto.Uint32(3),
	})

	got, err := New(nil, nil, dir, false, false).ExploreRss()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got[0].Rsses) != 1 {
		t.Fatalf("want 1 mapping of 1 process, got %+v", got)
	}
	want := &Rss{PhyAddr: "1000", PhyPages: 3, Vmas: []*Vma{{Addr: "1000", Pages: 3}}}
	if rss := got[0].Rsses[0]; !reflect.DeepEqual(rss, want) {
		t.Errorf("got phy_pages %d with %d VMAs, want %d with %d",
			rss.PhyPages, len(rss.Vmas), want.PhyPages, len(want.Vmas))
	}
}
