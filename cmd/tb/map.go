package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/elforama/testbuddy/internal/appmap"
	"github.com/elforama/testbuddy/internal/flow"
)

const mapUsage = `tb map: learn an app's screens once, then find, reach and check them by name

Map (drives the device; safe to stop and run again, it continues where it stopped and
retries what failed):
  tb map [-d DEVICE] [--app ID] [options]
      --time 10m            stop after this long (also --max-depth N, --max-screens N, --max-actions N)
      --start-flow F.yaml   run this flow after launch (sign in) before mapping
      --clear-state         launch with cleared app data each time it returns to the start
      --inputs FILE|auto    fill fields so forms can be passed: a YAML map of field pattern
                            (id, hint or label) to value, or "auto" for a sample of the
                            field's type (email, phone, number, url, date, password, text),
                            with a random part so no two are the same.
                            Write a secret as ${NAME}: it is read from the environment and
                            the map keeps only ${NAME}
      --deny RE, --allow RE actions never tapped / tapped anyway, by label (by id for an icon
                            with no words). By default a label that starts with delete,
                            remove, pay, buy, send, sign out, reset or the like, or a short one
                            with that word anywhere ("Yes, delete"), is not tapped, even disabled.
                            The map keeps them: later runs for the app use them unless given
                            again; "default" goes back to the built-in list (deny) or none (allow)
      --shots DIR           save a screenshot of each new screen there, named by screen id
      --fresh               start a new map instead of continuing the saved one; names and
                            aliases given to its screens carry over to the same screens
      --map FILE            the map file (default .tb/map/<app>-<platform>.json)

Read the map (no device):
  tb map show [SCREEN] [--edges] [--html [FILE]] [--json]
  tb map find <words>                    screens by name, or by an element they hold
  tb map name <NAME> --screen SCREEN     give a screen a name of your own
  tb map alias <NAME>[, NAME...] --screen SCREEN [--remove]
                                         other names that find a screen; show lists them
  tb map path <SCREEN> [--from SCREEN] [-o flow.yaml]
                                         a flow from launch to the screen
  tb map leads <ACTION> --to SCREEN [--on SCREEN] [-o flow.yaml]
                                         does the action lead there? Writes the flow that proves it
  tb map diff <old.json> <new.json>      screens, actions and links added, removed or moved
  tb map cover <flows...>                which mapped screens the flows reach

Use the map on a device:
  tb map where [-d DEVICE]               the screen the device is on
  tb map go <SCREEN> [-d DEVICE]         take the device to a screen
  tb map check [-d DEVICE]               walk every link again and report what changed
  where, go and check use the session's app, else the app of the map (--map, or the only one
  here); a crawl needs --app or a session opened with one. --no-wait fails at once when the
  device is busy with another command, as for tb do
  path and leads take --run [-d DEVICE] to run the flow they wrote

SCREEN is a screen's name, any of its other names, or its id (s12). When a name fits several
screens, or none, the command lists the candidates (id, name, aliases, three of its buttons),
closest first, and exits with 2: use the id, then tb map alias so the name finds it next time.
`

var mapFlags = []flagSpec{
	{[]string{"device", "d"}, textFlag}, {[]string{"platform", "p"}, textFlag}, {[]string{"app", "a"}, textFlag},
	{[]string{"map"}, textFlag}, {[]string{"json"}, boolFlag}, {[]string{"help", "h"}, boolFlag},
	{[]string{"time"}, textFlag}, {[]string{"max-depth"}, intFlag}, {[]string{"max-screens"}, intFlag},
	{[]string{"max-actions"}, intFlag}, {[]string{"start-flow"}, textFlag}, {[]string{"clear-state"}, boolFlag},
	{[]string{"inputs"}, textFlag}, {[]string{"shots"}, textFlag}, {[]string{"deny"}, textFlag}, {[]string{"allow"}, textFlag},
	{[]string{"fresh"}, boolFlag}, {[]string{"no-back"}, boolFlag}, {[]string{"edges"}, boolFlag},
	{[]string{"html"}, boolFlag}, {[]string{"screen"}, textFlag}, {[]string{"from"}, textFlag},
	{[]string{"to"}, textFlag}, {[]string{"on"}, textFlag}, {[]string{"output", "o"}, textFlag},
	{[]string{"run"}, boolFlag}, {[]string{"remove"}, boolFlag}, noWaitFlag,
}

