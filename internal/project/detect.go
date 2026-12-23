// Package project reads a project folder and says what it is, what it
// needs and how it runs, from the files every project already has:
// composer.json, package.json, requirements.txt or pyproject.toml, go.mod,
// WordPress's version file, Venturi's, and .env. Nothing in the folder is
// changed.
package project

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

// Need is a tool a project needs, at a version line it accepts.
type Need struct {
	Tool string `json:"tool"`          // php, node, python, go, composer, mariadb...
	Min  string `json:"min,omitempty"` // the lowest line it accepts: 8.2, 20
}

// Command is something run in the project's folder. Args may hold
// {port} (the port OWN DevKit gives the project) and {python} (the
// project's own Python, in .venv, once it has one).
type Command struct {
	Name string   `json:"name"` // web, vite, install...
	Args []string `json:"args"`
	// Show is the command as a person would type it.
	Show string `json:"show"`
	// Serves: it's the dev server NAME.localhost forwards to.
	Serves bool `json:"serves,omitempty"`
	// Unless: a file or folder whose presence means this setup step was
	// done (vendor, node_modules, .venv, .env).
	Unless string `json:"unless,omitempty"`
}

// Info is what a project is.
type Info struct {
	Name  string `json:"name"`
	Dir   string `json:"dir"`
	Kind  string `json:"kind"`  // laravel, wordpress, next, django, go, static, ...
	Title string `json:"title"` // Laravel 12, Next.js 16, WordPress 6.9
	// Serve is how NAME.localhost shows it: "php" (Caddy with PHP, from
	// Root), "static" (Caddy, files from Root), "proxy" (Caddy forwards to
	// its dev server) or "" (nothing to open, a library say).
	Serve string    `json:"serve"`
	Root  string    `json:"root,omitempty"`
	Needs []Need    `json:"needs"`
	Setup []Command `json:"setup,omitempty"`
	Dev   []Command `json:"dev,omitempty"`
	// Database is the database it expects, and DBTool the server.
	Database string   `json:"database,omitempty"`
	DBTool   string   `json:"dbTool,omitempty"`
	Notes    []string `json:"notes,omitempty"`
	// Twin is another project whose folder makes the same address, and has it.
	Twin string `json:"twin,omitempty"`
	// Env is what its commands are told besides; {dbhost} is the
	// database server's 127.0.0.1:port.
	Env map[string]string `json:"env,omitempty"`
}

// Detect reads a project folder.
func Detect(dir string) Info {
	in := Info{Name: filepath.Base(dir), Dir: dir}
	has := func(p string) bool { _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(p))); return err == nil }
	switch {
	case has("wp-includes/version.php"):
		wordpress(dir, &in)
	case has("venturi") && has("app/boot.php") && has("public/index.php"):
		venturi(dir, &in)
	case has("composer.json"):
		phpProject(dir, &in, has)
	case has("Gemfile"): // before package.json: Rails apps often have one too
		rubyProject(dir, &in, has)
	case has("package.json"):
		nodeProject(dir, &in, has)
	case has("manage.py") || has("requirements.txt") || has("pyproject.toml"):
		pythonProject(dir, &in, has)
	case has("go.mod"):
		goProject(dir, &in)
	case has("index.php") || has("public/index.php"):
		in.Kind, in.Title, in.Serve = "php", "PHP", "php"
		in.Root = dir
		if !has("index.php") {
			in.Root = filepath.Join(dir, "public") // served from public/, as most PHP apps are
		}
		in.Needs = []Need{{Tool: "php"}}
	case has("index.html") || has("public/index.html"):
		in.Kind, in.Title, in.Serve, in.Root = "static", "Static site", "static", dir
		if !has("index.html") {
			in.Root = filepath.Join(dir, "public")
		}
	default:
		in.Kind, in.Title = "folder", "A folder"
		if empty(dir) {
			in.Kind, in.Title = "empty", "Empty"
		}
	}
	if in.Needs == nil {
		in.Needs = []Need{}
	}
	return in
}

func empty(dir string) bool {
	e, _ := os.ReadDir(dir)
	return len(e) == 0
}

