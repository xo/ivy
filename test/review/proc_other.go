//go:build !unix

package review

import (
	"os"
	"os/exec"
)

// killGroup does nothing on a system without process groups. The end of
// the context kills only the first process.
func killGroup(*exec.Cmd) {}

// killRest does nothing on a system without process groups.
func killRest(*exec.Cmd) {}

// running reports whether the process pid runs. On Windows, os.FindProcess
// opens the process, and fails when it does not run.
func running(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	_ = p.Release()
	return true
}
