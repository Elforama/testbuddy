package web

import (
	"context"
	"errors"
)

type emulation struct {
	offline *bool
	geo     map[string]any
	media   map[string]any
}

func (e emulation) steps() []cdpStep {
	var steps []cdpStep
	if e.offline != nil {
		steps = append(steps, networkConditions(*e.offline))
	}
	if e.geo != nil {
		steps = append(steps, cdpStep{"Emulation.setGeolocationOverride", e.geo})
	}
	if e.media != nil {
		steps = append(steps, cdpStep{"Emulation.setEmulatedMedia", e.media})
	}
	return steps
}

func networkConditions(offline bool) cdpStep {
	return cdpStep{"Network.emulateNetworkConditions", map[string]any{
		"offline": offline, "latency": 0, "downloadThroughput": -1, "uploadThroughput": -1}}
}

func (d *Driver) emulate(ctx context.Context, change func(e *emulation) cdpStep) error {
	d.emuMu.Lock()
	step := change(&d.emu)
	d.mu.Lock()
	cur := d.curSessionLocked()
	var others []string
	for _, t := range d.tabs {
		if t != d.cur && !t.closed {
			others = append(others, t.session)
		}
	}
	for session := range d.frames {
		others = append(others, session)
	}
	d.mu.Unlock()
	reply := d.page.send(ctx, cur, step.m, step.p)
	for _, session := range others {
		d.page.send(ctx, session, step.m, step.p)
	}
	d.emuMu.Unlock()
	return reply(nil)
}

func (d *Driver) sendEmulation(ctx context.Context, session string) ([]cdpStep, []func(any) error) {
	d.emuMu.Lock()
	defer d.emuMu.Unlock()
	steps := d.emu.steps()
	replies := make([]func(any) error, len(steps))
	for i, step := range steps {
		replies[i] = d.page.send(ctx, session, step.m, step.p)
	}
	return steps, replies
}

func (d *Driver) SetLocation(ctx context.Context, lat, lon float64) error {
	return d.emulate(ctx, func(e *emulation) cdpStep {
		e.geo = map[string]any{"latitude": lat, "longitude": lon, "accuracy": 10}
		return cdpStep{"Emulation.setGeolocationOverride", e.geo}
	})
}

func (d *Driver) SetOrientation(ctx context.Context, orientation string) error { return ctx.Err() }

func (d *Driver) SetAirplaneMode(ctx context.Context, on bool) error {
	return d.emulate(ctx, func(e *emulation) cdpStep {
		e.offline = &on
		return networkConditions(on)
	})
}

func (d *Driver) ToggleAirplaneMode(ctx context.Context) error {
	return d.emulate(ctx, func(e *emulation) cdpStep {
		on := e.offline == nil || !*e.offline
		e.offline = &on
		return networkConditions(on)
	})
}

func (d *Driver) SetDarkMode(ctx context.Context, on bool) error {
	v := "light"
	if on {
		v = "dark"
	}
	return d.emulate(ctx, func(e *emulation) cdpStep {
		e.media = map[string]any{"features": []map[string]string{{"name": "prefers-color-scheme", "value": v}}}
		return cdpStep{"Emulation.setEmulatedMedia", e.media}
	})
}

func (d *Driver) DarkMode(ctx context.Context) (bool, error) {
	var dark bool
	err := d.eval(ctx, "matchMedia('(prefers-color-scheme: dark)').matches", &dark)
	return dark, err
}

func (d *Driver) AddMedia(ctx context.Context, paths []string) error {
	return errors.New("addMedia is not supported on web")
}

func (d *Driver) InstallApp(ctx context.Context, path string) error {
	return errors.New("installing apps is not supported on web")
}
