package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

type recorder struct {
	f       *os.File
	w       *bufio.Writer
	size    int64
	meta    Meta
	prior   int64
	has     bool
	last    time.Time
	scratch []byte
}

func outputDir() string { home, _ := os.UserHomeDir(); return filepath.Join(home, "DSO510 Studio") }
func (r *recorder) start() error {
	if err := os.MkdirAll(outputDir(), 0755); err != nil {
		return err
	}
	path := filepath.Join(outputDir(), "DSO510_"+time.Now().Format("20060102_150405.000")+".csv")
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if e != nil {
		return e
	}
	*r = recorder{f: f, w: bufio.NewWriterSize(f, 1<<20), last: time.Now()}
	return nil
}
func (r *recorder) close() error {
	if r.f == nil {
		return nil
	}
	e := r.w.Flush()
	e2 := r.f.Close()
	r.f = nil
	if e != nil {
		return e
	}
	return e2
}
func (r *recorder) flush() error {
	if r.f != nil && time.Since(r.last) >= time.Second {
		r.last = time.Now()
		return r.w.Flush()
	}
	return nil
}
func (r *recorder) add(b Block, num uint64) error {
	m := b.M
	if !r.has || m != r.meta || b.Frame {
		fmt.Fprintf(r.w, "# sample_rate_hz=%d\n# volts_per_div=%.6f\n# probe=%d\n# coupling=%s\n# trigger_index=%d\n# triggered=%d\n# zero_code=%d\n# offset_pwm=%d\n", m.Rate, float64(m.uv())*25e-6, 1+9*m.X10, []string{"AC", "DC"}[m.DC], m.Idx, m.Trig, m.Zero, m.Pwm)
		if !r.has {
			fmt.Fprintln(r.w, "time_s,volts,adc_code,frame")
		}
		r.meta = m
	}
	if r.has && !b.Frame && b.First != r.prior {
		fmt.Fprintf(r.w, "# gap=%d samples at %d\n", b.First-r.prior, r.prior)
	}
	r.has = true
	r.prior = b.First + int64(len(b.Data))
	row := r.scratch[:0]
	scale := m.uv()
	for j, v := range b.Data {
		row = strconv.AppendFloat(row, float64(b.First+int64(j))/float64(m.Rate), 'f', 9, 64)
		row = append(row, ',')
		row = strconv.AppendFloat(row, float64((int64(v)-int64(m.Zero))*scale)*1e-6, 'f', 6, 64)
		row = append(row, ',')
		row = strconv.AppendUint(row, uint64(v), 10)
		row = append(row, ',')
		row = strconv.AppendUint(row, num, 10)
		row = append(row, 10)
	}
	r.scratch = row[:0]
	n, e := r.w.Write(row)
	r.size += int64(n)
	if e != nil {
		return e
	}
	return r.flush()
}

var saveName = regexp.MustCompile(`^DSO510_[A-Za-z0-9_.]{1,80}\.(csv|png)$`)

// Файл появляется целиком или не появляется, готовые файлы не перезаписываются.
func saveFile(dir, name string, r io.Reader) error {
	if !saveName.MatchString(name) {
		return errors.New("недопустимое имя файла")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	path := filepath.Join(dir, name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}
