package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type tool struct {
	name, title, desc string
	readOnly, drives  bool
	props             obj
	required          []string
	run               func(json.RawMessage) (any, error)
}

var waves = []string{"sine", "square", "triangle", "sawtooth", "dc", "half_sine", "full_sine", "exp_rise", "exp_fall", "arbitrary", "uart"}
var modes = []string{"auto", "normal", "single"}
var edges = []string{"rising", "falling"}
var parities = []string{"none", "even", "odd"}

func num(desc string, lo, hi float64) obj {
	return obj{"type": "number", "description": desc, "minimum": lo, "maximum": hi}
}
func integer(desc string, lo, hi int) obj {
	return obj{"type": "integer", "description": desc, "minimum": lo, "maximum": hi}
}
func oneOf(desc string, v ...string) obj {
	return obj{"type": "string", "description": desc, "enum": v}
}
func flag(desc string) obj { return obj{"type": "boolean", "description": desc} }

// handler decodes strictly, opens the port for the duration of one call and closes it.
func handler[T any](f func(*session, T) (any, error)) func(json.RawMessage) (any, error) {
	return func(raw json.RawMessage) (any, error) {
		var a T
		d := json.NewDecoder(bytes.NewReader(raw))
		d.DisallowUnknownFields()
		if err := d.Decode(&a); err != nil {
			return nil, fmt.Errorf("bad arguments: %w", err)
		}
		s, err := connect()
		if err != nil {
			return nil, err
		}
		defer s.close()
		return f(s, a)
	}
}

func inRange(name string, v *float64, lo, hi float64) error {
	if v != nil && !(*v >= lo && *v <= hi) {
		return fmt.Errorf("%s must be from %g to %g", name, lo, hi)
	}
	return nil
}

func pick(name, v string, list []string) (int, error) {
	i := slices.Index(list, v)
	if i < 0 {
		return 0, fmt.Errorf("%s must be one of %s", name, strings.Join(list, ", "))
	}
	return i, nil
}

func nearest(list []int, v float64) int {
	best := 0
	for i, x := range list {
		if math.Abs(math.Log(float64(x)/v)) < math.Abs(math.Log(float64(list[best])/v)) {
			best = i
		}
	}
	return best
}

func bit(b bool) int {
	if b {
		return 1
	}
	return 0
}

// codeVolts is the size of one ADC step at the probe tip with the current settings.
func (s *session) codeVolts() float64 {
	return Meta{Vdiv: vdivs[s.st["vdiv"]], X10: s.st["x10"]}.volts(1)
}

func (s *session) settings() obj {
	o := obj{"port": s.port, "firmware": s.fw, "remote_control": s.ctl}
	if !s.ctl {
		o["note"] = "streaming only: scope_configure, scope_auto, generator_set, uart_send and frequency_response need the build with open-remote.patch"
		return o
	}
	c, lsb := s.st, s.codeVolts()
	probe := 1 + 9*c["x10"]
	at := func(l []string, i int) string {
		if i >= 0 && i < len(l) {
			return l[i]
		}
		return "unknown"
	}
	o["scope"] = obj{"volts_per_div": float64(vdivs[c["vdiv"]]*probe) / 1000, "time_per_div_s": float64(tdivs[c["tdiv"]]) / 1e9,
		"offset_v": float64(c["off"]) * lsb, "visible_range_v": []float64{float64(0-128-c["off"]) * lsb, float64(255-128-c["off"]) * lsb},
		"trigger_level_v": float64(c["lvl"]-128-c["off"]) * lsb, "trigger_mode": at(modes, c["mode"]), "trigger_edge": at(edges, c["edge"]),
		"trigger_position_percent": float64(c["pos"]) / 3, "coupling": at([]string{"AC", "DC"}, c["dc"]), "probe": fmt.Sprintf("x%d", probe), "running": c["run"] == 1}
	o["generator"] = obj{"output": c["gen"] == 1, "waveform": at(waves, c["gwave"]), "frequency_hz": c["gfreq"], "amplitude_vpp": float64(c["gamp"]) / 10,
		"center_v": float64(c["goff"]) / 10, "dc_v": float64(c["gdc"]) / 10, "duty_percent": c["gduty"]}
	if c["batt"] > 0 {
		o["battery_percent"] = c["batt"]
	}
	if c["uncal"] == 1 {
		o["warning"] = "no factory calibration found: voltages may be off"
	}
	return o
}

