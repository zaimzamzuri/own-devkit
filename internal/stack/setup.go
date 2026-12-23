package stack

// Setting tools up after they're unpacked, so they work at once.

import (
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/files"
)

// afterInstall runs in the unpacked folder before it's moved into place.
func afterInstall(ctx context.Context, t catalog.Tool, dir string) error {
	switch t.Name {
	case "python":
		if runtime.GOOS != "windows" {
			return nil // the Mac's comes with pip and pip3
		}
		// pip ships as a module; pip and pip3 commands that find python.exe
		// next to them, so they still work if a portable folder moves.
		os.MkdirAll(filepath.Join(dir, "Scripts"), 0o755)
		for _, n := range []string{"pip", "pip3"} {
			if err := os.WriteFile(filepath.Join(dir, "Scripts", n+".cmd"), []byte("@\"%~dp0..\\python.exe\" -m pip %*\r\n"), 0o755); err != nil {
				return err
			}
		}
		return nil
	case "restic":
		// the release names it after its version: restic_0.20.0_windows_amd64.exe
		for _, f := range files.In(dir, "restic_*") {
			if strings.HasSuffix(strings.ToLower(f), ".exe") || !strings.Contains(filepath.Base(f), ".") {
				return files.Move(f, filepath.Join(dir, "restic"+exeSuffix))
			}
		}
		return nil
	case "git":
		if runtime.GOOS != "windows" {
			return gitCommand(dir)
		}
		return nil
	case "composer":
		return pharCommand(dir, "composer", "composer.phar")
	case "wpcli":
		return pharCommand(dir, "wp", "wp-cli.phar")
	}
	return nil
}

// pharCommand makes composer and composer.bat (for composer.phar), say, so
// "composer install" works anywhere PHP is on PATH (cmd, PowerShell, Git
// Bash; a Mac's shells).
func pharCommand(dir, name, phar string) error {
	if runtime.GOOS == "windows" {
		if err := os.WriteFile(filepath.Join(dir, name+".bat"), []byte("@php \"%~dp0"+phar+"\" %*\r\n"), 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nphp \"$(dirname \"$0\")/"+phar+"\" \"$@\"\n"), 0o755)
}

// gitCommand makes cmd/git for the Mac's Git, which has to be told where
// its own parts are: it was built to run from any folder.
func gitCommand(dir string) error {
	os.MkdirAll(filepath.Join(dir, "cmd"), 0o755)
	for _, n := range []string{"git", "scalar"} {
		if !fileExists(filepath.Join(dir, "bin", n)) {
			continue
		}
		text := "#!/bin/sh\nd=$(cd \"$(dirname \"$0\")/..\" && pwd -P)\n" +
			"GIT_EXEC_PATH=$d/libexec/git-core GIT_TEMPLATE_DIR=$d/share/git-core/templates GIT_CONFIG_SYSTEM=$d/etc/gitconfig\n" +
			"export GIT_EXEC_PATH GIT_TEMPLATE_DIR GIT_CONFIG_SYSTEM\nexec \"$d/bin/" + n + "\" \"$@\"\n"
		if err := os.WriteFile(filepath.Join(dir, "cmd", n), []byte(text), 0o755); err != nil {
			return err
		}
	}
	// It comes with the helper that signs you in to GitHub and others in
	// your browser and keeps that in the Mac's keychain, but doesn't use it
	// unless told, as Git for Windows is.
	conf := filepath.Join(dir, "etc", "gitconfig")
	b, err := os.ReadFile(conf)
	if err != nil || !fileExists(filepath.Join(dir, "libexec", "git-core", "git-credential-manager")) || strings.Contains(string(b), "helper = manager") {
		return nil
	}
	return os.WriteFile(conf, append(b, "\n# from OWN DevKit: sign in in the browser\n[credential]\n\thelper = manager\n"...), 0o644)
}

// afterPlace runs once a version is in its final folder.
func (s *Stack) afterPlace(ctx context.Context, t catalog.Tool, dir string) error {
	if t.Editor != nil {
		return s.editorPlaced(t, dir)
	}
	switch t.Name {
	case "php":
		if err := s.phpCAList(ctx, dir); err != nil {
			return err
		}
		return s.PHPIni(dir)
	case "python":
		// pip's launchers hold the full path to python.exe, so pip goes in
		// here, in the final folder. (python -m pip works even if it moves.)
		if runtime.GOOS == "windows" && !fileExists(filepath.Join(dir, "Lib", "site-packages", "pip")) {
			cmd := exec.CommandContext(ctx, filepath.Join(dir, "python.exe"), "-m", "ensurepip", "--default-pip")
			hide(cmd)
			if out, err := cmd.CombinedOutput(); err != nil {
				return fmt.Errorf("pip couldn't be set up: %v: %s", err, lastLines(string(out), 3))
			}
		}
	case "msys2":
		if runtime.GOOS == "windows" {
			return s.setUpMSYS2(ctx, dir)
		}
	}
	return nil
}

// phpExtensions are turned on in php.ini, as most PHP apps expect them.
var phpExtensions = []string{"curl", "fileinfo", "gd", "intl", "mbstring", "exif", "mysqli", "openssl", "pdo_mysql", "pdo_pgsql", "pdo_sqlite", "pgsql", "sqlite3", "sodium", "zip"}

