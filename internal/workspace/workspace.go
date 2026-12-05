package workspace

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf16"

	"gopkg.in/yaml.v3"

	"github.com/elforama/testbuddy/internal/flow"
	"github.com/elforama/testbuddy/internal/legacy"
)

type Config struct {
	Flows          []string
	IncludeTags    []string
	ExcludeTags    []string
	FlowsOrder     []string
	ContinueOnFail bool
	TestOutputDir  string
	Path           string
}

var workspaceKeys = map[string]bool{"flows": true, "includeTags": true, "excludeTags": true, "executionOrder": true,
	"baselineBranch": true, "notifications": true, "disableRetries": true, "platform": true, "testOutputDir": true, "local": true}

func stringList(n *yaml.Node) []string {
	if n == nil {
		return nil
	}
	if n.Kind == yaml.ScalarNode {
		if n.Value == "" {
			return nil
		}
		var out []string
		for _, s := range strings.Split(n.Value, ",") {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	var out []string
	for _, c := range n.Content {
		out = append(out, c.Value)
	}
	return out
}

func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c := &Config{Flows: []string{"*"}, ContinueOnFail: true, Path: path}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return c, nil
	}
	m := doc.Content[0]
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i].Value, m.Content[i+1]
		switch k {
		case "flows":
			if l := stringList(v); len(l) > 0 {
				c.Flows = l
			}
		case "includeTags":
			c.IncludeTags = stringList(v)
		case "excludeTags":
			c.ExcludeTags = stringList(v)
		case "testOutputDir":
			c.TestOutputDir = v.Value
		case "executionOrder":
			for j := 0; j+1 < len(v.Content); j += 2 {
				switch v.Content[j].Value {
				case "flowsOrder":
					c.FlowsOrder = stringList(v.Content[j+1])
				case "continueOnFailure":
					var b bool
					if err := v.Content[j+1].Decode(&b); err == nil {
						c.ContinueOnFail = b
					}
				}
			}
		default:
			if !workspaceKeys[k] {
				fmt.Fprintf(os.Stderr, "warning: %s: unknown workspace key %q\n", path, k)
			}
		}
	}
	return c, nil
}

type Plan struct {
	Flows          []*flow.Flow
	Sequential     int
	ContinueOnFail bool
	Config         *Config
}

type Options struct {
	ConfigPath  string
	IncludeTags []string
	ExcludeTags []string
}

func Build(paths []string, o Options) (*Plan, error) {
	if len(paths) == 0 {
		return nil, fmt.Errorf("give a flow file or a folder of flows")
	}
	var cfg *Config
	if o.ConfigPath != "" {
		c, err := LoadConfig(o.ConfigPath)
		if err != nil {
			return nil, err
		}
		cfg = c
	}
	if len(paths) == 1 {
		if st, err := os.Stat(paths[0]); err == nil && !st.IsDir() {
			f, err := flow.ParseFile(paths[0])
			if err != nil {
				return nil, err
			}
			return &Plan{Flows: []*flow.Flow{f}, Config: cfg, ContinueOnFail: true}, nil
		}
	}
	files, cfg, err := discover(paths, cfg)
	if err != nil {
		return nil, err
	}
	include, exclude := o.IncludeTags, o.ExcludeTags
	if cfg != nil {
		include = append(include, cfg.IncludeTags...)
		exclude = append(exclude, cfg.ExcludeTags...)
	}
	var flows []*flow.Flow
	for _, file := range files {
		f, err := flow.ParseFile(file)
		if err != nil {
			return nil, err
		}
		if !tagsPass(f.Config.Tags, include, exclude) {
			continue
		}
		flows = append(flows, f)
	}
	if len(flows) == 0 {
		return nil, fmt.Errorf("no flows to run in %s", strings.Join(paths, ", "))
	}
	plan := &Plan{Flows: flows, Config: cfg, ContinueOnFail: true}
	if cfg != nil && len(cfg.FlowsOrder) > 0 {
		plan.ContinueOnFail = cfg.ContinueOnFail
		byName := map[string]*flow.Flow{}
		for _, f := range flows {
			byName[f.Name()] = f
		}
		var ordered []*flow.Flow
		for _, name := range cfg.FlowsOrder {
			f, ok := byName[name]
			if !ok {
				if len(ordered) == 0 {
					return nil, fmt.Errorf("could not find flow %q needed for executionOrder", name)
				}
				break
			}
			ordered = append(ordered, f)
		}
		used := map[*flow.Flow]bool{}
		for _, f := range ordered {
			used[f] = true
		}
		rest := ordered
		for _, f := range flows {
			if !used[f] {
				rest = append(rest, f)
			}
		}
		plan.Flows = rest
		plan.Sequential = len(ordered)
	}
	return plan, nil
}

