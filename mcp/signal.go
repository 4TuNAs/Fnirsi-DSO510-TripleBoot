package main

import (
	"math"
	"math/cmplx"
	"sort"
)

type peak struct {
	Hz   float64 `json:"hz"`
	Vpk  float64 `json:"v_peak"`
	Note string  `json:"note,omitempty"`
}

type analysis struct {
	Vpp      float64      `json:"vpp"`
	Min      float64      `json:"v_min"`
	Max      float64      `json:"v_max"`
	Mean     float64      `json:"v_mean"`
	RMS      float64      `json:"v_rms"`
	ACRMS    float64      `json:"v_ac_rms"`
	Freq     *float64     `json:"frequency_hz"`
	FreqNote string       `json:"frequency_note"`
	Duty     *float64     `json:"duty_percent,omitempty"`
	Clipped  float64      `json:"clipped_percent"`
	Peaks    []peak       `json:"spectrum_peaks"`
	BinHz    float64      `json:"spectrum_resolution_hz"`
	Warnings []string     `json:"warnings"`
	Envelope [][3]float64 `json:"waveform_time_min_max"`
}

func (f *frame) wave() []float64 {
	v := make([]float64, len(f.code))
	for i, c := range f.code {
		v[i] = f.volts(c)
	}
	return v
}

func fftInPlace(a []complex128) {
	n := len(a)
	for i, j := 1, 0; i < n; i++ {
		b := n >> 1
		for ; j&b != 0; b >>= 1 {
			j ^= b
		}
		if j |= b; i < j {
			a[i], a[j] = a[j], a[i]
		}
	}
	for m := 2; m <= n; m *= 2 {
		w := cmplx.Rect(1, -2*math.Pi/float64(m))
		for i := 0; i < n; i += m {
			t := complex(1, 0)
			for j := i; j < i+m/2; j++ {
				u, x := a[j], a[j+m/2]*t
				a[j], a[j+m/2] = u+x, u-x
				t *= w
			}
		}
	}
}

