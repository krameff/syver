package resource

import (
	"errors"
	"fmt"

	"github.com/krameff/syver/matchers"
	"github.com/samber/lo"
)

var errMissingRequiredAttribute = errors.New("syntax error: missing required attribute")

// errEmptyMatcher is returned for `{}` used where a matcher is expected. It is
// deliberately worded like the other syntax errors here: the spec is wrong, not
// the system under test.
var errEmptyMatcher = errors.New("syntax error: invalid matcher configuration. An empty map asserts nothing, exactly one matcher is required")

// errEmptyMatcherGroup is wrapped by emptyMatcherGroupError for a named group
// with no sub-matchers: `and: []`, `or: []`, `contain-elements: []` or
// `gjson: {}`. Each of those asserts nothing. `and`, `contain-elements` and
// `gjson` are vacuously true, so the test passed without the value ever being
// looked at; `or` is vacuously false, which `not:` turns into the same silent
// pass. `consist-of: []` is not one of them: it asserts the value is empty. A
// bare `[]` (`stderr: []`) is not either, because `syver add` writes it and
// existing specs depend on it.
var errEmptyMatcherGroup = errors.New("asserts nothing, at least one matcher is required")

func emptyMatcherGroupError(name string) error {
	return fmt.Errorf("syntax error: invalid '%s' argument. An empty value %w", name, errEmptyMatcherGroup)
}

// ErrVersionConstraintOutsidePackage is the version-constraint keyword used
// anywhere but a package: check's versions:, where it would have no package
// manager to order by. docs/package-versions.md quotes it.
var ErrVersionConstraintOutsidePackage = errors.New("syntax error: version-constraint orders package versions and is valid only under package: versions")

