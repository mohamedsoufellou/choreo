package studio

import (
	"fmt"
	"sort"
	"strings"
)

// The planner is the "smart navigator" half of the smart App Tester. It looks
// at what we've already explored vs what the app map knows about, and produces
// a tiny payload that nudges the model toward unvisited territory and away
// from screens we've already covered.
//
// Everything here is computed from in-memory state — zero extra LLM tokens.

type plannerStatus struct {
	VisitedScreens   []string         `json:"visitedScreens,omitempty"`
	UnvisitedTargets []plannerTarget  `json:"unvisitedTargets,omitempty"`
	CoveragePct      int              `json:"coveragePct"`
	NoNewScreenSteps int              `json:"noNewScreenSteps"`
	Saturated        bool             `json:"saturated,omitempty"`
	StopReason       string           `json:"stopReason,omitempty"`
	Hint             string           `json:"hint,omitempty"`
	Pathways         []plannerPathway `json:"pathways,omitempty"`
}

type plannerTarget struct {
	Screen   string   `json:"screen"`
	From     string   `json:"from,omitempty"`
	Via      string   `json:"via,omitempty"`
	Elements []string `json:"elements,omitempty"`
}

type plannerPathway struct {
	From string `json:"from"`
	Step string `json:"step"`
	To   string `json:"to"`
}

// computePlannerStatus returns a compact snapshot of where to go next. The
// model can read this from any tool result to skip screens we already covered.
func computePlannerStatus(session *uxSessionState, m *AppMap, currentScreenKey string) plannerStatus {
	if session == nil {
		return plannerStatus{}
	}
	visited := map[string]bool{}
	for _, k := range session.visitedScreenList() {
		visited[k] = true
	}

	known := 0
	if m != nil {
		known = len(m.Screens)
	}

	visitedCount := len(visited)
	coverage := 0
	if known > 0 {
		coverage = visitedCount * 100 / known
		if coverage > 100 {
			coverage = 100
		}
	}

	st := plannerStatus{
		VisitedScreens: sortedKeys(visited),
		CoveragePct:    coverage,
	}

	if m != nil && len(m.Screens) > 0 {
		st.UnvisitedTargets = buildUnvisitedTargets(m, visited, currentScreenKey, 5)
		st.Pathways = buildReturnPathways(m, currentScreenKey, 4)
	}

	streak := 0
	session.mu.Lock()
	streak = session.noNewScreenStreak
	session.mu.Unlock()
	st.NoNewScreenSteps = streak

	// Saturation logic: when we've covered most of what the app map knows AND
	// we've stopped finding new territory, signal that the bot should wrap up.
	if !session.isDeepReview() && known >= 4 && coverage >= 70 && streak >= 6 {
		st.Saturated = true
		st.StopReason = "Most known screens visited and no new territory found in the last few steps — call finish_exploration."
	}

	// Hint copy is human-readable and shown to the LLM in tool results.
	switch {
	case st.Saturated:
		st.Hint = st.StopReason
	case len(st.UnvisitedTargets) > 0:
		names := make([]string, 0, len(st.UnvisitedTargets))
		for _, t := range st.UnvisitedTargets {
			if t.From != "" {
				names = append(names, fmt.Sprintf("%s (from %s via %s)", t.Screen, t.From, t.Via))
			} else {
				names = append(names, t.Screen)
			}
			if len(names) >= 3 {
				break
			}
		}
		st.Hint = "Unvisited screens to try next: " + strings.Join(names, "; ") + "."
	case streak >= 3:
		st.Hint = fmt.Sprintf("%d actions without reaching a new screen — try - back or a different button instead of repeating.", streak)
	case visitedCount > 0 && known == visitedCount:
		st.Hint = "All discovered screens visited — try interactions on the current screen or call finish_exploration."
	}
	return st
}

func buildUnvisitedTargets(m *AppMap, visited map[string]bool, currentScreen string, limit int) []plannerTarget {
	if m == nil {
		return nil
	}
	// Index nav edges by destination so we can suggest a known way in.
	byTo := map[string][]NavEdge{}
	for _, edge := range m.Nav {
		if edge.To == "" {
			continue
		}
		byTo[edge.To] = append(byTo[edge.To], edge)
	}

	type scored struct {
		t     plannerTarget
		score int
	}
	scoredList := make([]scored, 0, len(m.Screens))
	for key, entry := range m.Screens {
		if key == "" || visited[key] {
			continue
		}
		target := plannerTarget{Screen: key}

		// Prefer screens reachable from the current screen.
		score := 0
		var bestEdge *NavEdge
		for i := range byTo[key] {
			e := &byTo[key][i]
			if e.From == currentScreen {
				bestEdge = e
				score += 6
				break
			}
			if bestEdge == nil {
				bestEdge = e
			}
		}
		if bestEdge != nil {
			target.From = bestEdge.From
			target.Via = bestEdge.Step
			score += 2
		}
		// Slight preference for richer screens (more elements = more value).
		if n := len(entry.Elements); n > 0 {
			score += min(n/4, 5)
		}
		// Top-3 element labels make for human-readable targets.
		labels := make([]string, 0, 3)
		for _, el := range entry.Elements {
			if t := strings.TrimSpace(el.Text); t != "" {
				labels = append(labels, truncate(t, 24))
				if len(labels) >= 3 {
					break
				}
			}
		}
		target.Elements = labels
		scoredList = append(scoredList, scored{t: target, score: score})
	}

	sort.SliceStable(scoredList, func(i, j int) bool {
		if scoredList[i].score == scoredList[j].score {
			return scoredList[i].t.Screen < scoredList[j].t.Screen
		}
		return scoredList[i].score > scoredList[j].score
	})

	if limit <= 0 {
		limit = 5
	}
	out := make([]plannerTarget, 0, limit)
	for _, s := range scoredList {
		out = append(out, s.t)
		if len(out) >= limit {
			break
		}
	}
	return out
}

func buildReturnPathways(m *AppMap, currentScreen string, limit int) []plannerPathway {
	if m == nil || currentScreen == "" {
		return nil
	}
	out := make([]plannerPathway, 0, limit)
	// Edges leading INTO the current screen tell us how to get back here.
	for _, edge := range m.Nav {
		if edge.To != currentScreen || edge.From == "" || edge.From == currentScreen {
			continue
		}
		out = append(out, plannerPathway{From: edge.From, Step: edge.Step, To: edge.To})
		if len(out) >= limit {
			break
		}
	}
	return out
}

func sortedKeys(m map[string]bool) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// attachPlannerStatus copies the planner snapshot into a tool result map so
// the model sees it on every observe / perform call. It's tiny on purpose.
func attachPlannerStatus(out map[string]any, status plannerStatus) {
	if out == nil {
		return
	}
	if len(status.VisitedScreens) == 0 && len(status.UnvisitedTargets) == 0 &&
		status.CoveragePct == 0 && status.NoNewScreenSteps == 0 && status.Hint == "" {
		return
	}
	out["planner"] = status
}
