package shared

import (
	"regexp"
	"strconv"
	"strings"
)

// ParseBoundsAttr parses Android bounds attribute "[x1,y1][x2,y2]".
func ParseBoundsAttr(bounds string) (x, y, width, height int, ok bool) {
	re := regexp.MustCompile(`\[(\d+),(\d+)\]\[(\d+),(\d+)\]`)
	matches := re.FindStringSubmatch(bounds)
	if len(matches) != 5 {
		return 0, 0, 0, 0, false
	}
	x1, _ := strconv.Atoi(matches[1])
	y1, _ := strconv.Atoi(matches[2])
	x2, _ := strconv.Atoi(matches[3])
	y2, _ := strconv.Atoi(matches[4])
	return x1, y1, x2 - x1, y2 - y1, true
}

// ParseBoolAttr parses common XML boolean attribute values.
func ParseBoolAttr(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "1", "yes":
		return true
	default:
		return false
	}
}
