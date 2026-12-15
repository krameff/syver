package doctest

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestExtract covers the marker forms the docs use: a fenced block, an
// indented one inside a list, a table, CRLF line endings, and each error.
//
// REVERT-PROOF: dropping the indent trim makes "indented fence" fail; dropping
// the CRLF replacement makes "crlf" fail (a "\r" is left on each line);
// returning the first of two markers instead of an error makes "repeated"
// fail.
func TestExtract(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		want    string
		wantErr string
	}{
		{
			name: "fenced block",
			text: "intro\n\n<!-- example: one -->\n```console\n$ syver --version\nsyver version 0.0.0\n```\nafter\n",
			want: "$ syver --version\nsyver version 0.0.0",
		},
		{
			name: "indented fence",
			text: "* item\n\n    <!-- example: one -->\n    ```yaml\n    file:\n      /x:\n        exists: true\n    ```\n",
			want: "file:\n  /x:\n    exists: true",
		},
		{
			name: "table",
			text: "<!-- example: one -->\n| a | b |\n| --- | --- |\n| 1 | 2 |\n\nnext\n",
			want: "| a | b |\n| --- | --- |\n| 1 | 2 |",
		},
		{
			name: "crlf",
			text: "<!-- example: one -->\r\n```text\r\nline one\r\nline two\r\n```\r\n",
			want: "line one\nline two",
		},
		{
			name: "other markers ignored",
			text: "<!-- example: two -->\n```text\nno\n```\n<!-- example: one -->\n~~~text\nyes\n~~~\n",
			want: "yes",
		},
		{
			name:    "missing",
			text:    "<!-- example: two -->\n```text\nno\n```\n",
			wantErr: "no <!-- example: one --> marker",
		},
		{
			name:    "repeated",
			text:    "<!-- example: one -->\n```text\na\n```\n<!-- example: one -->\n```text\nb\n```\n",
			wantErr: "marked twice",
		},
		{
			name:    "not a block",
			text:    "<!-- example: one -->\nprose\n",
			wantErr: "neither a code fence nor a table row",
		},
		{
			name:    "unclosed",
			text:    "<!-- example: one -->\n```text\na\n",
			wantErr: "not closed",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Extract(tt.text, "one")
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestMarkersAndTableRows: Markers lists every name in order, e2e: names
// included; TableRows drops the separator row and trims each cell.
//
// REVERT-PROOF: keeping the separator row makes the row count 3, not 2.
func TestMarkersAndTableRows(t *testing.T) {
	text := "<!-- example: a -->\n```\nx\n```\n  <!-- example: e2e:b -->\n| h1 | h2 |\n|:--|--:|\n| `x` | y |\n"
	assert.Equal(t, []string{"a", "e2e:b"}, Markers(text))

	table, err := Extract(text, "e2e:b")
	require.NoError(t, err)
	assert.Equal(t, [][]string{{"h1", "h2"}, {"`x`", "y"}}, TableRows(table))
}

// TestBlockReadsFromTheRepoRoot: Block takes a path from the repository root,
// whichever package directory the test runs in.
//
// REVERT-PROOF: joining the path to the working directory instead of the
// root makes Block fail to find docs/ from this package's directory.
func TestBlockReadsFromTheRepoRoot(t *testing.T) {
	root, err := RepoRoot()
	require.NoError(t, err)
	assert.False(t, strings.HasSuffix(root, "doctest"), "RepoRoot returned the package directory %s", root)
	got := Block(t, "docs/fips.md", "fips-md5-error")
	assert.NotEmpty(t, got)
}
