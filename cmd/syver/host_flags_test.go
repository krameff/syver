package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"github.com/krameff/syver/internal/doctest"
	"github.com/krameff/syver/util"
)

// clearHostEnv blanks the host identity variables, which nonEmptyEnvVars
// reads as unset, so the developer's own environment cannot leak into a row.
func clearHostEnv(t *testing.T) {
	t.Helper()
	for _, v := range []string{"SYVER_HOST_ID", "SYVER_LABELS", "GOSS_HOST_ID", "GOSS_LABELS"} {
		t.Setenv(v, "")
	}
}

// runCommandFlags runs the named subcommand's real flag set, Validators
// included, over args, and returns the config newRuntimeConfigFromCLI builds
// (nil if the flags were refused) and the error.
func runCommandFlags(t *testing.T, name string, args ...string) (*util.Config, error) {
	t.Helper()
	var flags []cli.Flag
	for _, c := range newApp().Commands {
		if c.Name == name {
			flags = c.Flags
		}
	}
	require.NotNil(t, flags, "newApp() has no %s subcommand", name)
	var cfg *util.Config
	cmd := &cli.Command{
		Name:  "syver",
		Flags: flags,
		Action: func(_ context.Context, c *cli.Command) error {
			cfg = newRuntimeConfigFromCLI(c)
			return nil
		},
	}
	err := cmd.Run(context.Background(), append([]string{"syver"}, args...))
	return cfg, err
}

// commandFlagNames lists every flag name a command declares.
func commandFlagNames(c *cli.Command) []string {
	var names []string
	for _, f := range c.Flags {
		names = append(names, f.Names()...)
	}
	return names
}

// TestHostFlagsOnValidateAndServeOnly (T-C1): --host-id and --label are flags
// of validate and serve, listed in their help, and of no other command.
//
// REVERT-PROOF: removing hostIDFlag() from serve's flags fails the serve row
// and its help check.
func TestHostFlagsOnValidateAndServeOnly(t *testing.T) {
	var walk func(cmds []*cli.Command)
	walk = func(cmds []*cli.Command) {
		for _, c := range cmds {
			names := commandFlagNames(c)
			want := c.Name == "validate" || c.Name == "serve"
			assert.Equal(t, want, slices.Contains(names, "host-id"), "%s --host-id", c.Name)
			assert.Equal(t, want, slices.Contains(names, "label"), "%s --label", c.Name)
			walk(c.Commands)
		}
	}
	app := newApp()
	assert.NotContains(t, commandFlagNames(app), "host-id", "not a root flag")
	walk(app.Commands)

	for _, cmd := range []string{"validate", "serve"} {
		stdout, _, code := runCLI(t, cmd, "--help")
		require.Equal(t, 0, code)
		assert.Contains(t, stdout, "--host-id string", cmd)
		assert.Contains(t, stdout, "--label string", cmd)
		assert.Contains(t, stdout, "SYVER_HOST_ID", cmd)
		assert.Contains(t, stdout, "SYVER_LABELS", cmd)
	}
	for _, cmd := range [][]string{{"render", "--help"}, {"add", "--help"}, {"add", "file", "--help"}, {"autoadd", "--help"}} {
		stdout, _, _ := runCLI(t, cmd...)
		assert.NotContains(t, stdout, "--host-id", cmd)
		assert.NotContains(t, stdout, "--label", cmd)
	}
}

