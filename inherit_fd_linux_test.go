package criu

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// TestPrepareKeepsSwrkSocket makes sure that files registered with
// AddInheritFd do not replace the RPC socket in the CRIU process.
func TestPrepareKeepsSwrkSocket(t *testing.T) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = null.Close() }()

	// Find out which number the socket is going to have. Registering that
	// many files makes sure that their numbers in the child include it.
	fds, err := syscall.Socketpair(syscall.AF_LOCAL, syscall.SOCK_SEQPACKET, 0)
	if err != nil {
		t.Fatal(err)
	}
	_ = syscall.Close(fds[0])
	_ = syscall.Close(fds[1])
	files := fds[1]

	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	t.Setenv("TEST_OUT", out)
	// Stands in for "criu swrk FD" and reports what FD is, followed by the
	// first and the last registered file.
	script := fmt.Sprintf("#!/bin/sh\nreadlink /proc/$$/fd/$2 /proc/$$/fd/%d /proc/$$/fd/%d > \"$TEST_OUT\"\n",
		extraFilesStartFd, extraFilesStartFd+files-1)
	path := filepath.Join(dir, "criu")
	// #nosec G306 -- the test has to execute this file
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}

	c := MakeCriu()
	c.SetCriuPath(path)
	for i := range files {
		c.AddInheritFd(fmt.Sprintf("key-%d", i), null)
	}
	if err := c.Prepare(); err != nil {
		t.Fatal(err)
	}
	if err := c.Cleanup(); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(got) != 3 || !strings.HasPrefix(got[0], "socket:") || got[1] != os.DevNull || got[2] != os.DevNull {
		t.Errorf("descriptors in the CRIU process: %q, want [socket:... %[2]s %[2]s]", got, os.DevNull)
	}
}
