package voice

import (
	"os/exec"
	"syscall"
)

// dieWithParent ends the listen program when termocode itself ends,
// even when it is killed: the microphone must not stay on.
func dieWithParent(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Pdeathsig = syscall.SIGTERM
}
