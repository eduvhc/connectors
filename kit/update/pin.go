package update

import (
	"fmt"
	"strconv"
	"strings"
)

func acceptUpTo(max string) (func(string) bool, error) {
	max = strings.TrimPrefix(strings.TrimSpace(max), "v")
	if max == "" {
		return func(string) bool { return true }, nil
	}
	parts := strings.Split(max, ".")
	if len(parts) > 2 {
		return nil, fmt.Errorf("invalid update limit %q: use MAJOR or MAJOR.MINOR", max)
	}
	limit := make([]int, len(parts))
	for index, part := range parts {
		number, err := strconv.Atoi(part)
		if err != nil || number < 0 {
			return nil, fmt.Errorf("invalid update limit %q: use MAJOR or MAJOR.MINOR", max)
		}
		limit[index] = number
	}
	return func(version string) bool {
		canonical, err := canonicalVersion(version)
		if err != nil {
			return false
		}
		fields := strings.SplitN(canonical, ".", 3)
		for index, bound := range limit {
			number, err := strconv.Atoi(fields[index])
			if err != nil || number > bound {
				return false
			}
			if number < bound {
				return true
			}
		}
		return true
	}, nil
}
