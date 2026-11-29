//go:build linux

package main

import (
	"os/exec"
	"testing"
	"time"
)

// A process group above the memory limit is killed well before it would end.
func TestStartLimitedKillsOverLimit(t *testing.T) {
	start := time.Now()
	wait, err := startLimited(exec.Command("sleep", "30"), 1) // any process uses more than 1 byte
	if err != nil {
		t.Fatal(err)
	}
	if err := wait(); err == nil {
		t.Fatal("over-limit process was not killed")
	}
	if time.Since(start) > 10*time.Second {
		t.Errorf("took %v to kill", time.Since(start))
	}
	wait, err = startLimited(exec.Command("true"), 1<<30)
	if err != nil || wait() != nil {
		t.Errorf("a small process failed: %v", err)
	}
	if groupRSS(-12345) != 0 {
		t.Error("RSS of a missing group")
	}
	if _, err := startLimited(exec.Command("/no/such/binary"), 1<<30); err == nil {
		t.Error("start of a missing binary succeeded")
	}
}
