//go:build !windows

package main

import (
	"errors"
	"io"
)

func ports() ([]string, string) { return nil, "" }
func openDevice(string) (io.ReadWriteCloser, error) {
	return nil, errors.New("only Windows is supported")
}
