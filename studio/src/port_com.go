//go:build !darwin

package main

import (
	"strconv"
	"strings"
)

func validPort(s string) bool {
	if !strings.HasPrefix(s, "COM") || len(s) > 7 {
		return false
	}
	n, e := strconv.Atoi(s[3:])
	return e == nil && n > 0 && n <= 4096 && s == "COM"+strconv.Itoa(n)
}
