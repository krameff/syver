package matchers

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/onsi/gomega/format"
)

// VersionOrdering orders package versions the way one package manager does.
// The resource that binds a version-constraint supplies it; package system
// implements it (system.ConstraintOrdering) without this package importing
// system.
type VersionOrdering interface {
	// Manager names the package manager, for messages.
	Manager() string
	// ValidateOperand reports whether v is a version a constraint may name.
	ValidateOperand(v string) error
	// Compare returns -1, 0 or 1 as installed is older than, the same as or
	// newer than operand.
	Compare(installed, operand string) (int, error)
}

// Limits on a version constraint, so a spec cannot make one check run an
// unbounded number of comparisons.
const (
	maxConstraintBytes       = 1024
	maxConstraintComparisons = 16
	maxConstraintVersion     = 256
)

// VersionComparison is one operator and version of a constraint.
type VersionComparison struct {
	Op      string
	Version string
}

// VersionConstraint is a parsed version-constraint: Alternatives are joined
// by "||" (any one may hold), and the comparisons in each by spaces (every
// one must hold).
type VersionConstraint struct {
	Alternatives [][]VersionComparison
}

// String writes the constraint in canonical form: one space after each
// operator and between comparisons, " || " between alternatives.
func (c VersionConstraint) String() string {
	alts := make([]string, len(c.Alternatives))
	for i, alt := range c.Alternatives {
		cmps := make([]string, len(alt))
		for j, cmp := range alt {
			cmps[j] = cmp.Op + " " + cmp.Version
		}
		alts[i] = strings.Join(cmps, " ")
	}
	return strings.Join(alts, " || ")
}

