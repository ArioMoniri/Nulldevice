//go:build !unix

package agent

import (
	"os/exec"
	"runtime"
	"strconv"
)

func ownGroup(*exec.Cmd) {}

// killGroup stops the command and, on Windows, the programs it started
// (taskkill follows the process tree). A job object would be tighter: a
// child that outlives its parent before the kill is missed.
func killGroup(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	if runtime.GOOS == "windows" {
		exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
	}
	cmd.Process.Kill()
}
