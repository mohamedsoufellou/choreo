package devicectl

// Element is a compact interactive UI element record.
type Element struct {
	Text string `json:"text,omitempty"`
	ID   string `json:"id,omitempty"`
	Role string `json:"role,omitempty"`
	X    int    `json:"x,omitempty"`
	Y    int    `json:"y,omitempty"`
}

// HasCenter reports whether the element has a usable tap center.
func (e Element) HasCenter() bool {
	return e.X > 0 && e.Y > 0
}