// TestHostIDFlagBeatsEnv (T-C2): the flag beats SYVER_HOST_ID; an exported
// but empty SYVER_HOST_ID is unset; labels from the flag replace the variable's
// as a whole.
//
// REVERT-PROOF: reading os.Getenv("SYVER_HOST_ID") in newRuntimeConfigFromCLI
// after the flag and letting it win fails "flag beats the variable".
func TestHostIDFlagBeatsEnv(t *testing.T) {
	for _, cmd := range []string{"validate", "serve"} {
		t.Run(cmd+" flag beats the variable", func(t *testing.T) {
			clearHostEnv(t)
			t.Setenv("SYVER_HOST_ID", "a")
			t.Setenv("SYVER_LABELS", "env=test,team=x")
			cfg, err := runCommandFlags(t, cmd, "--host-id", "b", "--label", "env=prod")
			require.NoError(t, err)
			assert.Equal(t, "b", cfg.HostID)
			assert.Equal(t, []string{"env=prod"}, cfg.Labels, "no merge with the variable")
		})
		t.Run(cmd+" variables", func(t *testing.T) {
			clearHostEnv(t)
			t.Setenv("SYVER_HOST_ID", "i-0abc123/eu-west-1")
			t.Setenv("SYVER_LABELS", "env=prod,group=web")
			cfg, err := runCommandFlags(t, cmd)
			require.NoError(t, err)
			assert.Equal(t, "i-0abc123/eu-west-1", cfg.HostID)
			assert.Equal(t, []string{"env=prod", "group=web"}, cfg.Labels)
		})
		t.Run(cmd+" empty variable is unset", func(t *testing.T) {
			clearHostEnv(t)
			cfg, err := runCommandFlags(t, cmd)
			require.NoError(t, err)
			assert.Empty(t, cfg.HostID)
			assert.Empty(t, cfg.Labels)
		})
	}
}

// TestHostFlagErrors (T-C3): a bad value from the flag or the variable is a
// usage error, exit 2, naming the flag and the rule.
//
// REVERT-PROOF: dropping the 253 length check in ValidateHostID fails the
// "254 bytes" row (it then runs, exit 0); dropping the duplicate-key check in
// ParseLabels fails the "duplicate key" row.
func TestHostFlagErrors(t *testing.T) {
	spec := passingSpec(t)
	long := strings.Repeat("a", 254)
	var many []string
	for i := range 65 {
		many = append(many, "--label", "k"+strings.Repeat("x", i%3)+string(rune('a'+i%26))+strings.Repeat("y", i/26)+"=v")
	}
	tests := []struct {
		name string
		env  map[string]string
		args []string
		want string
	}{
		{"empty", nil, []string{"--host-id", ""}, `--host-id: the value is empty; use 1 to 253 characters from A-Z a-z 0-9 . _ : @ / -`},
		{"a space", nil, []string{"--host-id", "web 01"}, `--host-id: the value contains ' '; use 1 to 253`},
		{"leading space", nil, []string{"--host-id", " web"}, `--host-id: the value contains ' '`},
		{"254 bytes", nil, []string{"--host-id", long}, `--host-id: the value is 254 characters long`},
		{"a #", nil, []string{"--host-id", "web#1"}, `--host-id: the value contains '#'`},
		{"env bad", map[string]string{"SYVER_HOST_ID": "web 01"}, nil, `from environment variable "SYVER_HOST_ID" for flag host-id: --host-id: the value contains ' '`},
		{"label without =", nil, []string{"--label", "prod"}, `--label: "prod" is not key=value`},
		{"duplicate key", nil, []string{"--label", "env=a", "--label", "env=b"}, `--label: the key "env" is given more than once`},
		{"bad key", nil, []string{"--label", "-env=a"}, `--label: the key "-env" is not valid; use 1 to 63 characters from A-Z a-z 0-9 . _ - starting with a letter or digit`},
		{"65 labels", nil, many, `--label: 65 labels given; at most 64`},
		{"257-byte value", nil, []string{"--label", "note=" + strings.Repeat("v", 257)}, `--label: the value of "note" is 257 bytes long; at most 256`},
		{"control character", nil, []string{"--label", "note=a\tb"}, `--label: the value of "note" contains a control character`},
		{"env label", map[string]string{"SYVER_LABELS": "env=a,env=b"}, nil, `from environment variable "SYVER_LABELS" for flag label: --label: the key "env" is given more than once`},
	}
	// serve is given an address it cannot listen on, so a value the flags
	// wrongly accept fails at once instead of serving until the test times out.
	for _, cmd := range [][]string{{"validate"}, {"serve", "--listen-addr", "no-port"}} {
		for _, tt := range tests {
			t.Run(cmd[0]+" "+tt.name, func(t *testing.T) {
				clearHostEnv(t)
				for k, v := range tt.env {
					t.Setenv(k, v)
				}
				args := append(append([]string{"-g", spec}, cmd...), tt.args...)
				stdout, stderr, code := runCLI(t, args...)
				assert.Equal(t, 2, code, "stderr %q", stderr)
				assert.Empty(t, stdout)
				assert.Contains(t, stderr, tt.want)
			})
		}
	}

	// A value at each limit is accepted.
	clearHostEnv(t)
	var labels []string
	for i := range 64 {
		labels = append(labels, "--label", "k"+string(rune('a'+i%26))+strings.Repeat("y", i/26)+"=")
	}
	_, err := runCommandFlags(t, "validate", append([]string{"--host-id", strings.Repeat("a", 253)}, labels...)...)
	assert.NoError(t, err)
	_, err = runCommandFlags(t, "validate", "--host-id", "arn:aws:ec2:eu-west-1:123:instance/i-0abc", "--label", "note="+strings.Repeat("v", 256), "--label", "tag=")
	assert.NoError(t, err)
}

