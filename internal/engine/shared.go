package engine

import (
	"context"

	"github.com/elforama/testbuddy/internal/flow"
)

type SharedScope struct {
	env       map[string]string
	clipboard *string
}

func (r *Runner) NewSharedScope(batches ...[]flow.KV) (*SharedScope, error) {
	saved := r.envStack
	r.envStack = nil
	defer func() { r.envStack = saved }()
	r.pushEnv()
	for _, kvs := range batches {
		if err := r.define(kvs); err != nil {
			return nil, err
		}
	}
	return &SharedScope{env: r.env()}, nil
}

func (s *SharedScope) Clipboard() *string { return s.clipboard }

func (r *Runner) RunShared(ctx context.Context, s *SharedScope, cmds []*flow.Command, f *flow.Flow) error {
	savedEnv, savedClip := r.envStack, r.copied
	r.envStack = []map[string]string{copyEnv(s.env)}
	r.copied = s.clipboard
	defer func() {
		s.clipboard = r.copied
		r.envStack, r.copied = savedEnv, savedClip
	}()
	return r.RunList(ctx, cmds, f)
}

func (r *Runner) SetClipboard(text *string) { r.copied = text }

func copyEnv(env map[string]string) map[string]string {
	cp := make(map[string]string, len(env))
	for k, v := range env {
		cp[k] = v
	}
	return cp
}