// constraintVersionShape is the characters a version in a constraint may
// hold, before any package manager's own grammar is applied: ASCII letters,
// digits and ._+~^:-, starting with a letter or digit. It matches the shape
// package system requires of every version it hands a tool.
var constraintVersionShape = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+~^:-]*$`)

// versionOperators, longest first so ">=" is not read as ">".
var versionOperators = []string{">=", "<=", "==", "!=", ">", "<", "="}

// ParseVersionConstraint parses a version-constraint:
//
//	constraint := alt ( WS? "||" WS? alt )*   any alt may hold
//	alt        := cmp ( WS cmp )*             every cmp must hold
//	cmp        := op WS? version
//	op         := ">=" | "<=" | ">" | "<" | "=" | "==" | "!="
//
// WS is one or more ASCII spaces or tabs. Every comparison needs an operator.
// It checks syntax and limits only; whether a version is one the host's
// package manager accepts is checked when the constraint is bound. Errors
// name the column (1-based, in bytes) and the text at fault.
func ParseVersionConstraint(raw string) (VersionConstraint, error) {
	var c VersionConstraint
	if len(raw) > maxConstraintBytes {
		return c, fmt.Errorf("version-constraint is %d bytes; the limit is %d", len(raw), maxConstraintBytes)
	}
	p := constraintParser{s: raw}
	count := 0
	for {
		p.skipSpace()
		var alt []VersionComparison
		for !p.atEnd() && !p.atOr() {
			if count == maxConstraintComparisons {
				return c, p.errorf("more than %d comparisons", maxConstraintComparisons)
			}
			cmp, err := p.comparison()
			if err != nil {
				return c, err
			}
			count++
			alt = append(alt, cmp)
			p.skipSpace()
		}
		if len(alt) == 0 {
			if p.atEnd() && len(c.Alternatives) == 0 {
				return c, fmt.Errorf("version-constraint %q has no comparisons", raw)
			}
			return c, p.errorf("an alternative is empty; write a comparison on each side of \"||\"")
		}
		c.Alternatives = append(c.Alternatives, alt)
		if p.atEnd() {
			return c, nil
		}
		p.i += 2 // "||"
	}
}

type constraintParser struct {
	s string
	i int
}

func (p *constraintParser) atEnd() bool { return p.i >= len(p.s) }

func (p *constraintParser) atOr() bool { return strings.HasPrefix(p.s[p.i:], "||") }

// skipSpace moves past spaces and tabs. A comparison's version ends only at
// a space, a tab, "||" or the end, so after skipSpace the parser is always at
// the next comparison, "||" or the end.
func (p *constraintParser) skipSpace() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t') {
		p.i++
	}
}

// word is the text from the current position to the next space or "||".
func (p *constraintParser) word() string {
	j := p.i
	for j < len(p.s) && p.s[j] != ' ' && p.s[j] != '\t' && !strings.HasPrefix(p.s[j:], "||") {
		j++
	}
	return p.s[p.i:j]
}

func (p *constraintParser) errorf(format string, a ...any) error {
	return fmt.Errorf("version-constraint %q: at column %d: %s", p.s, p.i+1, fmt.Sprintf(format, a...))
}

func (p *constraintParser) comparison() (VersionComparison, error) {
	start := p.i
	j := p.i
	for j < len(p.s) && strings.IndexByte("<>=!~^", p.s[j]) >= 0 {
		j++
	}
	opText := p.s[p.i:j]
	if opText == "" {
		w := p.word()
		return VersionComparison{}, p.errorf("%q has no operator; use \"=\" for an exact version", w)
	}
	op := ""
	for _, o := range versionOperators {
		if opText == o {
			op = o
			break
		}
	}
	if op == "" {
		return VersionComparison{}, p.errorf("%q is not an operator; use one of < <= > >= = == !=", opText)
	}
	p.i = j
	p.skipSpace()
	v := p.word()
	if v == "" {
		p.i = start
		return VersionComparison{}, p.errorf("%q has no version after it", op)
	}
	if len(v) > maxConstraintVersion {
		return VersionComparison{}, p.errorf("a version is %d bytes; the limit is %d", len(v), maxConstraintVersion)
	}
	if !constraintVersionShape.MatchString(v) {
		return VersionComparison{}, p.errorf("%q is not a version", v)
	}
	p.i += len(v)
	return VersionComparison{Op: op, Version: v}, nil
}

// BeVersionConstraintMatcher matches when every installed version satisfies
// the constraint, ordered by the host's package manager.
type BeVersionConstraintMatcher struct {
	fakeOmegaMatcher

	// Constraint is the constraint as written.
	Constraint string

	parsed   VersionConstraint
	ordering VersionOrdering
	// err is a parse or operand error found when the matcher was built. Match
	// returns it, so the check fails with it under not:, or: and
	// contain-element: alike.
	err error
}

// BeVersionConstraint parses raw and checks every operand with
// ord.ValidateOperand, before anything is compared. An invalid constraint
// gives a matcher whose Match returns the error.
func BeVersionConstraint(raw string, ord VersionOrdering) SyverMatcher {
	m := &BeVersionConstraintMatcher{Constraint: raw, ordering: ord}
	m.parsed, m.err = ParseVersionConstraint(raw)
	if m.err == nil && ord == nil {
		m.err = errors.New("version-constraint: no package version ordering")
	}
	if m.err != nil {
		return m
	}
	for _, alt := range m.parsed.Alternatives {
		for _, cmp := range alt {
			if err := ord.ValidateOperand(cmp.Version); err != nil {
				m.err = fmt.Errorf("version-constraint %q: %w", raw, err)
				return m
			}
		}
	}
	return m
}

// Err is the parse or operand error found when the matcher was built, or
// nil. A resource binding constraints checks it, so an invalid constraint
// fails the check even where Match would never be called, such as an or:
// branch after one that holds.
func (m *BeVersionConstraintMatcher) Err() error { return m.err }

// operatorError is an ordering error that can say which comparison it came
// from (system.EpochError).
type operatorError interface {
	WithOperator(op string) error
}

// Match takes one installed version or a list of them. Every version must
// satisfy the constraint. Every comparison is made, so an error in any of
// them is the result even when another alternative holds.
func (m *BeVersionConstraintMatcher) Match(actual any) (bool, error) {
	if m.err != nil {
		return false, m.err
	}
	versions, ok := toVersionStrings(actual)
	if !ok {
		return false, fmt.Errorf("expected an installed version or a list of them.  Got:\n%s", format.Object(actual, 1))
	}
	if len(versions) == 0 {
		return false, errors.New("version-constraint: no installed versions to check")
	}
	all := true
	for _, v := range versions {
		ok, err := m.satisfies(v)
		if err != nil {
			return false, err
		}
		all = all && ok
	}
	return all, nil
}

func (m *BeVersionConstraintMatcher) satisfies(installed string) (bool, error) {
	anyAlt := false
	for _, alt := range m.parsed.Alternatives {
		allCmp := true
		for _, cmp := range alt {
			n, err := m.ordering.Compare(installed, cmp.Version)
			if err != nil {
				var oe operatorError
				if errors.As(err, &oe) {
					err = oe.WithOperator(cmp.Op)
				}
				return false, err
			}
			allCmp = allCmp && holds(cmp.Op, n)
		}
		anyAlt = anyAlt || allCmp
	}
	return anyAlt, nil
}

// holds reports whether an ordering result n (-1, 0, 1) satisfies op.
func holds(op string, n int) bool {
	switch op {
	case ">=":
		return n >= 0
	case "<=":
		return n <= 0
	case ">":
		return n > 0
	case "<":
		return n < 0
	case "!=":
		return n != 0
	default: // "=", "=="
		return n == 0
	}
}

// toVersionStrings accepts a string, []string or []any of strings.
func toVersionStrings(in any) ([]string, bool) {
	switch v := in.(type) {
	case string:
		return []string{v}, true
	case []string:
		return v, true
	case []any:
		out := make([]string, 0, len(v))
		for _, e := range v {
			s, ok := e.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	}
	return nil, false
}

func (m *BeVersionConstraintMatcher) message() string {
	if m.ordering == nil {
		return "to satisfy version constraint"
	}
	return "to satisfy version constraint (ordered by " + m.ordering.Manager() + ")"
}

func (m *BeVersionConstraintMatcher) FailureResult(actual any) MatcherResult {
	return MatcherResult{
		Actual:   actual,
		Message:  m.message(),
		Expected: m.Constraint,
	}
}

func (m *BeVersionConstraintMatcher) NegatedFailureResult(actual any) MatcherResult {
	return MatcherResult{
		Actual:   actual,
		Message:  "not " + m.message(),
		Expected: m.Constraint,
	}
}

// String is what a trace line prints for the matcher.
func (m *BeVersionConstraintMatcher) String() string {
	return "version-constraint: " + m.Constraint
}

func (m *BeVersionConstraintMatcher) MarshalJSON() ([]byte, error) {
	return encodeNoHTMLEscape(map[string]any{"version-constraint": m.Constraint})
}
