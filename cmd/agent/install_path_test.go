package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallTarget(t *testing.T) {
	for _, tc := range []struct {
		name, exe, programFiles, want string
		copy                          bool
	}{
		{"from downloads", `C:\Users\budi\Downloads\meja-bantu-agent.exe`, `C:\Program Files`,
			`C:\Program Files\MejaBantu\meja-bantu-agent.exe`, true},
		{"trailing separator", `D:\agen.exe`, `C:\Program Files\`,
			`C:\Program Files\MejaBantu\meja-bantu-agent.exe`, true},
		{"already installed", `c:\program files\mejabantu\MEJA-BANTU-AGENT.EXE`, `C:\Program Files`,
			`C:\Program Files\MejaBantu\meja-bantu-agent.exe`, false},
		{"forward slashes", `C:/Program Files/MejaBantu/meja-bantu-agent.exe`, `C:\Program Files`,
			`C:\Program Files\MejaBantu\meja-bantu-agent.exe`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, copyNeeded, err := installTarget(tc.exe, tc.programFiles)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want || copyNeeded != tc.copy {
				t.Fatalf("got %q, copy %v; want %q, copy %v", got, copyNeeded, tc.want, tc.copy)
			}
		})
	}
}

func TestInstallTargetNeedsProgramFiles(t *testing.T) {
	if _, _, err := installTarget(`C:\a.exe`, ""); err == nil {
		t.Fatal("want error without ProgramFiles")
	}
}

func TestCopyProgram(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.exe")
	if err := os.WriteFile(src, []byte("program"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "MejaBantu", "meja-bantu-agent.exe")

	if err := copyProgram(src, dst); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != "program" {
		t.Fatalf("copy = %q, %v", got, err)
	}
	// A second install replaces the old copy.
	if err := os.WriteFile(src, []byte("baru"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := copyProgram(src, dst); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dst); string(got) != "baru" {
		t.Fatalf("second copy = %q", got)
	}
}
