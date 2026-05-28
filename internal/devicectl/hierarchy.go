package devicectl

import (
	"encoding/json"
	"encoding/xml"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	maxExtractElements = 60
	maxScreenElements  = 40
)

// ParseHierarchy parses hierarchy JSON or XML into deduplicated interactive elements.
func ParseHierarchy(raw []byte) (elements []Element, activity, screen string) {
	if len(raw) == 0 {
		return nil, "", ""
	}
	trimmed := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trimmed, "<") {
		return parseHierarchyXML(raw)
	}

	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, "", ""
	}
	var collected []Element
	collectElements(root, &collected)
	return dedupeElements(collected), "", ""
}

func parseHierarchyXML(raw []byte) ([]Element, string, string) {
	decoder := xml.NewDecoder(strings.NewReader(string(raw)))
	var collected []Element
	var activity, screen string

	for {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		attrs := xmlAttrMap(start.Attr)
		tag := start.Name.Local

		if activity == "" {
			if pkg := strings.TrimSpace(attrs["package"]); pkg != "" {
				activity = pkg
			}
		}

		role := strings.TrimSpace(attrs["type"])
		if role == "" {
			role = tag
		}
		if screen == "" && strings.Contains(role, "NavigationBar") {
			if title := firstNonEmpty(attrs["label"], attrs["name"], attrs["value"]); title != "" {
				screen = title
			}
		}

		if el := xmlNodeToElement(attrs, role); el != nil {
			collected = append(collected, *el)
		}
	}

	return dedupeElements(collected), activity, screen
}

func xmlAttrMap(attrs []xml.Attr) map[string]string {
	out := make(map[string]string, len(attrs))
	for _, attr := range attrs {
		out[attr.Name.Local] = attr.Value
	}
	return out
}

func xmlNodeToElement(attrs map[string]string, role string) *Element {
	if attrs["visible"] == "false" || attrs["displayed"] == "false" {
		return nil
	}

	text := firstNonEmpty(
		attrs["label"],
		attrs["text"],
		attrs["value"],
		attrs["content-desc"],
		attrs["contentDescription"],
		attrs["hint"],
	)
	id := firstNonEmpty(attrs["name"], attrs["resource-id"], attrs["resourceId"], attrs["identifier"])

	if text == "" && id == "" {
		return nil
	}
	if text == "" && strings.Contains(strings.ToLower(role), "layout") {
		return nil
	}

	x, y := centerFromAttrs(attrs)
	return &Element{
		Text: Truncate(text, 80),
		ID:   Truncate(id, 60),
		Role: Truncate(role, 40),
		X:    x,
		Y:    y,
	}
}

var androidBoundsRe = regexp.MustCompile(`\[(\d+),(\d+)\]\[(\d+),(\d+)\]`)

func centerFromAttrs(attrs map[string]string) (int, int) {
	if b := strings.TrimSpace(attrs["bounds"]); b != "" {
		return centerFromBoundsString(b)
	}
	return 0, 0
}

func centerFromBoundsString(bounds string) (int, int) {
	return CenterFromBoundsString(bounds)
}

// CenterFromBoundsString parses Android bounds="[x1,y1][x2,y2]" into a center point.
func CenterFromBoundsString(bounds string) (int, int) {
	m := androidBoundsRe.FindStringSubmatch(bounds)
	if len(m) == 5 {
		x1, _ := strconv.Atoi(m[1])
		y1, _ := strconv.Atoi(m[2])
		x2, _ := strconv.Atoi(m[3])
		y2, _ := strconv.Atoi(m[4])
		if x2 > x1 && y2 > y1 {
			return (x1 + x2) / 2, (y1 + y2) / 2
		}
	}
	return 0, 0
}

func centerFromNodeMap(m map[string]any) (int, int) {
	if b, ok := m["bounds"].(string); ok && b != "" {
		if x, y := centerFromBoundsString(b); x > 0 && y > 0 {
			return x, y
		}
	}
	if rect, ok := m["rect"].(map[string]any); ok {
		x := int(num(rect["x"]))
		y := int(num(rect["y"]))
		w := int(num(rect["width"]))
		h := int(num(rect["height"]))
		if w > 0 && h > 0 {
			return x + w/2, y + h/2
		}
	}
	return 0, 0
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v != "" {
			return v
		}
	}
	return ""
}

func collectElements(node any, out *[]Element) {
	if len(*out) >= maxExtractElements*2 {
		return
	}
	switch v := node.(type) {
	case map[string]any:
		if el := nodeToElement(v); el != nil {
			*out = append(*out, *el)
		}
		for _, key := range []string{"children", "child", "nodes", "elements", "subviews", "content"} {
			if child, ok := v[key]; ok {
				collectElements(child, out)
			}
		}
	case []any:
		for _, item := range v {
			collectElements(item, out)
		}
	}
}

