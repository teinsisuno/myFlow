//go:build windows

package opencode

import (
	"os/exec"
	"unsafe"

	"golang.org/x/sys/windows"
)

// processTree membungkus proses anak beserta Job Object Windows agar seluruh
// child process ikut berhenti saat task dibatalkan/di-shutdown.
type processTree struct {
	cmd      *exec.Cmd
	job      windows.Handle
	proc     windows.Handle
	killOnce bool
}

const (
	processSetQuotaFlag = 0x0100
	processTerminateFlg = 0x0001
	processQueryLimited = 0x1000
)

// startProcessTree menjalankan cmd di dalam Job Object dengan KILL_ON_JOB_CLOSE.
func startProcessTree(cmd *exec.Cmd) (*processTree, error) {
	var job windows.Handle
	if h, err := windows.CreateJobObject(nil, nil); err == nil {
		info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
		info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
		if _, err := windows.SetInformationJobObject(
			h, windows.JobObjectExtendedLimitInformation,
			uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)),
		); err == nil {
			job = h
		} else {
			_ = windows.CloseHandle(h)
		}
	}
	if err := cmd.Start(); err != nil {
		if job != 0 {
			_ = windows.CloseHandle(job)
		}
		return nil, err
	}
	pt := &processTree{cmd: cmd, job: job}
	if job != 0 && cmd.Process != nil {
		if h, err := windows.OpenProcess(processSetQuotaFlag|processTerminateFlg|processQueryLimited, false, uint32(cmd.Process.Pid)); err == nil {
			if err := windows.AssignProcessToJobObject(job, h); err == nil {
				pt.proc = h
			} else {
				_ = windows.CloseHandle(h)
			}
		}
	}
	return pt, nil
}

// kill menghentikan seluruh process tree.
func (p *processTree) kill() {
	if p == nil {
		return
	}
	if p.job != 0 {
		_ = windows.TerminateJobObject(p.job, 1)
	}
	if p.cmd != nil && p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
	}
}

// close melepas handle Job Object setelah proses selesai.
func (p *processTree) close() {
	if p == nil {
		return
	}
	if p.proc != 0 {
		_ = windows.CloseHandle(p.proc)
		p.proc = 0
	}
	if p.job != 0 {
		_ = windows.CloseHandle(p.job)
		p.job = 0
	}
}
