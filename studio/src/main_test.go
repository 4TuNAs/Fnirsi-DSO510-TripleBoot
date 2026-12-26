package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strconv"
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

func TestCtl(t *testing.T) {
	f := new(fake)
	e := Engine{dev: f}
	e.Running = true
	e.Mode = "frames"
	pack := func(k byte, s string) { e.packet(k, []byte(s)) }
	e.request(Request{Action: "ctl", Cmd: "AUTO"})
	pack(1, "fw=1.0.0\nmode=idle\nctl=1\n")
	e.request(Request{Action: "ctl", Cmd: "AUTO"})
	if f.String() != "FRAMES\nSTATE?\n" {
		t.Fatal("sent before the state is known", f.String())
	}
	pack(8, "tdiv=99\nvdiv=6\noff=0\nlvl=1\npos=1\n")
	if e.Ctl != nil {
		t.Fatal("bad state accepted")
	}
	pack(8, "tdiv=13\nvdiv=6\noff=-3\nlvl=128\npos=150\nrun=1\n")
	f.Reset()
	for _, bad := range []string{"", "STOP", "SET vdiv 1\nSTOP", "SET vdiv 1;LOG 1000", "SET vdiv x", "POWER"} {
		e.request(Request{Action: "ctl", Cmd: bad})
	}
	e.request(Request{Action: "ctl", Cmd: "SET off -20;SET vdiv 3;AUTO"})
	if f.String() != "SET off -20\nSET vdiv 3\nAUTO\n" || e.Ctl["off"] != -3 {
		t.Fatal(f.String(), e.Ctl)
	}
	pack(7, "ctl refused")
	if !e.Running || e.Error != "" {
		t.Fatal("refusal must not stop the stream")
	}
}

func TestDemoScope(t *testing.T) {
	var e Engine
	e.request(Request{Action: "start", Port: "demo", Mode: "frames"})
	shot := func(cmd string) (Meta, []byte) {
		e.request(Request{Action: "ctl", Cmd: cmd})
		e.Blocks = nil
		e.demoNext = time.Now().Add(-time.Millisecond)
		e.demo()
		if len(e.Blocks) == 0 {
			return Meta{}, nil
		}
		return e.Blocks[0].M, e.Blocks[0].Data
	}
	for k := range tdivs {
		m, b := shot("SET tdiv " + strconv.Itoa(k))
		screen := float64(m.Rate) * float64(tdivs[k]) * 1e-8
		if b == nil || float64(len(b)) < 3.9*screen || float64(m.Idx) < screen/2-1 || float64(len(b)-m.Idx) < screen/2-1 {
			t.Fatal(k, m, len(b))
		}
	}
	if m, b := shot("AUTO"); m.Trig != 1 || m.Vdiv != 500 || bytes.IndexByte(b, 255) >= 0 {
		t.Fatal(m)
	}
	if m, _ := shot("SET off 40"); m.Zero != 168 || e.Ctl["lvl"] != 243 {
		t.Fatal(m, e.Ctl)
	}
	if _, b := shot("SET mode 1;SET lvl 5"); b != nil {
		t.Fatal("normal mode must wait for the trigger")
	}
	if _, b := shot("SET lvl 243;SET mode 2"); b == nil || e.Ctl["run"] != 0 {
		t.Fatal("single")
	}
	if _, b := shot("SET edge 1"); b != nil {
		t.Fatal("stopped")
	}
}

func TestDemoGenerator(t *testing.T) {
	var e Engine
	e.request(Request{Action: "start", Port: "demo", Mode: "log", Rate: 100000})
	ctl := func(s string) {
		if ctlLines(s) == nil {
			t.Fatal("rejected", s)
		}
		e.request(Request{Action: "ctl", Cmd: s})
	}
	ctl("SET gamp 30;SET goff 15;SET ubaud 9600;SET gwave 10;UTX 0 4f4b;SEND 2")
	if e.Ctl["utx"] != 1 {
		t.Fatal("not sending")
	}
	b := e.demoRead(0, 100000, 400, true)
	bit := func(k float64) bool { return b[int((k+.5)*100000/9600)] > 128 }
	for i, want := range []byte{'O', 'K'} {
		var got byte
		for j := 0; j < 8; j++ {
			if bit(float64(i*10 + 1 + j)) {
				got |= 1 << j
			}
		}
		if got != want || bit(float64(i*10)) || !bit(float64(i*10+9)) {
			t.Fatal(i, got)
		}
	}
	ctl("ARB 0 000fff;SET garb 5")
	if e.gen.arb[1] != 1 || e.Ctl["gwave"] != 9 {
		t.Fatal(e.gen.arb[:3], e.Ctl)
	}
	for _, bad := range []string{"ARB 0 12", "ARB 0 FFF", "UTX 0 4", "SEND", "SEND 1000"} {
		if bad != "ARB 0 12" && ctlLines(bad) != nil {
			t.Fatal("accepted", bad)
		}
	}
}

func TestPresets(t *testing.T) {
	name := filepath.Join(t.TempDir(), "a", "generator.json")
	if b, err := presets(name, nil); err != nil || string(b) != "[]" {
		t.Fatal(string(b), err)
	}
	if _, err := presets(name, []byte("{}")); err == nil {
		t.Fatal("object accepted")
	}
	if _, err := presets(name, []byte(`[{"n":1}]`)); err != nil {
		t.Fatal(err)
	}
	if b, _ := presets(name, nil); string(b) != `[{"n":1}]` {
		t.Fatal(string(b))
	}
}
