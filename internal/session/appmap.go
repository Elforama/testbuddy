package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/elforama/testbuddy/internal/appmap"
	"github.com/elforama/testbuddy/internal/daemon"
	"github.com/elforama/testbuddy/internal/device"
	"github.com/elforama/testbuddy/internal/engine"
	"github.com/elforama/testbuddy/internal/flow"
	"github.com/elforama/testbuddy/internal/look"
)

type mapArgs struct {
	devArgs
	Mode       string            `json:"mode"`
	App        string            `json:"app"`
	File       string            `json:"file"`
	Fresh      bool              `json:"fresh"`
	ClearState bool              `json:"clearState"`
	StartFlow  string            `json:"startFlow"`
	MaxDepth   int               `json:"maxDepth"`
	MaxScreens int               `json:"maxScreens"`
	MaxActions int               `json:"maxActions"`
	Seconds    int               `json:"seconds"`
	Deny       string            `json:"deny"`
	Allow      string            `json:"allow"`
	Inputs     string            `json:"inputs"`
	NoBack     bool              `json:"noBack"`
	Secrets    map[string]string `json:"secrets"`
	Screen     string            `json:"screen"`
	Shots      string            `json:"shots"`
	JSON       bool              `json:"json"`
}

var mapSleep func(context.Context, time.Duration)

type mapDevice struct {
	d   *Dev
	cwd string
	app string
}

func (m *mapDevice) Read(ctx context.Context) (*look.Listing, error) {
	m.d.Drv.WaitSettled(ctx, 3*time.Second)
	scr, err := readNow(ctx, m.d)
	if err != nil {
		return nil, err
	}
	l := look.Build(scr, m.d.refs)
	m.d.last = l
	return l, nil
}

func (m *mapDevice) Run(ctx context.Context, steps []string) error {
	if len(steps) == 0 {
		return nil
	}
	text := "- " + strings.Join(steps, "\n- ") + "\n"
	cmds, err := flow.ParseCommands(m.cwd, []byte(text))
	if err != nil {
		return err
	}
	failed := ""
	err = m.d.runner.RunCommands(ctx, cmds, m.app, func(st engine.StepResult) {
		if st.Status == engine.Failed {
			failed = st.Desc
		}
	})
	if err != nil && failed != "" {
		return fmt.Errorf("%s: %v", failed, err)
	}
	return err
}

func mappedApp(cwd, file, platform string) string {
	files := []string{mapPath(cwd, file, "", platform)}
	if file == "" {
		files, _ = filepath.Glob(filepath.Join(cwd, ".tb", "map", "*-"+platform+".json"))
	}
	app := ""
	for _, f := range files {
		m, err := appmap.Load(f)
		if err != nil || m.Platform != platform {
			continue
		}
		if app != "" && app != m.App {
			return ""
		}
		app = m.App
	}
	return app
}

func mapPath(cwd, file, app, platform string) string {
	if file == "" {
		return appmap.DefaultPath(cwd, app, platform)
	}
	if !filepath.IsAbs(file) {
		return filepath.Join(cwd, file)
	}
	return file
}

func compileOption(name, pattern string) (*regexp.Regexp, error) {
	if pattern == "" {
		return nil, nil
	}
	re, err := regexp.Compile("(?i)" + pattern)
	if err != nil {
		return nil, fmt.Errorf("--%s: %v", name, err)
	}
	return re, nil
}

