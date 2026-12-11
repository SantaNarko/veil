//go:build !windows

package main

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"runtime"
)

func openBrowser(url string) {
	if runtime.GOOS == "darwin" {
		exec.Command("open", url).Start()
		return
	}
	exec.Command("xdg-open", url).Start()
}

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}

func autostartEnabled() bool        { return false }
func setAutostart(on bool) error    { return fmt.Errorf("automatic start is only available on Windows") }
func platformName() string          { return runtime.GOOS }
func subFS(f fs.FS, dir string) (fs.FS, error) { return fs.Sub(f, dir) }
