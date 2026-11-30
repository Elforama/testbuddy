package main

import (
	"regexp"
	"strings"
)

var commandAliases = map[string]string{
	"list-devices": "devices", "session": "open", "run": "do", "check-syntax": "check",
	"accessibility": "a11y", "guide": "agent-guide", "screenshot": "shot",
}

var sessionSubcommands = map[string]string{"start": "open", "stop": "close", "save": "save", "log": "log"}

func helpName(cmd string, rest []string) string {
	if cmd == "session" && len(rest) > 0 {
		if c, ok := sessionSubcommands[rest[0]]; ok {
			return c
		}
	}
	if c, ok := commandAliases[cmd]; ok {
		return c
	}
	return cmd
}

var commandsWithOwnHelp = map[string]bool{
	"test": true, "check": true, "mark": true, "a11y": true, "save": true, "go": true, "replay": true,
	"map": true, "doctor": true, "init": true, "skill": true,
}

func wantsHelp(args []string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		if a == "-h" || a == "--help" {
			return true
		}
	}
	return false
}

func commandHelp(cmd string) string {
	names := regexp.MustCompile(`\btb ` + regexp.QuoteMeta(cmd) + `\b`)
	var b strings.Builder
	keep := false
	for _, line := range strings.Split(usage, "\n") {
		switch {
		case strings.HasPrefix(line, "  tb "):
			head := line
			if len(head) > helpColumn {
				head = head[:helpColumn]
			}
			keep = names.MatchString(head)
		case strings.HasPrefix(line, strings.Repeat(" ", helpColumn)):
		default:
			keep = false
		}
		if keep {
			b.WriteString(line + "\n")
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return b.String() + "\nEvery command: tb help\n"
}

const helpColumn = 41
