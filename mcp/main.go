// dso510-mcp: MCP server (stdio) for the FNIRSI DSO-510 running Open Firmware.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"sync"
)

const version = "0.1.1"

type message struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}
type obj = map[string]any

func toolList() []obj {
	out := []obj{}
	for _, t := range tools {
		out = append(out, obj{"name": t.name, "description": t.desc,
			"inputSchema": obj{"type": "object", "properties": t.props, "required": append([]string{}, t.required...), "additionalProperties": false},
			"annotations": obj{"title": t.title, "readOnlyHint": t.readOnly, "destructiveHint": t.drives, "openWorldHint": false}})
	}
	return out
}

func callTool(params json.RawMessage) (res obj) {
	fail := func(s string) obj {
		return obj{"isError": true, "content": []obj{{"type": "text", "text": s}}}
	}
	defer func() {
		if r := recover(); r != nil {
			res = fail(fmt.Sprint("internal error: ", r))
		}
	}()
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return fail(err.Error())
	}
	i := slices.IndexFunc(tools, func(t tool) bool { return t.name == p.Name })
	if i < 0 {
		return fail("unknown tool " + p.Name)
	}
	if len(p.Arguments) == 0 || string(p.Arguments) == "null" {
		p.Arguments = []byte("{}")
	}
	v, err := tools[i].run(p.Arguments)
	if err != nil {
		return fail(err.Error())
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fail(err.Error())
	}
	return obj{"content": []obj{{"type": "text", "text": string(b)}}}
}

func serve(in io.Reader, out io.Writer) {
	var wmu, port sync.Mutex
	var wg sync.WaitGroup
	send := func(v obj) {
		b, _ := json.Marshal(v)
		wmu.Lock()
		defer wmu.Unlock()
		out.Write(append(b, '\n'))
	}
	sc := bufio.NewScanner(in)
	sc.Buffer(nil, 4<<20)
	for sc.Scan() {
		if len(sc.Bytes()) == 0 {
			continue
		}
		var m message
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			send(obj{"jsonrpc": "2.0", "id": nil, "error": obj{"code": -32700, "message": "parse error"}})
			continue
		}
		if len(m.ID) == 0 || m.Method == "" { // notification or a response
			continue
		}
		reply := func(r any) { send(obj{"jsonrpc": "2.0", "id": m.ID, "result": r}) }
		switch m.Method {
		case "initialize":
			var p struct{ ProtocolVersion string }
			json.Unmarshal(m.Params, &p)
			if !slices.Contains([]string{"2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25"}, p.ProtocolVersion) {
				p.ProtocolVersion = "2025-06-18"
			}
			reply(obj{"protocolVersion": p.ProtocolVersion, "capabilities": obj{"tools": obj{}},
				"serverInfo":   obj{"name": "dso510", "title": "FNIRSI DSO-510", "version": version},
				"instructions": "Controls a real handheld oscilloscope and signal generator. The scope must run Open Firmware (MODE + POWER) and DSO-510 Studio must be stopped, because only one program can use the port. Start with scope_status. Before switching the generator on, ask the user what its output is connected to: 0-3.1 V, for inputs only."})
		case "ping":
			reply(obj{})
		case "tools/list":
			reply(obj{"tools": toolList()})
		case "tools/call":
			wg.Add(1)
			go func() {
				defer wg.Done()
				port.Lock()
				defer port.Unlock()
				reply(callTool(m.Params))
			}()
		default:
			send(obj{"jsonrpc": "2.0", "id": m.ID, "error": obj{"code": -32601, "message": "method not found"}})
		}
	}
	wg.Wait()
}

func main() {
	if st, err := os.Stdin.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 || slices.Contains(os.Args, "--install") {
		wizard()
		return
	}
	serve(os.Stdin, os.Stdout)
}
