package studio

import (
	"testing"

	"github.com/mohamedsoufellou/choreo/pkg/flow"
)

func TestFindAppMapElementByText(t *testing.T) {
	m := &AppMap{
		Screens: map[string]ScreenEntry{
			"home": {
				Elements: []DiscoveredElement{
					{Text: "Chicken", ID: "category-chicken", Role: "Button"},
				},
			},
		},
	}
	el, ok := findAppMapElement(m, "home", flow.Selector{Text: "Chicken"})
	if !ok || el.ID != "category-chicken" {
		t.Fatalf("element=%+v ok=%v", el, ok)
	}
}

func TestFindAppMapElementLabelAsIDMistake(t *testing.T) {
	m := &AppMap{
		Screens: map[string]ScreenEntry{
			"home": {
				Elements: []DiscoveredElement{{Text: "Chicken", ID: "category-chicken"}},
			},
		},
	}
	el, ok := findAppMapElement(m, "home", flow.Selector{ID: "Chicken"})
	if !ok || el.ID != "category-chicken" {
		t.Fatalf("should map mistaken id label to element, got %+v ok=%v", el, ok)
	}
}

func TestSuggestTapYAML(t *testing.T) {
	got := suggestTapYAML(DiscoveredElement{Text: "Chicken", ID: "category-chicken"})
	want := `tapOn: {id: "category-chicken", text: "Chicken"}`
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestResolveAgentExploreStep(t *testing.T) {
	s := &Server{opts: Options{RootDir: t.TempDir()}}
	actx := AgentContext{AppID: "com.test.app"}
	m := &AppMap{
		AppID: "com.test.app",
		Screens: map[string]ScreenEntry{
			"home": {Elements: []DiscoveredElement{{Text: "Chicken", ID: "cat-chicken"}}},
		},
	}
	path := appMapPath(s.opts.RootDir, m.AppID)
	if err := saveAppMap(path, m); err != nil {
		t.Fatal(err)
	}
	s.journalSetLastScreenKey("home")

	step := &flow.TapOnStep{Selector: flow.Selector{ID: "Chicken"}}
	resolved, note, ok := s.resolveAgentExploreStep(actx, "home", step)
	if !ok {
		t.Fatal("expected resolve")
	}
	tap, ok := resolved.(*flow.TapOnStep)
	if !ok || tap.Selector.ID != "cat-chicken" {
		t.Fatalf("resolved=%+v", resolved)
	}
	if note == "" {
		t.Fatal("expected note")
	}
}