func readJSON(path string, v any) bool {
	b, err := os.ReadFile(path)
	return err == nil && json.Unmarshal(b, v) == nil
}

var lineRe = regexp.MustCompile(`(\d+)(?:\.(\d+))?`)

// minLine is the lowest version line a constraint such as "^8.2",
// ">=8.1 <8.5", "^7.4|^8.0" or ">=20" accepts: 8.2, 8.1, 7.4, 20.
func minLine(constraint string) string {
	best := ""
	for _, alt := range strings.Split(constraint, "|") {
		m := lineRe.FindStringSubmatch(alt)
		if m == nil {
			continue
		}
		v := m[1]
		if m[2] != "" {
			v += "." + m[2]
		}
		if best == "" || less(v, best) {
			best = v
		}
	}
	return best
}

// twoParts is a version's first two parts: 6.9.1 → 6.9.
func twoParts(v string) string {
	p := strings.Split(v, ".")
	return strings.Join(p[:min(2, len(p))], ".")
}

// major is a constraint's first number: "^12.0" → 12.
func major(constraint string) string {
	if m := lineRe.FindStringSubmatch(constraint); m != nil {
		return m[1]
	}
	return ""
}

func less(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		if len(pa[i]) != len(pb[i]) {
			return len(pa[i]) < len(pb[i])
		}
		if pa[i] != pb[i] {
			return pa[i] < pb[i]
		}
	}
	return len(pa) < len(pb)
}

// ---- PHP

func wordpress(dir string, in *Info) {
	in.Kind, in.Title, in.Serve, in.Root = "wordpress", "WordPress", "php", dir
	if b, err := os.ReadFile(filepath.Join(dir, "wp-includes", "version.php")); err == nil {
		if m := regexp.MustCompile(`\$wp_version\s*=\s*'([0-9.]+)'`).FindSubmatch(b); m != nil {
			in.Title = "WordPress " + twoParts(string(m[1]))
		}
	}
	in.Needs = []Need{{Tool: "php"}, {Tool: "mariadb"}}
	in.DBTool = "mariadb"
	in.Database = dbName(in.Name)
	if b, err := os.ReadFile(filepath.Join(dir, "wp-config.php")); err == nil {
		if m := regexp.MustCompile(`define\(\s*['"]DB_NAME['"]\s*,\s*['"]([^'"]+)['"]`).FindSubmatch(b); m != nil {
			in.Database = string(m[1])
		}
	} else {
		in.Notes = append(in.Notes, "WordPress asks for its database on the first visit: database "+in.Database+", user root, no password, host 127.0.0.1 with MariaDB's port.")
	}
}

// venturi: Venturi (sales funnels and checkout, plain PHP), served from
// public/, its database in MariaDB. Its first run installs it with its own
// installer, and its background worker (emails, webhooks, ad events) runs
// beside it; the owner's sign-in, made at install, is in its notes.
func venturi(dir string, in *Info) {
	in.Kind, in.Title, in.Serve, in.Root = "venturi", "Venturi", "php", filepath.Join(dir, "public")
	if m := regexp.MustCompile(`VENTURI_VERSION\s*=\s*'([0-9.]+)'`).FindStringSubmatch(readAll(filepath.Join(dir, "app", "boot.php"))); m != nil {
		in.Title = "Venturi " + twoParts(m[1])
	}
	in.Needs = []Need{{Tool: "php", Min: "8.3"}, {Tool: "mariadb"}}
	in.DBTool = "mariadb"
	in.Database = dbName(in.Name)
	if m := regexp.MustCompile(`define\(\s*'DB_NAME'\s*,\s*'([^']+)'`).FindStringSubmatch(readAll(filepath.Join(dir, "config.php"))); m != nil {
		in.Database = m[1]
	}
	in.Setup = []Command{{Name: "install", Args: []string{"venturi-install"}, Show: "php venturi install", Unless: "config.php"}}
	in.Dev = []Command{{Name: "worker", Args: []string{"php", "venturi", "worker", "--forever"}, Show: "php venturi worker --forever"}}
	if owner := strings.TrimSpace(readAll(filepath.Join(dir, "storage", "devkit-owner.txt"))); owner != "" {
		in.Notes = append(in.Notes, owner)
	}
}

