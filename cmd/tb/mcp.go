package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/elforama/testbuddy/internal/connect"
	"github.com/elforama/testbuddy/internal/daemon"
	"github.com/elforama/testbuddy/internal/device"
	"github.com/elforama/testbuddy/internal/driver"
)

func openDriver(ctx context.Context, info device.Info) (driver.Driver, error) {
	return connect.Open(ctx, info)
}

type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func schema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

var devProp = map[string]any{"type": "string", "description": "device name/serial or session name (default: TB_DEVICE); optional with one device connected, needed with several (open: this or platform)"}

var mcpTools = []mcpTool{
	{"devices", "List devices and open sessions.", schema(map[string]any{})},
	{"open", "Connect to a device, optionally naming it (e.g. alice) for multi-device work. With app: launches it (as a launchApp step does, recorded as the first step) and returns its screen, so no look or launchApp is needed. Without app: attaches to the device as it is, launches nothing, and says what is in front.", schema(map[string]any{
		"device": devProp, "name": map[string]any{"type": "string"}, "app": map[string]any{"type": "string", "description": "app ID to launch, or the URL to load for web; leave out to keep the device as it is"},
		"platform": map[string]any{"type": "string", "enum": []string{"android", "ios", "web"}},
		"headless": map[string]any{"type": "boolean", "description": "start Chrome without a window; web only"}})},
	{"look", "The screen: one line per element with @refs, indented under row:/grid:/scrollable headers where layout matters; scroll areas say what is out of view (12 more below); * marks elements new since the last look/run. json returns the same as JSON. screenshot adds a small image.", schema(map[string]any{
		"device": devProp, "screenshot": map[string]any{"type": "boolean"}, "all": map[string]any{"type": "boolean"}, "json": map[string]any{"type": "boolean"}})},
	{"run", "Run flow commands (YAML; @refs from look allowed). Returns each result and what changed on screen.", schema(map[string]any{
		"device": devProp, "commands": map[string]any{"type": "string", "description": "e.g. \"- tapOn: @3\\n- inputText: hi\""},
		"secrets": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "passwords and codes to type as ${NAME}: \"NAME=value\", or \"NAME\" to read it from the server's environment; never shown in results, recordings or saved flows"},
		"json":    map[string]any{"type": "boolean", "description": "return structured steps and the resulting screen"}}, "commands")},
	{"wait", "Wait (event-driven) until text appears, or is gone.", schema(map[string]any{
		"device": devProp, "text": map[string]any{"type": "string"}, "gone": map[string]any{"type": "boolean"},
		"timeout_ms": map[string]any{"type": "integer"}}, "text")},
	{"locate", "Inspect all matches and the runner's pick for a selector on the current screen, without acting.", schema(map[string]any{
		"device": devProp, "selector": map[string]any{"type": "string", "description": "text, @ref, or a YAML selector such as {id: login}"}}, "selector")},
	{"read", "The value the screen shows for a label, without touching anything: on/off for a switch or checkbox, a field's text, the rest of a text that starts with the label and a separator (Total: 5 gives 5), or the one value beside the label on its row (the answer then says where it came from). Fails when the label is not on screen (with similar elements), when tb cannot tell its value (look instead), or when the value differs from equals.", schema(map[string]any{
		"device": devProp, "label": map[string]any{"type": "string"},
		"equals": map[string]any{"type": "string", "description": "fail unless the value is this"}}, "label")},
	{"collect", "Scroll the screen's main scroll area a page at a time and return every row once, in list order, then the screen as it is now. Stops at rows (100), at max_scrolls (30, at most 200), or when two drags in a row change nothing; the first line names the area and says which. Drags nothing on a screen without a scroll area. Leaves the list scrolled; direction up at the top of a list can pull to refresh.", schema(map[string]any{
		"device": devProp, "direction": map[string]any{"type": "string", "enum": []string{"down", "up"}},
		"rows": map[string]any{"type": "integer"}, "max_scrolls": map[string]any{"type": "integer"}})},
	{"save_flow", "Save the commands that passed as a flow file (path), or as a named path back to this screen (name).", schema(map[string]any{
		"device": devProp, "path": map[string]any{"type": "string"},
		"name": map[string]any{"type": "string", "description": "instead of path: writes paths/<app>/<name>.yaml, ending with an assertVisible of this screen's heading; go runs it"}})},
	{"go", "Run a named path (saved with save_flow name) to get back to its screen in one call; without name, list the app's paths.", schema(map[string]any{
		"device": devProp, "name": map[string]any{"type": "string"}})},
	{"app_log", "The app's own error log (Android, iOS simulator): a crash with its stack, then its error lines. A failed run already shows the crash and the last lines.", schema(map[string]any{
		"device": devProp, "since": map[string]any{"type": "integer", "description": "seconds back (default 60)"}})},
	{"close", "Disconnect a device.", schema(map[string]any{"device": devProp})},
	{"map", "The app's screen map (tb map): crawl an app's screens and the taps between them, then find, reach and assert screens by name. Run \"show\" first: one line per screen with its id, name and aliases; name screens by those, and add your own words for a screen with \"alias 'basket, cart' --screen s7\". args are tb map's own, e.g. \"--app com.example -d alice --time 5m\" (a crawl here stops after 10m unless --time is given), \"show --edges\", \"find checkout\", \"path Settings\", \"leads Save --on 'Edit form' --to Home --run\", \"where\", \"go Settings\", \"check\".", schema(map[string]any{
		"args": map[string]any{"type": "string", "description": "arguments after tb map; quote names with spaces"}}, "args")},
}

