package client

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

// Owner Administrators, no inherited rules, full access for SYSTEM and
// Administrators only.
const (
	dirSDDL  = "O:BAD:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
	fileSDDL = "O:BAD:PAI(A;;FA;;;SY)(A;;FA;;;BA)"
)

// ConfigPath is %ProgramData%\MejaBantu\agent.json.
func ConfigPath() (string, error) {
	// Asked from Windows, as the environment variable can be overridden.
	base, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "MejaBantu", "agent.json"), nil
}

// restrict needs an elevated process.
func restrict(path string, dir bool) error {
	sddl := fileSDDL
	if dir {
		sddl = dirSDDL
	}
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		owner, nil, dacl, nil)
}
