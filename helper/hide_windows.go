package main

import (
	"errors"
	"os/exec"
	"syscall"
	"unsafe"
)

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

func bindLifetime(cmd *exec.Cmd) (func(), error) {
	kernel := syscall.NewLazyDLL("kernel32.dll")
	h, _, _ := kernel.NewProc("CreateJobObjectW").Call(0, 0)
	if h == 0 {
		return nil, errors.New("job")
	}
	release := func() { _ = syscall.CloseHandle(syscall.Handle(h)) }
	// JOBOBJECT_EXTENDED_LIMIT_INFORMATION on the supported amd64 build.
	type limitInfo struct {
		cpuProcess, cpuJob   int64
		flags                uint32
		minWS, maxWS         uintptr
		processes            uint32
		affinity             uintptr
		priority, scheduling uint32
	}
	type info struct {
		basic                                    limitInfo
		io                                       [6]uint64
		processMem, jobMem, peakProcess, peakJob uintptr
	}
	limits := info{}
	limits.basic.flags = 0x2000 // JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	ok, _, _ := kernel.NewProc("SetInformationJobObject").Call(h, 9, uintptr(unsafe.Pointer(&limits)), unsafe.Sizeof(limits))
	if ok == 0 {
		release()
		return nil, errors.New("job policy")
	}
	proc, e := syscall.OpenProcess(0x0100|0x0001, false, uint32(cmd.Process.Pid))
	if e != nil {
		release()
		return nil, e
	}
	defer syscall.CloseHandle(proc)
	ok, _, _ = kernel.NewProc("AssignProcessToJobObject").Call(h, uintptr(proc))
	if ok == 0 {
		release()
		return nil, errors.New("assign job")
	}
	return release, nil
}