func nodeToElement(m map[string]any) *Element {
	text := firstString(m, "text", "label", "name", "title", "value", "contentDescription", "accessibilityLabel")
	id := firstString(m, "resource-id", "resourceId", "id", "identifier", "accessibilityIdentifier")
	role := firstString(m, "class", "type", "role", "elementType", "tagName")
	visible := firstBool(m, "visible", "isVisible", "enabled")

	if text == "" && id == "" {
		return nil
	}
	if visible != nil && !*visible {
		return nil
	}
	if text == "" && strings.Contains(strings.ToLower(role), "layout") {
		return nil
	}
	x, y := centerFromNodeMap(m)
	return &Element{
		Text: Truncate(text, 80),
		ID:   Truncate(id, 60),
		Role: Truncate(role, 40),
		X:    x,
		Y:    y,
	}
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok {
			v = strings.TrimSpace(v)
			if v != "" {
				return v
			}
		}
	}
	return ""
}

func firstBool(m map[string]any, keys ...string) *bool {
	for _, k := range keys {
		if v, ok := m[k].(bool); ok {
			return &v
		}
	}
	return nil
}

func num(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	default:
		return 0
	}
}

// Truncate shortens s to at most max runes with an ellipsis suffix.
func Truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-1] + "…"
}

func dedupeElements(in []Element) []Element {
	seen := map[string]struct{}{}
	out := make([]Element, 0, len(in))
	for _, el := range in {
		key := elementKey(el)
		if key == "" || key == "|" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, el)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return elementScore(out[i]) > elementScore(out[j])
	})
	if len(out) > maxScreenElements {
		out = out[:maxScreenElements]
	}
	return out
}

func elementKey(el Element) string {
	return el.Text + "|" + el.ID + "|" + el.Role
}

func elementScore(el Element) int {
	score := 0
	if el.Text != "" {
		score += 2
	}
	if el.ID != "" {
		score++
	}
	if strings.Contains(strings.ToLower(el.Role), "button") ||
		strings.Contains(strings.ToLower(el.Role), "textfield") ||
		strings.Contains(strings.ToLower(el.Role), "input") ||
		strings.Contains(strings.ToLower(el.Role), "cell") {
		score += 2
	}
	return score
}

const maxHierarchyBytes = 8 * 1024

// CompactHierarchy turns raw hierarchy JSON/XML into a concise text summary.
func CompactHierarchy(raw []byte) string {
	if len(raw) == 0 {
		return "No hierarchy data available."
	}

	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		trimmed := strings.TrimSpace(string(raw))
		if len(trimmed) > maxHierarchyBytes {
			trimmed = trimmed[:maxHierarchyBytes] + "\n…(truncated)"
		}
		return trimmed
	}

	var lines []string
	walkHierarchy(root, 0, &lines)
	if len(lines) == 0 {
		return "Hierarchy parsed but no visible elements found."
	}

	out := strings.Join(lines, "\n")
	if len(out) > maxHierarchyBytes {
		out = out[:maxHierarchyBytes] + "\n…(truncated)"
	}
	return out
}

func walkHierarchy(node any, depth int, lines *[]string) {
	if len(*lines) > 500 {
		return
	}
	switch v := node.(type) {
	case map[string]any:
		extractNode(v, depth, lines)
		for _, key := range []string{"children", "child", "nodes", "elements", "subviews", "content"} {
			if child, ok := v[key]; ok {
				walkHierarchy(child, depth+1, lines)
			}
		}
		for _, val := range v {
			switch val.(type) {
			case map[string]any, []any:
				walkHierarchy(val, depth, lines)
			}
		}
	case []any:
		for _, item := range v {
			walkHierarchy(item, depth, lines)
		}
	}
}

func extractNode(m map[string]any, depth int, lines *[]string) {
	text := firstString(m, "text", "label", "name", "title", "value", "contentDescription", "accessibilityLabel")
	id := firstString(m, "resource-id", "resourceId", "id", "identifier", "accessibilityIdentifier")
	role := firstString(m, "class", "type", "role", "elementType", "tagName")
	visible := firstBool(m, "visible", "isVisible", "enabled")

	if text == "" && id == "" && role == "" {
		return
	}
	if visible != nil && !*visible {
		return
	}

	indent := strings.Repeat("  ", depth)
	line := indent + "-"
	if role != "" {
		line += " [" + role + "]"
	}
	if text != "" {
		line += " " + text
	}
	if id != "" {
		line += " id=" + id
	}
	*lines = append(*lines, line)
}
