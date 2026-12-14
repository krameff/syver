package syver

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"go.yaml.in/yaml/v3"
)

// renderedLinesHint is added to a document guard message when the spec was
// rendered as a template first, because its line numbers then count the
// rendered text, not the file.
const renderedLinesHint = ` (line numbers count the spec after its templates are rendered: see it with "syver render --debug")`

// checkSingleDocument returns an error if data holds a YAML document with
// content after the first one. Syver decodes only the first document, so
// anything after it would be ignored without a word. A document whose root is
// null (a trailing "---", "--- ~", or "---" followed only by comments) holds
// nothing and is allowed. rendered says whether data is template output, for
// the message.
//
// It runs after the real decode of data has succeeded (see readJSONData), so
// a first document that does not parse keeps the decode's own error; the
// first Decode here failing is not expected and is not reported.
func checkSingleDocument(data []byte, path string, rendered bool) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var first yaml.Node
	if err := dec.Decode(&first); err != nil {
		return nil
	}
	hint := ""
	if rendered {
		hint = renderedLinesHint
	}
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%s: the text after the first YAML document is not valid YAML (%w); "+
				"a spec must be a single YAML document, and syver reads only the first. "+
				"Remove what follows the first document, or merge it into it%s",
				specLabel(path), err, hint)
		}
		if nullDocument(&doc) {
			continue
		}
		return fmt.Errorf("%s:%d: a second YAML document starts here; a spec must be a single YAML document, "+
			"and syver reads only the first, so everything from this line on would be ignored. "+
			`Remove the "---" (or "...") that separates them, or move these checks into the first document%s`,
			specLabel(path), doc.Content[0].Line, hint)
	}
}

// nullDocument reports whether doc, a decoded document node, holds nothing:
// no root at all, or a null scalar root.
func nullDocument(doc *yaml.Node) bool {
	if len(doc.Content) == 0 {
		return true
	}
	root := doc.Content[0]
	return root.Kind == yaml.ScalarNode && root.ShortTag() == "!!null"
}
