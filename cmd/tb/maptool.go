package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"unicode"

	"github.com/elforama/testbuddy/internal/daemon"
)

func splitWords(text string) ([]string, error) {
	var words []string
	var cur strings.Builder
	quote := rune(0)
	started := false
	for _, r := range text {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, started = r, true
		case unicode.IsSpace(r):
			if started {
				words = append(words, cur.String())
				cur.Reset()
				started = false
			}
		default:
			cur.WriteRune(r)
			started = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("unclosed %c in %q", quote, text)
	}
	if started {
		words = append(words, cur.String())
	}
	return words, nil
}

func mapToolArgs(words []string) []string {
	for _, w := range words {
		switch w {
		case "show", "find", "name", "alias", "path", "leads", "diff", "cover", "where", "go", "check", "help", "--time", "-h", "--help":
			return words
		}
		if strings.HasPrefix(w, "--time=") {
			return words
		}
	}
	return append(words, "--time", "10m")
}

func mapTool(ctx context.Context, text string) daemon.Response {
	words, err := splitWords(text)
	if err != nil {
		return daemon.Response{Exit: 2, Text: err.Error()}
	}
	self, err := os.Executable()
	if err != nil {
		return daemon.Response{Exit: 1, Text: err.Error()}
	}
	cmd := exec.CommandContext(ctx, self, append([]string{"map"}, mapToolArgs(words)...)...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err = cmd.Run()
	resp := daemon.Response{OK: err == nil, Text: out.String()}
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		resp.Exit = exit.ExitCode()
	case err != nil:
		resp.Exit, resp.Text = 1, resp.Text+err.Error()
	}
	return resp
}
