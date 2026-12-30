//go:build windows

package sandboxd

import (
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	fsctlSetReparsePoint    = 0x000900A4
	ioReparseTagMountPoint  = 0xA0000003
	reparseMountPointHeader = 8
)

// createWindowsJunction creates an unprivileged NTFS directory junction at linkPath
// pointing to targetPath. Junctions are used instead of symlinks because they do not
// require Developer Mode or administrator privileges.
func createWindowsJunction(targetPath, linkPath string) error {
	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		return err
	}
	absLink, err := filepath.Abs(linkPath)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(absLink); err == nil {
		return fmt.Errorf("junction target path already exists: %s", absLink)
	}
	if err := os.Mkdir(absLink, 0o755); err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(absLink)
		}
	}()
	link16, err := windows.UTF16PtrFromString(absLink)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(link16, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return fmt.Errorf("open junction directory: %w", err)
	}
	defer windows.CloseHandle(h)
	substitute := `\??\` + absTarget
	printName := absTarget
	sub := windows.StringToUTF16(substitute)
	sub = sub[:len(sub)-1] // strip Windows API NUL; we add explicit terminators below
	printU := windows.StringToUTF16(printName)
	printU = printU[:len(printU)-1]
	subBytes := len(sub) * 2
	printBytes := len(printU) * 2
	pathBuffer := make([]uint16, 0, len(sub)+1+len(printU)+1)
	pathBuffer = append(pathBuffer, sub...)
	pathBuffer = append(pathBuffer, 0)
	pathBuffer = append(pathBuffer, printU...)
	pathBuffer = append(pathBuffer, 0)
	reparseDataLength := 8 + len(pathBuffer)*2
	total := reparseMountPointHeader + reparseDataLength
	buf := make([]byte, total)
	*(*uint32)(unsafe.Pointer(&buf[0])) = ioReparseTagMountPoint
	*(*uint16)(unsafe.Pointer(&buf[4])) = uint16(reparseDataLength)
	*(*uint16)(unsafe.Pointer(&buf[6])) = 0
	*(*uint16)(unsafe.Pointer(&buf[8])) = 0 // SubstituteNameOffset
	*(*uint16)(unsafe.Pointer(&buf[10])) = uint16(subBytes)
	*(*uint16)(unsafe.Pointer(&buf[12])) = uint16(subBytes + 2) // PrintNameOffset
	*(*uint16)(unsafe.Pointer(&buf[14])) = uint16(printBytes)
	for i, u := range pathBuffer {
		*(*uint16)(unsafe.Pointer(&buf[16+i*2])) = u
	}
	var returned uint32
	if err := windows.DeviceIoControl(h, fsctlSetReparsePoint, &buf[0], uint32(len(buf)), nil, 0, &returned, nil); err != nil {
		return fmt.Errorf("set junction reparse point: %w", err)
	}
	cleanup = false
	return nil
}