// TestGossHostVariablesIgnored (T-C4): GOSS_HOST_ID and GOSS_LABELS are not
// read; the new variables are SYVER_* only.
//
// REVERT-PROOF: adding "GOSS_HOST_ID" to --host-id's nonEmptyEnvVars chain
// fails the first assertion.
func TestGossHostVariablesIgnored(t *testing.T) {
	for _, cmd := range []string{"validate", "serve"} {
		clearHostEnv(t)
		t.Setenv("GOSS_HOST_ID", "goss-name")
		t.Setenv("GOSS_LABELS", "env=goss")
		cfg, err := runCommandFlags(t, cmd)
		require.NoError(t, err)
		assert.Empty(t, cfg.HostID, cmd)
		assert.Empty(t, cfg.Labels, cmd)
	}
}

// TestMainWritesHostOverride (T-C5): the real binary, on Linux, macOS and
// Windows, writes the override and labels into validate's json host block,
// and the run block with the version --version prints.
//
// REVERT-PROOF: leaving HostID out of newRuntimeConfigFromCLI makes id-source
// the discovered one.
func TestMainWritesHostOverride(t *testing.T) {
	spec := "matching:\n  host-ok:\n    content: a\n    matches: a\n"
	stdout, stderr, code := runMainStdin(t, strings.NewReader(spec), "-g", "-", "validate", "-f", "json", "--host-id", "web-01", "--label", "env=prod")
	require.Equal(t, 0, code, "stderr:\n%s", stderr)
	var doc struct {
		Host map[string]any `json:"host"`
		Run  map[string]any `json:"run"`
	}
	require.NoError(t, json.Unmarshal([]byte(stdout), &doc), stdout)
	assert.Equal(t, "web-01", doc.Host["id"])
	assert.Equal(t, "override", doc.Host["id-source"])
	assert.Equal(t, map[string]any{"env": "prod"}, doc.Host["labels"])
	assert.Len(t, doc.Host["fingerprint"], 64)
	assert.Equal(t, appVersion(), doc.Run["syver-version"])
	assert.Equal(t, "-", doc.Run["spec"])
}