func saveCSV(f *frame) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "DSO510 Studio")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("time_s,voltage_v,adc\n")
	for i, c := range f.code {
		fmt.Fprintf(&b, "%.9g,%.6g,%d\n", float64(i-f.Idx)/float64(f.Rate), f.volts(c), c)
	}
	name := filepath.Join(dir, "mcp_"+time.Now().Format("20060102_150405.000")+".csv")
	return name, os.WriteFile(name, []byte(b.String()), 0644)
}

type configArgs struct {
	Volts    *float64 `json:"volts_per_div"`
	Time     *float64 `json:"time_per_div_s"`
	Offset   *float64 `json:"offset_v"`
	Level    *float64 `json:"trigger_level_v"`
	Mode     *string  `json:"trigger_mode"`
	Edge     *string  `json:"trigger_edge"`
	Coupling *string  `json:"coupling"`
	Probe    *string  `json:"probe"`
	Run      *bool    `json:"running"`
}

func configure(s *session, a configArgs) (any, error) {
	if err := s.needCtl(); err != nil {
		return nil, err
	}
	if err := errors.Join(inRange("volts_per_div", a.Volts, .01, 100), inRange("time_per_div_s", a.Time, 5e-8, .05),
		inRange("offset_v", a.Offset, -400, 400), inRange("trigger_level_v", a.Level, -900, 900)); err != nil {
		return nil, err
	}
	var kv []any
	old := s.st
	x10 := s.st["x10"]
	for _, c := range []struct {
		key, name string
		v         *string
		list      []string
	}{{"x10", "probe", a.Probe, []string{"x1", "x10"}}, {"dc", "coupling", a.Coupling, []string{"AC", "DC"}},
		{"mode", "trigger_mode", a.Mode, modes}, {"edge", "trigger_edge", a.Edge, edges}} {
		if c.v == nil {
			continue
		}
		i, err := pick(c.name, *c.v, c.list)
		if err != nil {
			return nil, err
		}
		if c.key == "x10" {
			x10 = i
		}
		kv = append(kv, c.key, i)
	}
	if a.Volts != nil {
		kv = append(kv, "vdiv", nearest(vdivs, *a.Volts*1000/float64(1+9*x10)))
	}
	if a.Time != nil {
		kv = append(kv, "tdiv", nearest(tdivs, *a.Time*1e9))
	}
	if err := s.set(kv...); err != nil {
		return nil, err
	}
	var notes []string
	code := func(name string, v float64, lo, hi int) int {
		c := int(math.Round(v / s.codeVolts()))
		if c < lo || c > hi {
			notes = append(notes, name+" was limited by the range of this volts_per_div")
		}
		return min(max(c, lo), hi)
	}
	if a.Offset != nil {
		if err := s.set("off", code("offset_v", *a.Offset, -100, 100)); err != nil {
			return nil, err
		}
	}
	if a.Level != nil {
		zero := 128 + s.st["off"]
		if err := s.set("lvl", zero+code("trigger_level_v", *a.Level, -zero, 255-zero)); err != nil {
			return nil, err
		}
	}
	if a.Run != nil {
		if err := s.set("run", bit(*a.Run)); err != nil {
			return nil, err
		}
	}
	if err := s.settle(old); err != nil {
		return nil, err
	}
	o := s.settings()
	if notes != nil {
		o["notes"] = notes
	}
	return o, nil
}

type genArgs struct {
	Output *bool    `json:"output"`
	Wave   *string  `json:"waveform"`
	Freq   *float64 `json:"frequency_hz"`
	Amp    *float64 `json:"amplitude_vpp"`
	Center *float64 `json:"center_v"`
	DC     *float64 `json:"dc_v"`
	Duty   *float64 `json:"duty_percent"`
}

