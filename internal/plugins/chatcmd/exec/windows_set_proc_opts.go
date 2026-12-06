//go:build windows

package execplugin

import (
	"os/exec"
)

func SetupProcOpts(_ *exec.Cmd) {
}
