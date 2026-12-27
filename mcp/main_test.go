package main

import (
	"encoding/json"
	"io"
	"math"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

type pipe struct {
	c   *exec.Cmd
	in  io.WriteCloser
	out *os.File
}

func (p pipe) Read(b []byte) (int, error) {
	p.out.SetReadDeadline(time.Now().Add(12 * time.Millisecond))
	n, err := p.out.Read(b)
	if os.IsTimeout(err) {
		err = nil
	}
	return n, err
}
func (p pipe) Write(b []byte) (int, error) { return p.in.Write(b) }
func (p pipe) Close() error                { return nil } // the instrument keeps running between sessions

func sim(t *testing.T, env ...string) {
	c := exec.Command("sim/sim")
	c.Env = env
	in, _ := c.StdinPipe()
	r, w, _ := os.Pipe()
	c.Stdout = w
	if err := c.Start(); err != nil {
		t.Skip("build sim/sim first")
	}
	w.Close()
	t.Cleanup(func() { c.Process.Kill(); c.Wait() })
	findPorts = func() ([]string, string) { return []string{"SIM"}, "SIM" }
	openPort = func(string) (io.ReadWriteCloser, error) { return pipe{c, in, r}, nil }
}

func run(t *testing.T, name, args string) (map[string]any, string) {
	t.Helper()
	r := callTool([]byte(`{"name":"` + name + `","arguments":` + args + `}`))
	s := r["content"].([]obj)[0]["text"].(string)
	if r["isError"] == true {
		return nil, s
	}
	m := map[string]any{}
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatal(err, s)
	}
	return m, s
}
func ok(t *testing.T, name, args string) map[string]any {
	t.Helper()
	m, s := run(t, name, args)
	if m == nil {
		t.Fatalf("%s %s: %s", name, args, s)
	}
	return m
}
func near(t *testing.T, what string, got any, want, tol float64) {
	t.Helper()
	g, _ := got.(float64)
	if got == nil || math.Abs(g-want) > tol {
		t.Errorf("%s = %v, want %g", what, got, want)
	}
}

func TestScopeAndGenerator(t *testing.T) {
	sim(t)
	if g := ok(t, "scope_status", `{}`)["generator"].(obj); g["output"] != false {
		t.Fatal(g)
	}
	g := ok(t, "generator_set", `{"output":true,"waveform":"square","frequency_hz":1000,"amplitude_vpp":2,"center_v":1.5,"duty_percent":30}`)["generator"].(obj)
	near(t, "freq", g["frequency_hz"], 1000, 0)
	c := ok(t, "scope_configure", `{"volts_per_div":0.5,"time_per_div_s":0.0002,"offset_v":-1.5,"trigger_level_v":1.5,"trigger_mode":"auto"}`)["scope"].(obj)
	near(t, "offset", c["offset_v"], -1.5, .011)
	near(t, "level", c["trigger_level_v"], 1.5, .011)
	a := ok(t, "scope_capture", `{}`)["analysis"].(obj)
	near(t, "f", a["frequency_hz"], 1000, 2)
	near(t, "vpp", a["vpp"], 2, .06)
	near(t, "duty", a["duty_percent"], 30, 1)
	near(t, "clip", a["clipped_percent"], 0, 0)
	ok(t, "scope_configure", `{"volts_per_div":0.1}`)
	if a := ok(t, "scope_capture", `{}`)["analysis"].(obj); a["clipped_percent"].(float64) < 10 {
		t.Error("clipping missed")
	}
	near(t, "auto", ok(t, "scope_auto", `{}`)["scope"].(obj)["volts_per_div"], .5, 0)
	ok(t, "scope_configure", `{"running":false}`)
	ok(t, "scope_capture", `{}`)
	c = ok(t, "scope_configure", `{"probe":"x10","volts_per_div":5}`)["scope"].(obj)
	near(t, "x10", c["volts_per_div"], 5, 0)
	if g := ok(t, "generator_set", `{"output":false}`)["generator"].(obj); g["output"] != false {
		t.Error("output still on")
	}
}

func TestHum(t *testing.T) { // the user's signal: the old code reported 35 or 25 kHz here
	sim(t, "HUM=1")
	for _, td := range []string{"0.0001", "0.00005"} {
		ok(t, "scope_configure", `{"volts_per_div":0.2,"offset_v":0,"time_per_div_s":`+td+`}`)
		for range 25 {
			a := ok(t, "scope_capture", `{}`)["analysis"].(obj)
			if f, y := a["frequency_hz"].(float64); y && math.Abs(f-47610) > 300 {
				t.Errorf("wrong frequency %v (%v)", f, a["frequency_note"])
			}
			found := false
			for _, p := range a["spectrum_peaks"].([]any) {
				found = found || math.Abs(p.(obj)["hz"].(float64)-47610) < 200
			}
			if !found {
				t.Errorf("47.6 kHz missing: %v", a["spectrum_peaks"])
			}
		}
	}
	ok(t, "scope_configure", `{"time_per_div_s":0.005}`)
	near(t, "hum", ok(t, "scope_capture", `{}`)["analysis"].(obj)["frequency_hz"], 50, .5)
}

