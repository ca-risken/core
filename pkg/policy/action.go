package policy

import (
	"regexp"
	"strings"
)

func CompileAction(pattern string) (*regexp.Regexp, error) {
	alternatives := strings.Split(pattern, "|")
	for index, alternative := range alternatives {
		switch alternative {
		case "get", "list":
			alternatives[index] = "^[^/]+/" + alternative + "-[^/]+$"
		}
	}
	return regexp.Compile(strings.Join(alternatives, "|"))
}
