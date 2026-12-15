//go:build !windows && !linux

// Package procjob：其它平台为占位实现（子进程随父退出主要靠调用方显式停止）。
package procjob

import (
	"os"
	"os/exec"
)

// Job 占位类型。
type Job struct{}

// New 返回空 Job。
func New() (*Job, error) { return &Job{}, nil }

// Attach 无操作。
func (j *Job) Attach(cmd *exec.Cmd) {}

// Assign 无操作。
func (j *Job) Assign(p *os.Process) error { return nil }

// Close 无操作。
func (j *Job) Close() {}