func generator(s *session, a genArgs) (any, error) {
	if err := s.needCtl(); err != nil {
		return nil, err
	}
	if a.Output == nil {
		return nil, errors.New("output is required: true or false")
	}
	if err := errors.Join(inRange("frequency_hz", a.Freq, 1, 50000), inRange("amplitude_vpp", a.Amp, .1, 3), inRange("center_v", a.Center, 0, 3.1),
		inRange("dc_v", a.DC, 0, 3.1), inRange("duty_percent", a.Duty, 1, 99)); err != nil {
		return nil, err
	}
	var kv []any
	if !*a.Output {
		kv = append(kv, "gen", 0) // off first, so nothing below reaches the pin
	}
	if a.Wave != nil {
		i, err := pick("waveform", *a.Wave, waves[:9])
		if err != nil {
			return nil, err
		}
		kv = append(kv, "gwave", i)
	}
	for _, c := range []struct {
		k string
		v *float64
		m float64
	}{{"gfreq", a.Freq, 1}, {"gduty", a.Duty, 1}, {"gdc", a.DC, 10}, {"gamp", a.Amp, 10}, {"goff", a.Center, 10}} {
		if c.v != nil {
			kv = append(kv, c.k, int(math.Round(*c.v*c.m)))
		}
	}
	if *a.Output {
		kv = append(kv, "gen", 1)
	}
	if err := s.set(kv...); err != nil {
		return nil, err
	}
	o := s.settings()
	if a.Center != nil && s.st["goff"] != int(math.Round(*a.Center*10)) {
		o["note"] = "center_v was moved so that the wave fits into 0-3.1 V"
	}
	return o, nil
}

// restore puts settings back in an order in which the firmware does not clamp them.
func (s *session) restore(old map[string]int, keys ...string) error {
	var kv []any
	for _, k := range keys {
		kv = append(kv, k, old[k])
	}
	return s.set(kv...)
}

type sweepArgs struct {
	Start  float64  `json:"start_hz"`
	Stop   float64  `json:"stop_hz"`
	Points *int     `json:"points"`
	Amp    *float64 `json:"amplitude_vpp"`
}

func sweep(s *session, a sweepArgs) (res any, err error) {
	if err := s.needCtl(); err != nil {
		return nil, err
	}
	n, amp := 13, 2.0
	if a.Points != nil {
		n = *a.Points
	}
	if a.Amp != nil {
		amp = *a.Amp
	}
	if !(a.Start >= 20 && a.Stop > a.Start && a.Stop <= 50000) || n < 2 || n > 30 || !(amp >= .1 && amp <= 3) {
		return nil, errors.New("need 20 <= start_hz < stop_hz <= 50000, points 2-30, amplitude_vpp 0.1-3")
	}
	old := s.st
	defer func() {
		// the output goes off before anything else, then the user's settings return
		e := s.set("gen", 0)
		if e == nil {
			e = s.restore(old, "gwave", "gfreq", "gamp", "goff", "dc", "mode", "vdiv", "off", "lvl", "tdiv", "run", "gen")
		}
		if e != nil && err == nil {
			err = fmt.Errorf("the sweep finished but the previous settings were not restored: %w", e)
		}
	}()
	if err := s.set("gen", 0, "gwave", 0, "gfreq", int(a.Start), "gamp", int(math.Round(amp*10)), "goff", 15, "dc", 0, "mode", 0,
		"vdiv", nearest(vdivs, amp*1000/5/float64(1+9*old["x10"])), "off", 0, "gen", 1); err != nil {
		return nil, err
	}
	rows, worst := []obj{}, math.Inf(1)
	var prevF, prevDB, top float64
	var cutoff any
	for i := range n {
		f := int(math.Round(a.Start * math.Pow(a.Stop/a.Start, float64(i)/float64(n-1))))
		t := 0
		for t < len(tdivs)-1 && float64(tdivs[t])*float64(f) < 1e8 { // at least four periods in a record of 40 divisions
			t++
		}
		if err := s.set("gfreq", f, "tdiv", t); err != nil {
			return nil, err
		}
		var fr *frame
		clipped := false
		for range len(vdivs) { // fit volts/div to the signal
			var err error
			if fr, err = s.grab(); err != nil {
				return nil, err
			}
			lo, hi, v := int(slices.Min(fr.code)), int(slices.Max(fr.code)), s.st["vdiv"]
			clipped = lo == 0 || hi == 255
			if clipped && v < len(vdivs)-1 {
				v++
			} else if hi-lo < 60 && v > 0 {
				v--
			} else {
				break
			}
			if err := s.set("vdiv", v); err != nil {
				return nil, err
			}
		}
		out := 2 * tone(fr.wave(), float64(fr.Rate), float64(f))
		db := 20 * math.Log10(max(out, 1e-6)/amp)
		row := obj{"hz": f, "output_vpp": out, "gain_db": db}
		if clipped {
			row["clipped"] = true
		}
		rows = append(rows, row)
		if i == 0 {
			top = db
		} else if cutoff == nil && db <= top-3 {
			k := (top - 3 - prevDB) / (db - prevDB)
			cutoff = math.Round(prevF * math.Pow(float64(f)/prevF, k))
		}
		top, worst = max(top, db), min(worst, db)
		prevF, prevDB = float64(f), db
	}
	return obj{"generator_vpp": amp, "points": rows, "cutoff_minus_3db_hz": cutoff,
		"notes": "Magnitude only. Gain is relative to the amplitude set on the generator. The input was AC coupled, so readings at the lowest frequencies may be low. The previous settings were restored."}, nil
}

