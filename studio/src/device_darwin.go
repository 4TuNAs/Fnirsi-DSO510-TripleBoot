package main

/*
#cgo CFLAGS: -mmacosx-version-min=12.0 -fobjc-arc
#cgo LDFLAGS: -mmacosx-version-min=12.0 -framework Cocoa -framework WebKit -framework IOKit
#include <stdlib.h>
int serialOpen(const char *path);
int serialRead(int fd, void *buf, int n, int ms);
int serialWrite(int fd, const void *buf, int n, int ms);
char *serialPorts(void);
void runWindow(const char *url);
*/
import "C"

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"unsafe"
)

// Окно Cocoa обязано работать в главном потоке.
func init() { runtime.LockOSThread() }

var portName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

func validPort(s string) bool { return portName.MatchString(s) }

type tty struct{ fd C.int }

func (t tty) Close() error { return syscall.Close(int(t.fd)) }
func (t tty) Read(b []byte) (int, error) {
	n, err := C.serialRead(t.fd, unsafe.Pointer(&b[0]), C.int(len(b)), 12)
	if n < 0 {
		return 0, errors.Join(io.ErrClosedPipe, err)
	}
	return int(n), nil
}
func (t tty) Write(b []byte) (int, error) {
	n, err := C.serialWrite(t.fd, unsafe.Pointer(&b[0]), C.int(len(b)), 500)
	if int(n) != len(b) {
		return max(0, int(n)), errors.Join(io.ErrShortWrite, err)
	}
	return int(n), nil
}

func openDevice(name string) (io.ReadWriteCloser, error) {
	if all, _ := ports(); !validPort(name) || !slices.Contains(all, name) {
		return nil, fmt.Errorf("порт не найден")
	}
	p := C.CString("/dev/cu." + name)
	defer C.free(unsafe.Pointer(p))
	fd, err := C.serialOpen(p)
	if fd < 0 {
		if err == syscall.EBUSY {
			return nil, fmt.Errorf("порт занят другой программой")
		}
		return nil, err
	}
	return tty{fd}, nil
}

// ports: USB-порты и первый из них с VID 2E3C, PID 5720.
func ports() (all []string, auto string) {
	c := C.serialPorts()
	defer C.free(unsafe.Pointer(c))
	for _, ln := range strings.Split(C.GoString(c), "\n") {
		id, path, ok := strings.Cut(ln, " ")
		name, cu := strings.CutPrefix(path, "/dev/cu.")
		if !ok || !cu || !validPort(name) {
			continue
		}
		all = append(all, name)
		if auto == "" && id == "2e3c:5720" {
			auto = name
		}
	}
	slices.Sort(all)
	return
}

// browse возвращает true, когда окно закрыто.
func browse(url string) bool {
	u := C.CString(url)
	defer C.free(unsafe.Pointer(u))
	C.runWindow(u)
	return true
}
func folder(dir string) { exec.Command("/usr/bin/open", dir).Start() }
