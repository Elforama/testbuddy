package engine

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/elforama/testbuddy/internal/flow"
	"github.com/elforama/testbuddy/internal/js"
)

func (r *Runner) runFlowCmd(ctx context.Context, c *flow.Command, f *flow.Flow) (Status, error) {
	ok, err := r.evalCondition(ctx, c.When, r.adjusted(r.opts.OptionalTimeout))
	if err != nil {
		return "", err
	}
	if !ok {
		r.tracef("condition not met (%s): skipped", describeCondition(c.When))
		return Skipped, nil
	}
	r.pushEnv()
	defer r.popEnv()
	if err := r.define(c.Env); err != nil {
		return "", err
	}
	if c.SubFlow != nil {
		sub := c.SubFlow
		if err := r.define(sub.Config.Env); err != nil {
			return "", err
		}
		if sub.Config.AppID != "" && !r.pinnedApp {
			appID, err := r.eval(sub.Config.AppID)
			if err != nil {
				return "", err
			}
			defer func(parent string) { r.appID = parent }(r.appID)
			r.appID = appID
		}
		var err error
		if len(sub.Config.OnFlowStart) > 0 {
			err = r.runList(ctx, sub.Config.OnFlowStart, sub, nil)
		}
		if err == nil {
			err = r.runList(ctx, sub.Commands, sub, nil)
		}
		if len(sub.Config.OnFlowComplete) > 0 {
			if cerr := r.runList(ctx, sub.Config.OnFlowComplete, sub, nil); err == nil {
				err = cerr
			}
		}
		return "", err
	}
	return "", r.runList(ctx, c.Commands, f, nil)
}

func (r *Runner) repeat(ctx context.Context, c *flow.Command, f *flow.Flow) (Status, error) {
	limit := math.MaxInt
	if c.Times != "" {
		t, err := r.eval(c.Times)
		if err != nil {
			return "", err
		}
		if limit, err = flow.RepeatTimes(t); err != nil {
			if t != c.Times {
				return "", fmt.Errorf("invalid times %q (from %q): expected a number, 0 or more", t, c.Times)
			}
			return "", err
		}
	}
	n := 0
	for n < limit {
		if c.While != nil {
			ok, err := r.evalCondition(ctx, c.While, r.adjusted(r.opts.OptionalTimeout))
			if err != nil {
				return "", err
			}
			if !ok {
				r.tracef("repeat: the while condition no longer holds after %d times", n)
				break
			}
		}
		r.pushEnv()
		err := r.runList(ctx, c.Commands, f, nil)
		r.popEnv()
		if err != nil {
			return "", err
		}
		n++
	}
	if n == 0 {
		return Skipped, nil
	}
	return "", nil
}

func (r *Runner) retry(ctx context.Context, c *flow.Command, f *flow.Flow) (Status, error) {
	max := 1
	if c.MaxRetries != "" {
		t, err := r.eval(c.MaxRetries)
		if err != nil {
			return "", err
		}
		if max, err = retriesMade(t); err != nil {
			if t != c.MaxRetries {
				return "", fmt.Errorf("invalid maxRetries %q (from %q): expected a number, 0 or more", t, c.MaxRetries)
			}
			return "", err
		}
	}
	var last error
	for attempt := 0; attempt <= max; attempt++ {
		r.pushEnv()
		if err := r.define(c.Env); err != nil {
			r.popEnv()
			return "", err
		}
		var err error
		if c.SubFlow != nil {
			sub := c.SubFlow
			err = r.define(sub.Config.Env)
			if err == nil && len(sub.Config.OnFlowStart) > 0 {
				err = r.runList(ctx, sub.Config.OnFlowStart, sub, nil)
			}
			if err == nil {
				err = r.runList(ctx, sub.Commands, sub, nil)
			}
			if len(sub.Config.OnFlowComplete) > 0 {
				if cerr := r.runList(ctx, sub.Config.OnFlowComplete, sub, nil); err == nil {
					err = cerr
				}
			}
		} else {
			err = r.runList(ctx, c.Commands, f, nil)
		}
		r.popEnv()
		if err == nil {
			return "", nil
		}
		if !retryable(err) || ctx.Err() != nil || r.lost() {
			return "", err
		}
		last = err
		if attempt < max {
			r.tracef("retry: attempt %d of %d failed (%v): trying again", attempt+1, max+1, err)
		}
	}
	return "", last
}

func retriesMade(maxRetries string) (int, error) {
	n, err := flow.MaxRetries(maxRetries)
	return min(n, 3), err
}

func retryable(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var je *js.Error
	return !errors.As(err, &je) || !je.Syntax
}
