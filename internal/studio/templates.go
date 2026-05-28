package studio

import (
	"embed"
	"net/http"
)

//go:embed templates/*.yaml
var templateFS embed.FS

// Template holds metadata and optional content for a flow template.
type Template struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Content     string `json:"content,omitempty"`
}

// templateRegistry defines all available templates with their metadata.
var templateRegistry = []Template{
	{
		ID:          "login",
		Name:        "Login Flow",
		Description: "Standard email/password login flow",
		Category:    "Authentication",
	},
	{
		ID:          "onboarding",
		Name:        "Onboarding / Signup",
		Description: "New user signup/registration",
		Category:    "Authentication",
	},
	{
		ID:          "add-to-cart",
		Name:        "Add to Cart",
		Description: "Add product to shopping cart",
		Category:    "E-commerce",
	},
	{
		ID:          "checkout",
		Name:        "Full Checkout",
		Description: "Complete purchase checkout flow",
		Category:    "E-commerce",
	},
	{
		ID:          "scroll-feed",
		Name:        "Scroll Feed",
		Description: "Scroll through content feed",
		Category:    "Navigation",
	},
	{
		ID:          "search",
		Name:        "Search and Filter",
		Description: "Search and filter content",
		Category:    "Navigation",
	},
	{
		ID:          "navigation",
		Name:        "Tab Navigation",
		Description: "Tab and screen navigation",
		Category:    "Navigation",
	},
	{
		ID:          "form-validation",
		Name:        "Form Validation",
		Description: "Form input validation testing",
		Category:    "Forms",
	},
}

// handleTemplatesList handles GET /api/templates (no id param) — returns all templates without content.
func (s *Server) handleTemplatesList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := r.URL.Query().Get("id")
	if id != "" {
		s.handleTemplateGet(w, r, id)
		return
	}
	writeJSON(w, http.StatusOK, templateRegistry)
}

// handleTemplateGet returns a single template with full YAML content.
func (s *Server) handleTemplateGet(w http.ResponseWriter, r *http.Request, id string) {
	var found *Template
	for i := range templateRegistry {
		if templateRegistry[i].ID == id {
			found = &templateRegistry[i]
			break
		}
	}
	if found == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "template not found"})
		return
	}
	data, err := templateFS.ReadFile("templates/" + id + ".yaml")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not read template"})
		return
	}
	result := *found
	result.Content = string(data)
	writeJSON(w, http.StatusOK, result)
}
