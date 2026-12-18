#!/usr/bin/env bash
# Reads documented examples out of the docs, for the scripts under ci/ that
# run them (`<!-- example: e2e:NAME -->` markers). Sourced, never run. The
# rules are internal/doctest's, which the Go tests use for the other markers:
# the marker is an HTML comment on the line before a fenced block or a
# Markdown table; the block's own indentation is removed from each line, and
# "\r\n" line endings are read as "\n".

# doc_example FILE NAME prints the example marked NAME in FILE (NAME as it
# appears in the marker, e.g. e2e:fips-mode-on). It fails, printing why on
# stderr, when the marker is missing or repeated or no block follows it.
doc_example() {
  _doc_example_awk "$1" "$2" 0
}

# doc_example_next FILE NAME prints the first fenced block AFTER the example
# marked NAME: the output shown for a spec example, which the spec's own
# marker covers.
doc_example_next() {
  _doc_example_awk "$1" "$2" 1
}

# doc_example_names FILE PREFIX lists the marker names in FILE that start with
# PREFIX, one per line, in order.
doc_example_names() {
  tr -d '\r' <"$1" | awk -v prefix="$2" '
    match($0, /^[ \t]*<!-- example: [^ ]+ -->[ \t]*$/) {
      n = $0
      sub(/^[ \t]*<!-- example: /, "", n); sub(/ -->[ \t]*$/, "", n)
      if (index(n, prefix) == 1) print n
    }'
}

_doc_example_awk() {
  tr -d '\r' <"$1" | awk -v name="$2" -v skip="$3" -v file="$1" '
    function fail(msg) { printf "doc_example: %s: %s\n", file, msg > "/dev/stderr"; failed = 1; exit 1 }
    $0 ~ /^[ \t]*<!-- example: [^ ]+ -->[ \t]*$/ {
      n = $0
      sub(/^[ \t]*<!-- example: /, "", n); sub(/ -->[ \t]*$/, "", n)
      if (n == name) {
        if (marked) fail("example " name " is marked twice")
        marked = 1; state = "start"; blocks = 0
        next
      }
    }
    state == "start" || state == "seek" {
      body = $0; sub(/^[ \t]+/, "", body)
      if (substr(body, 1, 3) == "```" || substr(body, 1, 3) == "~~~") {
        indent = substr($0, 1, length($0) - length(body))
        fence = substr(body, 1, 3)
        if (blocks == skip) { state = "in"; next }
        state = "skipping"; next
      }
      if (state == "start" && substr(body, 1, 1) == "|" && skip == 0) {
        indent = substr($0, 1, length($0) - length(body))
        state = "table"
      } else if (state == "start") {
        fail("example " name ": no code fence or table after the marker")
      } else {
        next
      }
    }
    state == "skipping" {
      body = $0; sub(/^[ \t]+/, "", body)
      if (substr(body, 1, 3) == fence) { blocks++; state = "seek" }
      next
    }
    state == "in" {
      body = $0; sub(/^[ \t]+/, "", body)
      if (substr(body, 1, 3) == fence && body ~ /^[`~]+[ \t]*$/) { state = "done"; next }
      line = $0
      if (indent != "" && substr(line, 1, length(indent)) == indent) line = substr(line, length(indent) + 1)
      print line
      next
    }
    state == "table" {
      body = $0; sub(/^[ \t]+/, "", body)
      if (substr(body, 1, 1) != "|") { state = "done"; next }
      line = $0
      if (indent != "" && substr(line, 1, length(indent)) == indent) line = substr(line, length(indent) + 1)
      print line
      next
    }
    END {
      if (failed) exit 1
      if (!marked) { printf "doc_example: %s: no <!-- example: %s --> marker\n", file, name > "/dev/stderr"; exit 1 }
      if (state == "in") { printf "doc_example: %s: example %s: the block is not closed\n", file, name > "/dev/stderr"; exit 1 }
      if (state == "start" || state == "seek" || state == "skipping") { printf "doc_example: %s: example %s: no block found\n", file, name > "/dev/stderr"; exit 1 }
    }'
}
