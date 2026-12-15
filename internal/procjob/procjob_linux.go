//go:build linux

// Package procjob：Linux 用 Pdeathsig，父进程退出时内核给子进程发 SIGKILL。
package procjob

import (
	"os"
	"os/exec"
	"syscall"
)

// Job 在 Linux 上是空句柄；生命周期靠子进程的 Pdeathsig。
type Job struct{}

// New 返回空 Job。
func New() (*Job, error) { return &Job{}, nil }

// Attach 给子进程设置 Pdeathsig：父进程（server/agent）死亡时子进程随之被内核杀掉。
func (j *Job) Attach(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Pdeathsig = syscall.SIGKILL
}

// Assign 在 Linux 无需额外处理。
func (j *Job) Assign(p *os.Process) error { return nil }

// Close 无操作。
func (j *Job) Close() {}