type composerFile struct {
	Require    map[string]string `json:"require"`
	RequireDev map[string]string `json:"require-dev"`
}

func phpProject(dir string, in *Info, has func(string) bool) {
	var c composerFile
	readJSON(filepath.Join(dir, "composer.json"), &c)
	in.Kind, in.Title, in.Serve = "php", "PHP", "php"
	in.Root = dir
	if has("public") {
		in.Root = filepath.Join(dir, "public")
	}
	in.Needs = []Need{{Tool: "php", Min: minLine(c.Require["php"])}, {Tool: "composer"}}
	in.Setup = append(in.Setup, Command{Name: "install", Args: []string{"composer", "install", "--no-interaction"}, Show: "composer install", Unless: "vendor"})
	switch {
	case c.Require["laravel/framework"] != "":
		in.Kind, in.Title = "laravel", "Laravel "+major(c.Require["laravel/framework"])
		env := dotEnv(dir)
		switch env["DB_CONNECTION"] {
		case "mysql", "mariadb":
			in.DBTool = "mariadb"
		case "pgsql":
			in.DBTool = "postgresql"
		}
		if in.DBTool != "" {
			in.Database = env["DB_DATABASE"]
			if in.Database == "" {
				in.Database = dbName(in.Name)
			}
			in.Needs = append(in.Needs, Need{Tool: in.DBTool})
		}
		if has(".env.example") {
			in.Setup = append(in.Setup, Command{Name: "env", Args: []string{"copy-env"}, Show: "copy .env.example .env", Unless: ".env"})
		}
		in.Setup = append(in.Setup, Command{Name: "key", Args: []string{"php", "artisan", "key:generate", "--no-interaction"}, Show: "php artisan key:generate", Unless: "app-key"})
		if in.DBTool != "" || env["DB_CONNECTION"] == "sqlite" {
			in.Setup = append(in.Setup, Command{Name: "migrate", Args: []string{"php", "artisan", "migrate", "--force", "--no-interaction"}, Show: "php artisan migrate", Unless: "migrated"})
		}
	case c.Require["symfony/framework-bundle"] != "":
		in.Kind, in.Title = "symfony", "Symfony "+major(c.Require["symfony/framework-bundle"])
	}
	// Laravel's Vite, and any PHP app with a front end built by Node.
	if has("package.json") {
		var p packageFile
		readJSON(filepath.Join(dir, "package.json"), &p)
		pm := packageManager(dir, p)
		in.Needs = append(in.Needs, Need{Tool: "node", Min: minLine(p.Engines["node"])})
		if p.hasDeps() {
			in.Setup = append(in.Setup, Command{Name: "packages", Args: installPackages(pm), Show: pm + " install", Unless: "node_modules"})
		}
		if dev := p.Scripts["dev"]; strings.Contains(dev, "vite") {
			in.Dev = append(in.Dev, Command{Name: "vite", Args: runScript(pm, "dev", "--port", "{port2}"), Show: pm + " run dev"})
		}
	}
	if in.Kind == "laravel" {
		in.Dev = append(in.Dev, laravelWorkers(dir, major(c.Require["laravel/framework"]))...)
	}
}

// laravelWorkers run beside a Laravel app, as Laravel's own dev script
// runs them: the queue, unless jobs run as they're dispatched (sync), with
// queue:listen, which picks up code changes (queue:work would need a
// restart); and the scheduler, when the app schedules something (with
// nothing scheduled, it would only say so every minute).
func laravelWorkers(dir, major string) []Command {
	var out []Command
	q := dotEnv(dir)["QUEUE_CONNECTION"]
	if q == "" { // config/queue.php's default: database since Laravel 11
		q = "sync"
		if n, _ := strconv.Atoi(major); n >= 11 {
			q = "database"
		}
	}
	if q != "sync" && q != "null" {
		out = append(out, Command{Name: "queue", Args: []string{"php", "artisan", "queue:listen", "--tries=1"}, Show: "php artisan queue:listen"})
	}
	for _, f := range []string{"routes/console.php", "bootstrap/app.php", "app/Console/Kernel.php"} {
		if scheduleRe.MatchString(readAll(filepath.Join(dir, filepath.FromSlash(f)))) {
			out = append(out, Command{Name: "schedule", Args: []string{"php", "artisan", "schedule:work"}, Show: "php artisan schedule:work"})
			break
		}
	}
	return out
}

