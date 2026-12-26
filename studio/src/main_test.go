package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func vector(t *testing.T, k string) []byte {
	b, e := os.ReadFile("testdata/" + k + ".bin")
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func TestDecode(t *testing.T) {
	if crc([]byte("123456789")) != 0x29b1 {
		t.Fatal("CRC")
	}
	stream := vector(t, "stream")
	for step := 1; step <= len(stream); step++ {
		var d decoder
		var types []byte
		for i := 0; i < len(stream); i += step {
			d.feed(stream[i:min(i+step, len(stream))], func(k byte, p []byte) { types = append(types, k) })
		}
		if !bytes.Equal(types, []byte{1, 2, 4, 5, 6, 7}) || d.Bad != 1 {
			t.Fatal(step, types, d.Bad)
		}
	}
	var d decoder
	bad := vector(t, "frame")
	bad[10] ^= 8
	d.feed(append(append([]byte{0, 165, 90, 3, 255, 255}, bad...), vector(t, "frame")...), func(k byte, p []byte) {
		m, ok := decodeMeta(p, true)
		if !ok || m.Rate != 600000 || m.Zero != 46 || m.Idx != 3 || m.Level != 75 || m.Pwm != 1630 || m.uv() != 20000 {
			t.Fatal(m)
		}
	})
	if d.Bad != 1 || len(d.buf) > 1 {
		t.Fatal(d)
	}
}

type fake struct{ bytes.Buffer }

func (f *fake) Close() error { return nil }
func TestFrame(t *testing.T) {
	f := new(fake)
	e := Engine{dev: f}
	e.Running = true
	e.Mode = "single"
	e.dec.feed(vector(t, "info"), e.packet)
	e.dec.feed(vector(t, "frame"), e.packet)
	if f.String() != "FRAMES\nSTOP\n" || e.Running || e.Samples != 8 || e.Blocks[0].First != -3 {
		t.Fatal(e.State, f.String())
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	e.record()
	if !e.Recording {
		t.Fatal(e.RecError)
	}
	e.add(e.Blocks[0])
	e.endrec()
	b, err := os.ReadFile(filepath.Clean(e.File))
	if err != nil || !strings.Contains(string(b), "0.000000000,1.500000,121,1") {
		t.Fatal(err, string(b))
	}
}
func TestLog(t *testing.T) {
	e := Engine{dev: new(fake)}
	e.Running = true
	e.Mode = "log"
	e.Rate = 100000
	for _, v := range []string{"info", "logmeta", "log", "drop"} {
		e.dec.feed(vector(t, v), e.packet)
	}
	if e.Samples != 16 || e.next != 2048 || e.Gaps != 2032 || e.m.Rate == 0 {
		t.Fatal(e.State, e.next)
	}
	e.next = 1<<32 - 4
	e.packet(4, []byte{5, 0, 0, 0, 1})
	if e.next != 1<<32+6 || e.Gaps != 2041 {
		t.Fatal("wrap")
	}
	for _, rate := range rates {
		if command("log", rate) == "" {
			t.Fatal(rate)
		}
	}
	if command("log", 999) != "" || validPort(badPort) || !validPort(goodPort) {
		t.Fatal("arguments")
	}
}
func TestFastLog(t *testing.T) {
	r := recorder{w: nil}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	if err := r.start(); err != nil {
		t.Fatal(err)
	}
	b := Block{M: Meta{Vdiv: 50, Zero: 128, Rate: 500000}, Data: make([]byte, 1000)}
	tt := time.Now()
	for i := 0; i < 500; i++ {
		if err := r.add(b, 0); err != nil {
			t.Fatal(err)
		}
		b.First += 1000
	}
	name := r.f.Name()
	if err := r.close(); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Open(name)
	defer f.Close()
	n, _ := io.Copy(io.Discard, f)
	t.Log("500k rows in", time.Since(tt), n, "bytes")
}

func TestSaveFile(t *testing.T) {
	dir := t.TempDir()
	name := "DSO510_20261226_150405.123_fragment.csv"
	if err := saveFile(dir, name, strings.NewReader("ok")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, name)); string(b) != "ok" {
		t.Fatal("content", string(b))
	}
	if saveFile(dir, name, strings.NewReader("new")) == nil {
		t.Fatal("overwrote a file")
	}
	for _, bad := range []string{"", "a.csv", "../DSO510_1.csv", "DSO510_/../x.csv", "DSO510_1.sh", "DSO510_1.csv\n"} {
		if saveFile(dir, bad, strings.NewReader("x")) == nil {
			t.Fatal("accepted", bad)
		}
	}
	broken := "DSO510_broken.png"
	if saveFile(dir, broken, iotest.ErrReader(io.ErrUnexpectedEOF)) == nil {
		t.Fatal("no error")
	}
	if _, err := os.Stat(filepath.Join(dir, broken)); err == nil {
		t.Fatal("left a partial file")
	}
}
