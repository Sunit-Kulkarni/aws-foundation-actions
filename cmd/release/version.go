package main

import (
	"fmt"
	"regexp"
	"strconv"
)

// version is a release's number.
type version [3]int

// released is how a release's tag is written: no leading zeros, and
// nothing after the third number.
var released = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// parseVersion reads a version written as vMAJOR.MINOR.PATCH.
func parseVersion(text string) (version, error) {
	parts := released.FindStringSubmatch(text)
	if parts == nil {
		return version{}, fmt.Errorf("%q is not a version: write it as vMAJOR.MINOR.PATCH, such as v0.1.0", text)
	}
	var v version
	for i := range v {
		n, err := strconv.Atoi(parts[i+1])
		if err != nil {
			return version{}, fmt.Errorf("%q is not a version: %w", text, err)
		}
		v[i] = n
	}
	return v, nil
}

func (v version) String() string { return fmt.Sprintf("v%d.%d.%d", v[0], v[1], v[2]) }

// above says whether v comes after other.
func (v version) above(other version) bool {
	for i := range v {
		if v[i] != other[i] {
			return v[i] > other[i]
		}
	}
	return false
}