// scheduleRe finds a scheduled task: Schedule::command(...) in
// routes/console.php, ->withSchedule(...) in bootstrap/app.php, or
// $schedule->... in an older app's Console Kernel (not commented out).
var scheduleRe = regexp.MustCompile(`(?m)^\s*(Schedule::|->withSchedule\(|\$schedule->)`)

// dotEnv reads .env, or .env.example when there's no .env yet.
func dotEnv(dir string) map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		b, _ = os.ReadFile(filepath.Join(dir, ".env.example"))
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			out[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return out
}

// dbName makes a database name from a project's folder: my-shop → my_shop.
func dbName(folder string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(folder) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else if b.Len() > 0 && !strings.HasSuffix(b.String(), "_") {
			b.WriteByte('_')
		}
	}
	s := strings.Trim(b.String(), "_")
	if s == "" {
		s = "app"
	}
	return s
}

// ---- Node.js

type packageFile struct {
	Name            string            `json:"name"`
	Scripts         map[string]string `json:"scripts"`
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
	Engines         map[string]string `json:"engines"`
	PackageManager  string            `json:"packageManager"`
}

// hasDeps: it has packages to install (with none, npm install makes no
// node_modules, so it would look undone forever).
func (p packageFile) hasDeps() bool { return len(p.Dependencies)+len(p.DevDependencies) > 0 }

func (p packageFile) dep(name string) string {
	if v := p.Dependencies[name]; v != "" {
		return v
	}
	return p.DevDependencies[name]
}

// packageManager is the one the project uses: from packageManager in
// package.json, else its lock file; npm if neither says.
func packageManager(dir string, p packageFile) string {
	if pm, _, ok := strings.Cut(p.PackageManager, "@"); ok && pm != "" {
		return pm
	}
	for file, pm := range map[string]string{"pnpm-lock.yaml": "pnpm", "yarn.lock": "yarn", "bun.lockb": "bun", "bun.lock": "bun"} {
		if _, err := os.Stat(filepath.Join(dir, file)); err == nil {
			return pm
		}
	}
	return "npm"
}

// installPackages is a package manager's install. pnpm 11 and newer stop
// with an error when a package has a build script nobody said yes to; the
// project runs without it more often than not, so here it's left out and
// said in the log, as older ones do.
func installPackages(pm string) []string {
	if pm == "pnpm" {
		return []string{pm, "install", "--config.strict-dep-builds=false"}
	}
	return []string{pm, "install"}
}

// runScript runs a package.json script with extra arguments. npm needs "--"
// before them; the others would hand that to the script too, and Next.js,
// say, wouldn't start with it.
func runScript(pm, script string, extra ...string) []string {
	args := []string{pm, "run", script}
	if len(extra) > 0 && pm == "npm" {
		args = append(args, "--")
	}
	return append(args, extra...)
}

