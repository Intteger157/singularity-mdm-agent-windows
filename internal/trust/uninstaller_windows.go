package trust

import (
	"fmt"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// LockUninstaller keeps the protected file and its path in place until
// the caller starts the process. The caller must release the handles on failure.
func LockUninstaller(path string) (func(), error) {
	volume := filepath.VolumeName(path)
	if len(volume) != 2 || !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.ContainsAny(path[len(volume):], "/:") {
		return nil, fmt.Errorf("uninstaller must use a canonical local drive path")
	}
	root := volume + `\`
	parts := strings.Split(strings.TrimPrefix(path, root), `\`)
	for _, part := range parts {
		if !filepath.IsLocal(part) || strings.TrimRight(part, " .") != part {
			return nil, fmt.Errorf("invalid uninstaller path component")
		}
	}

	handles := make([]windows.Handle, 0, len(parts))
	release := func() {
		for _, handle := range handles {
			windows.CloseHandle(handle)
		}
		handles = nil
	}
	verified := false
	defer func() {
		if !verified {
			release()
		}
	}()

	dir := root
	for index := range parts {
		handle, err := openUninstallerPath(dir, true)
		if err != nil {
			return nil, fmt.Errorf("lock uninstaller directory %q: %w", dir, err)
		}
		handles = append(handles, handle)
		if err := verifyUninstallerACL(handle, index == len(parts)-1); err != nil {
			return nil, fmt.Errorf("uninstaller directory %q: %w", dir, err)
		}
		dir = filepath.Join(dir, parts[index])
	}
	handle, err := openUninstallerPath(path, false)
	if err != nil {
		return nil, fmt.Errorf("lock uninstaller: %w", err)
	}
	handles = append(handles, handle)
	if err := verifyUninstallerACL(handle, true); err != nil {
		return nil, fmt.Errorf("uninstaller file: %w", err)
	}

	verified = true
	return release, nil
}

func openUninstallerPath(path string, directory bool) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return windows.InvalidHandle, err
	}
	access := uint32(windows.GENERIC_READ)
	share := uint32(windows.FILE_SHARE_READ)
	flags := uint32(windows.FILE_FLAG_OPEN_REPARSE_POINT)
	if directory {
		access = windows.READ_CONTROL | windows.FILE_READ_ATTRIBUTES
		share |= windows.FILE_SHARE_WRITE
		flags |= windows.FILE_FLAG_BACKUP_SEMANTICS
	}
	handle, err := windows.CreateFile(name, access, share, nil, windows.OPEN_EXISTING, flags, 0)
	if err != nil {
		return windows.InvalidHandle, err
	}
	var info windows.ByHandleFileInformation
	err = windows.GetFileInformationByHandle(handle, &info)
	if err == nil && (info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 ||
		(info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0) != directory) {
		err = fmt.Errorf("expected a regular file or directory without reparse points")
	}
	if err != nil {
		windows.CloseHandle(handle)
		return windows.InvalidHandle, err
	}
	return handle, nil
}

// Only privileged principals may replace a component of the path or place a
// sibling DLL next to the executable. Ancestors can allow unrelated siblings.
func verifyUninstallerACL(handle windows.Handle, protectContents bool) error {
	sd, err := windows.GetSecurityInfo(handle, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return err
	}
	if !privilegedUninstallerSID(owner) {
		return fmt.Errorf("owner is not a trusted system principal")
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	if dacl == nil {
		return fmt.Errorf("a restrictive DACL is required")
	}

	const fileDeleteChild = 0x0040
	writeAccess := windows.ACCESS_MASK(windows.GENERIC_ALL | windows.GENERIC_WRITE | windows.WRITE_DAC |
		windows.WRITE_OWNER | windows.DELETE | windows.FILE_WRITE_ATTRIBUTES | windows.FILE_WRITE_EA | fileDeleteChild)
	if protectContents {
		writeAccess |= windows.FILE_WRITE_DATA | windows.FILE_APPEND_DATA
	}
	for i := uint16(0); i < dacl.AceCount; i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, uint32(i), &ace); err != nil {
			return err
		}
		if ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 || ace.Header.AceType == windows.ACCESS_DENIED_ACE_TYPE {
			continue
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			return fmt.Errorf("unsupported access control entry type %d", ace.Header.AceType)
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if ace.Mask&writeAccess != 0 && !privilegedUninstallerSID(sid) {
			return fmt.Errorf("unprivileged principal can modify this path")
		}
	}
	return nil
}

func privilegedUninstallerSID(sid *windows.SID) bool {
	if sid == nil {
		return false
	}
	switch sid.String() {
	case "S-1-5-18", "S-1-5-32-544", // SYSTEM, Builtin Administrators
		"S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464": // TrustedInstaller
		return true
	default:
		return false
	}
}
