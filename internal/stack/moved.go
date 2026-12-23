package stack

// A service on another port. Projects have its number in their own settings
// (.env, wp-config.php...) from when they were set up, so they'd go on
// asking the old port, where another program's server may answer by now. At
// the service's first start on the new one, they're told.

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/files"
)

// moveTo gives a service another port, and keeps the one its projects know
// until they're told.
func (c *Settings) moveTo(tool string, from, to int) {
	if tool == "caddy" {
		c.WebPort = to
	} else {
		c.Ports[tool] = to
	}
	if from == to {
		return
	}
	if c.Moved == nil {
		c.Moved = map[string]int{}
	}
	if c.Moved[tool] == 0 {
		c.Moved[tool] = from
	}
	if c.Moved[tool] == to { // back where it was
		delete(c.Moved, tool)
	}
}

// follow puts a service's new port in the settings of the projects that use
// it. For a database server, that's those whose database it has, with
// tables in it: a project that asks another program's server goes on doing
// that.
func (s *Stack) follow(ctx context.Context, t catalog.Tool, port int) {
	old := s.Settings().Moved[t.Name]
	if old == 0 {
		return
	}
	m := portMove{tool: t.Name, from: old, to: port, usual: t.Service.Port}
	if slices.Contains([]string{"mariadb", "mysql", "postgresql"}, t.Name) {
		var err error
		if m.dbs, err = s.whoseTables(ctx, t, port, old); err != nil {
			return // at its next start, then
		}
	}
	var told, run []string
	for _, name := range s.Projects() {
		m.wasAt, m.isAt = hostPort(siteName(name)+".localhost", old), hostPort(siteName(name)+".localhost", port)
		var in []string
		for _, f := range []string{".env", ".env.local", "wp-config.php", "config.php"} {
			change := m.env
			if strings.HasSuffix(f, ".php") {
				change = m.php
			}
			if changeFile(filepath.Join(s.ProjectDir(name), f), change) {
				in = append(in, f)
			}
		}
		if len(in) > 0 {
			told = append(told, name+" ("+strings.Join(in, ", ")+")")
			for _, f := range files.In(filepath.Join(s.Root, "run"), procPrefix(name)+"*.pid") {
				if livePID(f) != 0 {
					run = append(run, name)
					break
				}
			}
		}
	}
	if len(told) > 0 {
		text := fmt.Sprintf("%s's new port, %d, is in the settings of the projects that use it too: %s.", t.Title, port, strings.Join(told, ", "))
		if len(run) > 0 {
			text += " Stop and Run " + strings.Join(run, ", ") + " again to have it picked up."
		}
		s.note(text)
	}
	s.Update(func(st *Settings) { delete(st.Moved, t.Name) })
}

// whoseTables are a running server's databases: each one's name, without
// capitals, and whether it has tables. Those are left out whose name the kit's other
// MySQL-like server has too, where that one now has the old port: whose
// project it is, nobody can tell.
func (s *Stack) whoseTables(ctx context.Context, t catalog.Tool, port, old int) (map[string]bool, error) {
	ask := func(prog string, args ...string) (lines []string, err error) {
		var out []byte
		for i := 0; i < 5; i++ { // it may answer a moment after its port does
			cmd := exec.CommandContext(ctx, prog, args...)
			hide(cmd)
			if out, err = cmd.Output(); err == nil {
				return strings.Fields(string(out)), nil
			}
			time.Sleep(time.Second)
		}
		return nil, err
	}
	dbs := map[string]bool{}
	if t.Name == "postgresql" {
		psql := filepath.Join(s.ToolDir(t.Name, s.Active(t.Name)), "bin", "psql"+exeSuffix)
		in := func(db, sql string) ([]string, error) {
			return ask(psql, "-U", "postgres", "-h", "127.0.0.1", "-p", strconv.Itoa(port), "-X", "-A", "-t", "-d", db, "-c", sql)
		}
		all, err := in("postgres", "SELECT datname FROM pg_database WHERE datallowconn AND NOT datistemplate AND datname ~ '^[A-Za-z0-9_.-]+$'")
		if err != nil {
			return nil, err
		}
		for _, db := range all {
			n, err := in(db, "SELECT COUNT(*) FROM pg_tables WHERE schemaname NOT IN ('pg_catalog', 'information_schema')")
			dbs[strings.ToLower(db)] = err == nil && len(n) == 1 && n[0] != "0"
		}
		return dbs, nil
	}
	all, err := ask(s.sqlClient(t.Name), "-u", "root", "-h", "127.0.0.1", "-P", strconv.Itoa(port), "-N", "-e",
		"SELECT s.schema_name, EXISTS (SELECT 1 FROM information_schema.tables t WHERE t.table_schema = s.schema_name) FROM information_schema.schemata s WHERE s.schema_name NOT LIKE '% %'")
	if err != nil {
		return nil, err
	}
	for i := 0; i+1 < len(all); i += 2 {
		dbs[strings.ToLower(all[i])] = all[i+1] == "1"
	}
	twin := map[string]string{"mariadb": "mysql", "mysql": "mariadb"}[t.Name]
	if o, err := catalog.Get(twin); err == nil && s.Active(twin) != "" && s.portOf(o) == old {
		theirs, _ := os.ReadDir(filepath.Join(s.DataDir(twin), s.lineOf(o, s.Active(twin))))
		for _, e := range theirs {
			delete(dbs, strings.ToLower(e.Name()))
		}
	}
	return dbs, nil
}