func seconds(text string) (int, error) {
	if text == "" {
		return 0, nil
	}
	if n, err := strconv.Atoi(text); err == nil {
		return n, nil
	}
	d, err := time.ParseDuration(text)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("--time takes a duration such as 10m or 90s, not %q", text)
	}
	return int(d.Seconds()), nil
}

func findMap(a *args) (string, *appmap.Map, error) {
	if file := a.str("map"); file != "" {
		m, err := appmap.Load(file)
		return file, m, err
	}
	files, _ := filepath.Glob(filepath.Join(".tb", "map", "*.json"))
	type found struct {
		file string
		m    *appmap.Map
	}
	var maps []found
	var bad []string
	for _, f := range files {
		m, err := appmap.Load(f)
		if err != nil {
			bad = append(bad, fmt.Sprintf("%s: %v", f, err))
			continue
		}
		if p := a.str("platform"); p != "" && m.Platform != p {
			continue
		}
		if app := a.str("app"); app != "" && m.App != app {
			continue
		}
		maps = append(maps, found{f, m})
	}
	switch len(maps) {
	case 0:
		if len(bad) > 0 {
			return "", nil, fmt.Errorf("no map here could be read:\n  %s", strings.Join(bad, "\n  "))
		}
		return "", nil, errors.New("no map here (.tb/map): run tb map first, or pass --map FILE")
	case 1:
		return maps[0].file, maps[0].m, nil
	}
	var names []string
	for _, f := range maps {
		names = append(names, f.file)
	}
	sort.Strings(names)
	return "", nil, fmt.Errorf("several maps here: pick one with --map, -p or --app:\n  %s", strings.Join(names, "\n  "))
}

func mapFail(err error) int {
	fmt.Fprintln(os.Stderr, err)
	var amb *appmap.Ambiguous
	if errors.As(err, &amb) {
		return 2
	}
	return 1
}

func printJSON(v any) {
	data, _ := json.MarshalIndent(v, "", " ")
	fmt.Println(string(data))
}

func cmdMap(argv []string) int {
	a, err := parseArgs(argv, mapFlags...)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if a.flag("help") {
		fmt.Print(mapUsage)
		return 0
	}
	sub := ""
	if len(a.pos) > 0 {
		switch a.pos[0] {
		case "show", "find", "name", "alias", "path", "leads", "diff", "cover", "where", "go", "check", "help":
			sub = a.pos[0]
			a.pos = a.pos[1:]
		}
	}
	switch sub {
	case "help":
		fmt.Print(mapUsage)
		return 0
	case "":
		if len(a.pos) > 0 {
			fmt.Fprintf(os.Stderr, "unknown tb map command %q\n\n%s", a.pos[0], mapUsage)
			return 2
		}
		return mapCrawl(a)
	case "where", "go", "check":
		return mapOnDevice(sub, a)
	case "diff":
		return mapDiff(a)
	}
	file, m, err := findMap(a)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	switch sub {
	case "show":
		return mapShow(a, file, m)
	case "find":
		return mapFind(a, m)
	case "name":
		return mapName(a, file, m)
	case "alias":
		return mapAlias(a, file, m)
	case "path":
		return mapPathCmd(a, m)
	case "leads":
		return mapLeads(a, m)
	case "cover":
		return mapCover(a, m)
	}
	return 2
}

func deviceArgs(a *args) map[string]any {
	req := map[string]any{"device": a.str("device"), "platform": a.str("platform"), "app": a.str("app")}
	if file := a.str("map"); file != "" {
		abs, err := filepath.Abs(file)
		if err == nil {
			file = abs
		}
		req["file"] = file
	}
	if a.flag("json") {
		req["json"] = true
	}
	return req
}

