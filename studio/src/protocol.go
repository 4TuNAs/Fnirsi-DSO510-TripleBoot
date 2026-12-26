package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

var le = binary.LittleEndian
var rates = []int{1000, 2000, 5000, 10000, 20000, 50000, 100000, 200000, 500000}
var maxlen = []int{0, 512, 8215, 12, 1028, 8, 64, 64, 512}
var table [256]uint16

func init() {
	for i := range table {
		v := uint16(i << 8)
		for k := 0; k < 8; k++ {
			if v&32768 != 0 {
				v = v<<1 ^ 0x1021
			} else {
				v <<= 1
			}
		}
		table[i] = v
	}
}
func crc(b []byte) uint16 {
	v := uint16(65535)
	for _, x := range b {
		v = v<<8 ^ table[byte(v>>8)^x]
	}
	return v
}

type decoder struct {
	buf []byte
	Bad uint64
}

func (d *decoder) feed(b []byte, cb func(byte, []byte)) {
	d.buf = append(d.buf, b...)
	for len(d.buf) > 1 {
		i := bytes.Index(d.buf, []byte{165, 90})
		if i < 0 {
			if d.buf[len(d.buf)-1] == 165 {
				d.buf = d.buf[len(d.buf)-1:]
			} else {
				d.buf = nil
			}
			return
		}
		d.buf = d.buf[i:]
		if len(d.buf) < 5 {
			return
		}
		typ := d.buf[2]
		n := int(le.Uint16(d.buf[3:]))
		if typ < 1 || typ > 8 || n > maxlen[typ] {
			d.buf = d.buf[1:]
			continue
		}
		if len(d.buf) < n+7 {
			return
		}
		if crc(d.buf[2:n+5]) != le.Uint16(d.buf[n+5:]) {
			d.Bad++
			d.buf = d.buf[1:]
			continue
		}
		cb(typ, d.buf[5:n+5])
		d.buf = d.buf[n+7:]
	}
}

type Meta struct{ Rate, Vdiv, DC, X10, Zero, Pwm, Mode, Edge, Trig, Level, Idx int }

func (m Meta) uv() int64 {
	v := int64(m.Vdiv) * 40
	if m.X10 != 0 {
		v *= 10
	}
	return v
}
func decodeMeta(p []byte, frame bool) (m Meta, ok bool) {
	if (frame && (len(p) < 24 || len(p) != 23+int(le.Uint16(p[21:])))) || (!frame && len(p) != 12) {
		return
	}
	m.Rate = int(le.Uint32(p))
	m.Vdiv = int(le.Uint16(p[4:]))
	if frame {
		m.DC = int(p[6])
		m.X10 = int(p[7])
		m.Mode = int(p[8])
		m.Edge = int(p[9])
		m.Trig = int(p[10])
		m.Zero = int(int16(le.Uint16(p[11:])))
		m.Level = int(int16(le.Uint16(p[13:])))
		m.Idx = int(int32(le.Uint32(p[15:])))
		m.Pwm = int(le.Uint16(p[19:]))
	} else {
		m.X10 = int(p[6])
		m.DC = int(p[7])
		m.Zero = int(int16(le.Uint16(p[8:])))
		m.Pwm = int(le.Uint16(p[10:]))
	}
	return m, m.Vdiv > 0 && m.Rate > 0 && m.Rate <= 100000000 && m.X10 < 2 && m.DC < 2
}

type Block struct {
	M     Meta
	First int64
	Data  []byte
	Frame bool
}

func command(mode string, rate int) string {
	switch mode {
	case "frames", "single":
		return "FRAMES"
	case "log":
		for _, v := range rates {
			if rate == v {
				return fmt.Sprintf("LOG %d", v)
			}
		}
	}
	return ""
}
