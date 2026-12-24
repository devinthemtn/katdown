package main

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// finishUpdate tidies up after a self-update; it is run on every start.
func finishUpdate() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	// Windows can't delete a program that has only just stopped, so the
	// updater leaves the old one behind under this name.
	old, _ := filepath.Glob(exe + ".old.*")
	for _, p := range old {
		os.Remove(p) // fails while another window still runs it
	}
	recordVersion(exe)
}

// recordVersion corrects the version Windows lists under Installed apps, which
// the installer wrote. It does nothing for a copy that didn't come from the
// installer.
func recordVersion(exe string) {
	if releaseVersion(version) != version {
		return
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall\katdown`,
		registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	uninstaller, _, err := k.GetStringValue("UninstallString")
	if err != nil {
		return
	}
	if !strings.EqualFold(filepath.Dir(strings.Trim(uninstaller, `"`)), filepath.Dir(exe)) {
		return
	}
	if v, _, err := k.GetStringValue("DisplayVersion"); err == nil && v != version {
		k.SetStringValue("DisplayVersion", version)
	}
}
