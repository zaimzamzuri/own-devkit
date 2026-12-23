package project

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func write(t *testing.T, dir string, files map[string]string) string {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func needs(in Info) string {
	var out []string
	for _, n := range in.Needs {
		s := n.Tool
		if n.Min != "" {
			s += ">=" + n.Min
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func shows(cs []Command) string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Show)
	}
	return strings.Join(out, "; ")
}

func TestDetect(t *testing.T) {
	root := t.TempDir()
	laravel := write(t, filepath.Join(root, "shop"), map[string]string{
		"composer.json":    `{"require":{"php":"^8.2","laravel/framework":"^12.0"}}`,
		"package.json":     `{"scripts":{"dev":"vite","build":"vite build"},"devDependencies":{"vite":"^7.0","laravel-vite-plugin":"^2.0"}}`,
		".env.example":     "APP_KEY=\nDB_CONNECTION=mysql\nDB_DATABASE=shop_db\n",
		"public/index.php": "<?php",
	})
	in := Detect(laravel)
	if in.Kind != "laravel" || in.Title != "Laravel 12" || in.Serve != "php" || in.Root != filepath.Join(laravel, "public") {
		t.Errorf("laravel: %+v", in)
	}
	if needs(in) != "php>=8.2 composer mariadb node" || in.Database != "shop_db" || in.DBTool != "mariadb" {
		t.Errorf("laravel needs %q, db %q %q", needs(in), in.Database, in.DBTool)
	}
	if got := shows(in.Setup); got != "composer install; copy .env.example .env; php artisan key:generate; php artisan migrate; npm install" {
		t.Errorf("laravel setup: %s", got)
	}
	// no QUEUE_CONNECTION: Laravel 12's default is the database queue
	if len(in.Dev) != 2 || strings.Join(in.Dev[0].Args, " ") != "npm run dev -- --port {port2}" || shows(in.Dev[1:]) != "php artisan queue:listen" ||
		strings.Join(in.Dev[1].Args, " ") != "php artisan queue:listen --tries=1" {
		t.Errorf("laravel dev: %+v", in.Dev)
	}
	// jobs run as dispatched; a scheduled task in routes/console.php
	sched := Detect(write(t, filepath.Join(t.TempDir(), "crm"), map[string]string{
		"composer.json":      `{"require":{"laravel/framework":"^12.0"}}`,
		".env":               "QUEUE_CONNECTION=sync\n",
		"routes/console.php": "<?php\n\nuse Illuminate\\Support\\Facades\\Schedule;\n\nSchedule::command('reports:send')->daily();\n",
	}))
	if shows(sched.Dev) != "php artisan schedule:work" {
		t.Errorf("laravel with a schedule, sync queue: %+v", sched.Dev)
	}
	// Laravel 10: sync by default; the Kernel's example task is commented out
	old := Detect(write(t, filepath.Join(t.TempDir(), "legacy-app"), map[string]string{
		"composer.json":          `{"require":{"laravel/framework":"^10.0"}}`,
		"app/Console/Kernel.php": "<?php\n    protected function schedule(Schedule $schedule): void\n    {\n        // $schedule->command('inspire')->hourly();\n    }\n",
	}))
	if len(old.Dev) != 0 {
		t.Errorf("laravel 10, nothing to work: %+v", old.Dev)
	}
	old10 := Detect(write(t, filepath.Join(t.TempDir(), "legacy-queue"), map[string]string{
		"composer.json":          `{"require":{"laravel/framework":"^10.0"}}`,
		".env":                   "QUEUE_CONNECTION=redis\n",
		"app/Console/Kernel.php": "<?php\n        $schedule->command('backup:run')->daily();\n",
	}))
	if shows(old10.Dev) != "php artisan queue:listen; php artisan schedule:work" {
		t.Errorf("laravel 10 with redis and a schedule: %+v", old10.Dev)
	}

	next := write(t, filepath.Join(root, "site"), map[string]string{
		"package.json":   `{"scripts":{"dev":"next dev"},"dependencies":{"next":"16.0.3","react":"19"},"engines":{"node":">=20.9"}}`,
		"pnpm-lock.yaml": "",
	})
	in = Detect(next)
	if in.Kind != "next" || in.Title != "Next.js 16" || in.Serve != "proxy" || needs(in) != "node>=20.9" {
		t.Errorf("next: %+v", in)
	}
	if strings.Join(in.Dev[0].Args, " ") != "pnpm run dev --port {port} --hostname 127.0.0.1" || !in.Dev[0].Serves {
		t.Errorf("next dev: %+v", in.Dev[0])
	}
	if shows(in.Setup) != "pnpm install" || strings.Join(in.Setup[0].Args, " ") != "pnpm install --config.strict-dep-builds=false" {
		t.Errorf("next setup: %s", shows(in.Setup))
	}

	vite := write(t, filepath.Join(root, "app"), map[string]string{
		"package.json": `{"packageManager":"yarn@4.5.0","scripts":{"dev":"vite"},"dependencies":{"vue":"^3"},"devDependencies":{"vite":"^7"}}`,
	})
	in = Detect(vite)
	if in.Title != "Vite + Vue" || strings.Join(in.Dev[0].Args, " ") != "yarn run dev --port {port} --host 127.0.0.1 --strictPort" {
		t.Errorf("vite: %s %v", in.Title, in.Dev)
	}

	django := write(t, filepath.Join(root, "api"), map[string]string{
		"manage.py":        "",
		"requirements.txt": "Django==6.0.1\npsycopg[binary]\n",
		".python-version":  "3.14\n",
	})
	in = Detect(django)
	if in.Kind != "django" || in.Title != "Django 6" || needs(in) != "python>=3.14" {
		t.Errorf("django: %+v", in)
	}
	if strings.Join(in.Dev[0].Args, " ") != "{python} manage.py runserver 127.0.0.1:{port}" || shows(in.Setup) != "python -m venv .venv; pip install -r requirements.txt; python manage.py migrate" {
		t.Errorf("django: dev %v, setup %s", in.Dev, shows(in.Setup))
	}

	fast := write(t, filepath.Join(root, "svc"), map[string]string{"requirements.txt": "fastapi\nuvicorn[standard]\n", "app/main.py": ""})
	if in = Detect(fast); in.Kind != "fastapi" || !strings.Contains(strings.Join(in.Dev[0].Args, " "), "uvicorn app.main:app") {
		t.Errorf("fastapi: %+v", in)
	}

	gomod := write(t, filepath.Join(root, "pinger"), map[string]string{"go.mod": "module example.com/pinger\n\ngo 1.26.0\n"})
	if in = Detect(gomod); in.Title != "Go 1.26" || needs(in) != "go>=1.26" || in.Dev[0].Show != "go run ." {
		t.Errorf("go: %+v", in)
	}

	wp := write(t, filepath.Join(root, "My Blog"), map[string]string{"wp-includes/version.php": "<?php\n$wp_version = '6.9.1';\n"})
	if in = Detect(wp); in.Title != "WordPress 6.9" || in.Database != "my_blog" || needs(in) != "php mariadb" || len(in.Notes) == 0 {
		t.Errorf("wordpress: %+v", in)
	}

	static := write(t, filepath.Join(root, "landing"), map[string]string{"index.html": "<h1>hi</h1>"})
	if in = Detect(static); in.Serve != "static" || in.Root != static {
		t.Errorf("static: %+v", in)
	}
	built := write(t, filepath.Join(t.TempDir(), "built"), map[string]string{"public/index.html": "<h1>hi</h1>", "README.md": "built elsewhere"})
	if in = Detect(built); in.Serve != "static" || in.Root != filepath.Join(built, "public") {
		t.Errorf("static, from public/: %+v", in)
	}
	pub := write(t, filepath.Join(root, "plain"), map[string]string{"public/index.php": "<?php"})
	if in = Detect(pub); in.Kind != "php" || in.Root != filepath.Join(pub, "public") {
		t.Errorf("public/index.php: %+v", in)
	}
	bare := write(t, filepath.Join(root, "bare"), map[string]string{"package.json": `{"scripts":{"dev":"node server.js"}}`})
	if in = Detect(bare); len(in.Setup) != 0 || in.Dev[0].Show != "npm run dev" {
		t.Errorf("no dependencies, nothing to install: %+v", in.Setup)
	}
	os.MkdirAll(filepath.Join(root, "new"), 0o755)
	if in = Detect(filepath.Join(root, "new")); in.Kind != "empty" || in.Needs == nil {
		t.Errorf("empty: %+v", in)
	}
	if all := Scan(root); len(all) != 11 || all[0].Name != "api" {
		t.Errorf("scan: %d, first %s", len(all), all[0].Name)
	}
}

func TestMinLine(t *testing.T) {
	for in, want := range map[string]string{"^8.2": "8.2", ">=8.1 <8.5": "8.1", "^7.4|^8.0": "7.4", ">=20": "20", "~3.12.1": "3.12", "": "", "*": ""} {
		if got := minLine(in); got != want {
			t.Errorf("minLine(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRuby(t *testing.T) {
	compilers := " msys2" // on Windows; on a Mac, Apple's
	if runtime.GOOS == "darwin" {
		compilers = ""
	}
	rails := Detect(write(t, filepath.Join(t.TempDir(), "My Blog"), map[string]string{
		"Gemfile":             "source \"https://rubygems.org\"\nruby \"~> 3.4\"\ngem \"rails\", \"~> 8.1.0\"\ngem \"mysql2\"\n",
		"package.json":        `{"name":"blog","dependencies":{"esbuild":"^0.25"}}`,
		"bin/rails":           "#!/usr/bin/env ruby\n",
		"config/database.yml": "default: &default\n  adapter: mysql2\n  encoding: utf8mb4\ndevelopment:\n  <<: *default\n",
	}))
	if rails.Kind != "rails" || rails.Title != "Rails 8" || rails.Serve != "proxy" || rails.DBTool != "mariadb" || rails.Database != "my_blog_development" {
		t.Errorf("rails: %+v", rails)
	}
	if needs(rails) != "ruby>=3.4 mariadb"+compilers || rails.Env["DATABASE_URL"] != "mysql2://root@{dbhost}/my_blog_development" {
		t.Errorf("rails needs %s, env %v", needs(rails), rails.Env)
	}
	if len(rails.Setup) != 2 || rails.Setup[0].Unless != "bundled" || rails.Setup[1].Show != "bin/rails db:prepare" || rails.Dev[0].Show != "bin/rails server" {
		t.Errorf("rails steps: %+v / %+v", rails.Setup, rails.Dev)
	}
	pg := Detect(write(t, t.TempDir(), map[string]string{"Gemfile": "gem 'rails'\n", "config/database.yml": "default:\n  adapter: postgresql\n", ".ruby-version": "ruby-4.0.1\n"}))
	if pg.DBTool != "postgresql" || !strings.HasPrefix(pg.Env["DATABASE_URL"], "postgresql://postgres@{dbhost}/") || needs(pg) != "ruby>=4.0 postgresql"+compilers {
		t.Errorf("rails on PostgreSQL: %+v", pg)
	}
	lite := Detect(write(t, t.TempDir(), map[string]string{"Gemfile": "gem \"rails\"\n", "config/database.yml": "default:\n  adapter: sqlite3\n"}))
	if lite.DBTool != "" || lite.Env != nil {
		t.Errorf("rails on SQLite: %+v", lite)
	}
	sinatra := Detect(write(t, t.TempDir(), map[string]string{"Gemfile": "gem \"sinatra\"\ngem \"rackup\"\n", "config.ru": "run Sinatra::Application\n"}))
	if sinatra.Kind != "sinatra" || sinatra.Serve != "proxy" || sinatra.Dev[0].Show != "bundle exec rackup" {
		t.Errorf("sinatra: %+v", sinatra)
	}
	gem := Detect(write(t, t.TempDir(), map[string]string{"Gemfile": "gemspec\n"}))
	if gem.Kind != "ruby" || gem.Serve != "" || len(gem.Dev) != 0 {
		t.Errorf("a gem: %+v", gem)
	}
	// MSYS2's compilers: for Rails, and for gems with C code to compile
	small := Detect(write(t, t.TempDir(), map[string]string{"Gemfile": "gem \"sinatra\"\n", "config.ru": "run App\n",
		"Gemfile.lock": "GEM\n  specs:\n    mustermann (3.0.3)\n    sinatra (4.1.1)\n    webrick (1.9.1)\n    ffi (1.17.2-x64-mingw-ucrt)\n    nokogiri (1.18.9-x64-mingw-ucrt)\n      racc (~> 1.4)\n"}))
	if needs(small) != "ruby" {
		t.Errorf("no gem to compile, yet it needs %s", needs(small))
	}
	for lock, want := range map[string]bool{
		"":                                     true, // no telling yet
		"GEM\n  specs:\n    puma (7.0.4)\n":    true,
		"GEM\n  specs:\n    bcrypt (3.1.20)\n": true,
		"GEM\n  specs:\n    rack (3.2.3)\n":    false,
		"GEM\n  specs:\n    json (2.15.0-x64-mingw-ucrt)\n": false,
	} {
		if rubyCompiles(lock) != want {
			t.Errorf("rubyCompiles(%q) = %v", lock, !want)
		}
	}
}

func TestVenturi(t *testing.T) {
	root := t.TempDir()
	vt := write(t, filepath.Join(root, "Glow Shop"), map[string]string{
		"venturi":          "#!/usr/bin/env php\n<?php",
		"app/boot.php":     "<?php\nconst VENTURI_VERSION = '0.7.0';\n",
		"public/index.php": "<?php",
		"composer.json":    `{}`, // never mistaken for a plain PHP project
	})
	in := Detect(vt)
	if in.Kind != "venturi" || in.Title != "Venturi 0.7" || in.Serve != "php" || in.Root != filepath.Join(vt, "public") {
		t.Errorf("venturi: %+v", in)
	}
	if needs(in) != "php>=8.3 mariadb" || in.DBTool != "mariadb" || in.Database != "glow_shop" || len(in.Notes) != 0 {
		t.Errorf("venturi needs %q, db %q %q, notes %v", needs(in), in.DBTool, in.Database, in.Notes)
	}
	if shows(in.Setup) != "php venturi install" || in.Setup[0].Unless != "config.php" || shows(in.Dev) != "php venturi worker --forever" || in.Dev[0].Serves {
		t.Errorf("venturi setup %q, dev %q", shows(in.Setup), shows(in.Dev))
	}
	// installed: its own database, and the owner's sign-in in its notes
	write(t, vt, map[string]string{
		"config.php":               "<?php\ndefine('DB_HOST', '127.0.0.1');\ndefine('DB_NAME', 'glow');\n",
		"storage/devkit-owner.txt": "Sign in to Studio at /studio/login as owner@example.com with the password abc.\n",
	})
	if in = Detect(vt); in.Database != "glow" || len(in.Notes) != 1 || !strings.Contains(in.Notes[0], "owner@example.com") {
		t.Errorf("installed venturi: %+v", in)
	}
}
