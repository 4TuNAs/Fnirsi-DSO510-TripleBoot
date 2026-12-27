package main

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

var openPort, findPorts = openDevice, ports

var vdivs = []int{10, 20, 50, 100, 200, 500, 1000, 2000, 5000, 10000} // mV
var tdivs = []int{50, 100, 200, 500, 1000, 2000, 5000, 10000, 20000, 50000, 100000, 200000, 500000,
	1000000, 2000000, 5000000, 10000000, 20000000, 50000000} // ns

type frame struct {
	Meta
	code []byte
}

func (m Meta) volts(c byte) float64 { return float64(int64(int(c)-m.Zero)*m.uv()) / 1e6 }

// session holds the port only while one tool runs, so Studio can use it in between.
type session struct {
	dev     io.ReadWriteCloser
	dec     decoder
	port    string
	fw      string
	ctl     bool
	st      map[string]int
	states  int
	replies []string // "+text" for OK, "-text" for ERR
	frames  int
	last    *frame
	onLog   func(t byte, p []byte)
	buf     [32768]byte
}

func connect() (*session, error) {
	all, port := findPorts()
	if port == "" {
		return nil, fmt.Errorf("DSO-510 not found (serial ports: %v). Switch it on with MODE + POWER (Open Firmware) and connect a USB data cable", all)
	}
	dev, err := openPort(port)
	if err != nil {
		return nil, fmt.Errorf("cannot open %s: %w. Another program may be using it: press Stop in DSO-510 Studio", port, err)
	}
	s := &session{dev: dev, port: port}
	if err := s.write("INFO?"); err == nil {
		err = s.pump(3*time.Second, func() bool { return s.fw != "" && len(s.replies) > 0 })
		if err == nil && s.ctl {
			s.states = 0
			if err = s.write("STATE?"); err == nil {
				err = s.pump(3*time.Second, func() bool { return s.states > 0 })
			}
		}
		if err == nil {
			return s, nil
		}
	}
	dev.Close()
	return nil, errors.New("the instrument on " + port + " does not answer. It must be running Open Firmware (MODE + POWER)")
}

func (s *session) close() {
	s.write("STOP")
	s.pump(200*time.Millisecond, func() bool { return false })
	s.dev.Close()
}

func (s *session) write(l string) error {
	_, err := s.dev.Write([]byte(l + "\n"))
	return err
}

var errTimeout = errors.New("timed out waiting for the instrument")

func (s *session) pump(limit time.Duration, done func() bool) error {
	end := time.Now().Add(limit)
	for !done() {
		if time.Now().After(end) {
			return errTimeout
		}
		n, err := s.dev.Read(s.buf[:])
		if err != nil {
			return fmt.Errorf("USB connection lost: %w", err)
		}
		s.dec.feed(s.buf[:n], s.packet)
	}
	return nil
}

func (s *session) packet(t byte, p []byte) {
	switch t {
	case 1:
		for _, ln := range strings.Split(string(p), "\n") {
			switch k, v, _ := strings.Cut(ln, "="); k {
			case "fw":
				s.fw = v
			case "ctl":
				s.ctl = v == "1"
			}
		}
	case 2:
		if m, ok := decodeMeta(p, true); ok {
			s.frames++
			s.last = &frame{m, append([]byte(nil), p[23:]...)}
		}
	case 3, 4, 5:
		if s.onLog != nil {
			s.onLog(t, p)
		}
	case 6:
		s.replies = append(s.replies, "+"+string(p))
	case 7:
		s.replies = append(s.replies, "-"+string(p))
	case 8:
		m := map[string]int{}
		for _, ln := range strings.Split(string(p), "\n") {
			k, v, _ := strings.Cut(ln, "=")
			if n, err := strconv.Atoi(v); err == nil {
				m[k] = n
			}
		}
		if t, ok := m["tdiv"]; ok && t >= 0 && t < len(tdivs) && m["vdiv"] >= 0 && m["vdiv"] < len(vdivs) {
			s.st = m
			s.states++
		}
	}
}

// cmd sends one line and waits for its reply; replies to earlier lines are ignored.
func (s *session) cmd(l string) error {
	s.replies = nil
	if err := s.write(l); err != nil {
		return err
	}
	echo := "+" + l[:min(len(l), 32)]
	var bad string
	err := s.pump(2*time.Second, func() bool {
		for _, r := range s.replies {
			if r == echo {
				return true
			}
			if r[0] == '-' {
				bad = r[1:]
				return true
			}
		}
		return false
	})
	if bad != "" {
		return fmt.Errorf("the instrument refused %q: %s", l, bad)
	}
	return err
}

