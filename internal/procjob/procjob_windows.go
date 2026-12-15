//go:build windows

// Package procjob 把子进程绑定到 OS 级父子生命周期：
// Windows 用 Job 对象（KILL_ON_JOB_CLOSE），父进程被硬杀/崩溃时 OS 连带回收子进程，
// 从根上避免「父进程没了、子进程成为占着监听端口的孤儿」。
package procjob

import (
	"os"
	"os/exec"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Job 封装一个 Windows Job 对象。
type Job struct {
	handle windows.Handle
}

// New 创建带 KILL_ON_JOB_CLOSE 的 Job 对象。
func New() (*Job, error) {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	return &Job{handle: h}, nil
}

// Attach 是 Start 前的平台钩子（Windows 无需额外属性）。
func (j *Job) Attach(cmd *exec.Cmd) {}

// Assign 把已启动的子进程加入本 Job。失败时返回错误，调用方只记录不致命
// （正常退出仍有 stopAll/显式 Kill 兜底，但硬杀/崩溃时子进程可能成为孤儿）。
func (j *Job) Assign(p *os.Process) error {
	if j == nil || j.handle == 0 || p == nil {
		return nil
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false,
		uint32(p.Pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return windows.AssignProcessToJobObject(j.handle, h)
}

// Close 关闭 Job 句柄（同时触发子进程回收）。
func (j *Job) Close() {
	if j != nil && j.handle != 0 {
		windows.CloseHandle(j.handle)
		j.handle = 0
	}
}
