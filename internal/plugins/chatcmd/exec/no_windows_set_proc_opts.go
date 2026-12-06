//go:build !windows

package execplugin

import (
	"os/exec"
	"syscall"
)

func SetupProcOpts(cmd *exec.Cmd) {
	// Set process group ID so we can kill the entire process tree
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	// Set cancel function to kill the entire process group when context is cancelled
	cmd.Cancel = func() error {
		// Kill the entire process group by sending signal to negative PID
		// Use the process PID as PGID since we set Setpgid: true
		if cmd.Process != nil {
			// Kill the entire process group using negative PID
			return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}
}
