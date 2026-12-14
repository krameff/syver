package main

import (
	"bytes"
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"
)

// helpFlagExceptions lists root flags that are deliberately absent from a
// command's help, keyed by the command path as typed after "syver". It is
// empty: every root flag applies to every command. An entry needs a reason,
// such as a subcommand that redeclares the flag under another meaning.
var helpFlagExceptions = map[string][]string{}

// TestEverySubcommandHelpListsRootFlags renders `--help` for every command in
// the tree newApp builds, found by walking it rather than from a hand list,
// and checks that each flag the root declares is listed by its primary name.
//
// urfave/cli leaves an inherited flag out of a command, and out of its help,
// when any of the flag's names collides with one of the command's own. That is
// how serve lost every form of --log-level to its -l (--listen-addr) once
// before, and how a new local flag could silently do the same again.
//
// The help is not compared as text: only the flag names are, so a cosmetic
// change in urfave/cli's layout does not fail it. Line endings are normalised
// for Windows, and urfave/cli does not wrap help unless asked to, so the
// terminal width does not matter.
//
// REVERT-PROOF: removing serve's own logLevelFlag("loglevel", "L") fails the
// "serve" row with --log-level missing.
func TestEverySubcommandHelpListsRootFlags(t *testing.T) {
	root := newRunnableApp(t)
	var rootFlags []string
	for _, f := range root.Flags {
		rootFlags = append(rootFlags, f.Names()[0])
	}
	if len(rootFlags) == 0 {
		t.Fatal("the root command declares no flags")
	}

	var paths [][]string
	var walk func(prefix []string, cmds []*cli.Command)
	walk = func(prefix []string, cmds []*cli.Command) {
		for _, c := range cmds {
			if c.Hidden {
				continue
			}
			p := append(append([]string{}, prefix...), c.Name)
			paths = append(paths, p)
			walk(p, c.Commands)
		}
	}
	walk(nil, root.Commands)

	visited := map[string]bool{}
	for _, p := range paths {
		name := strings.Join(p, " ")
		visited[name] = true
		t.Run(name, func(t *testing.T) {
			app := newRunnableApp(t)
			var out bytes.Buffer
			app.Writer = &out
			app.ErrWriter = &out
			args := append(append([]string{"syver"}, p...), "--help")
			if err := app.Run(context.Background(), args); err != nil {
				t.Fatalf("%q: %v\n%s", args, err, out.String())
			}
			help := strings.ReplaceAll(out.String(), "\r\n", "\n")
			if !strings.Contains(help, "--help") {
				t.Fatalf("%q printed no help:\n%s", args, help)
			}
			for _, flag := range rootFlags {
				if exempt(helpFlagExceptions[name], flag) {
					continue
				}
				if !flagListed(help, flag) {
					t.Errorf("syver %s --help does not list the root flag --%s:\n%s", name, flag, help)
				}
			}
		})
	}

	// Guard against a walk that found nothing, or not the command this test
	// was written for.
	for _, want := range []string{"validate", "serve", "add", "add file", "autoadd", "render"} {
		if !visited[want] {
			t.Errorf("the walk never reached %q; walked %d commands", want, len(paths))
		}
	}
}

func exempt(list []string, flag string) bool {
	for _, f := range list {
		if f == flag {
			return true
		}
	}
	return false
}

// flagListed reports whether help lists --name as a flag of its own, so that
// --vars is not found inside --vars-inline.
func flagListed(help, name string) bool {
	re := regexp.MustCompile(`(^|[\s,])--` + regexp.QuoteMeta(name) + `([\s,=]|$)`)
	for line := range strings.Lines(help) {
		if re.MatchString(strings.TrimRight(line, "\n")) {
			return true
		}
	}
	return false
}