// sqlClient is the command line client of the MariaDB or MySQL in use.
func (s *Stack) sqlClient(tool string) string {
	bin := filepath.Join(s.ToolDir(tool, s.Active(tool)), "bin")
	if p := filepath.Join(bin, "mariadb"+exeSuffix); fileExists(p) {
		return p
	}
	return filepath.Join(bin, "mysql"+exeSuffix)
}

// portMove is a service's move from one port to another, for the settings
// of projects.
type portMove struct {
	tool        string
	from, to    int
	usual       int             // its usual port, which settings leave out
	dbs         map[string]bool // a database server's own (see whoseTables)
	wasAt, isAt string          // the project's address, when the web server moves
}

// has says whether it's this server a project's database is in, with tables.
func (m portMove) has(db string) bool { return m.dbs[strings.ToLower(db)] }

// envNames are the names a server's address, its port and a project's
// database have in .env, as frameworks have them.
var envNames = map[string][][3]string{
	"database": {{"DB_HOST", "DB_PORT", "DB_DATABASE"}, {"DB_HOST", "DB_PORT", "DB_NAME"}, {"DATABASE_HOST", "DATABASE_PORT", "DATABASE_NAME"},
		{"MYSQL_HOST", "MYSQL_PORT", "MYSQL_DATABASE"}, {"PGHOST", "PGPORT", "PGDATABASE"}, {"POSTGRES_HOST", "POSTGRES_PORT", "POSTGRES_DB"},
		{"database.default.hostname", "database.default.port", "database.default.database"}},
	"mailpit": {{"MAIL_HOST", "MAIL_PORT"}, {"SMTP_HOST", "SMTP_PORT"}, {"EMAIL_HOST", "EMAIL_PORT"}},
	"garnet":  {{"REDIS_HOST", "REDIS_PORT"}},
}

// serverURL is a server on this computer in a URL: DATABASE_URL and such.
var serverURL = regexp.MustCompile(`(?i)\b(mysql2?|mariadb|trilogy|postgres(?:ql)?|pgsql|smtp|redis)((?:\+\w+)?://(?:[^\s"'/@]*@)?(?:127\.0\.0\.1|localhost|\[::1\]))(?::(\d+))?(/[^\s"'?#]*)?([\w.-]?)`)

// urlOf is the tool a URL's scheme is for ("mysql" for MariaDB too).
var urlOf = map[string]string{"mysql": "mysql", "mysql2": "mysql", "mariadb": "mysql", "trilogy": "mysql", "postgres": "postgresql", "postgresql": "postgresql", "pgsql": "postgresql", "smtp": "mailpit", "redis": "garnet"}

func thisComputer(host string) bool {
	return host == "" || host == "127.0.0.1" || strings.EqualFold(host, "localhost") || host == "::1" || host == "[::1]"
}

// env is a .env with the new port in it, where it names this server.
func (m portMove) env(text string) string {
	if m.tool == "caddy" { // Laravel makes links of APP_URL
		if v, ok := envSays(text, "APP_URL"); ok && strings.EqualFold(strings.TrimSuffix(v, "/"), m.wasAt) {
			text = setEnvSays(text, "APP_URL", m.isAt)
		}
		return text
	}
	kind := m.tool
	if envNames[kind] == nil {
		kind = "database"
	}
	_, laravel := envSays(text, "APP_KEY")
	for _, n := range envNames[kind] {
		if n[0] == "DB_HOST" && !m.speaks(text) {
			continue // its database is another kind of server's, which may have one of that name too
		}
		host, hasHost := envSays(text, n[0])
		port, hasPort := envSays(text, n[1])
		if !thisComputer(host) || (!hasHost && !hasPort) && n[2] == "" {
			continue
		}
		if n[2] != "" {
			if db, _ := envSays(text, n[2]); !m.has(db) {
				continue
			}
		}
		switch {
		case hasPort && port == strconv.Itoa(m.from):
			text = setEnvSays(text, n[1], strconv.Itoa(m.to))
		case !hasPort && m.from == m.usual && laravel && (n[1] == "DB_PORT" || n[1] == "REDIS_PORT"): // it takes the usual one, unless it's told
			end := "\n"
			if strings.Contains(text, "\r\n") {
				end = "\r\n"
			}
			text = strings.TrimRight(text, "\r\n") + end + n[1] + "=" + strconv.Itoa(m.to) + end
		}
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		lines[i] = serverURL.ReplaceAllStringFunc(line, func(u string) string {
			p := serverURL.FindStringSubmatch(u)
			tool := urlOf[strings.ToLower(p[1])]
			if tool != m.tool && !(tool == "mysql" && m.tool == "mariadb") || p[5] != "" { // (127.0.0.10, localhost.example.com)
				return u
			}
			if p[3] != strconv.Itoa(m.from) && !(p[3] == "" && m.from == m.usual) {
				return u
			}
			if kind == "database" && !m.has(strings.TrimPrefix(p[4], "/")) {
				return u
			}
			return p[1] + p[2] + ":" + strconv.Itoa(m.to) + p[4]
		})
	}
	return strings.Join(lines, "\n")
}

