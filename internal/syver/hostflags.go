package syver

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// hostIDRule is appended to every --host-id error.
const hostIDRule = "use 1 to 253 characters from A-Z a-z 0-9 . _ : @ / -"

// maxLabels and maxLabelValue bound --label.
const (
	maxLabels     = 64
	maxLabelKey   = 63
	maxLabelValue = 256
)

// ValidateHostID is --host-id's Validator, on validate and serve; urfave/cli
// runs it for SYVER_HOST_ID too. The id is written verbatim, so it is 1 to 253
// characters from A-Z a-z 0-9 . _ : @ / - (FQDNs, UUIDs, cloud instance ids,
// ARNs, user@host, rack3/slot7), with no whitespace: a value with leading or
// trailing spaces is refused, not trimmed. A bad value is a usage error rather
// than a fallback to the discovered id, which would silently merge or split
// hosts downstream.
func ValidateHostID(id string) error {
	switch {
	case id == "":
		return fmt.Errorf("--host-id: the value is empty; %s", hostIDRule)
	case len(id) > 253:
		return fmt.Errorf("--host-id: the value is %d characters long; %s", len(id), hostIDRule)
	}
	for _, r := range id {
		if !hostIDRune(r) {
			return fmt.Errorf("--host-id: the value contains %q; %s", r, hostIDRule)
		}
	}
	return nil
}

func hostIDRune(r rune) bool {
	return ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z') || ('0' <= r && r <= '9') ||
		strings.ContainsRune("._:@/-", r)
}

// ValidateLabels is --label's Validator, on validate and serve; urfave/cli
// runs it for SYVER_LABELS too, and for a repeated flag after every item, with
// the items so far. Each item is key=value, split at the first "=". A key is 1
// to 63 characters from A-Z a-z 0-9 . _ - and starts with a letter or digit;
// a value is 0 to 256 bytes of UTF-8 with no control characters (an empty
// value is a tag). A repeated key or more than 64 labels is refused. The list
// is comma-separated, so a value cannot contain a comma.
func ValidateLabels(items []string) error {
	_, err := ParseLabels(items)
	return err
}

// ParseLabels validates --label items, as ValidateLabels, and returns them as
// a map. No items gives an empty map.
func ParseLabels(items []string) (map[string]string, error) {
	if len(items) > maxLabels {
		return nil, fmt.Errorf("--label: %d labels given; at most %d", len(items), maxLabels)
	}
	labels := make(map[string]string, len(items))
	for _, item := range items {
		key, value, ok := strings.Cut(item, "=")
		if !ok {
			return nil, fmt.Errorf("--label: %q is not key=value", item)
		}
		if err := checkLabelKey(key); err != nil {
			return nil, err
		}
		if err := checkLabelValue(key, value); err != nil {
			return nil, err
		}
		if _, dup := labels[key]; dup {
			return nil, fmt.Errorf("--label: the key %q is given more than once", key)
		}
		labels[key] = value
	}
	return labels, nil
}

func checkLabelKey(key string) error {
	bad := key == "" || len(key) > maxLabelKey || !isAlnum(rune(key[0]))
	for _, r := range key {
		if !isAlnum(r) && r != '.' && r != '_' && r != '-' {
			bad = true
		}
	}
	if bad {
		return fmt.Errorf("--label: the key %q is not valid; use 1 to %d characters from A-Z a-z 0-9 . _ - starting with a letter or digit", key, maxLabelKey)
	}
	return nil
}

func checkLabelValue(key, value string) error {
	switch {
	case len(value) > maxLabelValue:
		return fmt.Errorf("--label: the value of %q is %d bytes long; at most %d", key, len(value), maxLabelValue)
	case !utf8.ValidString(value):
		return fmt.Errorf("--label: the value of %q is not valid UTF-8", key)
	case strings.IndexFunc(value, unicode.IsControl) >= 0:
		return fmt.Errorf("--label: the value of %q contains a control character", key)
	}
	return nil
}

func isAlnum(r rune) bool {
	return ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z') || ('0' <= r && r <= '9')
}
