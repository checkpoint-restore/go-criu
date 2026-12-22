package crit

import (
	"path/filepath"
	"testing"

	criu_core "github.com/checkpoint-restore/go-criu/v8/crit/images/criu-core"
	"github.com/checkpoint-restore/go-criu/v8/crit/images/fdinfo"
	"github.com/checkpoint-restore/go-criu/v8/crit/images/fown"
	packet_sock "github.com/checkpoint-restore/go-criu/v8/crit/images/packet-sock"
	"github.com/checkpoint-restore/go-criu/v8/crit/images/pstree"
	sk_netlink "github.com/checkpoint-restore/go-criu/v8/crit/images/sk-netlink"
	sk_opts "github.com/checkpoint-restore/go-criu/v8/crit/images/sk-opts"
	"google.golang.org/protobuf/proto"
)

func testImage(magicName string, messages ...proto.Message) *CriuImage {
	image := &CriuImage{Magic: magicName}
	for _, message := range messages {
		image.Entries = append(image.Entries, &CriuEntry{Message: message})
	}
	return image
}

func TestExploreSkPacketAndNetlink(t *testing.T) {
	dir := t.TempDir()
	zero := proto.Uint32(0)
	owner := &fown.FownEntry{Uid: zero, Euid: zero, Signum: zero, PidType: zero, Pid: zero}
	opts := &sk_opts.SkOptsEntry{
		SoSndbuf: zero, SoRcvbuf: zero,
		SoSndTmoSec: proto.Uint64(0), SoSndTmoUsec: proto.Uint64(0),
		SoRcvTmoSec: proto.Uint64(0), SoRcvTmoUsec: proto.Uint64(0),
	}

	writeTestImage(t, filepath.Join(dir, "pstree.img"), testImage("PSTREE",
		&pstree.PstreeEntry{Pid: proto.Uint32(1), Ppid: zero, Pgid: zero, Sid: zero}))
	writeTestImage(t, filepath.Join(dir, "core-1.img"), testImage("CORE", &criu_core.CoreEntry{
		Mtype: criu_core.CoreEntry_X86_64.Enum(),
		Tc: &criu_core.TaskCoreEntry{
			TaskState: proto.Uint32(uint32(TaskAlive)), ExitCode: zero, Personality: zero, Flags: zero,
			BlkSigset: proto.Uint64(0), Comm: proto.String("test"),
		},
	}))
	writeTestImage(t, filepath.Join(dir, "ids-1.img"), testImage("IDS", &criu_core.TaskKobjIdsEntry{
		VmId: zero, FilesId: proto.Uint32(1), FsId: zero, SighandId: zero,
	}))
	writeTestImage(t, filepath.Join(dir, "fdinfo-1.img"), testImage("FDINFO",
		&fdinfo.FdinfoEntry{Id: proto.Uint32(1), Flags: zero, Type: fdinfo.FdTypes_PACKETSK.Enum(), Fd: proto.Uint32(3)},
		&fdinfo.FdinfoEntry{Id: proto.Uint32(2), Flags: zero, Type: fdinfo.FdTypes_NETLINKSK.Enum(), Fd: proto.Uint32(4)}))
	writeTestImage(t, filepath.Join(dir, "files.img"), testImage("FILES",
		&fdinfo.FileEntry{Id: proto.Uint32(1), Type: fdinfo.FdTypes_PACKETSK.Enum(), Psk: &packet_sock.PacketSockEntry{
			Id: proto.Uint32(1), Type: proto.Uint32(3), Protocol: proto.Uint32(0x0300), Flags: zero, Ifindex: zero,
			Fown: owner, Opts: opts, Version: zero, Reserve: zero, AuxData: proto.Bool(false), OrigDev: proto.Bool(false),
			VnetHdr: proto.Bool(false), Loss: proto.Bool(false), Timestamp: zero, CopyThresh: zero,
		}},
		&fdinfo.FileEntry{Id: proto.Uint32(2), Type: fdinfo.FdTypes_NETLINKSK.Enum(), Nlsk: &sk_netlink.NetlinkSkEntry{
			Id: proto.Uint32(2), Ino: zero, Protocol: proto.Uint32(6), State: proto.Uint32(1), Flags: zero, Portid: zero,
			DstPortid: zero, DstGroup: zero, Fown: owner, Opts: opts,
		}}))

	sks, err := New(nil, nil, dir, false, false).ExploreSk()
	if err != nil {
		t.Fatal(err)
	}
	if len(sks) != 1 || len(sks[0].Sockets) != 2 {
		t.Fatalf("want 2 sockets of 1 process, got %+v", sks)
	}
	packet, netlink := sks[0].Sockets[0], sks[0].Sockets[1]
	if packet.Type != "RAW" || packet.Protocol != "ALL" {
		t.Errorf("packet socket: got type %q, protocol %q", packet.Type, packet.Protocol)
	}
	if netlink.Type != "" || netlink.Protocol != "XFRM" || netlink.State != "CONNECTED" {
		t.Errorf("netlink socket: got type %q, protocol %q, state %q", netlink.Type, netlink.Protocol, netlink.State)
	}
}
