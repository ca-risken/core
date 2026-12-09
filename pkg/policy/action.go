package policy

import (
	"regexp"
	"strings"
)

func CompileAction(pattern string) (*regexp.Regexp, error) {
	const legacy = "get|list"
	if pattern == legacy || strings.HasPrefix(pattern, legacy+"|") {
		pattern = "^[^/]+/(get|list)-[^/]+$" + strings.TrimPrefix(pattern, legacy)
	}
	return regexp.Compile(pattern)
}