func nodeProject(dir string, in *Info, has func(string) bool) {
	var p packageFile
	readJSON(filepath.Join(dir, "package.json"), &p)
	pm := packageManager(dir, p)
	in.Kind, in.Title, in.Serve = "node", "Node.js", "proxy"
	in.Needs = []Need{{Tool: "node", Min: minLine(p.Engines["node"])}}
	if pm == "bun" {
		in.Needs = append(in.Needs, Need{Tool: "bun"})
	}
	if p.hasDeps() {
		in.Setup = []Command{{Name: "install", Args: installPackages(pm), Show: pm + " install", Unless: "node_modules"}}
	}
	dev := p.Scripts["dev"]
	script := "dev"
	if dev == "" {
		dev, script = p.Scripts["start"], "start"
	}
	// Each framework's own flags for the port and for 127.0.0.1, so the
	// project's address can forward to it.
	var extra []string
	switch {
	case p.dep("next") != "":
		in.Kind, in.Title = "next", "Next.js "+major(p.dep("next"))
		extra = []string{"--port", "{port}", "--hostname", "127.0.0.1"}
	case p.dep("nuxt") != "":
		in.Kind, in.Title = "nuxt", "Nuxt "+major(p.dep("nuxt"))
		extra = []string{"--port", "{port}", "--host", "127.0.0.1"}
	case p.dep("astro") != "":
		in.Kind, in.Title = "astro", "Astro "+major(p.dep("astro"))
		extra = []string{"--port", "{port}", "--host", "127.0.0.1"}
	case p.dep("@sveltejs/kit") != "":
		in.Kind, in.Title = "sveltekit", "SvelteKit"
		extra = []string{"--port", "{port}", "--host", "127.0.0.1", "--strictPort"}
	case p.dep("vite") != "" && strings.Contains(dev, "vite"):
		in.Kind, in.Title = "vite", "Vite"
		for _, fw := range []struct{ dep, name string }{{"react", "React"}, {"vue", "Vue"}, {"svelte", "Svelte"}, {"solid-js", "Solid"}, {"preact", "Preact"}, {"lit", "Lit"}} {
			if p.dep(fw.dep) != "" {
				in.Title = "Vite + " + fw.name
				break
			}
		}
		extra = []string{"--port", "{port}", "--host", "127.0.0.1", "--strictPort"}
	case p.dep("express") != "":
		in.Kind, in.Title = "express", "Express"
	case p.dep("fastify") != "":
		in.Kind, in.Title = "fastify", "Fastify"
	}
	if dev == "" {
		in.Serve = ""
		in.Notes = append(in.Notes, "package.json has no dev or start script, so there's nothing to run.")
		return
	}
	cmd := Command{Name: "web", Args: runScript(pm, script, extra...), Show: pm + " run " + script, Serves: true}
	if extra == nil {
		in.Notes = append(in.Notes, "It's given its port in PORT; a server that reads PORT opens at its .localhost address.")
	}
	in.Dev = []Command{cmd}
}

// ---- Python

func pythonProject(dir string, in *Info, has func(string) bool) {
	reqs := strings.ToLower(readAll(filepath.Join(dir, "requirements.txt")) + "\n" + readAll(filepath.Join(dir, "pyproject.toml")))
	in.Kind, in.Title, in.Serve = "python", "Python", ""
	in.Needs = []Need{{Tool: "python", Min: pythonMin(dir)}}
	in.Setup = []Command{{Name: "venv", Args: []string{"python", "-m", "venv", ".venv"}, Show: "python -m venv .venv", Unless: ".venv"}}
	switch {
	case has("requirements.txt"):
		in.Setup = append(in.Setup, Command{Name: "install", Args: []string{"{python}", "-m", "pip", "install", "-r", "requirements.txt"}, Show: "pip install -r requirements.txt", Unless: ".venv/.own-installed"})
	case has("pyproject.toml"):
		in.Setup = append(in.Setup, Command{Name: "install", Args: []string{"{python}", "-m", "pip", "install", "-e", "."}, Show: "pip install -e .", Unless: ".venv/.own-installed"})
	}
	dep := func(name string) bool {
		return regexp.MustCompile(`(?m)(^|["'\s])` + regexp.QuoteMeta(name) + `\b`).MatchString(reqs)
	}
	switch {
	case has("manage.py"):
		in.Kind, in.Title, in.Serve = "django", "Django", "proxy"
		if m := regexp.MustCompile(`(?i)django\s*[=~><]=?\s*(\d+)`).FindStringSubmatch(reqs); m != nil {
			in.Title += " " + m[1]
		}
		in.Dev = []Command{{Name: "web", Args: []string{"{python}", "manage.py", "runserver", "127.0.0.1:{port}"}, Show: "python manage.py runserver", Serves: true}}
		in.Setup = append(in.Setup, Command{Name: "migrate", Args: []string{"{python}", "manage.py", "migrate", "--noinput"}, Show: "python manage.py migrate", Unless: "db.sqlite3"})
	case dep("fastapi"):
		in.Kind, in.Title, in.Serve = "fastapi", "FastAPI", "proxy"
		in.Dev = []Command{{Name: "web", Args: []string{"{python}", "-m", "uvicorn", pyModule(dir) + ":app", "--reload", "--host", "127.0.0.1", "--port", "{port}"}, Show: "uvicorn " + pyModule(dir) + ":app --reload", Serves: true}}
	case dep("flask"):
		in.Kind, in.Title, in.Serve = "flask", "Flask", "proxy"
		in.Dev = []Command{{Name: "web", Args: []string{"{python}", "-m", "flask", "--app", pyModule(dir), "run", "--debug", "--host", "127.0.0.1", "--port", "{port}"}, Show: "flask --app " + pyModule(dir) + " run --debug", Serves: true}}
	}
}

