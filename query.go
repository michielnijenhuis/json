package json

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type segment struct {
	kind  segmentKind
	value string
	regex *regexp.Regexp
}

type segmentKind int

const (
	segLiteral segmentKind = iota
	segWildcard
	segRegex
)

// The Query func queries a deserialized JSON value (map[string]any, []any, or scalar)
// using Laravel-style dot notation with "*" wildcards and "[<regex>]" segments.
func Query(data any, path string, fallback ...any) (any, error) {
	var def any
	if len(fallback) > 0 {
		def = fallback[0]
	}

	if data == nil {
		return def, nil
	}
	if path == "" {
		return data, nil
	}

	segments, err := parsePath(path)
	if err != nil {
		return nil, err
	}

	return evalSegments(data, segments, def), nil
}

// parsePath parses dot-notation paths with "*" wildcards and "[<regex>]" segments.
// Regex patterns inside "[...]" may contain "." and "]" characters without breaking parsing.
func parsePath(path string) ([]segment, error) {
	var segments []segment
	var buf strings.Builder

	inSegmentBracket := false
	inRegexCharClass := false
	escaped := false

	flushLiteral := func() {
		if buf.Len() == 0 {
			return
		}
		raw := buf.String()
		buf.Reset()
		if raw == "*" {
			segments = append(segments, segment{kind: segWildcard, value: raw})
		} else {
			segments = append(segments, segment{kind: segLiteral, value: raw})
		}
	}

	for i := 0; i < len(path); i++ {
		ch := path[i]

		if inSegmentBracket {
			if escaped {
				buf.WriteByte(ch)
				escaped = false
				continue
			}
			if ch == '\\' {
				buf.WriteByte(ch)
				escaped = true
				continue
			}

			if ch == '[' {
				inRegexCharClass = true
				buf.WriteByte(ch)
				continue
			}

			if ch == ']' {
				if inRegexCharClass {
					// Closes the regex character class (e.g. [0-9]), not the path segment.
					inRegexCharClass = false
					buf.WriteByte(ch)
					continue
				}

				// Closes the path "[<regex>]" segment.
				pattern := buf.String()
				buf.Reset()
				re, err := regexp.Compile(pattern)
				if err != nil {
					return nil, fmt.Errorf("invalid regex in path segment [%s]: %w", pattern, err)
				}
				segments = append(segments, segment{
					kind:  segRegex,
					value: pattern,
					regex: re,
				})
				inSegmentBracket = false
				continue
			}

			buf.WriteByte(ch)
			continue
		}

		switch ch {
		case '[':
			flushLiteral()
			inSegmentBracket = true
			inRegexCharClass = false
			escaped = false
		case '.':
			flushLiteral()
		default:
			buf.WriteByte(ch)
		}
	}

	if escaped {
		return nil, fmt.Errorf("trailing escape '\\' in path %q", path)
	}
	if inSegmentBracket {
		return nil, fmt.Errorf("unclosed '[' in path %q", path)
	}

	flushLiteral()
	return segments, nil
}

func evalSegments(current any, segments []segment, def any) any {
	if len(segments) == 0 {
		return current
	}

	seg := segments[0]
	rest := segments[1:]

	switch seg.kind {
	case segWildcard:
		switch node := current.(type) {
		case map[string]any:
			keys := sortedKeys(node)
			out := make([]any, 0, len(keys))
			for _, k := range keys {
				res := evalSegments(node[k], rest, missSentinel)
				if res != missSentinel {
					out = append(out, res)
				}
			}
			return out
		case []any:
			out := make([]any, 0, len(node))
			for _, item := range node {
				res := evalSegments(item, rest, missSentinel)
				if res != missSentinel {
					out = append(out, res)
				}
			}
			return out
		default:
			if def == missSentinel {
				return missSentinel
			}
			return def
		}

	case segRegex:
		node, ok := current.(map[string]any)
		if !ok {
			if def == missSentinel {
				return missSentinel
			}
			return def
		}
		keys := sortedKeys(node)
		out := make([]any, 0)
		for _, k := range keys {
			if seg.regex.MatchString(k) {
				res := evalSegments(node[k], rest, missSentinel)
				if res != missSentinel {
					out = append(out, res)
				}
			}
		}
		if len(out) == 0 && len(rest) > 0 {
			if def == missSentinel {
				return missSentinel
			}
			return def
		}
		return out

	case segLiteral:
		switch node := current.(type) {
		case map[string]any:
			next, exists := node[seg.value]
			if !exists {
				if def == missSentinel {
					return missSentinel
				}
				return def
			}
			return evalSegments(next, rest, def)
		case []any:
			idx, err := strconv.Atoi(seg.value)
			if err != nil || idx < 0 || idx >= len(node) {
				if def == missSentinel {
					return missSentinel
				}
				return def
			}
			return evalSegments(node[idx], rest, def)
		default:
			if def == missSentinel {
				return missSentinel
			}
			return def
		}
	}

	return def
}

type sentinel struct{}

var missSentinel = sentinel{}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
