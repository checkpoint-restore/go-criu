package crit

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"math/bits"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"

	"github.com/checkpoint-restore/go-criu/v8/crit/images/fdinfo"
	"github.com/checkpoint-restore/go-criu/v8/crit/images/pipe"
	"github.com/checkpoint-restore/go-criu/v8/crit/images/regfile"
	sk_unix "github.com/checkpoint-restore/go-criu/v8/crit/images/sk-unix"
	"github.com/checkpoint-restore/go-criu/v8/magic"
	"google.golang.org/protobuf/proto"
)

const maxImmediateImageAllocation uint64 = 64 * 1024

// ensureRemainingBytes reports whether f is a regular file and, if so,
// whether it still holds at least size bytes after the current offset.
func ensureRemainingBytes(f *os.File, size uint64) (bool, error) {
	info, err := f.Stat()
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, nil
	}
	offset, err := f.Seek(0, io.SeekCurrent)
	if err != nil {
		return true, err
	}
	if offset < 0 || info.Size() < offset || size > uint64(info.Size()-offset) {
		return true, io.ErrUnexpectedEOF
	}
	return true, nil
}

func readExactBytes(f *os.File, size uint64) ([]byte, error) {
	if size > uint64(math.MaxInt) {
		return nil, fmt.Errorf("payload size %d exceeds the supported allocation size", size)
	}
	if size > maxImmediateImageAllocation {
		regular, err := ensureRemainingBytes(f, size)
		if err != nil {
			return nil, err
		}
		if !regular {
			// The remaining length of a pipe or device is unknown, so grow
			// the buffer only as data arrives instead of trusting size.
			var buffer bytes.Buffer
			n, err := buffer.ReadFrom(io.LimitReader(f, int64(size)))
			if err != nil {
				return nil, err
			}
			if uint64(n) != size {
				return nil, io.ErrUnexpectedEOF
			}
			return buffer.Bytes(), nil
		}
	}
	buffer := make([]byte, int(size))
	if _, err := io.ReadFull(f, buffer); err != nil {
		return nil, err
	}
	return buffer, nil
}