func matcherToGomegaMatcher(matcher any) (matchers.SyverMatcher, error) {
	// Default matchers
	switch x := matcher.(type) {
	case matchers.SyverMatcher:
		// Already bound by the resource, such as a package: check's
		// version-constraint (bindVersionConstraints). YAML never decodes to
		// one.
		return x, nil
	case string:
		return matchers.WithSafeTransform(matchers.ToString{}, matchers.Equal(x)), nil
	case float64, int:
		return matchers.WithSafeTransform(matchers.ToNumeric{}, matchers.BeNumerically("eq", x)), nil
	case bool:
		return matchers.Equal(x), nil
	case []any:
		subMatchers, err := sliceToGomega(x, "")
		if err != nil {
			return nil, err
		}
		var interfaceSlice []any
		for _, d := range subMatchers {
			interfaceSlice = append(interfaceSlice, d)
		}
		return matchers.ContainElements(interfaceSlice...), nil
	}
	if matcher == nil {
		return nil, errMissingRequiredAttribute
	}
	matcherMap, ok := matcher.(map[string]any)
	if !ok {
		return nil, invalidArgSyntaxError("matcher", "map", matcher)
		//panic(fmt.Sprintf("Syntax Error: Unexpected matcher type: %T\n\n", matcher))
	}
	keys := lo.Keys(matcherMap)
	// Guard the empty case before indexing keys[0]. An empty map asserts
	// nothing, so it is a spec mistake rather than a match failure -- but
	// without this it panics with an index-out-of-range instead of saying so.
	if len(keys) == 0 {
		return nil, errEmptyMatcher
	}
	if len(keys) > 1 {
		return nil, fmt.Errorf("syntax error: invalid matcher configuration. At a given nesting level, only one matcher is allowed. Found multiple matchers: %q", keys)
	}
	matchType := keys[0]
	value := matcherMap[matchType]
	switch matchType {
	case "equal":
		return matchers.Equal(value), nil
	case "have-prefix":
		v, isStr := value.(string)
		if !isStr {
			return nil, invalidArgSyntaxError("have-prefix", "string", value)
		}
		return matchers.WithSafeTransform(matchers.ToString{}, matchers.HavePrefix(v)), nil
	case "have-suffix":
		v, isStr := value.(string)
		if !isStr {
			return nil, invalidArgSyntaxError("have-suffix", "string", value)
		}
		return matchers.WithSafeTransform(matchers.ToString{}, matchers.HaveSuffix(v)), nil
	case "match-regexp":
		v, isStr := value.(string)
		if !isStr {
			return nil, invalidArgSyntaxError("match-regexp", "string", value)
		}
		return matchers.WithSafeTransform(matchers.ToString{}, matchers.MatchRegexp(v)), nil
	case "contain-substring":
		v, isStr := value.(string)
		if !isStr {
			return nil, invalidArgSyntaxError("contain-substring", "string", value)

		}
		return matchers.WithSafeTransform(matchers.ToString{}, matchers.ContainSubstring(v)), nil
	case "have-len":
		var v int
		switch val := value.(type) {
		case float64:
			v = int(val)
		case int:
			v = val
		default:
			return nil, invalidArgSyntaxError("have-len", "numeric", value)
		}
		return matchers.HaveLen(v), nil
	case "have-patterns":
		_, isArr := value.([]any)
		if !isArr {
			return nil, invalidArgSyntaxError("have-patterns", "array", value)

		}
		return matchers.WithSafeTransform(matchers.ToString{}, matchers.HavePatterns(value)), nil
	case "have-key":
		subMatcher, err := matcherToGomegaMatcher(value)
		if err != nil {
			return nil, err
		}
		return matchers.HaveKey(subMatcher), nil
	case "contain-element":
		switch value.(type) {
		case map[string]any, string, float64, int, matchers.SyverMatcher:
		default:
			return nil, invalidArgSyntaxError("contain-element", "matcher, string or numeric", value)

		}
		subMatcher, err := matcherToGomegaMatcher(value)
		if err != nil {
			return nil, err
		}
		return matchers.WithSafeTransform(matchers.ToArray{}, matchers.ContainElement(subMatcher)), nil
	case "contain-elements":
		subMatchers, err := sliceToGomega(value, "contains-elements")
		if err != nil {
			return nil, err
		}
		if len(subMatchers) == 0 {
			return nil, emptyMatcherGroupError(matchType)
		}
		var interfaceSlice []any
		for _, d := range subMatchers {
			interfaceSlice = append(interfaceSlice, d)
		}
		return matchers.WithSafeTransform(matchers.ToArray{}, matchers.ContainElements(interfaceSlice...)), nil
	case "not":
		subMatcher, err := matcherToGomegaMatcher(value)
		if err != nil {
			return nil, err
		}
		return matchers.Not(subMatcher), nil
	case "consist-of":
		subMatchers, err := sliceToGomega(value, "consist-of")
		if err != nil {
			return nil, err
		}
		var interfaceSlice []any
		for _, d := range subMatchers {
			interfaceSlice = append(interfaceSlice, d)
		}
		return matchers.ConsistOf(interfaceSlice...), nil
	case "and":
		subMatchers, err := sliceToGomega(value, "and")
		if err != nil {
			return nil, err
		}
		if len(subMatchers) == 0 {
			return nil, emptyMatcherGroupError(matchType)
		}
		return matchers.And(subMatchers...), nil
	case "or":
		subMatchers, err := sliceToGomega(value, "or")
		if err != nil {
			return nil, err
		}
		if len(subMatchers) == 0 {
			return nil, emptyMatcherGroupError(matchType)
		}
		return matchers.Or(subMatchers...), nil
	case "gt", "ge", "lt", "le":
		return matchers.WithSafeTransform(matchers.ToNumeric{}, matchers.BeNumerically(matchType, value)), nil

	case "semver-constraint":
		v, isStr := value.(string)
		if !isStr {
			return nil, invalidArgSyntaxError("semver-constraint", "string", value)

		}
		return matchers.BeSemverConstraint(v), nil
	case "version-constraint":
		if _, isStr := value.(string); !isStr {
			return nil, invalidArgSyntaxError("version-constraint", "string", value)
		}
		return nil, ErrVersionConstraintOutsidePackage
	case "gjson":
		var subMatchers []matchers.SyverMatcher
		valueI, ok := value.(map[string]any)
		if !ok {
			return nil, invalidArgSyntaxError("gjson", "map", value)
		}
		if len(valueI) == 0 {
			return nil, emptyMatcherGroupError(matchType)
		}
		for key, val := range valueI {
			subMatcher, err := matcherToGomegaMatcher(val)
			if err != nil {
				return nil, err
			}
			subMatchers = append(subMatchers, matchers.WithSafeTransform(matchers.Gjson{Path: key}, subMatcher))

		}
		return matchers.And(subMatchers...), nil
	default:
		return nil, fmt.Errorf("syntax error: unknown matcher: %s", matchType)

	}
}

func sliceToGomega(value any, name string) ([]matchers.SyverMatcher, error) {
	valueI, ok := value.([]any)
	if !ok {
		return nil, invalidArgSyntaxError(name, "array", value)
	}
	var subMatchers []matchers.SyverMatcher
	for _, v := range valueI {
		subMatcher, err := matcherToGomegaMatcher(v)
		if err != nil {
			return nil, err
		}
		subMatchers = append(subMatchers, subMatcher)
	}
	return subMatchers, nil
}

func invalidArgSyntaxError(name, expected string, value any) error {
	return fmt.Errorf("syntax error: invalid '%s' argument. Expected %s value, but received: %T: %v", name, expected, value, value)
}
