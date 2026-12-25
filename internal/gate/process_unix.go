//go:build unix

package gate

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

func processGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

func killTree(p *os.Process) {
	if err := syscall.Kill(-p.Pid, syscall.SIGKILL); err != nil {
		_ = p.Kill()
	}
}

func exitCode(state *os.ProcessState) int {
	if status := state.Sys().(syscall.WaitStatus); status.Signaled() {
		return -int(status.Signal())
	}
	return state.ExitCode()
}

func errnoText(n syscall.Errno) string {
	s := n.Error()
	return strings.ToUpper(s[:1]) + s[1:]
}

func startError(err error) string {
	var pe *os.PathError
	var n syscall.Errno
	if errors.As(err, &pe) && errors.As(err, &n) {
		return fmt.Sprintf("[Errno %d] %s: %s", n, errnoText(n), repr(pe.Path))
	}
	return err.Error()
}

func exception(err error) string {
	var n syscall.Errno
	if !errors.As(err, &n) {
		return err.Error()
	}
	name := map[syscall.Errno]string{
		syscall.EACCES: "PermissionError", syscall.EPERM: "PermissionError",
		syscall.ENOENT: "FileNotFoundError", syscall.EEXIST: "FileExistsError",
		syscall.ENOTDIR: "NotADirectoryError", syscall.EISDIR: "IsADirectoryError",
	}[n]
	if name == "" {
		name = "OSError"
	}
	return fmt.Sprintf("%s(%d, %s)", name, n, repr(errnoText(n)))
}
