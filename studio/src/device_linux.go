package main

import (
	"fmt"
	"io"
)

func ports() ([]string, string) { return nil, "" }
func openDevice(name string) (io.ReadWriteCloser, error) {
	return nil, fmt.Errorf("Windows COM required")
}
func browse(url string) bool { fmt.Println(url); return false }
func folder(dir string)      { fmt.Println(dir) }
