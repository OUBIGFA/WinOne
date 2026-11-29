//go:build windows

// Package desktopparent lets WinOne start a process under the desktop shell,
// as Explorer and Windows startup do. Such a process receives the shell's
// token instead of WinOne's (possibly elevated) one, and Task Manager no longer
// files it under WinOne. It never changes the shell or grants extra rights.
package desktopparent

import (
	"errors"
	"os/exec"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	// ErrDesktopUnavailable means Explorer has no desktop window yet, e.g.
	// early at sign-in or while Explorer restarts.
	ErrDesktopUnavailable = errors.New("Windows 桌面尚未就绪")
	// ErrDifferentAccount means the desktop belongs to another Windows account
	// than WinOne, so starting under it would switch the program's user.
	ErrDifferentAccount = errors.New("Windows 桌面属于其他账户")
)

var (
	user32                       = windows.NewLazySystemDLL("user32.dll")
	procGetShellWindow           = user32.NewProc("GetShellWindow")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
)

// Parent is an open desktop shell process usable as an explicit parent.
type Parent struct {
	handle   windows.Handle
	security *windows.SECURITY_DESCRIPTOR
	token    windows.Token
	// Elevated reports whether the desktop shell itself runs elevated, which
	// happens only when Windows runs Explorer with administrator rights.
	Elevated bool
}

// Handle is valid until Close.
func (p *Parent) Handle() windows.Handle { return p.handle }

// Start applies the desktop parent and creates the process in its security
// context. A nil parent preserves ordinary exec.Cmd behavior.
func (p *Parent) Start(command *exec.Cmd) error {
	if p != nil {
		if command.SysProcAttr == nil {
			command.SysProcAttr = &syscall.SysProcAttr{}
		}
		p.Apply(command.SysProcAttr)
	}
	return p.WithToken(command.Start)
}

// WithToken scopes impersonation to creation only. Windows otherwise gives
// the inherited primary token an administrator-only descriptor, preventing
// Chromium from opening its own token to create GPU/renderer sandboxes.
func (p *Parent) WithToken(start func() error) error {
	if p == nil || p.token == 0 {
		return start()
	}
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		if err := windows.SetThreadToken(nil, p.token); err != nil {
			runtime.UnlockOSThread()
			done <- err
			return
		}
		err := start()
		revertErr := windows.RevertToSelf()
		if revertErr == nil {
			runtime.UnlockOSThread()
		}
		// If reverting fails, exit while locked so Go retires this OS thread;
		// never return an impersonating thread to the scheduler.
		done <- errors.Join(err, revertErr)
	}()
	return <-done
}

// Close releases the parent handle; a process already created keeps running.
func (p *Parent) Close() {
	if p != nil && p.token != 0 {
		p.token.Close()
		p.token = 0
	}
	if p != nil && p.handle != 0 {
		windows.CloseHandle(p.handle)
		p.handle = 0
	}
	if p != nil {
		// syscall.SecurityAttributes stores an address, so explicitly retain
		// its descriptor through the caller's process creation and cleanup.
		runtime.KeepAlive(p.security)
	}
}