type uartFmt struct {
	Baud   int     `json:"baud"`
	Parity *string `json:"parity"`
	Bits   *int    `json:"data_bits"`
	Invert bool    `json:"inverted"`
}

func (u uartFmt) check(maxBaud int) (bits, parity int, err error) {
	bits = 8
	if u.Bits != nil {
		bits = *u.Bits
	}
	if u.Parity != nil {
		if parity, err = pick("parity", *u.Parity, parities); err != nil {
			return
		}
	}
	if u.Baud < 300 || u.Baud > maxBaud || bits < 7 || bits > 8 {
		err = fmt.Errorf("baud must be 300-%d and data_bits 7 or 8", maxBaud)
	}
	return
}

func uartProps(maxBaud int) obj {
	return obj{"baud": integer("Baud rate", 300, maxBaud), "parity": oneOf("Default none", parities...), "data_bits": integer("Default 8", 7, 8),
		"inverted": flag("true if idle is low (RS-232 style polarity)")}
}
func with(p obj, k string, v any) obj { p[k] = v; return p }

func bytesOut(b []byte) obj {
	text := strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' || r >= 32 && r < 127 {
			return r
		}
		return '.'
	}, string(latin1(b)))
	return obj{"bytes": len(b), "hex": hex.EncodeToString(b), "ascii": text}
}
func latin1(b []byte) []rune {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return r
}

type rxArgs struct {
	uartFmt
	Seconds *float64 `json:"seconds"`
	Level   *float64 `json:"threshold_v"`
}

func uartReceive(s *session, a rxArgs) (any, error) {
	bits, parity, err := a.check(115200)
	if err != nil {
		return nil, err
	}
	sec := 1.0
	if a.Seconds != nil {
		sec = *a.Seconds
	}
	if !(sec >= .05 && sec <= 10) {
		return nil, errors.New("seconds must be from 0.05 to 10")
	}
	rate := 500000
	for _, r := range []int{5000, 10000, 20000, 50000, 100000, 200000} {
		if r >= 10*a.Baud {
			rate = r
			break
		}
	}
	f, lost, err := s.record(rate, time.Duration(sec*1e9))
	if err != nil {
		return nil, err
	}
	v := f.wave()
	lo, hi := slices.Min(v), slices.Max(v)
	level := (lo + hi) / 2
	if a.Level != nil {
		level = *a.Level
	}
	o := obj{"sample_rate_hz": f.Rate, "seconds": float64(len(v)) / float64(f.Rate), "v_min": lo, "v_max": hi, "threshold_v": level, "lost_samples": lost}
	if a.Level == nil && hi-lo < .3 {
		o["bytes"], o["note"] = 0, "no activity: the line did not change by more than 0.3 V"
		return o, nil
	}
	b, fe, pe := decodeUART(v, float64(f.Rate), float64(a.Baud), level, bits, parity, a.Invert)
	o["framing_errors"], o["parity_errors"] = fe, pe
	if len(b) > 4096 {
		o["truncated_from_bytes"] = len(b)
		b = b[:4096]
	}
	for k, x := range bytesOut(b) {
		o[k] = x
	}
	if fe+pe > 0 {
		o["note"] = "if the line was already busy when recording began, the first few bytes may be wrong"
	}
	if fe*10 > len(b) {
		o["warning"] = "many framing errors: check baud, polarity and format"
	}
	return o, nil
}