// peaks finds spectral lines in all samples (Hann window, zero-padded), strongest first.
func peaks(v []float64, rate, lsb float64) []peak {
	if len(v) > 1<<17 {
		v = v[:1<<17]
	}
	n, mean, size := len(v), 0.0, 1
	if n < 64 {
		return nil
	}
	for _, x := range v {
		mean += x / float64(n)
	}
	for size < 2*n {
		size *= 2
	}
	a, sum := make([]complex128, size), 0.0
	for i, x := range v {
		w := .5 - .5*math.Cos(2*math.Pi*float64(i)/float64(n-1))
		sum += w
		a[i] = complex((x-mean)*w, 0)
	}
	fftInPlace(a)
	mag := make([]float64, size/2)
	for i := range mag {
		mag[i] = cmplx.Abs(a[i]) * 2 / sum
	}
	s := append([]float64(nil), mag...)
	sort.Float64s(s)
	floor := max(s[len(s)/2]*6, lsb/8)
	lobe := 2*size/n + 1 // half-width of the Hann main lobe
	var out []peak
	for i := lobe / 2; i < len(mag)-1; i++ {
		if i == 0 || mag[i] < floor || mag[i] <= mag[i-1] || mag[i] < mag[i+1] {
			continue
		}
		top := true
		for j := max(0, i-lobe); j <= min(len(mag)-1, i+lobe); j++ {
			top = top && mag[j] <= mag[i]
		}
		if !top {
			continue
		}
		l, c, r := math.Log(mag[i-1]+1e-15), math.Log(mag[i]), math.Log(mag[i+1]+1e-15)
		d := .5 * (l - r) / (l - 2*c + r)
		out = append(out, peak{Hz: (float64(i) + d) * rate / float64(size), Vpk: math.Exp(c - .25*(l-r)*d)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Vpk > out[j].Vpk })
	return out[:min(len(out), 8)]
}

// period measures by threshold crossings and accepts the result only if all periods agree
// and they cover at least half of the record.
func period(v []float64, lo, hi, rate float64) (freq, duty float64, ok bool) {
	mid, band := (lo+hi)/2, (hi-lo)*.1
	var rise []float64
	var high float64
	up, edge, fell := v[0] > mid, -1.0, -1.0
	for i := 1; i < len(v); i++ {
		p, x := v[i-1], v[i]
		at := float64(i-1) + (mid-p)/(x-p)
		if !up {
			if p <= mid && x > mid {
				edge = at
			}
			if x >= mid+band && edge >= 0 {
				if n := len(rise); n > 0 && fell > 0 {
					high += fell - rise[n-1]
				}
				rise, up, edge = append(rise, edge), true, -1
			}
		} else {
			if p >= mid && x < mid {
				edge = at
			}
			if x <= mid-band && edge >= 0 {
				fell, up, edge = edge, false, -1
			}
		}
	}
	n := len(rise) - 1
	if n < 2 || rise[n]-rise[0] < .5*float64(len(v)) { // crossings in a small part only: a drifting signal
		return
	}
	t := (rise[n] - rise[0]) / float64(n)
	for i := 1; i <= n; i++ {
		if math.Abs(rise[i]-rise[i-1]-t) > max(.1*t, 1.5) {
			return
		}
	}
	return rate / t, 100 * high / (rise[n] - rise[0]), true
}

func analyse(f *frame) analysis {
	v, rate := f.wave(), float64(f.Rate)
	a := analysis{Min: math.Inf(1), Max: math.Inf(-1), Warnings: []string{}, Peaks: []peak{}}
	sq, clip, n := 0.0, 0, float64(len(v))
	for i, x := range v {
		a.Min, a.Max = min(a.Min, x), max(a.Max, x)
		a.Mean += x / n
		sq += x * x / n
		if c := f.code[i]; c == 0 || c == 255 {
			clip++
		}
	}
	lsb := float64(f.uv()) / 1e6
	a.Vpp, a.RMS, a.ACRMS = a.Max-a.Min, math.Sqrt(sq), math.Sqrt(max(0, sq-a.Mean*a.Mean))
	a.Clipped, a.BinHz = 100*float64(clip)/n, rate/n
	if clip > 0 {
		a.Warnings = append(a.Warnings, "The signal is clipped by the ADC range: amplitudes are wrong. Use a larger volts_per_div or move the offset.")
	}
	if p := peaks(v, rate, lsb); p != nil {
		a.Peaks = p
	}
	quiet := a.Vpp < 6*lsb
	if quiet {
		a.Warnings = append(a.Warnings, "Almost no signal: a few ADC steps only.")
	}
	if fr, d, ok := period(v, a.Min, a.Max, rate); ok && !quiet {
		a.Freq, a.Duty, a.FreqNote = &fr, &d, "from threshold crossings, all periods agree"
	} else if len(a.Peaks) > 0 && a.Peaks[0].Hz > 3*a.BinHz && (len(a.Peaks) < 2 || a.Peaks[0].Vpk > 1.5*a.Peaks[1].Vpk) {
		a.Freq, a.FreqNote = &a.Peaks[0].Hz, "from the strongest spectral line; crossings are irregular"
	} else {
		a.FreqNote = "no single dominant frequency can be stated; see spectrum_peaks"
	}
	for i := range a.Peaks {
		if a.Peaks[i].Hz < 3*a.BinHz {
			a.Peaks[i].Note = "fewer than 3 periods captured: slow drift or a lower frequency, value unreliable"
		}
	}
	if len(a.Peaks) > 0 && a.Peaks[0].Hz < 3*a.BinHz {
		a.Warnings = append(a.Warnings, "A slow component (possibly 50/60 Hz mains hum) dominates. Capture again with a longer time_per_div to measure it.")
	}
	buckets := min(120, len(v))
	for b := range buckets {
		l, h := b*len(v)/buckets, (b+1)*len(v)/buckets
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, x := range v[l:h] {
			lo, hi = min(lo, x), max(hi, x)
		}
		a.Envelope = append(a.Envelope, [3]float64{float64(l-f.Idx) / rate, lo, hi})
	}
	return a
}

// tone returns the peak amplitude of one frequency: least squares over whole periods.
func tone(v []float64, rate, hz float64) float64 {
	n := int(math.Floor(float64(len(v))*hz/rate) * rate / hz)
	if n < 8 {
		return math.NaN()
	}
	var mean, s, c float64
	for _, x := range v[:n] {
		mean += x / float64(n)
	}
	for i, x := range v[:n] {
		sn, cs := math.Sincos(2 * math.Pi * hz * float64(i) / rate)
		s, c = s+(x-mean)*sn, c+(x-mean)*cs
	}
	return 2 * math.Hypot(s, c) / float64(n)
}

// decodeUART reads 7/8-bit frames. parity: 0 none, 1 even, 2 odd.
// A recording may begin inside a byte; if that spoils the start, decoding begins after the first idle gap.
func decodeUART(v []float64, rate, baud, level float64, bits, parity int, inv bool) ([]byte, int, int) {
	out, fe, pe := decodeFrom(0, v, rate, baud, level, bits, parity, inv)
	if fe+pe > 0 {
		for run, j := 0, 0; j < len(v); j++ {
			if (v[j] > level) == inv {
				run = 0
			} else if run++; float64(run) > 12*rate/baud {
				if o, f, p := decodeFrom(j, v, rate, baud, level, bits, parity, inv); len(o) > 0 && f+p < fe+pe {
					return o, f, p
				}
				break
			}
		}
	}
	return out, fe, pe
}

func decodeFrom(start int, v []float64, rate, baud, level float64, bits, parity int, inv bool) (out []byte, framing, parityErr int) {
	hi := func(t float64) bool { i := int(t); return i >= len(v) || (v[i] > level) != inv }
	bit := rate / baud
	total := 1 + float64(bits) + 1
	if parity > 0 {
		total++
	}
	i := start
	for i++; i < len(v); i++ {
		if !hi(float64(i-1)) || hi(float64(i)) {
			continue
		}
		t := float64(i)
		if t+total*bit > float64(len(v)) {
			break
		}
		if hi(t + bit/2) {
			continue
		}
		b, ones := 0, 0
		for k := range bits {
			if hi(t + (float64(k)+1.5)*bit) {
				b |= 1 << k
				ones++
			}
		}
		if parity > 0 {
			if hi(t + (float64(bits)+1.5)*bit) {
				ones++
			}
			if ones%2 != parity-1 {
				parityErr++
			}
		}
		if !hi(t + (total-.5)*bit) {
			framing++
		}
		out = append(out, byte(b))
		i = int(t + (total-.5)*bit)
	}
	return
}
