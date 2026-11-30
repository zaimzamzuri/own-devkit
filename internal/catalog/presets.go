package catalog

// Presets are ready-made stacks: the tools a kind of project usually needs,
// installed and started in one go.

// Preset is a ready-made stack.
type Preset struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
	Tools       []PresetTool `json:"tools"`
	// Start lists services to start (and start with OWN DevKit).
	Start []string `json:"start"`
}

// PresetTool is a tool and the version line it wants ("" is the newest).
type PresetTool struct {
	Name string `json:"name"`
	Line string `json:"line"`
}

// Presets, in the order they're shown.
var Presets = []Preset{
	{ID: "laravel", Title: "Laravel", Description: "PHP, Composer, Node.js for Vite, MariaDB, and Mailpit for mail. Then: composer create-project laravel/laravel, in a terminal.",
		Tools: []PresetTool{{"php", "8.4"}, {"composer", ""}, {"node", "24"}, {"mariadb", "11.8"}, {"mailpit", ""}}, Start: []string{"mariadb", "mailpit"}},
	{ID: "wordpress", Title: "WordPress", Description: "PHP, MariaDB and Caddy, so each project folder is a site at NAME.localhost, and Mailpit to see its emails.",
		Tools: []PresetTool{{"php", "8.4"}, {"mariadb", "11.8"}, {"caddy", ""}, {"mailpit", ""}}, Start: []string{"mariadb", "caddy", "mailpit"}},
	{ID: "node-postgres", Title: "Node.js and PostgreSQL", Description: "Node.js (with npm), PostgreSQL, and Mailpit. For Express, Next.js, NestJS and the like.",
		Tools: []PresetTool{{"node", "24"}, {"postgresql", ""}, {"mailpit", ""}}, Start: []string{"postgresql", "mailpit"}},
	{ID: "python-postgres", Title: "Python and PostgreSQL", Description: "Python (with pip), PostgreSQL, and Mailpit. For Django, Flask and FastAPI.",
		Tools: []PresetTool{{"python", ""}, {"postgresql", ""}, {"mailpit", ""}}, Start: []string{"postgresql", "mailpit"}},
	{ID: "go", Title: "Go and PostgreSQL", Description: "The Go toolchain and PostgreSQL.",
		Tools: []PresetTool{{"go", ""}, {"postgresql", ""}}, Start: []string{"postgresql"}},
}

// GetPreset finds a preset.
func GetPreset(id string) (Preset, bool) {
	for _, p := range Presets {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}