type txArgs struct {
	uartFmt
	Text *string `json:"text"`
	Hex  *string `json:"hex"`
	Stop *int    `json:"stop_bits"`
}

func uartSend(s *session, a txArgs) (res any, err error) {
	if err := s.needCtl(); err != nil {
		return nil, err
	}
	bits, parity, err := a.check(921600)
	if err != nil {
		return nil, err
	}
	if (a.Text == nil) == (a.Hex == nil) {
		return nil, errors.New("give either text or hex")
	}
	var data []byte
	if a.Text != nil {
		data = []byte(*a.Text)
	} else if data, err = hex.DecodeString(strings.Join(strings.Fields(*a.Hex), "")); err != nil {
		return nil, fmt.Errorf("hex: %w", err)
	}
	if len(data) < 1 || len(data) > 256 {
		return nil, errors.New("a message is 1-256 bytes")
	}
	stop := 1
	if a.Stop != nil {
		stop = *a.Stop
	}
	if stop < 1 || stop > 2 {
		return nil, errors.New("stop_bits must be 1 or 2")
	}
	old := s.st
	defer func() {
		e := s.set("gen", 0)
		if e == nil {
			e = s.restore(old, "gwave", "gamp", "goff", "gen")
		}
		if e != nil && err == nil {
			err = fmt.Errorf("the message was sent but the generator settings were not restored: %w", e)
		}
	}()
	if err := s.set("gen", 0, "gamp", 30, "goff", 15, "ubaud", a.Baud, "upar", parity, "ustop", stop, "ubits", bits, "uinv", bit(a.Invert), "urep", 0); err != nil {
		return nil, err
	}
	for i := 0; i < len(data); i += 48 {
		if err := s.cmd(fmt.Sprintf("UTX %d %x", i, data[i:min(i+48, len(data))])); err != nil {
			return nil, err
		}
	}
	if err := s.set("gwave", 10, "gen", 1); err != nil { // idle level first: the receiver must not see a glitch as a byte
		return nil, err
	}
	time.Sleep(20 * time.Millisecond)
	if err := s.cmd(fmt.Sprintf("SEND %d", len(data))); err != nil {
		return nil, err
	}
	air := time.Duration(float64(len(data)*12+2) / float64(a.Baud) * 1e9)
	s.pump(air+100*time.Millisecond, func() bool { return false })
	if err := s.pump(2*time.Second, func() bool { return s.st["utx"] == 0 }); err != nil {
		return nil, err
	}
	return obj{"sent": bytesOut(data), "baud": a.Baud, "levels_v": []float64{0, 3}, "note": "The generator is back to its previous state."}, nil
}

type captureArgs struct {
	Save bool `json:"save_csv"`
}

func capture(s *session, a captureArgs) (any, error) {
	f, err := s.grab()
	if err != nil {
		return nil, err
	}
	probe := 1 + 9*f.X10
	o := obj{"sample_rate_hz": f.Rate, "samples": len(f.code), "duration_s": float64(len(f.code)) / float64(f.Rate), "volts_per_div": float64(f.Vdiv*probe) / 1000,
		"adc_step_v": float64(f.uv()) / 1e6, "coupling": []string{"AC", "DC"}[f.DC], "probe": fmt.Sprintf("x%d", probe), "triggered": f.Trig == 1, "analysis": analyse(f)}
	if a.Save {
		if o["csv_file"], err = saveCSV(f); err != nil {
			return nil, err
		}
	}
	return o, nil
}

func auto(s *session, _ struct{}) (any, error) {
	if err := s.needCtl(); err != nil {
		return nil, err
	}
	n, old := s.states, s.st
	if err := s.cmd("AUTO"); err != nil {
		return nil, err
	}
	// busy=1 is reported when the search starts; if the search changes nothing there may be no other sign of it
	s.pump(1500*time.Millisecond, func() bool { return s.states > n && s.st["busy"] != 0 })
	if err := s.pump(20*time.Second, func() bool { return s.st["busy"] == 0 }); err != nil {
		return nil, err
	}
	if err := s.settle(old); err != nil {
		return nil, err
	}
	return s.settings(), nil
}

