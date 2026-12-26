package main

import (
	"math"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var ctlLine = regexp.MustCompile(`^(SET [a-z0-9]{1,6} -?[0-9]{1,6}|ARB [0-9]{1,3} [0-9a-f]{3,96}|UTX [0-9]{1,3} [0-9a-f]{2,96}|SEND [0-9]{1,3}|AUTO|ZERO|SAVE)$`)

func ctlLines(s string) []string {
	l := strings.Split(s, ";")
	for _, v := range l {
		if !ctlLine.MatchString(v) {
			return nil
		}
	}
	return l
}

func parseCtl(p []byte) map[string]int {
	m := map[string]int{}
	for _, ln := range strings.Split(string(p), "\n") {
		k, v, _ := strings.Cut(ln, "=")
		if n, err := strconv.Atoi(v); err == nil {
			m[k] = n
		}
	}
	for _, k := range []string{"tdiv", "vdiv", "off", "lvl", "pos"} {
		if _, ok := m[k]; !ok {
			return nil
		}
	}
	if m["tdiv"] < 0 || m["tdiv"] >= len(tdivs) || m["vdiv"] < 0 || m["vdiv"] >= len(vdivs) {
		return nil
	}
	return m
}

var vdivs = []int{10, 20, 50, 100, 200, 500, 1000, 2000, 5000, 10000}
var tdivs = []int{50, 100, 200, 500, 1000, 2000, 5000, 10000, 20000, 50000, 100000, 200000, 500000, 1000000, 2000000, 5000000, 10000000, 20000000, 50000000}

// Пределы как в прошивке: remote.c.
var limits = map[string][2]int{"tdiv": {0, 18}, "vdiv": {0, 9}, "off": {-100, 100}, "lvl": {0, 255}, "pos": {0, 299}, "mode": {0, 2}, "edge": {0, 1},
	"dc": {0, 1}, "x10": {0, 1}, "run": {0, 1}, "page": {0, 0}, "gen": {0, 1}, "gwave": {0, 10}, "gfreq": {1, 50000}, "gamp": {1, 30}, "goff": {0, 31},
	"gdc": {0, 31}, "gduty": {1, 99}, "m1": {0, 11}, "m2": {0, 11}, "m3": {0, 11}, "aoff": {0, 3},
	"garb": {1, 999999}, "ubaud": {300, 921600}, "upar": {0, 2}, "ustop": {1, 2}, "ubits": {7, 8}, "uinv": {0, 1}, "urep": {0, 60000}}

func demoScope() map[string]int {
	return map[string]int{"tdiv": 11, "vdiv": 5, "off": -75, "lvl": 128, "pos": 150, "dc": 1, "run": 1, "gen": 1, "gfreq": 1000, "gamp": 20, "goff": 15,
		"gduty": 50, "m2": 2, "m3": 8, "aoff": 2, "batt": 80, "mode": 0, "edge": 0, "x10": 0, "page": 0, "gwave": 0, "gdc": 15, "m1": 0, "busy": 0, "uncal": 0,
		"garb": 0, "ubaud": 115200, "upar": 0, "ustop": 1, "ubits": 8, "uinv": 0, "urep": 0, "utx": 0}
}

// Генератор демо-прибора. Его выход подключён к входу через RC-фильтр 5 кГц (UART — напрямую).
type demoGen struct {
	arb  [400]float64
	tx   [256]byte
	bits []bool
	from float64
	end  time.Time
	y    float64
}

const demoRC = 1 / (2 * math.Pi * 5000)

func (e *Engine) demoClock() float64 {
	if e.Mode == "log" {
		return float64(e.next) / float64(e.Rate)
	}
	return 0
}

func (e *Engine) demoSend(n int) {
	c, g := e.Ctl, &e.gen
	g.bits = nil
	for _, v := range g.tx[:n] {
		odd := false
		g.bits = append(g.bits, false)
		for i := 0; i < c["ubits"]; i++ {
			b := v>>i&1 == 1
			odd = odd != b
			g.bits = append(g.bits, b)
		}
		if c["upar"] > 0 {
			g.bits = append(g.bits, odd == (c["upar"] == 1))
		}
		for i := 0; i < c["ustop"]; i++ {
			g.bits = append(g.bits, true)
		}
	}
	g.from = e.demoClock()
	g.end = time.Now().Add(time.Duration(float64(len(g.bits)) / float64(c["ubaud"]) * 1e9))
}

func (e *Engine) demoVolts(t float64) float64 {
	c, g := e.Ctl, &e.gen
	if c["gen"] == 0 {
		return 0
	}
	x := math.Mod(t*float64(c["gfreq"]), 1)
	var s float64
	switch c["gwave"] {
	case 1:
		if x*100 < float64(c["gduty"]) {
			s = 1
		}
	case 2:
		s = 1 - math.Abs(2*x-1)
	case 3:
		s = x
	case 4:
		return float64(c["gdc"]) / 10
	case 5:
		s = max(0, math.Sin(2*math.Pi*x))
	case 6:
		s = math.Sin(math.Pi * x)
	case 7:
		s = (1 - math.Exp(-5*x)) / (1 - math.Exp(-5))
	case 8:
		s = (math.Exp(-5*x) - math.Exp(-5)) / (1 - math.Exp(-5))
	case 9:
		s = g.arb[int(x*400)]
	case 10:
		s = 1
		k, period := (t-g.from)*float64(c["ubaud"]), float64(len(g.bits))+float64(c["urep"]*c["ubaud"])/1000
		if c["urep"] > 0 && c["utx"] == 1 && k > 0 {
			k = math.Mod(k, period)
		}
		if k >= 0 && k < float64(len(g.bits)) && !g.bits[int(k)] {
			s = 0
		}
		if c["uinv"] == 1 {
			s = 1 - s
		}
	default:
		s = .5 + .5*math.Sin(2*math.Pi*x)
	}
	return float64(c["goff"])/10 + (s-.5)*float64(c["gamp"])/10
}

func (e *Engine) demoCtl(line string) {
	c := map[string]int{}
	for k, v := range e.Ctl {
		c[k] = v
	}
	defer func() { e.Ctl = c; e.Last = line[:min(len(line), 32)] }()
	level := func(v int) { c["lvl"] = min(max(v, 0), 255) }
	f := strings.Fields(line)
	n := 0
	if len(f) > 1 {
		n, _ = strconv.Atoi(f[len(f)-1])
	}
	switch f[0] {
	case "AUTO":
		c["pos"], c["mode"], c["run"], c["vdiv"], c["tdiv"] = 150, 0, 1, 0, 0
		amp, mid := c["gamp"]*100, c["goff"]*100*c["dc"]
		for c["vdiv"] < 9 && (vdivs[c["vdiv"]]*6 < amp || vdivs[c["vdiv"]]*4 < mid) {
			c["vdiv"]++
		}
		for c["tdiv"] < 18 && tdivs[c["tdiv"]]*c["gfreq"] < 200000000 {
			c["tdiv"]++
		}
		c["off"] = -mid * 25 / vdivs[c["vdiv"]]
		level(128)
	case "ARB", "UTX":
		at, _ := strconv.Atoi(f[1])
		w := 2
		if f[0] == "ARB" {
			w = 3
		}
		for i := 0; i+w <= len(f[2]); i, at = i+w, at+1 {
			v, _ := strconv.ParseUint(f[2][i:i+w], 16, 16)
			if w == 3 && at < 400 {
				e.gen.arb[at] = float64(v) / 4095
			} else if w == 2 && at < 256 {
				e.gen.tx[at] = byte(v)
			}
		}
	case "DONE":
		c["utx"] = 0
	case "SEND":
		c["utx"] = 0
		if n > 0 {
			c["gen"], c["gwave"], c["utx"] = 1, 10, 1
			e.Ctl = c
			e.demoSend(min(n, 256))
		} else {
			e.gen.bits = nil
		}
	case "SET":
		r, ok := limits[f[1]]
		if !ok {
			return
		}
		n = min(max(n, r[0]), r[1])
		zero := 128 + c["off"]
		if f[1] == "vdiv" {
			level(zero + int(math.Round(float64((c["lvl"]-zero)*vdivs[c["vdiv"]])/float64(vdivs[n]))))
		}
		if f[1] == "off" {
			level(c["lvl"] + n - c["off"])
		}
		if f[1] == "garb" {
			c["gwave"] = 9
		}
		c[f[1]] = n
		if f[1] == "gamp" || f[1] == "goff" {
			c["goff"] = min(max(c["goff"], (c["gamp"]+1)/2), (3100-c["gamp"]*50)/100)
		}
	}
}

// Коды АЦП для n отсчётов с момента t.
func (e *Engine) demoRead(t float64, rate, n int, fresh bool) []byte {
	c, dt := e.Ctl, 1/float64(rate)
	k := 1 - math.Exp(-dt/demoRC)
	if c["gwave"] == 10 {
		k = 1
	}
	warm := 0
	if fresh {
		e.gen.y = e.demoVolts(t)
	}
	if fresh && k < 1 {
		warm = min(int(6*demoRC/dt), 20000)
	}
	probe, dc := 1.0, 0.0
	if c["x10"] == 1 {
		probe = 10
	}
	if c["dc"] == 0 {
		dc = float64(c["goff"]) / 10
	}
	b := make([]byte, n)
	for i := -warm; i < n; i++ {
		e.gen.y += (e.demoVolts(t+float64(i+warm)*dt) - e.gen.y) * k
		if i >= 0 {
			v := e.gen.y - dc + .004*rand.NormFloat64()
			b[i] = byte(math.Round(min(max(128+float64(c["off"])+v/probe*25000/float64(vdivs[c["vdiv"]]), 0), 255)))
		}
	}
	return b
}

func (e *Engine) demo() {
	if time.Now().Before(e.demoNext) {
		return
	}
	e.demoNext = e.demoNext.Add(25 * time.Millisecond)
	if time.Since(e.demoNext) > time.Second {
		e.demoNext = time.Now()
	}
	if e.Ctl["utx"] == 1 && e.Ctl["urep"] == 0 && time.Now().After(e.gen.end) {
		done := e.Last
		e.demoCtl("DONE")
		e.Last = done
	}
	c := e.Ctl
	m := Meta{Rate: e.Rate, Vdiv: vdivs[c["vdiv"]], DC: c["dc"], X10: c["x10"], Zero: 128 + c["off"], Mode: c["mode"], Edge: c["edge"], Level: c["lvl"]}
	if e.Mode == "log" {
		b := e.demoRead(float64(e.next)/float64(e.Rate), e.Rate, e.Rate/40, e.next == 0)
		e.add(Block{m, e.next, b, false})
		e.next += int64(len(b))
		return
	}
	if c["run"] == 0 {
		return
	}
	ns := tdivs[c["tdiv"]]
	m.Rate = 48000000
	if ns >= 10000 {
		m.Rate = 240000000 / (ns / 500)
	} else if ns >= 5000 {
		m.Rate = 24000000
	}
	screen := int(int64(m.Rate) * int64(ns) * 10 / 1000000000)
	b := e.demoRead(rand.Float64(), m.Rate, min(4*screen, 4800), true)
	pre := c["pos"] * screen / 300
	m.Idx = pre
	armed := false
	for i := pre; i < len(b)-(screen-pre); i++ {
		d := int(b[i]) - c["lvl"]
		if c["edge"] == 1 {
			d = -d
		}
		if d < -3 {
			armed = true
		} else if armed && d >= 0 {
			m.Idx, m.Trig = i, 1
			break
		}
	}
	if m.Trig == 0 && m.Mode != 0 {
		return
	}
	if m.Mode == 2 {
		e.demoCtl("SET run 0")
	}
	e.Frames++
	e.add(Block{m, -int64(m.Idx), b, true})
}
