package cli

import (
	"strings"
)

// flagsTakingAdjacentValue lists flags whose value is the next argv token (not booleans).
// Keep in sync when adding string/int slice flags that use a separate value token.
func flagsTakingAdjacentValue() map[string]struct{} {
	return map[string]struct{}{
		"-p":                      {},
		"--platform":              {},
		"--device":                {},
		"-udid":                   {},
		"-d":                      {},
		"--driver":                {},
		"--appium-url":            {},
		"--caps":                  {},
		"--app-file":              {},
		"--team-id":               {},
		"--wda-bundle-id":         {},
		"--start-emulator":        {},
		"--start-simulator":       {},
		"--boot-timeout":          {},
		"--driver-start-timeout":  {},
		"--config":                {},
		"--env-file":              {},
		"--output":                {},
		"--parallel":              {},
		"--browser":               {},
		"--user-data-dir":         {},
		"--wait-for-idle-timeout": {},
		"--typing-frequency":      {},
		"-e":                      {},
		"--env":                   {},
		"--include-tags":          {},
		"--exclude-tags":          {},
	}
}

func consumeFlagTail(a []string, i int) (chunk []string, nextIdx int) {
	tok := a[i]
	if strings.HasPrefix(tok, "-") && strings.Contains(tok, "=") {
		return []string{tok}, i + 1
	}

	nextTakers := flagsTakingAdjacentValue()
	if _, ok := nextTakers[tok]; ok && i+1 < len(a) && !strings.HasPrefix(a[i+1], "-") {
		return []string{tok, a[i+1]}, i + 2
	}

	return []string{tok}, i + 1
}

// reorderFlowArgsAfterVerb moves trailing flags before positional flow paths.
// urfave/cli v2 follows POSIX convention: flags before args. Users often write
// "choreo test flow.yaml --platform ios".
func reorderFlowArgsAfterVerb(orig []string) []string {
	if len(orig) < 2 {
		return orig
	}

	leader := orig[1]
	switch leader {
	case "wda", "version", "v", "help", "h", "studio":
		return orig
	}

	withTest := leader == "test"
	tail := orig[2:]
	if !withTest {
		tail = orig[1:]
	}

	tail = reorderTail(tail)

	out := make([]string, 0, len(orig)+2)
	out = append(out, orig[0])
	if withTest {
		out = append(out, "test")
	}
	out = append(out, tail...)
	return out
}

func reorderTail(tail []string) []string {
	if len(tail) == 0 {
		return tail
	}

	type phase int
	const (
		phaseLeadingFlags phase = iota
		phasePaths
		phaseTrailingFlags
	)

	var leading, trailing [][]string
	var paths []string
	p := phaseLeadingFlags

	for i := 0; i < len(tail); {
		tok := tail[i]
		if tok == "--" {
			paths = append(paths, tail[i+1:]...)
			break
		}
		if strings.HasPrefix(tok, "-") {
			chunk, ni := consumeFlagTail(tail, i)
			switch p {
			case phaseLeadingFlags:
				leading = append(leading, chunk)
			case phasePaths:
				p = phaseTrailingFlags
				fallthrough
			case phaseTrailingFlags:
				trailing = append(trailing, chunk)
			}
			i = ni
			continue
		}

		paths = append(paths, tok)
		if p == phaseLeadingFlags {
			p = phasePaths
		}
		i++
	}

	out := make([]string, 0, len(tail))
	for _, c := range leading {
		out = append(out, c...)
	}
	for _, c := range trailing {
		out = append(out, c...)
	}
	out = append(out, paths...)
	return out
}
