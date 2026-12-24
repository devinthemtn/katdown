package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Runs build/windows/katdown-win.sh with stand-ins for katdown.exe and wslpath.
func TestKatdownWinScript(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the script runs in WSL")
	}
	src, err := os.ReadFile("build/windows/katdown-win.sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	writeFiles(t, dir, map[string]string{
		"katdown.exe": "#!/bin/sh\necho \"$@\" > " + log + "\n",
		// -w keeps the path as it is; -u knows one Windows file.
		"wslpath": "#!/bin/sh\n[ \"$1\" = -w ] && echo \"$2\" && exit\n[ \"$2\" = 'C:\\a.md' ] && echo " + dir + "/doc.md\n",
		"run.sh":  strings.Replace(string(src), "@EXE@", filepath.Join(dir, "katdown.exe"), 1),
		"doc.md":  "",
		"sub/x":   "",
	})
	for _, f := range []string{"katdown.exe", "wslpath"} {
		if err := os.Chmod(filepath.Join(dir, f), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) (string, error) {
		os.Remove(log)
		cmd := exec.Command("bash", append([]string{filepath.Join(dir, "run.sh")}, args...)...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"))
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	for _, args := range [][]string{{"doc.md"}, {"-html", "doc.md"}, {`C:\a.md`}, {"-version"}, {}} {
		if out, err := run(args...); err != nil {
			t.Errorf("%q: %v: %s", args, err, out)
			continue
		}
		var got []byte
		for range 50 { // it starts katdown in the background
			if got, _ = os.ReadFile(log); len(got) > 0 {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if len(got) == 0 {
			t.Errorf("%q: katdown.exe not started", args)
		}
	}
	for arg, want := range map[string]string{"notse.md": "no such file", `C:\gone.md`: "no such file", "sub": "is a folder"} {
		out, err := run(arg)
		if err == nil || !strings.Contains(out, want) {
			t.Errorf("%s: err %v, output %q; want a failure with %q", arg, err, out, want)
		}
	}
}

// These scripts only run on Windows, so check for the two mistakes that lost
// other programs' data.
func TestWindowsInstallersLeaveOtherProgramsAlone(t *testing.T) {
	nsi, err := os.ReadFile("build/windows/nsis/project.nsi")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(nsi), "\n") {
		if f := strings.Fields(line); len(f) > 2 && f[0] == "RMDir" && f[1] == "/r" && strings.Contains(f[2], "$INSTDIR") {
			t.Errorf("the uninstaller deletes a folder the user chose, with all it holds: %s", line)
		}
	}
	ps1, err := os.ReadFile("build/windows/install.ps1")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(ps1), "\n") {
		if strings.Contains(line, "New-Item -Force") && !strings.Contains(line, "Test-Path") &&
			(strings.Contains(line, "OpenWithProgids") || strings.Contains(line, "$progids")) {
			t.Errorf("New-Item -Force empties the Open with list: %s", line)
		}
	}
}
