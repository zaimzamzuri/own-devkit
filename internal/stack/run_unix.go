//go:build !windows

package stack

// How PHP, the databases and Apache run on the Mac.

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
)

const eol = "\n"

// What messages call the computer, and a web server it may have already.
const (
	thisPC     = "this Mac"
	systemName = "Macs"
	likeIIS    = ""

	noLinksNote = "Links in it couldn't be made there."
	whereSSH    = ""
)

// ExamplePath is what a full path looks like here.
func ExamplePath(name string) string { return "/Volumes/Work/" + name }

// One PHP-FPM serves each PHP version: it starts and ends its own workers
// as pages are asked for.
const phpWorkers = 1

const phpProgram = "php-fpm"

// phpWorker is the name of what serves a PHP version: its log's and PID file's.
func phpWorker(version string, _ int) string { return phpProgram + "-" + version }

func (s *Stack) servePHP(version, dir string, _ int, addr string) error {
	conf := filepath.Join(s.DataDir("php"), version+".conf")
	if err := os.MkdirAll(filepath.Dir(conf), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(conf, []byte(fpmConf(s.logFile(phpWorker(version, 0)), addr)), 0o644); err != nil {
		return err
	}
	args := append([]string{"-F", "-y", conf, "-c", filepath.Join(dir, "php.ini")}, s.phpFirstArgs(dir)...)
	return s.spawn(phpWorker(version, 0), []string{
		// two of the Mac's own libraries stop a program that forks, as
		// PHP-FPM's workers do, unless they're told it's fine
		"OBJC_DISABLE_INITIALIZE_FORK_SAFETY=YES", "PGGSSENCMODE=disable",
	}, filepath.Join(dir, "php-fpm"), args...)
}

func fpmConf(log, addr string) string {
	return "; Written by OWN DevKit each time the web server starts.\n" +
		"[global]\nerror_log = \"" + log + "\"\n" + // (its folder may be Tom's, or have a bracket in it)
		"[www]\nlisten = " + addr + "\nlisten.allowed_clients = 127.0.0.1\n" +
		// four are ready for the next pages (2.5 MB each), up to 32 work at
		// once; not "ondemand", where a page can wait for a long one to end
		"pm = dynamic\npm.max_children = 32\npm.start_servers = 4\npm.min_spare_servers = 4\npm.max_spare_servers = 8\n" +
		"clear_env = no\ncatch_workers_output = yes\ndecorate_workers_output = no\n"
}

// phpMail sends PHP's mail() to Mailpit, where you see every email an app
// sends.
func (s *Stack) phpMail(port int) map[string]string {
	return map[string]string{"sendmail_path": fmt.Sprintf(`"%s sendmail -S 127.0.0.1:%d"`, ShellQuote(filepath.Join(s.Current("mailpit"), "mailpit")), port)}
}

// ShellQuote makes a text one word for a shell.
func ShellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// exeOf is the file a tool's build must have, relative to its top, so a
// folder of the wrong thing is spotted.
var exeOf = map[string][]string{
	"php": {"php-fpm"}, "node": {"bin/node"}, "python": {"bin/python3"}, "go": {"bin/go"}, "java": {"bin/java"},
	"bun": {"bun"}, "deno": {"deno"}, "mariadb": {"bin/mariadbd", "bin/mysqld"}, "postgresql": {"bin/postgres"},
	"mailpit": {"mailpit"}, "caddy": {"caddy"}, "composer": {"composer.phar"},
}

func tailscaleProgram() string {
	return "/Applications/Tailscale.app/Contents/MacOS/Tailscale" // it's its own command line
}

// realNetwork says a network card's name is a real one's: en0, en1... on a
// Mac; its virtual ones (bridge100, utun3, vmenet0) have other names.
func realNetwork(name string) bool {
	return runtime.GOOS != "darwin" || strings.HasPrefix(name, "en")
}

// extFile is an extension's file in a PHP's ext folder.
func extFile(name string) string { return name + ".so" }

var (
	builtInMu sync.Mutex
	builtIn   = map[string][]string{}
)

// builtInExtensions are the ones a PHP always has: the kit's PHP for the
// Mac comes with nearly all of them inside.
func builtInExtensions(dir string) []string {
	builtInMu.Lock()
	defer builtInMu.Unlock()
	if l, ok := builtIn[dir]; ok {
		return l
	}
	cmd := exec.Command(filepath.Join(dir, "php"), "-n", "-m")
	hide(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var l []string
	for _, line := range strings.Split(string(out), "\n") {
		name := strings.ToLower(strings.TrimSpace(line))
		if name == "" || strings.HasPrefix(name, "[") || slices.Contains(l, name) {
			continue
		}
		if name == "zend opcache" {
			name = "opcache"
		}
		if !slices.Contains(l, name) {
			l = append(l, name)
		}
	}
	builtIn[dir] = l
	return l
}

// setUpMariaDB is the command that makes a new data folder: root with no
// password, as on Windows.
func setUpMariaDB(dir, data string, _ int) (string, []string) {
	// the script can't read a path with a space in it, so its own folder is
	// the one above where it runs
	return filepath.Join(dir, "scripts", "mariadb-install-db"), []string{"--no-defaults", "--basedir=..", "--datadir=" + data,
		"--auth-root-authentication-method=normal", "--skip-test-db", "--skip-name-resolve"}
}

// socketFile is a database's socket: in the kit, or in this person's own
// temporary folder when the kit's drive has no sockets (exFAT, as most USB
// sticks are) or the kit is too deep down for one: a Mac takes 103 letters.
func (s *Stack) socketFile(tool string) string {
	run := filepath.Join(s.Root, "run")
	s.socketsOnce.Do(func() {
		probe := filepath.Join(run, fmt.Sprintf(".sock-%06d", os.Getpid())) // as long as the longest, mariadb.sock
		l, err := net.Listen("unix", probe)
		if err == nil {
			l.Close()
		}
		os.Remove(probe)
		s.noSockets = err != nil
	})
	if !s.noSockets {
		return filepath.Join(run, tool+".sock")
	}
	var st syscall.Stat_t
	syscall.Stat(run, &st)
	return filepath.Join(os.TempDir(), fmt.Sprintf("own-devkit-%x-%x-%s.sock", uint32(st.Dev), st.Ino, tool))
}

// socketArgs give MariaDB or MySQL a socket file of its own in the kit
// (the usual one, /tmp/mysql.sock, may be another program's).
func (s *Stack) socketArgs(tool, dir string) []string {
	args := []string{"--socket=" + s.socketFile(tool)}
	if tool == "mariadb" {
		args = append(args, "--basedir="+dir)
	}
	return args
}

// phpSocket has PHP find that database at "localhost", which means its
// socket file here.
func (s *Stack) phpSocket(tool string) map[string]string {
	q := `"` + s.socketFile(tool) + `"`
	return map[string]string{"mysqli.default_socket": q, "pdo_mysql.default_socket": q}
}

// everywhere says a port can only be had on all of the computer's
// addresses at once: a Mac gives ports under 1024 to anyone, but not on
// one address such as 127.0.0.1. The web server then turns other
// computers away.
func everywhere(port int) bool { return runtime.GOOS == "darwin" && port > 0 && port < 1024 }

// apache is the Apache that serves PHP projects: the one every Mac has.
func (s *Stack) apache() (apacheBuild, error) {
	a := apacheBuild{Program: "/usr/sbin/httpd", Root: "/usr", Modules: "/usr/libexec/apache2", MimeTypes: "/private/etc/apache2/mime.types", Unix: true}
	if !fileExists(a.Program) || !fileExists(filepath.Join(a.Modules, "mod_proxy_fcgi.so")) {
		return apacheBuild{}, errors.New("this Mac has no Apache of its own")
	}
	return a, nil
}

// ApacheInKit says Apache comes with the kit (it's downloaded), not with
// the system.
const ApacheInKit = false

func apacheRuns() error { return nil }

// dotnetEnv is where a .NET program finds the kit's runtime.
func dotnetEnv(root string) []string {
	return []string{"DOTNET_ROOT=" + root, "DOTNET_ROOT_ARM64=" + root}
}