func skipExactBytes(f *os.File, size uint64) error {
	if size > math.MaxInt64 {
		return fmt.Errorf("payload size %d exceeds the supported file offset", size)
	}
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		_, err = io.CopyN(io.Discard, f, int64(size))
		return err
	}
	nextOffset, err := f.Seek(int64(size), io.SeekCurrent)
	if err != nil {
		return err
	}
	if nextOffset < 0 || nextOffset > info.Size() {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func alignPayloadSize(size, alignment uint64) (uint64, error) {
	if alignment == 0 || alignment&(alignment-1) != 0 {
		return 0, fmt.Errorf("invalid payload alignment %d", alignment)
	}
	if size > math.MaxUint64-(alignment-1) {
		return 0, fmt.Errorf("payload size %d overflows alignment %d", size, alignment)
	}
	return (size + alignment - 1) &^ (alignment - 1), nil
}

// Helper to decode magic name from hex value
func ReadMagic(f *os.File) (string, error) {
	magicMap := magic.LoadMagic()
	// Read magic
	magicBuf := make([]byte, 4)
	if _, err := io.ReadFull(f, magicBuf); err != nil {
		return "", err
	}
	magicValue := uint64(binary.LittleEndian.Uint32(magicBuf))
	if magicValue == magicMap.ByName["IMG_COMMON"] ||
		magicValue == magicMap.ByName["IMG_SERVICE"] {
		if _, err := io.ReadFull(f, magicBuf); err != nil {
			return "", err
		}
		magicValue = uint64(binary.LittleEndian.Uint32(magicBuf))
	}

	// Identify magic
	magicName, ok := magicMap.ByValue[magicValue]
	if !ok {
		return "", fmt.Errorf("unknown magic 0x%x", magicValue)
	}

	return magicName, nil
}

// Helper to convert bytes into a more readable unit
func countBytes(n int64) string {
	const unit int64 = 1024
	if n < unit {
		return fmt.Sprint(n, " B")
	}
	div, exp := unit, 0
	for i := n / unit; i >= unit; i /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

// Function to count number of top-level entries
func countImg(f *os.File) (*CriuImage, error) {
	img := CriuImage{}
	var err error

	// Identify magic
	if img.Magic, err = ReadMagic(f); err != nil {
		return nil, err
	}

	count := 0
	if img.Magic == "GHOST_FILE" {
		if err := walkGhostFileEntries(f, true, func(*CriuEntry) {
			count++
		}); err != nil {
			return nil, err
		}
	} else if entryType, decodeExtra, ok := extraPayloadDecoderForMagic(img.Magic); ok {
		if err := walkDefaultEntries(f, entryType, decodeExtra, true, func(*CriuEntry) {
			count++
		}); err != nil {
			return nil, err
		}
	} else {
		sizeBuf := make([]byte, 4)
		// Read payload size and increment counter until EOF.
		for {
			if _, err := io.ReadFull(f, sizeBuf); err != nil {
				if err == io.EOF {
					break
				}
				return nil, err
			}

			payloadSize := uint64(binary.LittleEndian.Uint32(sizeBuf))
			if err = skipExactBytes(f, payloadSize); err != nil {
				return nil, err
			}
			count++
		}
	}
	// Decrement counter by 1 for pagemap file,
	// as pagemap head is not a top-level entry
	if img.Magic == "PAGEMAP" {
		count--
	}

	entry := CriuEntry{Extra: strconv.Itoa(count)}
	img.Entries = append(img.Entries, &entry)
	return &img, nil
}

// Helper to decode image when file path is given
func getImg(path string, entryType proto.Message) (*CriuImage, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("error opening binary file: %w", err)
	}
	defer func() { _ = file.Close() }()

	return decodeImg(file, entryType, false)
}

// Helper to decode an image and return its first entry
func getFirstEntry[T proto.Message](path string, entryType T) (T, error) {
	var zero T
	img, err := getImg(path, entryType)
	if err != nil {
		return zero, err
	}
	if len(img.Entries) == 0 {
		return zero, fmt.Errorf("%s has no entries", path)
	}
	entry, ok := img.Entries[0].Message.(T)
	if !ok {
		return zero, fmt.Errorf("%s has an unexpected entry type", path)
	}
	return entry, nil
}

// Global variables to cache loaded images
var (
	filesImg, regImg, pipeImg, unixSkImg *CriuImage
)

func invalidateCache() {
	filesImg = nil
	regImg = nil
	pipeImg = nil
	unixSkImg = nil
}

// Helper to fetch a file if it exists in files.img
func getFile(dir string, fID uint32) (*fdinfo.FileEntry, error) {
	var err error
	if filesImg == nil {
		filesImg, err = getImg(filepath.Join(dir, "files.img"), &fdinfo.FileEntry{})
		if err != nil {
			return nil, err
		}
	}

	var file *fdinfo.FileEntry
	for _, entry := range filesImg.Entries {
		file = entry.Message.(*fdinfo.FileEntry)
		if file.GetId() == fID {
			return file, nil
		}
	}

	return nil, nil
}

// Helper to get file path for exploring file descriptors
func getFilePath(dir string, fID uint32, fType fdinfo.FdTypes) (string, error) {
	var filePath string
	var err error
	// Fetch the file, if it exists in file.img
	file, err := getFile(dir, fID)
	if err != nil {
		return "", err
	}

	switch fType {
	case fdinfo.FdTypes_REG:
		filePath, err = getRegFilePath(dir, file, fID)
	case fdinfo.FdTypes_PIPE:
		filePath, err = getPipeFilePath(dir, file, fID)
	case fdinfo.FdTypes_UNIXSK:
		filePath, err = getUnixSkFilePath(dir, file, fID)
	default:
		filePath = fmt.Sprintf("%s.%d", fType.String(), fID)
	}

	return filePath, err
}

// Helper to get file path of regular files
func getRegFilePath(dir string, file *fdinfo.FileEntry, fID uint32) (string, error) {
	var err error
	if file != nil {
		if file.GetReg() != nil {
			return file.GetReg().GetName(), nil
		}
		return "unknown", nil
	}

	if regImg == nil {
		regImg, err = getImg(filepath.Join(dir, "reg-files.img"), &regfile.RegFileEntry{})
		if err != nil {
			return "", err
		}
	}
	for _, entry := range regImg.Entries {
		regFile := entry.Message.(*regfile.RegFileEntry)
		if regFile.GetId() == fID {
			return regFile.GetName(), nil
		}
	}

	return "unknown", nil
}

// Helper to get file path of pipe files
func getPipeFilePath(dir string, file *fdinfo.FileEntry, fID uint32) (string, error) {
	var err error
	if file != nil {
		if file.GetPipe() != nil {
			return fmt.Sprintf("pipe[%d]", file.GetPipe().GetPipeId()), nil
		}
		return "pipe[?]", nil
	}

	if pipeImg == nil {
		pipeImg, err = getImg(filepath.Join(dir, "pipes.img"), &pipe.PipeEntry{})
		if err != nil {
			return "", err
		}
	}
	for _, entry := range pipeImg.Entries {
		pipeFile := entry.Message.(*pipe.PipeEntry)
		if pipeFile.GetId() == fID {
			return fmt.Sprintf("pipe[%d]", pipeFile.GetPipeId()), nil
		}
	}

	return "pipe[?]", nil
}

// Helper to get file path of UNIX socket files
func getUnixSkFilePath(dir string, file *fdinfo.FileEntry, fID uint32) (string, error) {
	var err error
	if file != nil {
		if file.GetUsk() != nil {
			return fmt.Sprintf(
				"unix[%d (%d) %s]",
				file.GetUsk().GetIno(),
				file.GetUsk().GetPeer(),
				file.GetUsk().GetName(),
			), nil
		}
		return "unix[?]", nil
	}

	if unixSkImg == nil {
		unixSkImg, err = getImg(filepath.Join(dir, "unixsk.img"), &sk_unix.UnixSkEntry{})
		if err != nil {
			return "", err
		}
	}
	for _, entry := range unixSkImg.Entries {
		unixSkFile := entry.Message.(*sk_unix.UnixSkEntry)
		if unixSkFile.GetId() == fID {
			return fmt.Sprintf(
				"unix[%d (%d) %s]",
				unixSkFile.GetIno(),
				unixSkFile.GetPeer(),
				unixSkFile.GetName(),
			), nil
		}
	}

	return "unix[?]", nil
}

// FindPs performs a short-circuiting depth-first search to find
// a process with a given PID in a process tree.
func (ps *PsTree) FindPs(pid uint32) *PsTree {
	if ps.PID == pid {
		return ps
	}
	for _, child := range ps.Children {
		if process := child.FindPs(pid); process != nil {
			return process
		}
	}
	return nil
}

// Helper to convert slice of uint32 into IP address string
func processIP(parts []uint32) string {
	// IPv4
	if len(parts) == 1 {
		ip := make(net.IP, net.IPv4len)
		binary.LittleEndian.PutUint32(ip, parts[0])
		return ip.String()
	}
	// IPv6
	if len(parts) == 4 {
		var ip [net.IPv6len]byte
		for i, part := range parts {
			binary.LittleEndian.PutUint32(ip[i*4:], part)
		}
		return netip.AddrFrom16(ip).String()
	}
	// Invalid
	return ""
}

// tcpState represents the state of a TCP connection.
type tcpState uint8

// https://github.com/torvalds/linux/blob/999f6631/include/net/tcp_states.h#L12
const (
	tcpEstablished tcpState = iota + 1
	tcpSynSent
	tcpSynReceived
	tcpFinWait1
	tcpFinWait2
	tcpTimeWait
	tcpClose
	tcpCloseWait
	tcpLastAck
	tcpListen
	tcpClosing
	tcpNewSynRecv
)

var states = map[tcpState]string{
	tcpEstablished: "ESTABLISHED",
	tcpSynSent:     "SYN_SENT",
	tcpSynReceived: "SYN_RECV",
	tcpFinWait1:    "FIN_WAIT1",
	tcpFinWait2:    "FIN_WAIT2",
	tcpTimeWait:    "TIME_WAIT",
	tcpClose:       "CLOSE",
	tcpCloseWait:   "CLOSE_WAIT",
	tcpLastAck:     "LAST_ACK",
	tcpListen:      "LISTEN",
	tcpClosing:     "CLOSING",
	tcpNewSynRecv:  "NEW_SYN_RECV",
}

// Helper to identify socket state
func getSkState(state tcpState) string {
	if stateName, ok := states[state]; ok {
		return stateName
	}
	if state == 0 {
		return ""
	}
	return strconv.FormatUint(uint64(state), 10)
}

func socketMapName(m map[uint32]string, value uint32) string {
	if name, ok := m[value]; ok {
		return name
	}
	if value == 0 {
		return ""
	}
	return strconv.FormatUint(uint64(value), 10)
}

// Helper to identify address family
func getAddressFamily(family uint32) string {
	return socketMapName(addressFamilyMap, family)
}

// Helper to identify socket type
func getSkType(skType uint32) string {
	return socketMapName(socketTypeMap, skType)
}

// Helper to identify socket protocol
func getSkProtocol(protocol uint32) string {
	return socketMapName(socketProtocolMap, protocol)
}

// https://github.com/torvalds/linux/blob/v6.12/include/uapi/linux/netlink.h#L9
var netlinkProtocolMap = map[uint32]string{
	0:  "ROUTE",
	2:  "USERSOCK",
	4:  "SOCK_DIAG",
	5:  "NFLOG",
	6:  "XFRM",
	7:  "SELINUX",
	8:  "ISCSI",
	9:  "AUDIT",
	10: "FIB_LOOKUP",
	11: "CONNECTOR",
	12: "NETFILTER",
	13: "IP6_FW",
	14: "DNRTMSG",
	15: "KOBJECT_UEVENT",
	16: "GENERIC",
	18: "SCSITRANSPORT",
	19: "ECRYPTFS",
	20: "RDMA",
	21: "CRYPTO",
	22: "SMC",
}

// Helper to identify netlink socket protocol
func getNetlinkProtocol(protocol uint32) string {
	return socketMapName(netlinkProtocolMap, protocol)
}

// https://github.com/torvalds/linux/blob/v6.12/include/uapi/linux/if_ether.h
var packetProtocolMap = map[uint16]string{
	0x0003: "ALL",
	0x0800: "IPV4",
	0x0806: "ARP",
	0x86dd: "IPV6",
}

// Helper to identify packet socket protocol, which CRIU stores in network byte order
func getPacketProtocol(protocol uint32) string {
	if protocol == 0 {
		return ""
	}
	etherType := bits.ReverseBytes16(uint16(protocol))
	if name, ok := packetProtocolMap[etherType]; ok {
		return name
	}
	return fmt.Sprintf("0x%04x", etherType)
}
