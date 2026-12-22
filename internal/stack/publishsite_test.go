package stack

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zaimzamzuri/own-devkit/internal/project"
)

func TestNearestLine(t *testing.T) {
	ruby := []string{"4.0", "3.4", "3.3"}
	for v, want := range map[string]string{
		"3.4.7":  "3.4", // the same line
		"3.4":    "3.4",
		"3.2.9":  "3.3", // the oldest newer one
		"4.1.0":  "4.0", // newer than all: the newest
		"8.6.0":  "8.5",
		"8.4.28": "8.4",
	} {
		lines := ruby
		if strings.HasPrefix(v, "8.") {
			lines = []string{"8.5", "8.4", "8.3", "8.2", "8.1"}
		}
		if got := nearestLine(v, lines); got != want {
			t.Errorf("nearestLine(%s) = %s, want %s", v, got, want)
		}
	}
	if nearestLine("3.4", nil) != "" {
		t.Error("no lines, no line")
	}
}

func TestRepoAddresses(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/me/shop.git":     "git@github.com:me/shop.git",
		"https://github.com/me/shop":         "git@github.com:me/shop.git",
		"git@github.com:me/shop.git":         "git@github.com:me/shop.git",
		"ssh://git@github.com/me/shop.git":   "git@github.com:me/shop.git",
		"git@gitlab.com:group/sub/thing.git": "git@gitlab.com:group/sub/thing.git", // not GitHub: as it is
	} {
		got, key := sshRepo(in)
		if got != want {
			t.Errorf("sshRepo(%s) = %s", in, got)
		}
		if strings.Contains(in, "github") != (key == "https://github.com/me/shop/settings/keys/new") {
			t.Errorf("key page for %s: %q", in, key)
		}
	}
}

func TestWithoutLogin(t *testing.T) {
	for repo, want := range map[string]string{
		"https://github.com/you/app.git":                       "https://github.com/you/app.git",
		"https://ghp_secret@github.com/you/app.git":            "https://github.com/you/app.git",
		"https://you:secret@git.example.com:8443/team/app.git": "https://git.example.com:8443/team/app.git",
		"ssh://git@git.example.com:2222/team/app.git":          "ssh://git@git.example.com:2222/team/app.git",
		"ssh://git:secret@git.example.com:2222/team/app.git":   "ssh://git@git.example.com:2222/team/app.git",
		"git@github.com:you/app.git":                           "git@github.com:you/app.git",
	} {
		if got := withoutLogin(repo); got != want {
			t.Errorf("%s: %s, not %s", repo, got, want)
		}
	}
}

func TestGitSays(t *testing.T) {
	const always = "fatal: Could not read from remote repository.\n\nPlease make sure you have the correct access rights\nand the repository exists.\n"
	for out, want := range map[string]string{
		"git@git.example.com: Permission denied (publickey).\r\n" + always:                                                             "git@git.example.com: Permission denied (publickey)",
		"ssh: connect to host 192.168.1.9 port 22: No route to host\r\n" + always:                                                      "ssh: connect to host 192.168.1.9 port 22: No route to host",
		"To github.com:you/app.git\n ! [rejected]        main -> main (fetch first)\nerror: failed to push some refs to 'x'\nhint: Up": "! [rejected]        main -> main (fetch first)",
		"Cloning into 'app'...\nremote: Not found.\nfatal: repository 'https://github.com/you/app.git/' not found\n":                   "remote: Not found. / fatal: repository 'https://github.com/you/app.git/' not found",
		always: "and the repository exists.",
	} {
		if got := gitSays(out); !strings.HasSuffix(got, want) {
			t.Errorf("%q: %q, not %q", out, got, want)
		}
	}
}

func TestLaravelServerEnv(t *testing.T) {
	local := "APP_NAME=Shop\nAPP_ENV=local\nAPP_KEY=base64:LOCALKEY\nAPP_DEBUG=true\nAPP_URL=http://shop.localhost:8088\n\n# mail\nMAIL_MAILER=smtp\nMAIL_HOST=127.0.0.1\nMAIL_PORT=1025\nDB_CONNECTION=sqlite\nCACHE_STORE=redis\nQUEUE_CONNECTION=database\nSTRIPE_KEY=pk_live_kept\n"
	env := laravelServerEnv(local, "shop.example.com", "mariadb", "shop_db", "shop_db", `p@ss"w$rd`)
	for _, want := range []string{"APP_NAME=Shop\n", "APP_ENV=production\n", "APP_DEBUG=false\n", "APP_URL=https://shop.example.com\n",
		"DB_CONNECTION=mariadb\n", "DB_DATABASE=shop_db\n", "DB_USERNAME=shop_db\n", `DB_PASSWORD="p@ss\"w\$rd"` + "\n",
		"MAIL_MAILER=log\n", "CACHE_STORE=database\n", "QUEUE_CONNECTION=database\n", "STRIPE_KEY=pk_live_kept\n", "# mail\n"} {
		if !strings.Contains(env, want) {
			t.Errorf("missing %q in\n%s", want, env)
		}
	}
	for _, gone := range []string{"LOCALKEY", "MAIL_HOST", "MAIL_PORT", "APP_DEBUG=true", "localhost"} {
		if strings.Contains(env, gone) {
			t.Errorf("%q is still there:\n%s", gone, env)
		}
	}
	if !strings.Contains(env, "APP_KEY=base64:") || len(envValue(env, "APP_KEY")) < 50 {
		t.Errorf("no new app key: %q", envValue(env, "APP_KEY"))
	}
	if laravelServerEnv(local, "a.example", "mariadb", "d", "u", "p") == env {
		t.Error("two servers got the same app key")
	}
	pg := laravelServerEnv(local, "shop.example.com", "postgresql", "shop_db", "shop_db", "pw")
	if !strings.Contains(pg, "DB_CONNECTION=pgsql\n") || !strings.Contains(pg, "DB_PORT=5432\n") {
		t.Errorf("PostgreSQL .env:\n%s", pg)
	}
}