// shellWords splits a documented command line as a POSIX shell would for
// the forms the docs use: words separated by spaces, single and double
// quotes, no expansion.
func shellWords(t *testing.T, line string) []string {
	t.Helper()
	var words []string
	var cur strings.Builder
	inWord := false
	var quote rune
	for _, r := range line {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			cur.WriteRune(r)
		case r == '\'' || r == '"':
			quote, inWord = r, true
		case r == ' ' || r == '\t':
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	require.Zero(t, quote, "unclosed quote in %q", line)
	if inWord {
		words = append(words, cur.String())
	}
	return words
}

// runDocumentedErrors runs a console example from the docs: each "$ " line
// is a syver command, optionally after VAR=value assignments, and the lines
// after it, to the next command, are its whole output (stdout and stderr).
// Each must exit 2 and print exactly those lines. The spec file the commands
// need is put in place first (-g is not written in the docs: the commands run
// in a directory holding syver.yaml).
func runDocumentedErrors(t *testing.T, block string) {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "syver.yaml"), []byte("matching:\n  a:\n    content: a\n    matches: a\n"), 0o600))
	t.Chdir(dir)
	type example struct {
		cmd  string
		want []string
	}
	var examples []example
	for _, line := range strings.Split(block, "\n") {
		if cmd, ok := strings.CutPrefix(line, "$ "); ok {
			examples = append(examples, example{cmd: cmd})
			continue
		}
		require.NotEmpty(t, examples, "output before the first command: %q", line)
		examples[len(examples)-1].want = append(examples[len(examples)-1].want, line)
	}
	require.NotEmpty(t, examples, "no commands in the example")
	for _, ex := range examples {
		clearHostEnv(t)
		words := shellWords(t, ex.cmd)
		for len(words) > 0 && strings.Contains(words[0], "=") && !strings.HasPrefix(words[0], "-") {
			k, v, _ := strings.Cut(words[0], "=")
			t.Setenv(k, v)
			words = words[1:]
		}
		require.NotEmpty(t, words)
		require.Equal(t, "syver", words[0], "a documented command must run syver: %q", ex.cmd)
		stdout, stderr, code := runCLI(t, words[1:]...)
		assert.Equal(t, 2, code, "%s", ex.cmd)
		got := strings.TrimRight(stdout+stderr, "\n")
		want := strings.TrimRight(strings.Join(ex.want, "\n"), "\n")
		assert.Equal(t, want, got, "%s", ex.cmd)
	}
}

// TestDocHostFlagErrors (T-C3, docs): the error texts docs/host-identity.md
// shows for --host-id and --label (examples error-host-id and error-labels)
// are exactly what syver prints.
//
// REVERT-PROOF: changing the "; use 1 to 253" wording in hostIDRule fails the
// error-host-id example.
func TestDocHostFlagErrors(t *testing.T) {
	for _, name := range []string{"error-host-id", "error-labels"} {
		t.Run(name, func(t *testing.T) {
			runDocumentedErrors(t, doctest.Block(t, "docs/host-identity.md", name))
		})
	}
}

// TestRunDocumentedErrors pins the example runner on a block written here,
// so it is proven before the docs exist.
//
// REVERT-PROOF: dropping the VAR=value handling makes the second command run
// with no SYVER_HOST_ID and exit 0.
func TestRunDocumentedErrors(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteString("$ syver validate --host-id 'web 01'\n")
	buf.WriteString(`Incorrect Usage: invalid value "web 01" for flag -host-id: --host-id: the value contains ' '; use 1 to 253 characters from A-Z a-z 0-9 . _ : @ / -` + "\n")
	buf.WriteString("Run 'syver validate --help' for usage.\n")
	buf.WriteString("$ SYVER_HOST_ID=\"web 01\" syver validate\n")
	buf.WriteString(`Incorrect Usage: could not parse "web 01" as string value from environment variable "SYVER_HOST_ID" for flag host-id: --host-id: the value contains ' '; use 1 to 253 characters from A-Z a-z 0-9 . _ : @ / -` + "\n")
	buf.WriteString("Run 'syver --help' for usage.\n")
	runDocumentedErrors(t, buf.String())
}
