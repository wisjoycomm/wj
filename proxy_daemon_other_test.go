//go:build !windows

package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestStopProxyOnlyKillsTheProxy(t *testing.T) {
	for name, isProxy := range map[string]bool{"usage_meter.py": true, "other.txt": false} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			file := filepath.Join(t.TempDir(), name)
			writeTestFile(t, file, "x")
			cmd := exec.Command("tail", "-f", file)
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			exited := make(chan struct{})
			go func() {
				_ = cmd.Wait()
				close(exited)
			}()
			t.Cleanup(func() {
				_ = cmd.Process.Kill()
				<-exited
			})
			writeTestFile(t, proxyPidPath(home), strconv.Itoa(cmd.Process.Pid))
			_ = stopProxy(home, io.Discard)
			stopped := false
			select {
			case <-exited:
				stopped = true
			case <-time.After(2 * time.Second):
			}
			if stopped != isProxy {
				t.Errorf("stopped = %v, want %v", stopped, isProxy)
			}
			if _, err := os.Stat(proxyPidPath(home)); err == nil {
				t.Error("pid file left behind")
			}
		})
	}
}