type mcpRequest struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type mcpJob struct {
	req    mcpRequest
	key    string
	ctx    context.Context
	cancel context.CancelFunc
}

type mcpServer struct {
	mu      sync.Mutex
	cond    *sync.Cond
	queue   []*mcpJob
	pending map[string]*mcpJob
	eof     bool
	out     *json.Encoder
}

func idKey(id json.RawMessage) string {
	var b bytes.Buffer
	if json.Compact(&b, id) != nil {
		return string(id)
	}
	return b.String()
}

var mcpRead func(method string)

func cmdMCP(argv []string) int {
	s := &mcpServer{pending: map[string]*mcpJob{}, out: json.NewEncoder(os.Stdout)}
	s.cond = sync.NewCond(&s.mu)
	done := make(chan struct{})
	go func() { defer close(done); s.work() }()
	in := bufio.NewReaderSize(os.Stdin, 1<<20)
	for {
		line, err := in.ReadBytes('\n')
		if len(line) == 0 && err != nil {
			break
		}
		var req mcpRequest
		if json.Unmarshal(line, &req) != nil {
			continue
		}
		if len(req.ID) == 0 {
			if req.Method == "notifications/cancelled" {
				var p struct {
					RequestID json.RawMessage `json:"requestId"`
				}
				if json.Unmarshal(req.Params, &p) == nil && len(p.RequestID) > 0 {
					s.cancel(idKey(p.RequestID))
				}
			}
			if mcpRead != nil {
				mcpRead(req.Method)
			}
			continue
		}
		if req.Method != "initialize" && req.Method != "tools/call" {
			s.mu.Lock()
			s.out.Encode(mcpReply(context.Background(), req))
			s.mu.Unlock()
			if mcpRead != nil {
				mcpRead(req.Method)
			}
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		j := &mcpJob{req: req, key: idKey(req.ID), ctx: ctx, cancel: cancel}
		s.mu.Lock()
		if _, dup := s.pending[j.key]; req.Method != "initialize" && !dup {
			s.pending[j.key] = j
		}
		s.queue = append(s.queue, j)
		s.cond.Signal()
		s.mu.Unlock()
		if mcpRead != nil {
			mcpRead(req.Method)
		}
	}
	s.mu.Lock()
	s.eof = true
	s.cond.Signal()
	s.mu.Unlock()
	<-done
	return 0
}

func (s *mcpServer) cancel(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j, ok := s.pending[key]; ok {
		delete(s.pending, key)
		j.cancel()
	}
}

func (s *mcpServer) work() {
	for {
		s.mu.Lock()
		for len(s.queue) == 0 && !s.eof {
			s.cond.Wait()
		}
		if len(s.queue) == 0 {
			s.mu.Unlock()
			return
		}
		j := s.queue[0]
		s.queue[0] = nil
		s.queue = s.queue[1:]
		s.mu.Unlock()
		var reply map[string]any
		if j.ctx.Err() == nil {
			reply = mcpReply(j.ctx, j.req)
		}
		s.mu.Lock()
		if j.ctx.Err() == nil {
			s.out.Encode(reply)
		}
		if s.pending[j.key] == j {
			delete(s.pending, j.key)
		}
		s.mu.Unlock()
		j.cancel()
	}
}

func mcpReply(ctx context.Context, req mcpRequest) map[string]any {
	reply := map[string]any{"jsonrpc": "2.0", "id": req.ID}
	switch req.Method {
	case "initialize":
		reply["result"] = map[string]any{
			"protocolVersion": "2025-06-18",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "testbuddy", "version": version},
			"instructions": "Drive Android, iOS or Chrome: open with app launches the app and returns its screen (@refs), look reads the screen later, run flow commands " +
				"(answers include what changed), wait for text, save_flow to keep a working flow (or, with name, a path back to this screen: go runs it). Run whole suites with the CLI: tb test.",
		}
	case "ping":
		reply["result"] = map[string]any{}
	case "tools/list":
		reply["result"] = map[string]any{"tools": mcpTools}
	case "tools/call":
		var p struct {
			Name string         `json:"name"`
			Args map[string]any `json:"arguments"`
		}
		json.Unmarshal(req.Params, &p)
		reply["result"] = mcpCall(ctx, p.Name, p.Args)
	default:
		reply["error"] = map[string]any{"code": -32601, "message": "method not found"}
	}
	return reply
}