// pyModule is the module that holds the app: app.py, main.py, or app/main.py.
func pyModule(dir string) string {
	for _, c := range []struct{ file, mod string }{{"main.py", "main"}, {"app.py", "app"}, {"app/main.py", "app.main"}, {"src/main.py", "src.main"}} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(c.file))); err == nil {
			return c.mod
		}
	}
	return "app"
}

func pythonMin(dir string) string {
	if m := regexp.MustCompile(`requires-python\s*=\s*["']([^"']+)["']`).FindStringSubmatch(readAll(filepath.Join(dir, "pyproject.toml"))); m != nil {
		return minLine(m[1])
	}
	if v := strings.TrimSpace(readAll(filepath.Join(dir, ".python-version"))); v != "" {
		return minLine(v)
	}
	return ""
}

func readAll(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

// ---- Ruby

func rubyProject(dir string, in *Info, has func(string) bool) {
	gemfile := readAll(filepath.Join(dir, "Gemfile"))
	gem := func(name string) bool {
		return regexp.MustCompile(`(?m)^\s*gem\s+["']` + regexp.QuoteMeta(name) + `["']`).MatchString(gemfile)
	}
	in.Kind, in.Title, in.Serve = "ruby", "Ruby", ""
	in.Needs = []Need{{Tool: "ruby", Min: rubyMin(dir, gemfile)}}
	in.Setup = []Command{{Name: "install", Args: []string{"bundle", "install"}, Show: "bundle install", Unless: "bundled"}}
	switch {
	case gem("rails") || has("bin/rails"):
		in.Kind, in.Title, in.Serve = "rails", "Rails", "proxy"
		if m := regexp.MustCompile(`(?m)^\s*gem\s+["']rails["']\s*,\s*["'][~><=\s]*(\d+)`).FindStringSubmatch(gemfile); m != nil {
			in.Title += " " + m[1]
		}
		scheme := ""
		switch railsAdapter(dir) {
		case "mysql2", "trilogy":
			in.DBTool, scheme = "mariadb", railsAdapter(dir)
		case "postgresql":
			in.DBTool, scheme = "postgresql", "postgresql"
		}
		if in.DBTool != "" {
			user := "root"
			if in.DBTool == "postgresql" {
				user = "postgres"
			}
			in.Database = dbName(in.Name) + "_development"
			in.Needs = append(in.Needs, Need{Tool: in.DBTool})
			// Rails takes the kit's database server from DATABASE_URL, over
			// whatever config/database.yml says for development
			in.Env = map[string]string{"DATABASE_URL": scheme + "://" + user + "@{dbhost}/" + in.Database}
		}
		in.Setup = append(in.Setup, Command{Name: "db", Args: []string{"ruby", "bin/rails", "db:prepare"}, Show: "bin/rails db:prepare", Unless: "migrated"})
		in.Dev = []Command{{Name: "web", Args: []string{"ruby", "bin/rails", "server", "-p", "{port}", "-b", "127.0.0.1"}, Show: "bin/rails server", Serves: true}}
	case has("config.ru"):
		in.Kind, in.Title, in.Serve = "rack", "Rack", "proxy"
		if gem("sinatra") {
			in.Kind, in.Title = "sinatra", "Sinatra"
		}
		in.Dev = []Command{{Name: "web", Args: []string{"bundle", "exec", "rackup", "-p", "{port}", "-o", "127.0.0.1"}, Show: "bundle exec rackup", Serves: true}}
	}
	compiles := in.Kind == "rails" || rubyCompiles(readAll(filepath.Join(dir, "Gemfile.lock")))
	switch {
	case runtime.GOOS == "darwin":
		in.Notes = append(in.Notes, "OWN DevKit has no Ruby for Macs yet, so it uses the one you've installed.")
		if compiles {
			in.Notes = append(in.Notes, "Gems with C code in them are compiled with Apple's command line tools (xcode-select --install, in Terminal).")
		}
	case compiles:
		in.Needs = append(in.Needs, Need{Tool: "msys2"})
		in.Notes = append(in.Notes, "Gems with C code in them are compiled with MSYS2's compilers, which OWN DevKit adds once (about 1 GB).")
	}
}

// compiledGems have C code that's compiled on install, with no ready-made
// Windows build (or not always one).
var compiledGems = regexp.MustCompile(`(?m)^    (puma|nio4r|bcrypt|bootsnap|msgpack|debug|websocket-driver|eventmachine|thin|json|racc|bigdecimal|date|io-console|psych|stringio|strscan|redcarpet|hiredis|pg|mysql2|trilogy|byebug|unf_ext|oj|sassc|escape_utils|ed25519|bcrypt_pbkdf|curb|charlock_holmes) \(([^)]*)\)$`)

// rubyCompiles says whether bundle install would compile something: a
// Gemfile.lock that names a gem with C code (and not its ready-made
// Windows build), or none yet, when there's no telling.
func rubyCompiles(lock string) bool {
	if lock == "" {
		return true
	}
	for _, m := range compiledGems.FindAllStringSubmatch(lock, -1) {
		if !strings.Contains(m[2], "mingw") {
			return true
		}
	}
	return false
}

// railsAdapter is the database adapter config/database.yml names first.
func railsAdapter(dir string) string {
	if m := regexp.MustCompile(`(?m)^\s*adapter:\s*["']?(\w+)`).FindStringSubmatch(readAll(filepath.Join(dir, "config", "database.yml"))); m != nil {
		return m[1]
	}
	return ""
}

// rubyMin is the lowest Ruby line a project asks for: .ruby-version, or
// the Gemfile's ruby line.
func rubyMin(dir, gemfile string) string {
	if v := strings.TrimPrefix(strings.TrimSpace(readAll(filepath.Join(dir, ".ruby-version"))), "ruby-"); v != "" {
		return minLine(v)
	}
	if m := regexp.MustCompile(`(?m)^\s*ruby\s+["']([^"']+)["']`).FindStringSubmatch(gemfile); m != nil {
		return minLine(m[1])
	}
	return ""
}

// ---- Go

func goProject(dir string, in *Info) {
	in.Kind, in.Title, in.Serve = "go", "Go", "proxy"
	if m := regexp.MustCompile(`(?m)^go\s+(\d+\.\d+)`).FindStringSubmatch(readAll(filepath.Join(dir, "go.mod"))); m != nil {
		in.Needs = []Need{{Tool: "go", Min: m[1]}}
		in.Title = "Go " + m[1]
	} else {
		in.Needs = []Need{{Tool: "go"}}
	}
	in.Dev = []Command{{Name: "web", Args: []string{"go", "run", "."}, Show: "go run .", Serves: true}}
	in.Notes = append(in.Notes, "It's given its port in PORT; a server that reads PORT opens at its .localhost address.")
}

// ---- several

// Folder says whether something in the projects folder is a project: a folder
// that isn't hidden. A Mac takes line breaks and \ in a name, which would end
// up as settings of their own in the web server's: those are left alone.
func Folder(e os.DirEntry) bool {
	return e.IsDir() && !strings.HasPrefix(e.Name(), ".") &&
		!strings.ContainsFunc(e.Name(), func(r rune) bool { return r < ' ' || r == '\\' || r == 0x7f })
}

// Scan reads every project in the projects folder, sorted by name.
func Scan(root string) []Info {
	entries, _ := os.ReadDir(root)
	var out []Info
	for _, e := range entries {
		if Folder(e) {
			out = append(out, Detect(filepath.Join(root, e.Name())))
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// DBName is the database name a project folder gets: My Shop → my_shop.
func DBName(folder string) string { return dbName(folder) }
