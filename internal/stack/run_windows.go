package stack

// How PHP, the databases and Apache run on Windows.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

const eol = "\r\n" // Windows' text files

// What messages call the computer, and a web server it may have already.
const (
	thisPC     = "this PC"
	systemName = "Windows"
	likeIIS    = ", such as IIS"

	noLinksNote = "Links in it weren't made: Windows makes them only in Developer Mode (Settings, System, For developers)."
	whereSSH    = ": Windows' OpenSSH (Settings, System, Optional features) or Git in My kit"
)

// ExamplePath is what a full path looks like here.
func ExamplePath(name string) string { return `D:\` + name }

// phpWorkers is how many PHP processes serve web pages for Caddy, for each
// PHP version: PHP's FastCGI server answers one request at a time on Windows.
const phpWorkers = 4

// phpProgram is what serves PHP pages: its PID files and logs carry the name.
const phpProgram = "php-cgi"

// phpWorker is the name of one of a PHP version's workers: its log's and PID file's.
func phpWorker(version string, worker int) string {
	return fmt.Sprintf("%s-%s-%d", phpProgram, version, worker)
}

func (s *Stack) servePHP(version, dir string, worker int, addr string) error {
	args := append([]string{"-b", addr}, s.phpFirstArgs(dir)...)
	// PHP_FCGI_MAX_REQUESTS=0: a worker would otherwise quit after 500
	// requests, with nothing to start it again.
	return s.spawn(phpWorker(version, worker), []string{"PHP_FCGI_MAX_REQUESTS=0", "PHPRC=" + dir},
		filepath.Join(dir, "php-cgi.exe"), args...)
}

// phpMail sends PHP's mail() to Mailpit, where you see every email an app
// sends.
func (s *Stack) phpMail(port int) map[string]string {
	return map[string]string{"SMTP": "127.0.0.1", "smtp_port": strconv.Itoa(port), "sendmail_from": "devkit@localhost"}
}

// exeOf is the file a tool's build must have, relative to its top, so a
// folder of the wrong thing is spotted.
var exeOf = map[string][]string{
	"php": {"php.exe"}, "node": {"node.exe"}, "python": {"python.exe"}, "go": {"bin/go.exe"}, "java": {"bin/java.exe"},
	"bun": {"bun.exe"}, "deno": {"deno.exe"}, "mariadb": {"bin/mariadbd.exe", "bin/mysqld.exe"}, "postgresql": {"bin/postgres.exe"},
	"mailpit": {"mailpit.exe"}, "caddy": {"caddy.exe"}, "composer": {"composer.phar"},
}

func tailscaleProgram() string {
	return filepath.Join(os.Getenv("ProgramFiles"), "Tailscale", "tailscale.exe")
}

// realNetwork says a network card's name is a real one's.
func realNetwork(name string) bool { return true }

// extFile is an extension's file in a PHP's ext folder.
func extFile(name string) string { return "php_" + name + ".dll" }

// builtInExtensions are the ones a PHP always has; Windows' come as files.
func builtInExtensions(dir string) []string { return nil }

// setUpMariaDB is the command that makes a new data folder.
func setUpMariaDB(dir, data string, port int) (string, []string) {
	return filepath.Join(dir, "bin", "mariadb-install-db.exe"), []string{"--datadir=" + data, "--port=" + strconv.Itoa(port)}
}

// socketArgs and phpSocket are for systems where "localhost" means a
// database's socket file.
func (s *Stack) socketArgs(tool, dir string) []string    { return nil }
func (s *Stack) phpSocket(tool string) map[string]string { return nil }

// everywhere says a port can only be had on all of the computer's
// addresses at once; the web server then turns other computers away.
func everywhere(port int) bool { return false }

// apache is the Apache that serves PHP projects: Apache Lounge's build, in
// the kit.
func (s *Stack) apache() (apacheBuild, error) {
	v := s.Active("apache")
	if v == "" {
		return apacheBuild{}, errors.New("add Apache first")
	}
	root := s.ToolDir("apache", v)
	return apacheBuild{Program: filepath.Join(root, "bin", "httpd.exe"), Root: root, Modules: filepath.Join(root, "modules"), MimeTypes: filepath.Join(root, "conf", "mime.types")}, nil
}

// ApacheInKit says Apache comes with the kit (it's downloaded), not with
// the system.
const ApacheInKit = true

// apacheRuns says what Apache needs is there: Microsoft's Visual C++
// runtime (its build, like PHP's, needs it).
func apacheRuns() error {
	sys := filepath.Join(os.Getenv("SystemRoot"), "System32")
	if fileExists(filepath.Join(sys, "vcruntime140.dll")) && fileExists(filepath.Join(sys, "msvcp140.dll")) {
		return nil
	}
	return errors.New("Apache needs Microsoft's Visual C++ runtime, which this PC doesn't have: install it from Microsoft (aka.ms/vs/17/release/vc_redist.x64.exe), or turn Apache off in Settings")
}

// dotnetEnv is where a .NET program finds the kit's runtime.
func dotnetEnv(root string) []string {
	return []string{"DOTNET_ROOT=" + root, "DOTNET_ROOT_X64=" + root, "DOTNET_MULTILEVEL_LOOKUP=0"}
}
