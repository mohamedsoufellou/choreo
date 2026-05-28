package devicectl

import "testing"

func TestParseHierarchyJSON(t *testing.T) {
	raw := []byte(`{
  "type": "View",
  "children": [
    {"type": "Button", "text": "Login", "id": "login-btn", "bounds": {"x": 10, "y": 20, "width": 100, "height": 40}}
  ]
}`)
	elements, _, _ := ParseHierarchy(raw)
	if len(elements) == 0 {
		t.Fatal("expected elements")
	}
	if elements[0].Text != "Login" {
		t.Fatalf("text = %q", elements[0].Text)
	}
	if elements[0].ID != "login-btn" {
		t.Fatalf("id = %q", elements[0].ID)
	}
}

func TestCompactHierarchy(t *testing.T) {
	raw := []byte(`{"type":"Button","text":"OK"}`)
	out := CompactHierarchy(raw)
	if out == "" {
		t.Fatal("expected compact output")
	}
}

func TestStepForActionBack(t *testing.T) {
	step, err := StepForAction(ActionRequest{Action: "back"})
	if err != nil {
		t.Fatal(err)
	}
	if step.Type() != "back" {
		t.Fatalf("type = %q", step.Type())
	}
}
