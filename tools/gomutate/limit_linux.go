//go:build linux

package main

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// startLimited starts cmd in its own process group and kills the group if its
// resident memory goes above limit bytes. A mutant can turn a bounded loop into
// one that appends forever; without this it exhausts the machine's memory long
// before the test timeout and takes the whole CI runner down. wait returns an
// error if the command failed or was killed.
func startLimited(cmd *exec.Cmd, limit int64) (wait func() error, err error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	pgid := cmd.Process.Pid
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		t := time.NewTicker(200 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if groupRSS(pgid) > limit {
					_ = syscall.Kill(-pgid, syscall.SIGKILL)
					return
				}
			}
		}
	}()
	wait = func() error {
		err := cmd.Wait()
		_ = syscall.Kill(-pgid, syscall.SIGKILL) // leftover test binaries
		close(done)
		<-stopped
		return err
	}
	return wait, nil
}

// groupRSS sums the resident memory of every process in a process group.
func groupRSS(pgid int) int64 {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0
	}
	page := int64(os.Getpagesize())
	var total int64
	for _, e := range entries {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		data, err := os.ReadFile("/proc/" + e.Name() + "/stat")
		if err != nil {
			continue
		}
		// Fields after the command name, which is in parentheses and may contain spaces.
		s := string(data)
		i := strings.LastIndexByte(s, ')')
		if i < 0 {
			continue
		}
		f := strings.Fields(s[i+1:])
		// f[0] = state (field 3), f[2] = pgrp (field 5), f[21] = rss in pages (field 24).
		if len(f) < 22 {
			continue
		}
		if g, _ := strconv.Atoi(f[2]); g != pgid {
			continue
		}
		rss, _ := strconv.ParseInt(f[21], 10, 64)
		total += rss * page
	}
	return total
}
