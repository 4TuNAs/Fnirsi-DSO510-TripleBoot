package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var kernel = syscall.NewLazyDLL("kernel32.dll")
var getDCB = kernel.NewProc("GetCommState")
var setDCB = kernel.NewProc("SetCommState")
var setTimeout = kernel.NewProc("SetCommTimeouts")
var queryDOS = kernel.NewProc("QueryDosDeviceW")
var clearComm = kernel.NewProc("PurgeComm")
var setup = kernel.NewProc("SetupComm")

type comm struct{ h syscall.Handle }

func (c comm) Close() error { return syscall.CloseHandle(c.h) }
func (c comm) Read(b []byte) (int, error) {
	var n uint32
	e := syscall.ReadFile(c.h, b, &n, nil)
	return int(n), e
}
func (c comm) Write(b []byte) (int, error) {
	var n uint32
	e := syscall.WriteFile(c.h, b, &n, nil)
	return int(n), e
}
func ptr(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func openDevice(name string) (io.ReadWriteCloser, error) {
	if !validPort(name) {
		return nil, fmt.Errorf("COM?")
	}
	h, e := syscall.CreateFile(ptr("\\\\.\\"+name), syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_EXISTING, 0, 0)
	if e != nil {
		return nil, e
	}
	c := comm{h}
	var d [28]byte
	le.PutUint32(d[:], 28)
	if ok, _, err := getDCB.Call(uintptr(h), uintptr(unsafe.Pointer(&d[0]))); ok == 0 {
		c.Close()
		return nil, err
	}
	le.PutUint32(d[4:], 115200)
	le.PutUint32(d[8:], 0x1011)
	d[18] = 8
	d[19] = 0
	d[20] = 0
	setup.Call(uintptr(h), 1<<20, 4096)
	if ok, _, err := setDCB.Call(uintptr(h), uintptr(unsafe.Pointer(&d[0]))); ok == 0 {
		c.Close()
		return nil, err
	}
	t := [5]uint32{2, 0, 12, 0, 500}
	if ok, _, err := setTimeout.Call(uintptr(h), uintptr(unsafe.Pointer(&t[0]))); ok == 0 {
		c.Close()
		return nil, err
	}
	clearComm.Call(uintptr(h), 12)
	return c, nil
}
func reg(path string) syscall.Handle {
	var h syscall.Handle
	syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE, ptr(path), 0, syscall.KEY_READ, &h)
	return h
}
func sub(path string) []string {
	h := reg(path)
	if h == 0 {
		return nil
	}
	defer syscall.RegCloseKey(h)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var names []string
	var b [512]uint16
	for i := uint32(0); ; i++ {
		n := uint32(len(b))
		if syscall.RegEnumKeyEx(h, i, &b[0], &n, nil, nil, nil, nil) != nil {
			break
		}
		names = append(names, syscall.UTF16ToString(b[:n]))
	}
	return names
}
func ports() (all []string, auto string) {
	buf := make([]uint16, 65536)
	n, _, _ := queryDOS.Call(0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	present := map[string]bool{}
	for i := 0; i < int(n); {
		s := syscall.UTF16ToString(buf[i:n])
		if s == "" {
			break
		}
		if validPort(s) {
			present[s] = true
		}
		i += len(syscall.StringToUTF16(s))
	}
	for i := 1; i <= 4096; i++ {
		s := fmt.Sprintf("COM%d", i)
		if present[s] {
			all = append(all, s)
		}
	}
	root := "SYSTEM\\CurrentControlSet\\Enum\\USB\\"
	for _, id := range sub(root) {
		if !strings.HasPrefix(strings.ToUpper(id), "VID_2E3C&PID_5720") {
			continue
		}
		path := root + id + "\\"
		for _, inst := range sub(path) {
			h := reg(path + inst + "\\Device Parameters")
			if h == 0 {
				continue
			}
			var b [128]uint16
			sz := uint32(256)
			err := syscall.RegQueryValueEx(h, ptr("PortName"), nil, nil, (*byte)(unsafe.Pointer(&b[0])), &sz)
			syscall.RegCloseKey(h)
			port := syscall.UTF16ToString(b[:])
			if err == nil && present[port] {
				return all, port
			}
		}
	}
	return
}
func browse(url string) bool {
	for _, key := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		dir := os.Getenv(key)
		if dir == "" {
			continue
		}
		for _, p := range []string{"Microsoft/Edge/Application/msedge.exe", "Google/Chrome/Application/chrome.exe"} {
			exe := filepath.Join(dir, p)
			if _, err := os.Stat(exe); err == nil {
				if exec.Command(exe, "--app="+url, "--window-size=1440,940").Start() == nil {
					return false
				}
			}
		}
	}
	syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW").Call(0, uintptr(unsafe.Pointer(ptr("open"))), uintptr(unsafe.Pointer(ptr(url))), 0, 0, 1)
	return false
}
func folder(dir string) {
	exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), dir).Start()
}