func (s *Service) appMap(ctx context.Context, req daemon.Request, send func(daemon.Response)) daemon.Response {
	a, err := decode[mapArgs](req)
	if err != nil {
		return fail(2, "%v", err)
	}
	d, err := s.resolve(ctx, a.devArgs)
	if err != nil {
		return fail(2, "%v", err)
	}
	if err := s.lockOpen(ctx, d, req, send); err != nil {
		return fail(1, "%v", err)
	}
	defer d.mu.Unlock()
	if a.App != "" {
		d.AppID = a.App
	}
	platform := string(d.Info.Platform)
	app := d.AppID
	if app == "" && a.Mode != "crawl" {
		app = mappedApp(req.Cwd, a.File, platform)
	}
	if app == "" {
		return fail(2, "name the app to map with --app")
	}
	if d.Info.Platform == device.Web && !device.IsURL(app) {
		return fail(2, "set the web app's URL with --app")
	}
	path := mapPath(req.Cwd, a.File, app, platform)
	dev := &mapDevice{d: d, cwd: req.Cwd, app: app}
	if err := d.keepSecrets(a.Secrets); err != nil {
		return fail(2, "%v", err)
	}
	var env []flow.KV
	for k, v := range a.Secrets {
		env = append(env, flow.KV{Key: k, Value: v})
	}
	d.runner.SetEnv(env)
	if a.Mode == "crawl" {
		s.mu.Lock()
		busy := s.mapping[path]
		s.mapping[path] = true
		s.mu.Unlock()
		if busy {
			return fail(1, "%s is being mapped from another device: wait for that crawl, or pass --map FILE", path)
		}
		defer func() {
			s.mu.Lock()
			delete(s.mapping, path)
			s.mu.Unlock()
		}()
	}

	var m, before *appmap.Map
	if a.Mode == "crawl" && a.Fresh {
		before, _ = appmap.Load(path)
	}
	if !(a.Mode == "crawl" && a.Fresh) {
		m, err = appmap.Load(path)
		if err != nil && !(a.Mode == "crawl" && errors.Is(err, os.ErrNotExist)) {
			if errors.Is(err, os.ErrNotExist) {
				return fail(2, "no map at %s: run tb map first", path)
			}
			return fail(2, "%v", err)
		}
	}
	if m != nil && (m.App != app || m.Platform != platform) {
		return fail(2, "%s maps %s on %s, not %s on %s: pass --map or --fresh", path, m.App, m.Platform, app, platform)
	}
	denyPat, allowPat := a.Deny, a.Allow
	inherited := ""
	for _, old := range []*appmap.Map{m, before} {
		if old != nil && denyPat == "" && old.Deny != "" {
			denyPat = old.Deny
			inherited += fmt.Sprintf("note: using the deny list saved with the map, %q (--deny default for the built-in one)\n", old.Deny)
		}
		if old != nil && allowPat == "" && old.Allow != "" {
			allowPat = old.Allow
			inherited += fmt.Sprintf("note: using the allow list saved with the map, %q (--allow default for none)\n", old.Allow)
		}
	}
	if denyPat == "default" {
		denyPat = ""
	}
	if allowPat == "default" {
		allowPat = ""
	}
	deny, err := compileOption("deny", denyPat)
	if err != nil {
		return fail(2, "%v", err)
	}
	allow, err := compileOption("allow", allowPat)
	if err != nil {
		return fail(2, "%v", err)
	}
	opt := appmap.Options{Sleep: mapSleep, MaxDepth: a.MaxDepth, MaxScreens: a.MaxScreens, MaxActions: a.MaxActions, Deny: deny, Allow: allow,
		Back: d.Info.Platform == device.Android && !a.NoBack}
	if a.Seconds > 0 {
		opt.Deadline = time.Now().Add(time.Duration(a.Seconds) * time.Second)
	}
	switch a.Inputs {
	case "":
	case "auto":
		opt.Inputs = appmap.AutoInputs()
	default:
		file := a.Inputs
		if !filepath.IsAbs(file) {
			file = filepath.Join(req.Cwd, file)
		}
		if opt.Inputs, err = appmap.LoadInputs(file); err != nil {
			return fail(2, "%v", err)
		}
	}
	if !a.JSON {
		opt.Progress = func(line string) { send(daemon.Response{OK: true, Text: line + "\n"}) }
	}

	if m != nil {
		d.hideSecretsIn(m)
	}
	switch a.Mode {
	case "where":
		l, err := dev.Read(ctx)
		if err != nil {
			return fail(1, "%v", err)
		}
		place := m.Where(l)
		resp := daemon.Response{OK: true, Text: place.Text()}
		resp.JSON, _ = json.Marshal(place)
		return resp
	case "go":
		target, err := m.Resolve(a.Screen)
		if err != nil {
			return fail(2, "%v", err)
		}
		c := appmap.NewCrawler(m, dev, opt)
		if err := c.GoTo(ctx, target); err != nil {
			return fail(1, "could not reach %q: %v", target.Names.Display, err)
		}
		return daemon.Response{OK: true, Text: fmt.Sprintf("on %s %q\n", target.ID, target.Names.Display)}
	case "check":
		return checkAnswer(appmap.NewCrawler(m, dev, opt).Check(ctx))
	}

	kept := ""
	if m != nil && (a.StartFlow != "" || a.ClearState) {
		kept = "note: the saved map keeps its start (" + strings.Join(m.Start, ", ") + "); --start-flow and --clear-state apply to a new one: pass --fresh\n"
	}
	if m == nil {
		launch := "launchApp"
		if a.ClearState {
			launch = "launchApp: {clearState: true}"
		}
		start := []string{launch}
		if a.StartFlow != "" {
			file := a.StartFlow
			if !filepath.IsAbs(file) {
				file = filepath.Join(req.Cwd, file)
			}
			if _, err := os.Stat(file); err != nil {
				return fail(2, "--start-flow: %v", err)
			}
			rel, err := filepath.Rel(req.Cwd, file)
			mapRel, merr := filepath.Rel(req.Cwd, path)
			if err == nil && merr == nil && !strings.HasPrefix(rel, "..") && !strings.HasPrefix(mapRel, "..") {
				file = rel
			}
			quoted, _ := json.Marshal(file)
			start = append(start, "runFlow: "+string(quoted))
		}
		m = appmap.New(app, platform, start)
	}
	m.Deny, m.Allow = denyPat, allowPat
	if a.Shots != "" {
		dir := a.Shots
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(req.Cwd, dir)
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fail(2, "--shots: %v", err)
		}
		opt.Shot = func(sc *appmap.Screen) {
			if file, err := s.saveShotTo(ctx, d, 0, filepath.Join(dir, sc.ID+".png"), false); err == nil {
				sc.Shot = file
			}
		}
	}
	d.hideSecretsIn(m)
	saved := false
	keep := func(m *appmap.Map) {
		onDisk := map[string]bool{}
		if disk, err := appmap.Load(path); err == nil && (!a.Fresh || saved) {
			m.TakeGivenNames(disk)
			for _, s := range disk.Screens {
				onDisk[s.ID] = true
			}
		}
		if before != nil {
			m.KeepNames(before, onDisk)
		}
		saved = true
	}
	opt.Checkpoint = func(m *appmap.Map) {
		m.Finish()
		keep(m)
		m.Save(path)
	}
	c := appmap.NewCrawler(m, dev, opt)
	crawlErr := c.Crawl(ctx)
	keep(m)
	if len(m.Screens) > 0 {
		if err := m.Save(path); err != nil {
			return fail(1, "%v", err)
		}
	}
	if crawlErr != nil {
		return fail(1, "%v", crawlErr)
	}
	text := inherited + kept + m.Headline() + "\n"
	if why := c.Stopped(); why != "" {
		text += "stopped early: " + why + " (run tb map again to continue)\n"
	}
	text += fmt.Sprintf("%d actions in %.0f s, %d returns by relaunch\n", m.Stats.Actions, m.Stats.Seconds, m.Stats.Restores)
	if lines := m.Denied(); len(lines) > 0 {
		text += "not tapped, on the deny list (--allow RE to tap them):\n  " + strings.Join(lines, "\n  ") + "\n"
	}
	text += "saved " + path + "\n"
	resp := daemon.Response{OK: true, Text: text}
	if a.JSON {
		resp.JSON, _ = json.Marshal(struct {
			File    string        `json:"file"`
			Stopped string        `json:"stopped,omitempty"`
			Screens int           `json:"screens"`
			Edges   int           `json:"edges"`
			Stats   appmap.Stats  `json:"stats"`
			Summary []screenBrief `json:"summary"`
		}{path, c.Stopped(), len(m.Screens), len(m.Edges), m.Stats, briefs(m)})
	}
	return resp
}

func checkAnswer(rep *appmap.CheckReport) daemon.Response {
	resp := daemon.Response{OK: rep.Passed(), Text: rep.Text()}
	if !rep.Passed() {
		resp.Exit = 1
	}
	resp.JSON, _ = json.Marshal(rep)
	return resp
}

type screenBrief struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Aliases []string `json:"aliases,omitempty"`
}

func briefs(m *appmap.Map) []screenBrief {
	out := []screenBrief{}
	for _, s := range m.Screens {
		out = append(out, screenBrief{s.ID, s.Names.Display, s.Kind, s.Names.Aliases})
	}
	return out
}
