//go:build !linux

package main

import "os/exec"

// startLimited starts cmd. The memory limit is only enforced on Linux (CI).
func startLimited(cmd *exec.Cmd, _ int64) (wait func() error, err error) {
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd.Wait, nil
}