func mapCrawl(a *args) int {
	secs, err := seconds(a.str("time"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	req := deviceArgs(a)
	req["mode"] = "crawl"
	req["seconds"] = secs
	req["maxDepth"] = a.num("max-depth", 0)
	req["maxScreens"] = a.num("max-screens", 0)
	req["maxActions"] = a.num("max-actions", 0)
	req["startFlow"] = a.str("start-flow")
	req["clearState"] = a.flag("clear-state")
	req["inputs"] = a.str("inputs")
	noWait(a, req)
	if file := a.str("inputs"); file != "" && file != "auto" {
		data, err := os.ReadFile(file)
		if err != nil {
			fmt.Fprintln(os.Stderr, "--inputs:", err)
			return 2
		}
		secrets, err := secretsNamedIn(string(data))
		if err != nil {
			fmt.Fprintf(os.Stderr, "--inputs %s: %v\n", file, err)
			return 2
		}
		req["secrets"] = secrets
	}
	if err := addMapSecrets(a, req); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	req["shots"] = a.str("shots")
	req["deny"] = a.str("deny")
	req["allow"] = a.str("allow")
	req["fresh"] = a.flag("fresh")
	req["noBack"] = a.flag("no-back")
	return callDaemon("map", req)
}

func onDeviceRequest(mode string, a *args) map[string]any {
	req := deviceArgs(a)
	req["mode"] = mode
	noWait(a, req)
	if mode == "go" {
		req["screen"] = strings.Join(a.pos, " ")
	}
	return req
}

var secretRef = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

func secretsNamedIn(text string) (map[string]string, error) {
	secrets := map[string]string{}
	for _, m := range secretRef.FindAllStringSubmatch(text, -1) {
		v, ok := os.LookupEnv(m[1])
		if !ok {
			return nil, fmt.Errorf("${%s} is not set in the environment", m[1])
		}
		secrets[m[1]] = v
	}
	return secrets, nil
}

func addMapSecrets(a *args, req map[string]any) error {
	files := []string{a.str("map")}
	if files[0] == "" {
		files, _ = filepath.Glob(filepath.Join(".tb", "map", "*.json"))
	}
	var steps []string
	for _, f := range files {
		m, err := appmap.Load(f)
		if err != nil || (a.str("app") != "" && m.App != a.str("app")) {
			continue
		}
		for _, e := range m.Edges {
			steps = append(steps, e.Steps...)
		}
		for _, s := range m.Screens {
			steps = append(steps, s.Path...)
			for _, act := range s.Actions {
				steps = append(steps, act.Reach...)
			}
		}
	}
	secrets, err := secretsNamedIn(strings.Join(steps, "\n"))
	if err != nil {
		return fmt.Errorf("the map's steps use %v", err)
	}
	have, _ := req["secrets"].(map[string]string)
	if have == nil {
		have = map[string]string{}
	}
	for k, v := range secrets {
		have[k] = v
	}
	req["secrets"] = have
	return nil
}

func mapOnDevice(mode string, a *args) int {
	if mode == "go" && len(a.pos) == 0 {
		fmt.Fprintln(os.Stderr, "usage: tb map go <SCREEN> [-d DEVICE]")
		return 2
	}
	req := onDeviceRequest(mode, a)
	if err := addMapSecrets(a, req); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	return callDaemon("map", req)
}

func mapShow(a *args, file string, m *appmap.Map) int {
	if a.flag("html") {
		out := strings.TrimSuffix(file, ".json") + ".html"
		if o := a.str("output"); o != "" {
			out = o
		}
		if len(a.pos) > 0 {
			out = a.pos[0]
			if len(a.pos) > 1 || !strings.HasSuffix(strings.ToLower(out), ".html") {
				fmt.Fprintf(os.Stderr, "--html writes the whole map to a page: give a FILE ending in .html, not %q (tb map show SCREEN without --html shows one screen)\n", strings.Join(a.pos, " "))
				return 2
			}
		}
		if err := os.WriteFile(out, []byte(m.HTML()), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Println(out)
		return 0
	}
	if len(a.pos) > 0 {
		s, err := m.Resolve(strings.Join(a.pos, " "))
		if err != nil {
			return mapFail(err)
		}
		if a.flag("json") {
			printJSON(s)
			return 0
		}
		fmt.Print(m.Detail(s))
		return 0
	}
	if a.flag("json") {
		type edge struct {
			From  string `json:"from"`
			To    string `json:"to"`
			Label string `json:"label"`
			Kind  string `json:"kind"`
		}
		type screen struct {
			ID     string   `json:"id"`
			Name   string   `json:"name"`
			Names  []string `json:"names"`
			Alias  []string `json:"aliases,omitempty"`
			Kind   string   `json:"kind"`
			Parent string   `json:"parent,omitempty"`
			Depth  int      `json:"depth"`
			Anchor string   `json:"anchor,omitempty"`
		}
		out := struct {
			File     string   `json:"file"`
			App      string   `json:"app"`
			Platform string   `json:"platform"`
			Screens  []screen `json:"screens"`
			Edges    []edge   `json:"edges"`
		}{File: file, App: m.App, Platform: m.Platform}
		for _, s := range m.Screens {
			out.Screens = append(out.Screens, screen{s.ID, s.Names.Display, s.Names.All(), s.Names.Aliases, s.Kind, s.Parent, s.Depth, s.Anchor})
		}
		for _, e := range m.Edges {
			out.Edges = append(out.Edges, edge{e.From, e.To, e.Label, e.Kind})
		}
		printJSON(out)
		return 0
	}
	fmt.Print(m.Summary(a.flag("edges")))
	return 0
}

func mapFind(a *args, m *appmap.Map) int {
	if len(a.pos) == 0 {
		fmt.Fprintln(os.Stderr, "usage: tb map find <words>")
		return 2
	}
	hits := m.Find(strings.Join(a.pos, " "))
	if a.flag("json") {
		if hits == nil {
			hits = []appmap.Hit{}
		}
		printJSON(hits)
	} else {
		for _, h := range hits {
			fmt.Printf("%-4s %-40s %3.0f%%  %s\n", h.ID, h.Name, h.Score*100, h.Why)
		}
	}
	if len(hits) == 0 {
		fmt.Fprintln(os.Stderr, "nothing in the map matches")
		return 1
	}
	return 0
}

func mapName(a *args, file string, m *appmap.Map) int {
	if len(a.pos) == 0 || a.str("screen") == "" {
		fmt.Fprintln(os.Stderr, "usage: tb map name <NAME> --screen SCREEN")
		return 2
	}
	s, err := m.Resolve(a.str("screen"))
	if err != nil {
		return mapFail(err)
	}
	name := strings.Join(a.pos, " ")
	given := []string{name}
	for _, g := range s.Names.Given {
		if !strings.EqualFold(g, name) {
			given = append(given, g)
		}
	}
	s.Names.Given = given
	m.Rename()
	if err := m.Save(file); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("%s is now %q\n", s.ID, s.Names.Display)
	return 0
}

func mapAlias(a *args, file string, m *appmap.Map) int {
	var names []string
	for _, n := range strings.Split(strings.Join(a.pos, " "), ",") {
		if n = strings.TrimSpace(n); n != "" {
			names = append(names, n)
		}
	}
	if len(names) == 0 || a.str("screen") == "" {
		fmt.Fprintln(os.Stderr, "usage: tb map alias <NAME>[, NAME...] --screen SCREEN [--remove]")
		return 2
	}
	s, err := m.Resolve(a.str("screen"))
	if err != nil {
		return mapFail(err)
	}
	var changed []string
	if a.flag("remove") {
		changed = s.RemoveAliases(names)
	} else if changed, err = m.AddAliases(s, names); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if len(changed) > 0 {
		if err := m.Save(file); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	aliases := "none"
	if len(s.Names.Aliases) > 0 {
		aliases = strings.Join(s.Names.Aliases, ", ")
	}
	fmt.Printf("%s %s: aliases %s\n", s.ID, s.Names.Display, aliases)
	return 0
}

func emitFlow(a *args, m *appmap.Map, name, yaml string, steps []appmap.FlowStep) int {
	out := a.str("output")
	if out != "" {
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		if err := os.WriteFile(out, []byte(yaml), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		if !a.flag("json") {
			fmt.Printf("wrote %s\n", out)
		}
	} else if !a.flag("json") && !a.flag("run") {
		fmt.Print(yaml)
	}
	if !a.flag("run") {
		return 0
	}
	var lines []string
	for _, s := range steps {
		lines = append(lines, "- "+s.Text)
	}
	secrets, err := secretsNamedIn(strings.Join(lines, "\n"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	req := map[string]any{"device": a.str("device"), "platform": a.str("platform"), "app": m.App,
		"commands": strings.Join(lines, "\n") + "\n", "secrets": secrets}
	if a.flag("json") {
		req["json"] = true
	}
	return callDaemon("do", req)
}

func mapPathCmd(a *args, m *appmap.Map) int {
	if len(a.pos) == 0 {
		fmt.Fprintln(os.Stderr, "usage: tb map path <SCREEN> [--from SCREEN] [-o flow.yaml] [--run]")
		return 2
	}
	to, err := m.Resolve(strings.Join(a.pos, " "))
	if err != nil {
		return mapFail(err)
	}
	var edges []*appmap.Edge
	if from := a.str("from"); from != "" {
		start, err := m.Resolve(from)
		if err != nil {
			return mapFail(err)
		}
		lead, err := m.FromLaunch(start)
		if err != nil {
			return mapFail(err)
		}
		rest, err := m.Route(start, to)
		if err != nil {
			return mapFail(err)
		}
		edges = append(lead, rest...)
	} else if edges, err = m.FromLaunch(to); err != nil {
		return mapFail(err)
	}
	name := "Reach " + to.Names.Display
	return emitFlow(a, m, name, m.Flow(name, edges), m.Steps(edges))
}

type leadsResult struct {
	Action  string `json:"action"`
	On      string `json:"on"`
	To      string `json:"to"`
	Leads   bool   `json:"leads"`
	MapSays string `json:"mapSays"`
	Flow    string `json:"flow,omitempty"`
}

func mapLeads(a *args, m *appmap.Map) int {
	if len(a.pos) == 0 || a.str("to") == "" {
		fmt.Fprintln(os.Stderr, "usage: tb map leads <ACTION> --to SCREEN [--on SCREEN] [-o flow.yaml] [--run]")
		return 2
	}
	query := strings.Join(a.pos, " ")
	to, err := m.Resolve(a.str("to"))
	if err != nil {
		return mapFail(err)
	}
	var on *appmap.Screen
	var act *appmap.Action
	if name := a.str("on"); name != "" {
		if on, err = m.Resolve(name); err != nil {
			return mapFail(err)
		}
		if act, err = m.FindAction(on, query); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
	} else {
		type place struct {
			s *appmap.Screen
			a *appmap.Action
		}
		var places, direct []place
		for _, s := range m.Screens {
			if s.Kind == appmap.KindExternal {
				continue
			}
			if got, err := m.FindAction(s, query); err == nil {
				places = append(places, place{s, got})
				if got.To == to.ID {
					direct = append(direct, place{s, got})
				}
			}
		}
		pick := places
		if len(direct) > 0 {
			pick = direct
		}
		switch len(pick) {
		case 0:
			fmt.Fprintf(os.Stderr, "no screen in the map has an action called %q\n", query)
			return 2
		case 1:
			on, act = pick[0].s, pick[0].a
		default:
			var names []string
			for _, p := range pick {
				names = append(names, fmt.Sprintf("%s %q", p.s.ID, p.s.Names.Display))
			}
			fmt.Fprintf(os.Stderr, "%q is on several screens: %s. Say which with --on\n", query, strings.Join(names, ", "))
			return 2
		}
	}
	res := leadsResult{Action: act.Label, On: on.Names.Display, To: to.Names.Display}
	switch act.Status {
	case appmap.StatusDone, appmap.StatusSampled:
		got := m.Screen(act.To)
		res.Leads = got == to
		switch {
		case got == nil:
			res.MapSays = "the map does not say where it leads"
		case res.Leads && act.Status == appmap.StatusSampled:
			res.MapSays = fmt.Sprintf("it leads to %q, judged from the rows like it that were tapped", got.Names.Display)
		case res.Leads:
			res.MapSays = fmt.Sprintf("it leads to %q", got.Names.Display)
		case got == on:
			res.MapSays = "it stays on the same screen"
		default:
			res.MapSays = fmt.Sprintf("it leads to %q", got.Names.Display)
		}
	default:
		res.MapSays = "it was not tapped while mapping (" + act.Status + ")"
	}
	lead, err := m.FromLaunch(on)
	if err != nil {
		return mapFail(err)
	}
	steps := m.Steps(lead)
	for _, r := range act.Reach {
		steps = append(steps, appmap.FlowStep{Text: r})
	}
	steps = append(steps, appmap.FlowStep{Text: "tapOn: " + act.Selector}, appmap.FlowStep{Text: "assertVisible: " + to.Anchor, Assert: true})
	name := fmt.Sprintf("%s on %s leads to %s", act.Label, on.Names.Display, to.Names.Display)
	var b strings.Builder
	head := strings.SplitN(m.Flow(name, nil), "---\n", 2)[0]
	b.WriteString(head + "---\n")
	for _, s := range steps {
		b.WriteString("- " + s.Text + "\n")
	}
	if to.Anchor != "" {
		res.Flow = a.str("output")
	}
	if a.flag("json") && !a.flag("run") {
		printJSON(res)
	} else if !a.flag("json") {
		verdict := "no"
		if res.Leads {
			verdict = "yes"
		}
		fmt.Printf("%s: %q on %q: %s\n", verdict, act.Label, on.Names.Display, res.MapSays)
	}
	if to.Anchor == "" {
		fmt.Fprintf(os.Stderr, "%q has nothing on it that tells it apart from other screens, so no flow can assert it\n", to.Names.Display)
		if res.Leads && !a.flag("run") && a.str("output") == "" {
			return 0
		}
		return 1
	}
	code := emitFlow(a, m, name, b.String(), steps)
	if code != 0 {
		return code
	}
	if !res.Leads && !a.flag("run") {
		return 1
	}
	return 0
}

func mapDiff(a *args) int {
	if len(a.pos) != 2 {
		fmt.Fprintln(os.Stderr, "usage: tb map diff <old.json> <new.json> [--json]")
		return 2
	}
	old, err := appmap.Load(a.pos[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	now, err := appmap.Load(a.pos[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	rep := appmap.Diff(old, now)
	if a.flag("json") {
		printJSON(rep)
	} else {
		fmt.Print(rep.Text())
	}
	if rep.Empty() {
		return 0
	}
	return 1
}

func mapCover(a *args, m *appmap.Map) int {
	if len(a.pos) == 0 {
		fmt.Fprintln(os.Stderr, "usage: tb map cover <flows or folders...> [--json]")
		return 2
	}
	files, err := checkFiles(a.pos)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	var flows []*flow.Flow
	for _, file := range files {
		f, err := flow.ParseFile(file)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		flows = append(flows, f)
	}
	cov := m.Cover(flows)
	if a.flag("json") {
		printJSON(cov)
	} else {
		fmt.Print(cov.Text())
	}
	return 0
}
