package criu

import (
	"os"
	"testing"

	"github.com/checkpoint-restore/go-criu/v8/rpc"
)

func TestRequestLeavesOptsUnchanged(t *testing.T) {
	c := MakeCriu()
	c.SetCriuPath("/nonexistent/criu")
	c.AddInheritFd("a", os.Stdout)
	opts := &rpc.CriuOpts{}

	if err := c.Dump(opts, NoNotify{}); err == nil {
		t.Fatal("expected an error from a missing criu binary")
	}

	if opts.NotifyScripts != nil {
		t.Error("NotifyScripts was left set on the caller's opts")
	}
	if opts.InheritFd != nil {
		t.Error("InheritFd was left set on the caller's opts")
	}
}
