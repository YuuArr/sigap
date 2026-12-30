package collect

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

var watchedServices = []string{"Spooler", "wuauserv"}

const (
	runKey        = `Software\Microsoft\Windows\CurrentVersion\Run`
	runKey32      = `Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Run`
	startupFolder = `Microsoft\Windows\Start Menu\Programs\Startup`
)

var stateNames = map[svc.State]string{
	svc.Stopped:         "stopped",
	svc.StartPending:    "start_pending",
	svc.StopPending:     "stop_pending",
	svc.Running:         "running",
	svc.ContinuePending: "continue_pending",
	svc.PausePending:    "pause_pending",
	svc.Paused:          "paused",
}

// services asks for read access only, so it also works without elevation.
func services() map[string]string {
	out := map[string]string{}
	manager, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return out
	}
	defer windows.CloseServiceHandle(manager)
	for _, name := range watchedServices {
		out[name] = serviceState(manager, name)
	}
	return out
}

func serviceState(manager windows.Handle, name string) string {
	ptr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return "unknown"
	}
	handle, err := windows.OpenService(manager, ptr, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return "unknown"
	}
	service := &mgr.Service{Name: name, Handle: handle}
	defer service.Close()
	status, err := service.Query()
	if err != nil {
		return "unknown"
	}
	if state, ok := stateNames[status.State]; ok {
		return state
	}
	return "unknown"
}

// startupCount counts the Run keys and Startup folders of the machine and of
// its users. Only numbers leave this function, never program or user names.
// The keys of users who are not signed in are not loaded, so not counted.
func startupCount() int {
	count := countValues(registry.LOCAL_MACHINE, runKey) + countValues(registry.LOCAL_MACHINE, runKey32)

	// As a service this runs as SYSTEM, so HKEY_CURRENT_USER is no help.
	if users, err := registry.OpenKey(registry.USERS, "", registry.ENUMERATE_SUB_KEYS); err == nil {
		defer users.Close()
		sids, _ := users.ReadSubKeyNames(-1)
		for _, sid := range sids {
			// S-1-5-21-* are people; *_Classes are their file associations.
			if strings.HasPrefix(sid, "S-1-5-21-") && !strings.HasSuffix(sid, "_Classes") {
				count += countValues(registry.USERS, sid+`\`+runKey)
			}
		}
	}

	if dir, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0); err == nil {
		count += countFiles(filepath.Join(dir, startupFolder))
	}
	if profiles, err := windows.KnownFolderPath(windows.FOLDERID_UserProfiles, 0); err == nil {
		entries, _ := os.ReadDir(profiles)
		for _, e := range entries {
			if e.IsDir() {
				count += countFiles(filepath.Join(profiles, e.Name(), `AppData\Roaming`, startupFolder))
			}
		}
	}
	return count
}

func countValues(root registry.Key, path string) int {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return 0
	}
	defer key.Close()
	names, err := key.ReadValueNames(-1)
	if err != nil {
		return 0
	}
	return len(names)
}

func countFiles(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	count := 0
	for _, e := range entries {
		if !strings.EqualFold(e.Name(), "desktop.ini") {
			count++
		}
	}
	return count
}