// speaks says whether the kind of database a .env names (pgsql, sqlsrv,
// django.db.backends.mysql) is this server's. One that names none may be.
func (m portMove) speaks(text string) bool {
	for _, key := range []string{"DB_CONNECTION", "DB_DRIVER", "DB_ENGINE", "DB_ADAPTER", "DB_TYPE"} {
		v, _ := envSays(text, key)
		v = strings.ToLower(v)
		has := func(words ...string) bool {
			return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(v, w) })
		}
		switch {
		case has("pgsql", "postgres"):
			return m.tool == "postgresql"
		case has("mysql", "maria", "trilogy"):
			return m.tool != "postgresql"
		case has("sqlite", "sqlsrv", "mssql", "sqlserver", "oracle", "mongo"):
			return false
		}
	}
	return true
}

func envLine(key string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^([ \t]*(?:export[ \t]+)?` + regexp.QuoteMeta(key) + `[ \t]*=[ \t]*)("[^"\r\n]*"|'[^'\r\n]*'|[^\s#]*)`)
}

// envSays is what a .env says for a key (a commented line says nothing).
func envSays(text, key string) (string, bool) {
	m := envLine(key).FindStringSubmatch(text)
	if m == nil {
		return "", false
	}
	return strings.Trim(m[2], `"'`), true
}

// setEnvSays changes what it says, in the quotes it has.
func setEnvSays(text, key, value string) string {
	at := envLine(key).FindStringSubmatchIndex(text)
	if at == nil {
		return text
	}
	quote := ""
	if q := text[at[4]:at[5]]; len(q) > 1 && (q[0] == '"' || q[0] == '\'') {
		quote = q[:1]
	}
	return text[:at[4]] + quote + value + quote + text[at[5]:]
}

// php is a wp-config.php, or another file of define()s (Venturi's
// config.php), with the new port in it.
func (m portMove) php(text string) string {
	if m.tool != "mariadb" && m.tool != "mysql" {
		return text
	}
	db, _ := definedAs(text, "DB_NAME")
	host, ok := definedAs(text, "DB_HOST")
	_, there := m.dbs[strings.ToLower(db)]
	ours := there && host == "127.0.0.1:"+strconv.Itoa(m.from) // as the kit writes it, for a site whose first visit is still to come
	if !ok || !m.has(db) && !ours {
		return text
	}
	if port, ok := definedAs(text, "DB_PORT"); ok {
		if thisComputer(host) && port == strconv.Itoa(m.from) {
			return defineAs(text, "DB_PORT", strconv.Itoa(m.to))
		}
		return text
	}
	name, port, _ := strings.Cut(host, ":") // WordPress has them in one
	if port == "" {
		port = strconv.Itoa(m.usual)
	}
	if name == "" || !thisComputer(name) || port != strconv.Itoa(m.from) || exeSuffix == "" && strings.EqualFold(name, "localhost") { // that's the server's socket there, which stays
		return text
	}
	return defineAs(text, "DB_HOST", name+":"+strconv.Itoa(m.to))
}

func defineLine(name string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^([ \t]*define\(\s*['"]` + name + `['"]\s*,\s*)('[^'\r\n]*'|"[^"\r\n]*"|\d+)(\s*\))`)
}

func definedAs(text, name string) (string, bool) {
	m := defineLine(name).FindStringSubmatch(text)
	if m == nil {
		return "", false
	}
	return strings.Trim(m[2], `"'`), true
}

func defineAs(text, name, value string) string {
	at := defineLine(name).FindStringSubmatchIndex(text)
	quote := ""
	if q := text[at[4]]; q == '"' || q == '\'' {
		quote = string(q)
	}
	return text[:at[4]] + quote + value + quote + text[at[5]:]
}

// changeFile changes a text file, if it's there: whole, or not at all. It
// says whether anything changed.
func changeFile(path string, change func(string) string) bool {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real // a link stays one
	}
	st, err := os.Stat(path)
	if err != nil || st.IsDir() || st.Size() > 1<<20 {
		return false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	text := change(string(b))
	if text == string(b) {
		return false
	}
	tmp := path + ".own-new"
	if err := os.WriteFile(tmp, []byte(text), st.Mode().Perm()); err == nil {
		if files.Move(tmp, path) == nil {
			return true
		}
	}
	os.Remove(tmp)
	return false
}

// note keeps something to tell about what was just done, for whoever shows
// the owner how it went.
func (s *Stack) note(text string) {
	s.notesMu.Lock()
	s.notes = append(s.notes, text)
	s.notesMu.Unlock()
}

// TakeNotes gives what's to tell, once.
func (s *Stack) TakeNotes() []string {
	s.notesMu.Lock()
	defer s.notesMu.Unlock()
	n := s.notes
	s.notes = nil
	return n
}
