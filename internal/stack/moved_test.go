package stack

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

// A service on another port: what projects say about it follows, and
// nothing else in their files changes.
func TestPortMove(t *testing.T) {
	maria := portMove{tool: "mariadb", from: 3306, to: 3307, usual: 3306, dbs: map[string]bool{"shop": true, "fresh": false}}
	pg := portMove{tool: "postgresql", from: 5432, to: 5433, usual: 5432, dbs: map[string]bool{"shop": true}}
	mail := portMove{tool: "mailpit", from: 1025, to: 1026, usual: 1025}
	redis := portMove{tool: "garnet", from: 6379, to: 6380, usual: 6379}
	web := portMove{tool: "caddy", from: 80, to: 8080, usual: 80, wasAt: "http://shop.localhost", isAt: "http://shop.localhost:8080"}
	for _, c := range []struct {
		what      string
		m         portMove
		php       bool
		was, want string // want "" is no change
	}{
		{"Laravel", maria, false, "APP_KEY=base64:x\nDB_CONNECTION=mysql\nDB_HOST=127.0.0.1\nDB_PORT=3306\nDB_DATABASE=shop\nDB_USERNAME=root\n",
			"APP_KEY=base64:x\nDB_CONNECTION=mysql\nDB_HOST=127.0.0.1\nDB_PORT=3307\nDB_DATABASE=shop\nDB_USERNAME=root\n"},
		{"its quotes, comment and line ends stay", maria, false, "DB_HOST='localhost'\r\nexport DB_PORT = \"3306\" # the usual\r\nDB_DATABASE=\"Shop\"\r\n",
			"DB_HOST='localhost'\r\nexport DB_PORT = \"3307\" # the usual\r\nDB_DATABASE=\"Shop\"\r\n"},
		{"Laravel with no port", maria, false, "APP_KEY=x\r\nDB_DATABASE=shop\r\n", "APP_KEY=x\r\nDB_DATABASE=shop\r\nDB_PORT=3307\r\n"},
		{"Laravel on another kind of server", maria, false, "APP_KEY=x\nDB_CONNECTION=pgsql\nDB_HOST=127.0.0.1\nDB_DATABASE=shop\n", ""},
		{"and on Microsoft's, on that port", maria, false, "DB_CONNECTION=sqlsrv\nDB_HOST=127.0.0.1\nDB_PORT=3306\nDB_DATABASE=shop\n", ""},
		{"Laravel with PostgreSQL and no port", pg, false, "APP_KEY=x\nDB_CONNECTION=pgsql\nDB_DATABASE=shop\n", "APP_KEY=x\nDB_CONNECTION=pgsql\nDB_DATABASE=shop\nDB_PORT=5433\n"},
		{"Django", pg, false, "DB_ENGINE=django.db.backends.postgresql\nDB_HOST=localhost\nDB_PORT=5432\nDB_NAME=shop\n", "DB_ENGINE=django.db.backends.postgresql\nDB_HOST=localhost\nDB_PORT=5433\nDB_NAME=shop\n"},
		{"a connection of the project's own", maria, false, "DB_CONNECTION=tenant\nDB_PORT=3306\nDB_DATABASE=shop\n", "DB_CONNECTION=tenant\nDB_PORT=3307\nDB_DATABASE=shop\n"},
		{"another server's database", maria, false, "DB_HOST=127.0.0.1\nDB_PORT=3306\nDB_DATABASE=accounts\n", ""},
		{"an empty one may be another server's", maria, false, "DB_HOST=127.0.0.1\nDB_PORT=3306\nDB_DATABASE=fresh\n", ""},
		{"a server elsewhere", maria, false, "DB_HOST=db.example.com\nDB_PORT=3306\nDB_DATABASE=shop\n", ""},
		{"another port", maria, false, "DB_HOST=127.0.0.1\nDB_PORT=3310\nDB_DATABASE=shop\n", ""},
		{"in a comment", maria, false, "# DB_PORT=3306\n#DB_DATABASE=shop\nDB_CONNECTION=sqlite\n", ""},
		{"CodeIgniter", maria, false, "database.default.hostname = localhost\ndatabase.default.database = shop\ndatabase.default.port = 3306\n",
			"database.default.hostname = localhost\ndatabase.default.database = shop\ndatabase.default.port = 3307\n"},
		{"Symfony", maria, false, `DATABASE_URL="mysql://root:@127.0.0.1:3306/shop?serverVersion=11.8-MariaDB&charset=utf8mb4"` + "\n",
			`DATABASE_URL="mysql://root:@127.0.0.1:3307/shop?serverVersion=11.8-MariaDB&charset=utf8mb4"` + "\n"},
		{"Prisma, with no port", maria, false, "DATABASE_URL=mysql://root@localhost/shop\n", "DATABASE_URL=mysql://root@localhost:3307/shop\n"},
		{"a URL to another server's", maria, false, "DATABASE_URL=mysql://root@localhost:3306/accounts\nLIVE=mysql://a:b@db.example.com:3306/shop\nPG=postgresql://postgres@127.0.0.1:3306/shop\n", ""},
		{"PostgreSQL", pg, false, "PGHOST=localhost\nPGPORT=5432\nPGDATABASE=shop\nDATABASE_URL=postgresql+asyncpg://postgres:x@localhost:5432/shop\n",
			"PGHOST=localhost\nPGPORT=5433\nPGDATABASE=shop\nDATABASE_URL=postgresql+asyncpg://postgres:x@localhost:5433/shop\n"},
		{"mail", mail, false, "APP_KEY=x\nMAIL_HOST=127.0.0.1\nMAIL_PORT=1025\nMAILER_DSN=smtp://localhost:1025\nDB_PORT=1025\n",
			"APP_KEY=x\nMAIL_HOST=127.0.0.1\nMAIL_PORT=1026\nMAILER_DSN=smtp://localhost:1026\nDB_PORT=1025\n"},
		{"mail that goes out for real", mail, false, "MAIL_HOST=smtp.example.com\nMAIL_PORT=1025\n", ""},
		{"Laravel without mail settings", mail, false, "APP_KEY=x\nMAIL_MAILER=log\n", ""},
		{"servers whose address only begins so", mail, false, "MAILER_DSN=smtp://localhost.example.com:587\nB=smtp://localhost-mail:1025\nC=smtp://127.0.0.10\n", ""},
		{"and Redis on another of this computer's", redis, false, "REDIS_URL=redis://127.0.0.10:6379\nA=redis://127.0.0.1\n", "REDIS_URL=redis://127.0.0.10:6379\nA=redis://127.0.0.1:6380\n"},
		{"Laravel mail with no port", mail, false, "APP_KEY=x\nMAIL_HOST=127.0.0.1\n", ""},
		{"Redis", redis, false, "REDIS_HOST=127.0.0.1\nREDIS_PORT=6379\nCACHE_URL=redis://localhost:6379/1\n", "REDIS_HOST=127.0.0.1\nREDIS_PORT=6380\nCACHE_URL=redis://localhost:6380/1\n"},
		{"the web server", web, false, "APP_NAME=Shop\nAPP_URL=http://shop.localhost/\nDB_PORT=80\n", "APP_NAME=Shop\nAPP_URL=http://shop.localhost:8080\nDB_PORT=80\n"},
		{"an address of its own", web, false, "APP_URL=https://shop.example.com\n", ""},
		{"another project's address", web, false, "APP_URL=http://shop.localhost:3000\n", ""},

		{"WordPress", maria, true, "<?php\ndefine( 'DB_NAME', 'shop' );\ndefine( 'DB_HOST', '127.0.0.1:3306' );\n/* DB_HOST */\n",
			"<?php\ndefine( 'DB_NAME', 'shop' );\ndefine( 'DB_HOST', '127.0.0.1:3307' );\n/* DB_HOST */\n"},
		{"WordPress, its first visit still to come", maria, true, "define( 'DB_NAME', 'fresh' );\ndefine( 'DB_HOST', '127.0.0.1:3306' );\n",
			"define( 'DB_NAME', 'fresh' );\ndefine( 'DB_HOST', '127.0.0.1:3307' );\n"},
		{"WordPress of another server", maria, true, "define( 'DB_NAME', 'blog' );\ndefine( 'DB_HOST', '127.0.0.1:3306' );\n", ""},
		{"WordPress of another server, perhaps", maria, true, "define( 'DB_NAME', 'fresh' );\ndefine( 'DB_HOST', '127.0.0.1' );\n", ""},
		{"WordPress with no port", maria, true, "define(\"DB_NAME\", \"shop\");\ndefine(\"DB_HOST\", \"127.0.0.1\");\n", "define(\"DB_NAME\", \"shop\");\ndefine(\"DB_HOST\", \"127.0.0.1:3307\");\n"},
		{"WordPress on a server elsewhere", maria, true, "define( 'DB_NAME', 'shop' );\ndefine( 'DB_HOST', 'db.example.com:3306' );\n", ""},
		{"WordPress with a socket", maria, true, "define( 'DB_NAME', 'shop' );\ndefine( 'DB_HOST', ':/run/mysqld/mysqld.sock' );\n", ""},
		{"Venturi", maria, true, "define('DB_HOST', '127.0.0.1');\ndefine('DB_PORT', 3306);\ndefine('DB_NAME', 'shop');\n", "define('DB_HOST', '127.0.0.1');\ndefine('DB_PORT', 3307);\ndefine('DB_NAME', 'shop');\n"},
		{"Venturi with a socket", maria, true, "define('DB_HOST', '/run/mysqld/mysqld.sock');\ndefine('DB_PORT', 3306);\ndefine('DB_NAME', 'shop');\n", ""},
		{"PHP and PostgreSQL's port", pg, true, "define('DB_HOST', '127.0.0.1');\ndefine('DB_PORT', 5432);\ndefine('DB_NAME', 'shop');\n", ""},
	} {
		change := c.m.env
		if c.php {
			change = c.m.php
		}
		if c.want == "" {
			c.want = c.was
		}
		if got := change(c.was); got != c.want {
			t.Errorf("%s:\n%q\nis\n%q\nnot\n%q", c.what, c.was, got, c.want)
		} else if again := change(got); again != got {
			t.Errorf("%s, a second time:\n%q\nis\n%q", c.what, got, again)
		}
	}
	// "localhost" is the server's socket on a Mac, wherever its port is
	local := "define( 'DB_NAME', 'shop' );\ndefine( 'DB_HOST', 'localhost' );\n"
	want := local
	if exeSuffix != "" {
		want = strings.Replace(local, "localhost", "localhost:3307", 1)
	}
	if got := maria.php(local); got != want {
		t.Errorf("WordPress at localhost: %q", got)
	}
}

