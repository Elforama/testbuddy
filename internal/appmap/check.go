package appmap

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/elforama/testbuddy/internal/look"
)

type CheckLine struct {
	From   string `json:"from"`
	Action string `json:"action"`
	Want   string `json:"want"`
	Got    string `json:"got,omitempty"`
	Result string `json:"result"`
	Error  string `json:"error,omitempty"`
}

type CheckReport struct {
	OK          int         `json:"ok"`
	Changed     int         `json:"changed"`
	Failed      int         `json:"failed"`
	Unreachable int         `json:"unreachable"`
	Lines       []CheckLine `json:"lines"`
	Stopped     string      `json:"stopped,omitempty"`
}

func (r *CheckReport) Passed() bool {
	return r.Changed+r.Failed+r.Unreachable == 0 && r.Stopped == ""
}

func (r *CheckReport) Text() string {
	var b strings.Builder
	for _, l := range r.Lines {
		if l.Result == "ok" {
			continue
		}
		switch l.Result {
		case "changed":
			fmt.Fprintf(&b, "changed  %s: %s now leads to %s, not %s\n", l.From, l.Action, l.Got, l.Want)
		case "failed":
			fmt.Fprintf(&b, "failed   %s: %s: %s\n", l.From, l.Action, firstLine(l.Error))
		case "unreachable":
			fmt.Fprintf(&b, "lost     %s: %s\n", l.From, firstLine(l.Error))
		}
	}
	fmt.Fprintf(&b, "%d edges ok, %d changed, %d failed, %d screens not reached\n", r.OK, r.Changed, r.Failed, r.Unreachable)
	if r.Stopped != "" {
		fmt.Fprintf(&b, "stopped early: %s; the edges after it were not checked\n", r.Stopped)
	}
	return b.String()
}

func (c *Crawler) Check(ctx context.Context) *CheckReport {
	rep := &CheckReport{}
	m := c.Map
	c.at = nil
	for _, s := range m.Screens {
		switch {
		case ctx.Err() != nil:
			rep.Stopped = "stopped"
		case !c.Opt.Deadline.IsZero() && time.Now().After(c.Opt.Deadline):
			rep.Stopped = "the time budget ran out"
		}
		if rep.Stopped != "" {
			break
		}
		if s.Kind == KindExternal {
			continue
		}
		edges := m.EdgesFrom(s.ID)
		if len(edges) == 0 && s.Depth > 0 {
			continue
		}
		lost := false
		for _, e := range edges {
			if ctx.Err() != nil {
				rep.Stopped = "stopped"
				break
			}
			want := m.Screen(e.To)
			if want == nil || lost || e.Kind == "back" {
				continue
			}
			line := CheckLine{From: s.Names.Display, Action: e.Label, Want: want.Names.Display}
			if err := c.goTo(ctx, s); err != nil {
				if ctx.Err() != nil {
					rep.Stopped = "stopped"
					break
				}
				lost = true
				rep.Unreachable++
				rep.Lines = append(rep.Lines, CheckLine{From: s.Names.Display, Result: "unreachable", Error: err.Error()})
				c.say("lost %s: %v", s.Names.Display, firstLine(err.Error()))
				continue
			}
			run := append([]string(nil), e.Steps...)
			if e.Kind != "back" {
				run[len(run)-1] = withTimeout(run[len(run)-1], c.Opt.TapTimeout)
			}
			c.at = nil
			if err := c.Dev.Run(ctx, run); err != nil {
				if ctx.Err() != nil {
					rep.Stopped = "stopped"
					break
				}
				line.Result, line.Error = "failed", err.Error()
				rep.Failed++
				rep.Lines = append(rep.Lines, line)
				c.say("failed %s: %s", s.Names.Display, e.Label)
				continue
			}
			l, v, err := c.read(ctx)
			for try := 0; try < 7 && err == nil && ctx.Err() == nil; try++ {
				if want.Kind == KindExternal && m.isExternal(l) {
					break
				}
				if want.Kind != KindExternal && !m.isExternal(l) && m.ScoreView(want, v) >= ExpectedScreen {
					break
				}
				c.Opt.Sleep(ctx, 400*time.Millisecond)
				l, v, err = c.read(ctx)
			}
			if ctx.Err() != nil {
				rep.Stopped = "stopped"
				break
			}
			if err != nil {
				line.Result, line.Error = "failed", err.Error()
				rep.Failed++
				rep.Lines = append(rep.Lines, line)
				continue
			}
			got := "an unknown screen"
			same := false
			switch {
			case m.isExternal(l):
				got = "outside the app (" + l.App + ")"
				same = want.Kind == KindExternal && want.Route == l.App
			case m.ScoreView(want, v) >= ExpectedScreen && want.Kind != KindExternal:
				best := m.Match(v)
				same = best.Screen == want || best.Score-m.ScoreView(want, v) < 0.1
				if !same {
					got = best.Screen.Names.Display
				}
			default:
				if best := m.Match(v); best.Screen != nil && best.Score >= SameScreen {
					got = best.Screen.Names.Display
				}
			}
			if same {
				line.Result = "ok"
				rep.OK++
				if want.Kind != KindExternal {
					c.at, c.top = want, want == s && len(e.Steps) == 1
				}
			} else {
				line.Result, line.Got = "changed", got
				rep.Changed++
				c.say("changed %s: %s leads to %s, not %s", s.Names.Display, e.Label, got, want.Names.Display)
			}
			rep.Lines = append(rep.Lines, line)
		}
	}
	if ctx.Err() != nil && rep.Stopped == "" {
		rep.Stopped = "stopped"
	}
	return rep
}

type Place struct {
	Screen string  `json:"screen,omitempty"`
	ID     string  `json:"id,omitempty"`
	Score  float64 `json:"score"`
	Known  bool    `json:"known"`
	Next   string  `json:"next,omitempty"`
	NextAt float64 `json:"nextScore,omitempty"`
}

func (p Place) Text() string {
	switch {
	case p.Known:
		return fmt.Sprintf("%s %q (%.0f%%)\n", p.ID, p.Screen, p.Score*100)
	case p.Screen != "":
		return fmt.Sprintf("unknown screen; the closest is %s %q (%.0f%%)\n", p.ID, p.Screen, p.Score*100)
	}
	return "unknown screen\n"
}

func (m *Map) Where(l *look.Listing) Place {
	if m.isExternal(l) {
		return Place{Screen: "outside the app (" + l.App + ")"}
	}
	got := m.Locate(l)
	p := Place{Score: got.Score}
	if got.Screen != nil {
		p.Screen, p.ID = got.Screen.Names.Display, got.Screen.ID
		p.Known = got.Score >= SameScreen
	}
	if got.Next != nil {
		p.Next, p.NextAt = got.Next.Names.Display, got.NextAt
	}
	return p
}