func Files(paths []string) ([]string, error) {
	files, _, err := discover(paths, nil)
	return files, err
}

func discover(paths []string, cfg *Config) ([]string, *Config, error) {
	var files []string
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			return nil, nil, err
		}
		if !st.IsDir() {
			files = append(files, p)
			continue
		}
		if cfg == nil {
			for _, name := range []string{"config.yaml", "config.yml"} {
				cp := filepath.Join(p, name)
				if _, err := os.Stat(cp); err == nil {
					c, err := LoadConfig(cp)
					if err != nil {
						return nil, nil, err
					}
					cfg = c
					break
				}
			}
		}
		globs := []string{"*"}
		if cfg != nil {
			globs = cfg.Flows
		}
		found, err := glob(p, globs, cfg)
		if err != nil {
			return nil, nil, err
		}
		files = append(files, found...)
	}
	var unique []string
	seen := map[string]bool{}
	for _, file := range files {
		abs, _ := filepath.Abs(file)
		if !seen[abs] {
			seen[abs] = true
			unique = append(unique, file)
		}
	}
	return unique, cfg, nil
}

func tagsPass(tags, include, exclude []string) bool {
	has := func(list []string) bool {
		for _, t := range tags {
			for _, w := range list {
				if t == w {
					return true
				}
			}
		}
		return false
	}
	if len(include) > 0 && !has(include) {
		return false
	}
	return !has(exclude)
}

func glob(dir string, patterns []string, cfg *Config) ([]string, error) {
	var inc, exc []string
	for _, p := range patterns {
		if strings.HasPrefix(p, "!") {
			exc = append(exc, p[1:])
		} else {
			inc = append(inc, p)
		}
	}
	if len(inc) == 0 {
		return nil, fmt.Errorf("the workspace flows list has only exclusions")
	}
	root := dir
	if st, err := os.Lstat(dir); err == nil && st.Mode()&os.ModeSymlink != 0 {
		root = dir + string(filepath.Separator)
	}
	var out []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && strings.HasPrefix(d.Name(), ".") && d.Name() != ".tb" && d.Name() != legacy.FlowsFolder() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		rel = filepath.ToSlash(rel)
		ok := false
		for _, p := range inc {
			if globMatch(p, rel) {
				ok = true
				break
			}
		}
		for _, p := range exc {
			if globMatch(p, rel) {
				ok = false
			}
		}
		if ok && isFlowFile(path, cfg) {
			out = append(out, path)
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

func globMatch(pattern, path string) bool {
	return matchSegs(strings.Split(pattern, "/"), strings.Split(path, "/"))
}

func matchSegs(pat, segs []string) bool {
	if len(pat) == 0 {
		return len(segs) == 0
	}
	if pat[0] == "**" {
		for i := 0; i <= len(segs); i++ {
			if matchSegs(pat[1:], segs[i:]) {
				return true
			}
		}
		return false
	}
	if len(segs) == 0 {
		return false
	}
	if ok, _ := filepath.Match(pat[0], segs[0]); !ok {
		return false
	}
	return matchSegs(pat[1:], segs[1:])
}

func isFlowFile(path string, cfg *Config) bool {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".yaml" && ext != ".yml" {
		return false
	}
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if base == "config" {
		return false
	}
	if cfg != nil {
		if a, _ := filepath.Abs(cfg.Path); a != "" {
			if b, _ := filepath.Abs(path); a == b {
				return false
			}
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	data = decodeBOM(data)
	if !bytes.Contains(data, []byte("\n---")) && !bytes.HasPrefix(data, []byte("---")) {
		return false
	}
	return true
}

func decodeBOM(data []byte) []byte {
	switch {
	case bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}):
		return data[3:]
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
		return decodeUTF16(data[2:], binary.LittleEndian)
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		return decodeUTF16(data[2:], binary.BigEndian)
	}
	return data
}

func decodeUTF16(data []byte, order binary.ByteOrder) []byte {
	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = order.Uint16(data[2*i:])
	}
	return []byte(string(utf16.Decode(units)))
}