func TestMoveTo(t *testing.T) {
	c := Settings{WebPort: 80, Ports: map[string]int{}}
	c.moveTo("mariadb", 3306, 3307)
	c.moveTo("mariadb", 3307, 3308) // before it ever started there
	if c.Ports["mariadb"] != 3308 || c.Moved["mariadb"] != 3306 {
		t.Errorf("projects still know 3306: %+v", c)
	}
	c.moveTo("mariadb", 3308, 3306)
	if _, moved := c.Moved["mariadb"]; moved || c.Ports["mariadb"] != 3306 {
		t.Errorf("back where it was: %+v", c)
	}
	c.moveTo("caddy", 80, 8080)
	c.moveTo("mailpit", 1025, 1025)
	if c.WebPort != 8080 || c.Ports["caddy"] != 0 || c.Moved["caddy"] != 80 || len(c.Moved) != 1 {
		t.Errorf("the web server: %+v", c)
	}
}

// The web server on another port: its projects' own settings say so, once,
// and the owner is told which.
func TestFollow(t *testing.T) {
	s, err := OpenAt(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	caddy, err := catalog.Get("caddy")
	if err != nil {
		t.Fatal(err)
	}
	put := func(name, file, text string) string {
		p := filepath.Join(s.ProjectDir(name), file)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(text), 0o600)
		return p
	}
	shop := put("My Shop", ".env", "APP_URL=http://my-shop.localhost\n")
	live := put("live", ".env", "APP_URL=https://live.example.com\n")
	link := filepath.Join(s.ProjectDir("live"), ".env.local")
	linked := os.Symlink(put("shared", "env", "APP_URL=\"http://live.localhost\"\n"), link) == nil // (Windows may not let it)
	s.follow(context.Background(), caddy, 80)
	if n := s.TakeNotes(); len(n) != 0 {
		t.Errorf("nothing moved, yet it says %q", n)
	}
	if err := s.SetPort(caddy, 8080); err != nil {
		t.Fatal(err)
	}
	s.follow(context.Background(), caddy, 8080)
	if got := readFile(shop); got != "APP_URL=http://my-shop.localhost:8080\n" {
		t.Errorf("My Shop: %q", got)
	}
	if got := readFile(live); got != "APP_URL=https://live.example.com\n" {
		t.Errorf("live: %q", got)
	}
	if st, _ := os.Stat(shop); exeSuffix == "" && st.Mode().Perm() != 0o600 {
		t.Errorf("others may read it now: %v", st.Mode())
	}
	if linked {
		if st, err := os.Lstat(link); err != nil || st.Mode()&os.ModeSymlink == 0 || readFile(link) != "APP_URL=\"http://live.localhost:8080\"\n" {
			t.Errorf("the linked file: %q, %v", readFile(link), err)
		}
	}
	n := s.TakeNotes()
	if len(n) != 1 || !strings.Contains(n[0], "8080") || !strings.Contains(n[0], "My Shop (.env)") || strings.Contains(n[0], "live (.env)") {
		t.Errorf("it says %q", n)
	}
	if len(s.TakeNotes()) != 0 || len(s.Settings().Moved) != 0 {
		t.Error("it's said, or done, twice")
	}
	if left := filesIn(s.ProjectDir("My Shop")); left != 1 {
		t.Errorf("%d files in My Shop, not one", left)
	}
}