func mcpCall(ctx context.Context, name string, args map[string]any) map[string]any {
	str := func(k string) string { s, _ := args[k].(string); return s }
	call := func(cmd string, a map[string]any) daemon.Response {
		defaultDevice(a)
		withOwner(a)
		if ctx.Err() != nil {
			return daemon.Response{Exit: 1, Text: cmd + " was cancelled"}
		}
		c, err := daemon.Connect()
		if err != nil {
			return daemon.Response{Exit: 1, Text: err.Error()}
		}
		defer c.Close()
		stop := context.AfterFunc(ctx, func() { c.Close() })
		defer stop()
		raw, _ := json.Marshal(a)
		cwd, _ := os.Getwd()
		var parts strings.Builder
		resp, err := c.Call(daemon.Request{Cmd: cmd, Args: raw, Cwd: cwd}, func(r daemon.Response) { parts.WriteString(r.Text) })
		if err != nil {
			return daemon.Response{Exit: 1, Text: err.Error()}
		}
		resp.Text = parts.String() + resp.Text
		return resp
	}
	var resp daemon.Response
	var image []byte
	var structured json.RawMessage
	switch name {
	case "devices":
		resp = call("devices", map[string]any{})
	case "open":
		headless, _ := args["headless"].(bool)
		params := map[string]any{"device": str("device"), "name": str("name"), "app": str("app"), "platform": openPlatform(str("platform"), str("device"), str("app"))}
		if headless {
			params["headless"] = true
		}
		if err := explicitDevice(str("platform"), str("device"), str("app")); err != nil {
			resp = daemon.Response{Exit: 2, Text: err.Error()}
			break
		}
		resp = call("open", params)
	case "look":
		shot, _ := args["screenshot"].(bool)
		all, _ := args["all"].(bool)
		asJSON, _ := args["json"].(bool)
		resp = call("look", map[string]any{"device": str("device"), "all": all, "shot": shot, "json": asJSON})
		if shot {
			for _, l := range strings.Split(resp.Text, "\n") {
				if p, ok := strings.CutPrefix(l, "screenshot: "); ok {
					image, _ = os.ReadFile(p)
				}
			}
		}
		if asJSON && len(resp.JSON) > 0 {
			resp.Text = string(resp.JSON)
		}
	case "run":
		params := map[string]any{"device": str("device"), "commands": toCommandList([]string{str("commands")})}
		if asJSON, _ := args["json"].(bool); asJSON {
			params["json"] = true
		}
		var specs []string
		list, _ := args["secrets"].([]any)
		for _, x := range list {
			specs = append(specs, fmt.Sprint(x))
		}
		secrets, err := secretsFrom(specs)
		if err != nil {
			resp = daemon.Response{Exit: 2, Text: err.Error()}
			break
		}
		if len(secrets) > 0 {
			params["secrets"] = secrets
		}
		resp = call("do", params)
		if params["json"] == true && len(resp.JSON) > 0 {
			structured = resp.JSON
			resp.Text = string(structured)
		}
	case "wait":
		key := "visible"
		if g, _ := args["gone"].(bool); g {
			key = "notVisible"
		}
		t := 17000
		if f, ok := args["timeout_ms"].(float64); ok {
			t = int(f)
		}
		sel, _ := json.Marshal(str("text"))
		resp = call("do", map[string]any{"device": str("device"),
			"commands": fmt.Sprintf("- extendedWaitUntil:\n    %s: %s\n    timeout: %d\n", key, sel, t)})
	case "save_flow":
		params := map[string]any{"device": str("device"), "path": str("path")}
		if name := str("name"); name != "" {
			params["name"] = name
		}
		resp = call("save", params)
	case "go":
		resp = call("go", map[string]any{"device": str("device"), "name": str("name")})
	case "locate":
		resp = call("locate", map[string]any{"device": str("device"), "selector": str("selector")})
		if len(resp.JSON) > 0 {
			structured = resp.JSON
			resp.Text = string(structured)
		}
	case "read":
		params := map[string]any{"device": str("device"), "label": str("label"), "json": true}
		if v, ok := args["equals"].(string); ok {
			params["equals"] = v
		}
		resp = call("read", params)
		structured = resp.JSON
	case "collect":
		params := map[string]any{"device": str("device"), "direction": str("direction")}
		for _, k := range []string{"rows", "max_scrolls"} {
			if n, ok := args[k].(float64); ok {
				params[k] = int(n)
			}
		}
		resp = call("collect", params)
	case "app_log":
		since, _ := args["since"].(float64)
		resp = call("applog", map[string]any{"device": str("device"), "since": int(since)})
	case "close":
		resp = call("close", map[string]any{"device": str("device")})
	case "map":
		resp = mapTool(ctx, str("args"))
	default:
		resp = daemon.Response{Exit: 2, Text: "unknown tool " + name}
	}
	content := []map[string]any{{"type": "text", "text": resp.Text}}
	if image != nil {
		content = append(content, map[string]any{"type": "image", "mimeType": "image/png", "data": base64.StdEncoding.EncodeToString(image)})
	}
	result := map[string]any{"content": content, "isError": resp.Exit != 0}
	if len(structured) > 0 {
		result["structuredContent"] = structured
	}
	return result
}