const wiring = " The output is 0-3.1 V and unprotected: only connect it to inputs, never to a powered output or mains. Confirm the wiring with the user first."

var tools = []tool{
	{name: "scope_status", title: "Read settings", readOnly: true, props: obj{}, desc: "Read the DSO-510 settings: input range, timebase, trigger, generator state, battery, firmware.",
		run: handler(func(s *session, _ struct{}) (any, error) { return s.settings(), nil })},
	{name: "scope_capture", title: "Capture the signal", props: obj{"save_csv": flag("Also save all samples to the 'DSO510 Studio' folder in the user's home directory")},
		desc: "Take one capture from the probe and measure it: Vpp, RMS, frequency, duty, spectrum lines, clipping, a min/max outline of the waveform. The record is 40 divisions long (4 screens) at most. Starts the scope if it was stopped. Check the warnings before trusting the numbers.",
		run:  handler(capture)},
	{name: "scope_auto", title: "Auto setup", props: obj{}, desc: "Let the scope choose volts/div, time/div and trigger for the present signal (same as a short press of AUTO).", run: handler(auto)},
	{name: "scope_configure", title: "Change scope settings", desc: "Change only the given scope settings. volts_per_div and time_per_div_s are rounded to the nearest step the scope has (10 mV-10 V at x1, 50 ns-50 ms). Waits until the input stage has settled, then returns the settings in effect.",
		props: obj{"volts_per_div": num("V per division at the probe tip", .01, 100), "time_per_div_s": num("Seconds per division", 5e-8, .05),
			"offset_v": num("Vertical shift: a positive value moves the trace up by this many volts", -400, 400), "trigger_level_v": num("Trigger level in volts", -900, 900),
			"trigger_mode": oneOf("", modes...), "trigger_edge": oneOf("", edges...), "coupling": oneOf("", "AC", "DC"), "probe": oneOf("Must match the switch on the probe", "x1", "x10"), "running": flag("false stops acquisition")},
		run: handler(configure)},
	{name: "generator_set", title: "Set the signal generator", drives: true, desc: "Set the built-in signal generator and switch its output on or off." + wiring,
		props: obj{"output": flag("true = output on"), "waveform": oneOf("", waves[:9]...), "frequency_hz": integer("", 1, 50000), "amplitude_vpp": num("Peak to peak, 0.1 V steps", .1, 3),
			"center_v": num("Middle of the wave, 0.1 V steps", 0, 3.1), "dc_v": num("Level for waveform dc", 0, 3.1), "duty_percent": integer("Square wave only", 1, 99)},
		required: []string{"output"}, run: handler(generator)},
	{name: "uart_receive", title: "Listen to UART", readOnly: true, desc: "Record the probe signal for some seconds and decode it as UART, up to 115200 baud. The signal must fit the present volts/div; needs scope_configure first if it is clipped or tiny.",
		props:    with(with(uartProps(115200), "seconds", num("Recording time, default 1", .05, 10)), "threshold_v", num("Logic threshold; default is the middle of the signal", -100, 100)),
		required: []string{"baud"}, run: handler(uartReceive)},
	{name: "uart_send", title: "Send UART data", drives: true, desc: "Send one UART message (1-256 bytes, 0/3 V levels) from the generator output, then return the generator to its previous state." + wiring,
		props:    with(with(with(uartProps(921600), "text", obj{"type": "string", "description": "UTF-8 text; add \\n yourself if the receiver needs it"}), "hex", obj{"type": "string", "description": "Bytes as hex instead of text"}), "stop_bits", integer("Default 1", 1, 2)),
		required: []string{"baud"}, run: handler(uartSend)},
	{name: "frequency_response", title: "Measure frequency response", drives: true, desc: "Bode magnitude of a circuit: generator output -> circuit input, probe -> circuit output. Sweeps a sine and restores all settings afterwards. Takes up to about a minute." + wiring,
		props:    obj{"start_hz": num("", 20, 50000), "stop_hz": num("", 20, 50000), "points": integer("Default 13, log spaced", 2, 30), "amplitude_vpp": num("Default 2", .1, 3)},
		required: []string{"start_hz", "stop_hz"}, run: handler(sweep)},
}