// Open returns the current desktop shell process after verifying that it runs
// for the same Windows account as this process.
func Open() (*Parent, error) {
	shell, _, _ := procGetShellWindow.Call()
	if shell == 0 {
		return nil, ErrDesktopUnavailable
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(shell, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return nil, ErrDesktopUnavailable
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_CREATE_PROCESS|windows.PROCESS_DUP_HANDLE|windows.READ_CONTROL, false, pid)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*Parent, error) { windows.CloseHandle(process); return nil, err }
	var token windows.Token
	if err = windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token); err != nil {
		return fail(err)
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return fail(err)
	}
	owner, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return fail(err)
	}
	if !user.User.Sid.Equals(owner.User.Sid) {
		return fail(ErrDifferentAccount)
	}
	// ParentProcess supplies the execution token, but default process/thread
	// security still comes from the creator. Copy only the verified shell's
	// access and integrity rules so an elevated creator cannot leave a normal
	// child unable to open itself for Chromium/Crashpad IPC. Explorer is read-only.
	security, err := windows.GetSecurityInfo(process, windows.SE_KERNEL_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.GROUP_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION|windows.LABEL_SECURITY_INFORMATION)
	if err != nil {
		return fail(err)
	}
	// The desktop may have been recreated while it was being opened; a stale
	// process must not become the parent of a newly started program.
	if current, _, _ := procGetShellWindow.Call(); current != shell {
		return fail(ErrDesktopUnavailable)
	}
	parent := &Parent{handle: process, security: security, Elevated: token.IsElevated()}
	if windows.GetCurrentProcessToken().IsElevated() && !parent.Elevated {
		var source windows.Token
		if err = windows.OpenProcessToken(process, windows.TOKEN_QUERY|windows.TOKEN_DUPLICATE|windows.READ_CONTROL, &source); err != nil {
			return fail(err)
		}
		defer source.Close()
		// The token is a separate securable object from the process and thread.
		// Preserve its own descriptor; do not change Explorer's shared token.
		tokenSecurity, err := windows.GetSecurityInfo(windows.Handle(source), windows.SE_KERNEL_OBJECT,
			windows.OWNER_SECURITY_INFORMATION|windows.GROUP_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION|windows.LABEL_SECURITY_INFORMATION)
		if err != nil {
			return fail(err)
		}
		attributes := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: tokenSecurity}
		if err = windows.DuplicateTokenEx(source, windows.TOKEN_QUERY|windows.TOKEN_IMPERSONATE, attributes, windows.SecurityImpersonation, windows.TokenImpersonation, &parent.token); err != nil {
			return fail(err)
		}
	}
	return parent, nil
}

// Apply sets the desktop parent and matching object permissions. Go duplicates
// standard handles into the parent; wrap creation in WithToken and keep Parent
// open until it returns. Prefer Start for exec.Cmd callers.
func (p *Parent) Apply(attr *syscall.SysProcAttr) {
	attr.ParentProcess = syscall.Handle(p.handle)
	security := p.SecurityAttributes()
	if attr.ProcessAttributes == nil {
		attr.ProcessAttributes = &syscall.SecurityAttributes{Length: security.Length, SecurityDescriptor: uintptr(unsafe.Pointer(security.SecurityDescriptor))}
	}
	if attr.ThreadAttributes == nil {
		attr.ThreadAttributes = &syscall.SecurityAttributes{Length: security.Length, SecurityDescriptor: uintptr(unsafe.Pointer(security.SecurityDescriptor))}
	}
}

// SecurityAttributes is for the native console CreateProcess path. Keep Parent
// open until creation completes. This does not make process handles inheritable.
func (p *Parent) SecurityAttributes() *windows.SecurityAttributes {
	return &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: p.security}
}

// StartupInfo returns an extended startup block naming this parent for a
// direct CreateProcess call with SecurityAttributes(). The caller adds
// EXTENDED_STARTUPINFO_PRESENT and calls release after creation returns.
func (p *Parent) StartupInfo(base windows.StartupInfo) (info *windows.StartupInfoEx, release func(), err error) {
	list, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return nil, nil, err
	}
	// The container keeps this value alive until Delete.
	handle := new(windows.Handle)
	*handle = p.handle
	if err = list.Update(windows.PROC_THREAD_ATTRIBUTE_PARENT_PROCESS, unsafe.Pointer(handle), unsafe.Sizeof(*handle)); err != nil {
		list.Delete()
		return nil, nil, err
	}
	info = &windows.StartupInfoEx{StartupInfo: base, ProcThreadAttributeList: list.List()}
	info.Cb = uint32(unsafe.Sizeof(*info))
	return info, list.Delete, nil
}