func TestWPServerConfig(t *testing.T) {
	sample := "define( 'DB_NAME', 'database_name_here' );\ndefine( 'DB_USER', 'username_here' );\ndefine( 'DB_PASSWORD', 'password_here' );\ndefine( 'DB_HOST', 'localhost' );\ndefine( 'AUTH_KEY',         'put your unique phrase here' );\ndefine( 'NONCE_SALT',       'put your unique phrase here' );\n"
	c := wpServerConfig(sample, "wp_db", "wp_db", `it's\here`)
	for _, want := range []string{"'DB_NAME', 'wp_db'", "'DB_USER', 'wp_db'", `'DB_PASSWORD', 'it\'s\\here'`, "'DB_HOST', 'localhost'"} {
		if !strings.Contains(c, want) {
			t.Errorf("missing %s in\n%s", want, c)
		}
	}
	if strings.Contains(c, "put your unique phrase here") {
		t.Error("the secret keys weren't made")
	}
}

func TestDatabaseURL(t *testing.T) {
	dir := t.TempDir()
	if u := databaseURL(project.Info{Kind: "rails", Dir: dir}, "mariadb", "u", "p/w", "db"); u != "mysql2://u:p%2Fw@127.0.0.1:3306/db" {
		t.Errorf("rails: %s", u)
	}
	os.MkdirAll(filepath.Join(dir, "config"), 0o755)
	os.WriteFile(filepath.Join(dir, "config", "database.yml"), []byte("default:\n  adapter: trilogy\n"), 0o644)
	if u := databaseURL(project.Info{Kind: "rails", Dir: dir}, "mariadb", "u", "p", "db"); !strings.HasPrefix(u, "trilogy://") {
		t.Errorf("trilogy: %s", u)
	}
	if u := databaseURL(project.Info{Kind: "django"}, "mariadb", "u", "p", "db"); !strings.HasPrefix(u, "mysql://") {
		t.Errorf("others: %s", u)
	}
	for _, kind := range []string{"rails", "django", "next"} {
		if u := databaseURL(project.Info{Kind: kind, Dir: dir}, "postgresql", "u", "p/w", "db"); u != "postgresql://u:p%2Fw@127.0.0.1:5432/db" {
			t.Errorf("%s on PostgreSQL: %s", kind, u)
		}
	}
}

func TestStripSandboxLine(t *testing.T) {
	f := filepath.Join(t.TempDir(), "d.sql")
	os.WriteFile(f, []byte("/*M!999999\\- enable the sandbox mode */ \n-- MariaDB dump\nCREATE TABLE t (i int);\n"), 0o644)
	if err := stripSandboxLine(f); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(f); string(b) != "-- MariaDB dump\nCREATE TABLE t (i int);\n" {
		t.Errorf("after: %q", b)
	}
	os.WriteFile(f, []byte("-- MySQL dump\nCREATE TABLE t (i int);\n"), 0o644)
	stripSandboxLine(f)
	if b, _ := os.ReadFile(f); !strings.HasPrefix(string(b), "-- MySQL dump") {
		t.Errorf("a dump without it changed: %q", b)
	}
}

func TestStartWith(t *testing.T) {
	f := filepath.Join(t.TempDir(), "export.sql")
	const export = "\nDROP TABLE IF EXISTS `wp_options`;\nINSERT INTO `wp_options` VALUES (1, 'Größe 电脑 😀');\n"
	os.WriteFile(f, []byte(export), 0o600)
	if err := startWith(f, dumpStart); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(f)
	if string(b) != dumpStart+export || !strings.HasPrefix(string(b), "/*!40101 SET NAMES utf8mb4 */;\n") {
		t.Errorf("%s", b)
	}
	if _, err := os.Stat(f + ".tmp"); err == nil {
		t.Error("a copy is left behind")
	}
}

func TestParsePGMajor(t *testing.T) {
	for in, want := range map[string]int{"pg_dump (PostgreSQL) 18.1\n": 18, "pg_dump (PostgreSQL) 19.0": 19, "pg_dump (PostgreSQL) 15.20 (Debian 15.20-0+deb12u1)": 15, "pg_dump (PostgreSQL) 19beta1": 0, "": 0, "nonsense": 0} {
		if got := parsePGMajor(in); got != want {
			t.Errorf("%q: %d, want %d", in, got, want)
		}
	}
}
