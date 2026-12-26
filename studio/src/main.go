package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
)

//go:embed index.html
var page string

type Request struct {
	Action, Port, Mode, Cmd string
	Rate                    int
	reply                   chan State
}
type State struct {
	Ports                                                   []string
	Auto, Port, Mode, Hint, Error, FW, File, Last, RecError string
	Running, Connected, Recording                           bool
	Session, Frames, Samples, Gaps, Bad                     uint64
	Size                                                    int64
	Rate                                                    int
	Blocks                                                  []Block
	Ctl                                                     map[string]int
}
type Engine struct {
	State
	dev                    io.ReadWriteCloser
	dec                    decoder
	rec                    recorder
	m                      Meta
	next                   int64
	wanted                 string
	retry, since, lastScan time.Time
	ready                  bool
	demoNext               time.Time
	ctl                    bool
	gen                    demoGen
}

func (e *Engine) scan() { e.Ports, e.Auto = ports(); e.lastScan = time.Now() }
func (e *Engine) endrec() {
	if err := e.rec.close(); err != nil {
		e.RecError = err.Error()
	}
	e.Recording = false
}
func (e *Engine) record() {
	e.RecError = ""
	if err := e.rec.start(); err != nil {
		e.RecError = err.Error()
		return
	}
	e.File = e.rec.f.Name()
	e.Recording = true
	e.Size = 0
}
func (e *Engine) send(s string) bool {
	if e.dev == nil {
		return false
	}
	n, err := e.dev.Write([]byte(s + "\n"))
	if err != nil || n != len(s)+1 {
		e.disconnect()
		return false
	}
	return true
}
func (e *Engine) disconnect() {
	if e.dev != nil {
		e.dev.Close()
		e.dev = nil
	}
	e.Connected = false
	e.ready = false
	e.retry = time.Now().Add(time.Second)
	e.Hint = "Ожидание USB"
	if e.Recording {
		e.endrec()
		e.RecError = "Связь прервалась. Запись завершена."
	}
}
func (e *Engine) stop() {
	if e.dev != nil && e.ready {
		e.send("STOP")
	}
	e.Running = false
	e.endrec()
	e.disconnect()
	e.Hint = "Остановлено"
	e.wanted = ""
}
func (e *Engine) reset() {
	e.Session++
	e.m = Meta{}
	e.next = 0
	e.Blocks = nil
	e.Frames = 0
	e.Samples = 0
	e.Gaps = 0
	e.Bad = 0
	e.dec = decoder{}
	e.Last = ""
	e.FW = ""
	e.Ctl = nil
	e.ctl = false
	e.Error = ""
}
func (e *Engine) request(q Request) {
	switch q.Action {
	case "scan":
		e.scan()
	case "start":
		if command(q.Mode, q.Rate) == "" || !(q.Port == "auto" || q.Port == "demo" || validPort(q.Port)) {
			e.Error = "Проверьте параметры"
			return
		}
		e.stop()
		e.reset()
		e.Mode = q.Mode
		e.Rate = q.Rate
		e.wanted = q.Port
		e.Port = q.Port
		e.Running = true
		e.retry = time.Time{}
		e.RecError = ""
		e.Hint = "Поиск прибора"
		if q.Port == "demo" {
			e.Connected = true
			e.FW = "DEMO"
			e.Hint = "Демо"
			e.demoNext = time.Now()
			e.Ctl = demoScope()
			e.gen = demoGen{}
		}
	case "stop":
		e.stop()
	case "record":
		if e.Recording {
			e.endrec()
		} else if e.Running && e.Connected && e.Mode != "single" {
			e.record()
		}
	case "folder":
		if os.MkdirAll(outputDir(), 0755) == nil {
			folder(outputDir())
		}
	case "ctl":
		if !e.Running || e.Ctl == nil {
			return
		}
		for _, l := range ctlLines(q.Cmd) {
			if e.wanted == "demo" {
				e.demoCtl(l)
			} else if !e.send(l) {
				return
			}
		}
	case "info":
		if e.ready {
			e.send("INFO?")
		}
	}
}
func (e *Engine) add(b Block) {
	if e.Recording {
		if e.rec.size >= 96<<20 {
			e.endrec()
			if e.RecError == "" {
				e.record()
			}
		}
		if e.Recording {
			if err := e.rec.add(b, e.Frames); err != nil {
				e.RecError = err.Error()
				e.endrec()
			}
			e.Size = e.rec.size
		}
	}
	e.Samples += uint64(len(b.Data))
	if b.Frame {
		e.Blocks = nil
	}
	if len(e.Blocks) >= 2048 {
		e.Blocks = e.Blocks[1024:]
	}
	b.Data = append([]byte(nil), b.Data...)
	e.Blocks = append(e.Blocks, b)
	if e.Mode == "single" {
		e.stop()
		e.Hint = "Один кадр"
	}
}
func (e *Engine) packet(t byte, p []byte) {
	if !e.Running {
		return
	}
	if t == 1 {
		var fw, mode string
		for _, ln := range strings.Split(string(p), "\n") {
			k, v, _ := strings.Cut(ln, "=")
			if k == "fw" {
				fw = v
			}
			if k == "ctl" {
				e.ctl = v == "1"
			}
			if k == "mode" {
				mode = v
			}
		}
		if fw == "" {
			return
		}
		e.FW = fw
		if !e.ready {
			e.ready = true
			e.Connected = true
			e.Hint = "Подключено"
			e.Error = ""
			e.send(command(e.Mode, e.Rate))
			if e.ctl && e.Mode != "single" {
				e.send("STATE?")
			}
		} else if mode == "idle" && e.Mode == "log" && e.m.Rate > 0 {
			e.stop()
			e.Hint = "Лог остановлен прибором"
		}
		return
	}
	if !e.ready {
		return
	}
	switch t {
	case 2:
		if e.Mode == "log" {
			return
		}
		m, ok := decodeMeta(p, true)
		if !ok {
			e.dec.Bad++
			return
		}
		e.Frames++
		e.add(Block{m, -int64(m.Idx), p[23:], true})
	case 3:
		if e.Mode != "log" {
			return
		}
		m, ok := decodeMeta(p, false)
		if !ok {
			e.m = Meta{}
			e.dec.Bad++
			return
		}
		e.m = m
	case 4:
		if e.Mode != "log" || e.m.Rate == 0 || len(p) <= 4 {
			return
		}
		delta := uint32(le.Uint32(p) - uint32(e.next))
		if delta > 0x80000000 {
			e.dec.Bad++
			return
		}
		e.Gaps += uint64(delta)
		e.next += int64(delta)
		e.add(Block{e.m, e.next, p[4:], false})
		e.next += int64(len(p) - 4)
	case 5:
		if len(p) == 8 && e.Mode == "log" {
			delta := uint32(le.Uint32(p) - uint32(e.next))
			if delta <= 0x80000000 {
				e.next += int64(delta)
				e.Gaps += uint64(delta)
			}
		}
	case 6:
		e.Last = string(p)
	case 8:
		if c := parseCtl(p); c != nil {
			e.Ctl = c
		}
	case 7:
		if strings.HasPrefix(string(p), "ctl") {
			e.Last = string(p)
			return
		}
		e.stop()
		e.Error = string(p)
	}
}
func (e *Engine) tick(buf []byte) {
	if e.Recording {
		if err := e.rec.flush(); err != nil {
			e.endrec()
			e.RecError = err.Error()
		}
	}
	if !e.Running {
		return
	}
	if e.wanted == "demo" {
		e.demo()
		return
	}
	if e.dev == nil {
		if time.Now().Before(e.retry) {
			return
		}
		e.scan()
		port := e.wanted
		if port == "auto" {
			port = e.Auto
		}
		e.retry = time.Now().Add(time.Second)
		if port == "" {
			e.Hint = "Ожидание DSO-510"
			return
		}
		dev, err := openDevice(port)
		if err != nil {
			e.Error = port + " · " + err.Error()
			return
		}
		e.reset()
		e.Port = port
		e.dev = dev
		e.since = time.Now()
		e.Hint = "Запрос INFO"
		e.send("INFO?")
		return
	}
	n, err := e.dev.Read(buf)
	if err != nil {
		e.disconnect()
		return
	}
	if n > 0 {
		e.dec.feed(buf[:n], e.packet)
		e.Bad = e.dec.Bad
	}
	if !e.ready && e.Running && time.Since(e.since) > 3*time.Second {
		e.stop()
		e.Error = "Нет ответа Open Firmware. Проверьте режим и порт."
	}
}
func loop(ch chan Request) {
	e := &Engine{}
	e.Hint = "Готов к запуску"
	e.scan()
	buf := make([]byte, 32768)
	for {
		select {
		case q := <-ch:
			if q.Action == "quit" {
				e.stop()
				q.reply <- e.State
				return
			}
			e.request(q)
			s := e.State
			if q.Action == "poll" {
				e.Blocks = nil
			} else {
				s.Blocks = nil
			}
			q.reply <- s
		default:
			if e.dev == nil {
				time.Sleep(4 * time.Millisecond)
			}
			e.tick(buf)
		}
	}
}
func main() {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	host := ln.Addr().String()
	origin := "http://" + host
	key := rand.Text()
	url := origin + "/" + key + "/"
	ch := make(chan Request)
	go loop(ch)
	beat := make(chan bool, 1)
	quit := make(chan bool, 1)
	srv := &http.Server{ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 8 * time.Second}
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src 'self' data: blob:; frame-ancestors 'none'; base-uri 'none'")
		if r.Host != host {
			http.NotFound(w, r)
			return
		}
		if r.Method == "GET" && r.URL.Path == "/"+key+"/" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, page)
			return
		}
		if r.Method != "POST" || r.Header.Get("Origin") != origin || !slices.Contains([]string{"/" + key + "/control", "/" + key + "/save", "/" + key + "/presets"}, r.URL.Path) {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/"+key+"/save" {
			http.NewResponseController(w).SetReadDeadline(time.Now().Add(time.Minute))
			http.NewResponseController(w).SetWriteDeadline(time.Now().Add(time.Minute))
			if err := saveFile(outputDir(), r.URL.Query().Get("name"), http.MaxBytesReader(w, r.Body, 512<<20)); err != nil {
				http.Error(w, err.Error(), 400)
			}
			return
		}
		if r.URL.Path == "/"+key+"/presets" {
			b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
			if err == nil {
				b, err = presets(presetFile(), b)
			}
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write(b)
			return
		}
		var q Request
		if json.NewDecoder(io.LimitReader(r.Body, 16384)).Decode(&q) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		select {
		case beat <- true:
		default:
		}
		if q.Action == "quit" {
			select {
			case quit <- true:
			default:
			}
			io.WriteString(w, "{}")
			return
		}
		q.reply = make(chan State, 1)
		select {
		case ch <- q:
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(<-q.reply)
	})
	go srv.Serve(ln)
	if browse(url) {
		select {
		case quit <- true:
		default:
		}
	}
	timer := time.NewTimer(90 * time.Second)
	for {
		select {
		case <-beat:
			timer.Reset(120 * time.Second)
			continue
		case <-quit:
		case <-timer.C:
		}
		break
	}
	q := Request{Action: "quit", reply: make(chan State, 1)}
	ch <- q
	<-q.reply
	srv.Close()
}