func TestSweep(t *testing.T) {
	sim(t)
	before := ok(t, "scope_status", `{}`)
	r := ok(t, "frequency_response", `{"start_hz":100,"stop_hz":50000,"points":9}`)
	for _, p := range r["points"].([]any) {
		f := p.(obj)["hz"].(float64)
		near(t, "gain", p.(obj)["gain_db"], -10*math.Log10(1+f*f/25e6), .4)
	}
	near(t, "cutoff", r["cutoff_minus_3db_hz"], 5000, 600)
	a, _ := json.Marshal(before)
	b, _ := json.Marshal(ok(t, "scope_status", `{}`))
	if string(a) != string(b) {
		t.Errorf("not restored\n%s\n%s", a, b)
	}
}

func TestUART(t *testing.T) {
	sim(t)
	ok(t, "scope_configure", `{"volts_per_div":1,"offset_v":-1.5}`)
	before, _ := json.Marshal(ok(t, "scope_status", `{}`)["generator"])
	ok(t, "uart_send", `{"baud":9600,"text":"hello"}`)
	after, _ := json.Marshal(ok(t, "scope_status", `{}`)["generator"])
	if string(before) != string(after) {
		t.Errorf("%s\n%s", before, after)
	}
	// long repeated message played by the simulator while the server listens
	for _, c := range []struct {
		baud, par int
		name      string
	}{{9600, 0, "none"}, {115200, 1, "even"}} {
		s, err := connect()
		if err != nil {
			t.Fatal(err)
		}
		msg := strings.Repeat("DSO-510 test ", 19)
		s.set("ubaud", c.baud, "upar", c.par, "gamp", 30, "goff", 15, "gwave", 10, "gen", 1)
		for i := 0; i < len(msg); i += 48 {
			s.cmd("UTX " + num0(i) + " " + hexs(msg[i:min(i+48, len(msg))]))
		}
		s.cmd("SEND " + num0(len(msg)))
		if c.baud == 115200 { // repeat, so that the listener surely meets it
			s.set("urep", 20)
			s.cmd("SEND " + num0(len(msg)))
		}
		f, _, err := s.record(500000, 300*time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		b, _, pe := decodeUART(f.wave(), 500000, float64(c.baud), 1.5, 8, c.par, false)
		// the recording starts inside a byte: the first few are lost
		if len(b) < 100 || !strings.Contains(msg+msg, string(b[8:])) || pe > 3 {
			t.Errorf("%d: %q", c.baud, b)
		}
		s.close()
	}
	if r := ok(t, "uart_receive", `{"baud":9600,"seconds":0.2}`); r["bytes"].(float64) != 0 {
		t.Error(r)
	}
}

func num0(i int) string    { b, _ := json.Marshal(i); return string(b) }
func hexs(s string) string { return bytesOut([]byte(s))["hex"].(string) }

func TestDecoderSynthetic(t *testing.T) {
	for _, baud := range []float64{9600, 115200} {
		for par := range 3 {
			want := []byte("Привет, UART 123\x00\xff")
			var v []float64
			put := func(level, n float64, at *float64) {
				for end := *at + n*500000/baud; float64(len(v)) < end; {
					v = append(v, level)
				}
				*at += n * 500000 / baud
			}
			at := 0.0
			put(3, 15, &at)
			for _, c := range want {
				put(0, 1, &at)
				ones := 0
				for k := range 8 {
					ones += int(c >> k & 1)
					put(3*float64(c>>k&1), 1, &at)
				}
				if par > 0 {
					put(3*float64((ones+par-1)%2), 1, &at)
				}
				put(3, 1, &at)
			}
			put(3, 5, &at)
			got, fe, pe := decodeUART(v, 500000, baud, 1.5, 8, par, false)
			if string(got) != string(want) || fe+pe > 0 {
				t.Errorf("%g/%d: %q framing %d parity %d", baud, par, got, fe, pe)
			}
		}
	}
}

func TestRefusals(t *testing.T) {
	sim(t)
	for _, c := range [][2]string{{"generator_set", `{}`}, {"generator_set", `{"output":true,"amplitude_vpp":9}`}, {"generator_set", `{"output":true,"waveform":"uart"}`},
		{"uart_send", `{"baud":9600}`}, {"uart_send", `{"baud":9600,"hex":"zz"}`}, {"frequency_response", `{"start_hz":1,"stop_hz":5}`}, {"scope_configure", `{"foo":1}`}, {"nope", `{}`}} {
		if m, _ := run(t, c[0], c[1]); m != nil {
			t.Errorf("%v accepted", c)
		}
	}
	if g := ok(t, "scope_status", `{}`)["generator"].(obj); g["output"] != false {
		t.Error("a refused call switched the output on")
	}
}

func TestAddServer(t *testing.T) {
	b, err := addServer([]byte("\xef\xbb\xbf"+`{"preferences":{"a":1.50,"u":"<&>"},"mcpServers":{"rea":{"command":"npx","args":["x"]}}}`), `C:\Users\Имя\x.exe`)
	if err != nil || !json.Valid(b) {
		t.Fatal(err)
	}
	for _, w := range []string{`"rea"`, `"npx"`, `1.50`, `<&>`, `"dso510"`, `C:\\Users\\Имя\\x.exe`} {
		if !strings.Contains(string(b), w) {
			t.Errorf("%s lost in %s", w, b)
		}
	}
	if _, err := addServer([]byte(`{broken`), "x"); err == nil {
		t.Error("broken file accepted")
	}
	if b, err := addServer(nil, "x"); err != nil || !json.Valid(b) {
		t.Error(err)
	}
}