// phpSettings suit development: room for real uploads and imports. (Its
// mail() goes to Mailpit: see phpMail.)
var phpSettings = map[string]string{
	"memory_limit": "512M", "upload_max_filesize": "64M", "post_max_size": "64M",
	"max_execution_time": "120", "date.timezone": "UTC",
}

// phpCAList puts Mozilla's list of trusted certificates, pinned in the
// catalog, into a PHP's extras\ssl, where PHPIni points curl and OpenSSL:
// the builds have none, so every HTTPS request from PHP would fail.
func (s *Stack) phpCAList(ctx context.Context, dir string) error {
	ca := catalog.All().CACert
	if ca == nil {
		return nil
	}
	path, err := s.download(ctx, *ca, nil)
	if err != nil {
		return fmt.Errorf("PHP's list of trusted certificates (for HTTPS) couldn't be fetched: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "extras", "ssl"), 0o755); err != nil {
		return err
	}
	return copyFile(path, filepath.Join(dir, "extras", "ssl", "cacert.pem"))
}

// SetPHPIni changes settings in a PHP's php.ini (such as smtp_port when
// Mailpit moves).
func SetPHPIni(dir string, kv map[string]string) error {
	ini := filepath.Join(dir, "php.ini")
	b, err := os.ReadFile(ini)
	if err != nil {
		return err
	}
	text := string(b)
	for k, v := range kv {
		re := regexp.MustCompile(`(?m)^;?\s*` + regexp.QuoteMeta(k) + `\s*=.*$`)
		line := k + " = " + v
		if loc := re.FindStringIndex(text); loc != nil {
			text = text[:loc[0]] + line + text[loc[1]:]
		} else {
			text += eol + line + eol
		}
	}
	if text == string(b) {
		return nil
	}
	return os.WriteFile(ini, []byte(text), 0o644)
}

// PHPIni writes php.ini from php.ini-development the first time, and keeps
// extension_dir (and the CA bundle, if there is one) pointing at this
// folder: they're absolute paths, so they follow a portable folder that moved.
func (s *Stack) PHPIni(dir string) error {
	ini := filepath.Join(dir, "php.ini")
	b, err := os.ReadFile(ini)
	fresh := err != nil
	if fresh {
		if b, err = os.ReadFile(filepath.Join(dir, "php.ini-development")); err != nil {
			return fmt.Errorf("this PHP has no php.ini-development")
		}
	}
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	set := func(key, value string) {
		re := regexp.MustCompile(`(?m)^;?\s*` + regexp.QuoteMeta(key) + `\s*=.*$`)
		line := key + " = " + value
		if loc := re.FindStringIndex(text); loc != nil {
			text = text[:loc[0]] + line + text[loc[1]:]
		} else {
			text += "\n" + line + "\n"
		}
	}
	set("extension_dir", `"`+filepath.Join(dir, "ext")+`"`)
	if fresh {
		for _, ext := range phpExtensions {
			if fileExists(filepath.Join(dir, "ext", extFile(ext))) {
				// (some lines carry a note: ";extension=exif ; Must be after mbstring")
				text = regexp.MustCompile(`(?m)^;extension=`+regexp.QuoteMeta(ext)+`(\s*;.*)?\s*$`).ReplaceAllString(text, "extension="+ext+"$1")
			}
		}
		for k, v := range phpSettings {
			set(k, v)
		}
		for k, v := range s.phpServices() {
			set(k, v)
		}
	}
	if ca := filepath.Join(dir, "extras", "ssl", "cacert.pem"); fileExists(ca) {
		set("curl.cainfo", `"`+ca+`"`)
		set("openssl.cafile", `"`+ca+`"`)
	}
	out := strings.ReplaceAll(text, "\n", eol)
	if !fresh && out == string(b) {
		return nil
	}
	return os.WriteFile(ini, []byte(out), 0o644)
}

// phpServices are a new PHP's settings for the kit's services as they are now:
// the port Mailpit has, and the socket of the database that runs. (When one
// of them starts, every PHP is told again.)
func (s *Stack) phpServices() map[string]string {
	mail := 1025
	if t, err := catalog.Get("mailpit"); err == nil {
		mail = s.portOf(t)
	}
	kv := s.phpMail(mail)
	for _, name := range []string{"mariadb", "mysql"} {
		if t, err := catalog.Get(name); err == nil && s.ours(t) {
			maps.Copy(kv, s.phpSocket(name))
			break
		}
	}
	return kv
}

// Repair puts back what a moved portable folder breaks: the junctions to
// the versions in use, and PHP's absolute paths.
func (s *Stack) Repair() {
	for _, t := range catalog.All().Tools {
		v := s.Active(t.Name)
		if v == "" {
			continue
		}
		dir := s.ToolDir(t.Name, v)
		if s.NoLinks {
			// nothing to re-point: PATH and every command use the version itself
		} else if target, err := filepath.EvalSymlinks(s.Current(t.Name)); err != nil || !strings.EqualFold(filepath.Clean(target), filepath.Clean(dir)) {
			relink(s.Current(t.Name), dir)
		}
		if t.Name == "php" {
			for _, iv := range s.Installed("php") {
				s.PHPIni(s.ToolDir("php", iv))
			}
		}
	}
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " / ")
}
