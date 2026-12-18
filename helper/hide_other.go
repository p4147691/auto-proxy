//go:build !windows

package main

import "os/exec"

func hideWindow(cmd *exec.Cmd)                   {}
func bindLifetime(cmd *exec.Cmd) (func(), error) { return func() {}, nil }
