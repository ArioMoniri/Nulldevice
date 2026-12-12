//go:build !unix

package agent

import "os/exec"

func ownGroup(*exec.Cmd) {}

// killGroup stops the command. Children it started are not followed on
// this platform yet; a Windows job object is the way to do that.
func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		cmd.Process.Kill()
	}
}