func (s *session) needCtl() error {
	if s.ctl {
		return nil
	}
	return errors.New("this Open Firmware can only stream the signal. Remote control needs the build with open-remote.patch")
}

// settle waits for the offset filter of the input stage (time constant about 0.35 s, as in units.c).
func (s *session) settle(old map[string]int) error {
	d := max(s.st["off"]-old["off"], old["off"]-s.st["off"])
	if d == 0 && s.st["vdiv"] != old["vdiv"] {
		d = 2 // the same offset needs a slightly different voltage in another range
	}
	wait := time.Duration(0)
	if d > 0 {
		wait = 40 * time.Millisecond
		for n := 1; n < 2*d; n *= 2 {
			wait += 243 * time.Millisecond
		}
	}
	if s.st["dc"] != old["dc"] {
		wait = max(wait, 1500*time.Millisecond) // the coupling capacitor charges
	}
	if wait == 0 {
		return nil
	}
	if err := s.pump(wait, func() bool { return false }); err != errTimeout {
		return err
	}
	return nil
}

// set applies settings in order and waits until the instrument reports them.
func (s *session) set(kv ...any) error {
	for i := 0; i < len(kv); i += 2 {
		k, v := kv[i].(string), kv[i+1].(int)
		if s.st[k] == v {
			continue
		}
		if err := s.cmd(fmt.Sprintf("SET %s %d", k, v)); err != nil {
			return err
		}
		if err := s.pump(1500*time.Millisecond, func() bool { return s.st[k] == v }); err != nil && err != errTimeout {
			return err // a clamped value never matches; the caller reports the real state
		}
	}
	return nil
}

// grab returns a capture made after the current settings took effect.
func (s *session) grab() (*frame, error) {
	if s.ctl {
		if s.st["page"] != 0 { // an open menu on the scope pauses capture
			if err := s.set("page", 0); err != nil {
				return nil, err
			}
		}
		if s.st["run"] == 0 {
			if err := s.set("run", 1); err != nil {
				return nil, err
			}
		}
	}
	if err := s.cmd("FRAMES"); err != nil {
		return nil, err
	}
	limit := 5 * time.Second
	if s.ctl {
		limit += time.Duration(tdivs[s.st["tdiv"]]) * 160
	}
	s.frames = 0 // the first frame may have been queued before the change
	err := s.pump(limit, func() bool {
		return s.frames >= 2 && (!s.ctl || s.last.Vdiv == vdivs[s.st["vdiv"]] && s.last.X10 == s.st["x10"] && s.last.DC == s.st["dc"] && s.last.Zero == 128+s.st["off"])
	})
	if err == errTimeout {
		if s.ctl && s.st["mode"] != 0 {
			return nil, errors.New("no capture: the trigger condition is not met. Use trigger_mode auto or change the level")
		}
		return nil, errors.New("no capture arrived. Close any menu on the scope and make sure it is running, not stopped")
	}
	if err != nil {
		return nil, err
	}
	f := s.last
	return f, s.cmd("STOP")
}

// record logs samples continuously. Returns the settings, codes and number of lost samples.
func (s *session) record(rate int, d time.Duration) (*frame, int, error) {
	var m Meta
	var out []byte
	var next, lost uint32
	want := int(float64(rate) * d.Seconds())
	skip := func(at uint32) {
		if n := at - next; n < 1<<31 {
			lost += n
			next = at
		}
	}
	s.onLog = func(t byte, p []byte) {
		switch {
		case t == 3:
			m, _ = decodeMeta(p, false)
		case t == 5 && len(p) == 8:
			skip(le.Uint32(p))
		case t == 4 && len(p) > 4 && m.Rate > 0:
			skip(le.Uint32(p))
			out = append(out, p[4:]...)
			next += uint32(len(p) - 4)
		}
	}
	defer func() { s.onLog = nil }()
	if err := s.cmd(fmt.Sprintf("LOG %d", rate)); err != nil {
		return nil, 0, err
	}
	err := s.pump(d+3*time.Second, func() bool { return len(out) >= want })
	if e := s.cmd("STOP"); err == nil {
		err = e
	}
	if err != nil {
		return nil, 0, err
	}
	return &frame{m, out}, int(lost), nil
}
