package stack

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// PHP reads the kit's file before the pages of WordPress sites and shared
// projects only: with a debugger, say, the others begin with their own code.
func TestPHPFirst(t *testing.T) {
	s, err := OpenAt(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	php := s.ToolDir("php", "8.4.29")
	os.MkdirAll(php, 0o755)
	os.WriteFile(filepath.Join(php, ".own-build"), []byte("8.4.29"), 0o644)
	for name, file := range map[string]string{"My Blog": "wp-includes/version.php", "bedrock": "wp/wp-includes/version.php", "firm": "news/wp-includes/version.php", "shop": "index.php", "api": "index.php"} {
		f := filepath.Join(s.ProjectDir(name), file)
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, []byte("<?php\n$wp_version = '6.9.1';\n"), 0o644)
		os.WriteFile(filepath.Join(s.ProjectDir(name), "index.php"), []byte("<?php\n"), 0o644)
	}
	s.Update(func(st *Settings) {
		st.Active["php"] = "8.4.29"
		st.Shares = map[string]Share{"shop": {Network: true, Port: 8101}}
	})
	if err := s.writePHPFirst(s.webPlan()); err != nil {
		t.Fatal(err)
	}
	ini := readFile(filepath.Join(s.DataDir("php"), "sites", "first.ini"))
	for host, first := range map[string]bool{"my-blog": true, "bedrock": true, "firm": true, "shop": true, "api": false} {
		if strings.Contains(ini, "[HOST="+host+".localhost]\nauto_prepend_file=\""+filepath.ToSlash(filepath.Join(s.DataDir("php"), "first.php"))+"\"\n") != first {
			t.Errorf("%s: first %v is wrong in:\n%s", host, !first, ini)
		}
	}
	// a php.ini with a first file of its own, or that keeps PHP to certain
	// folders, is left alone
	if env := s.phpFirstEnv(php); len(env) != 1 || env[0] != "PHP_INI_SCAN_DIR="+filepath.Join(s.DataDir("php"), "sites") {
		t.Error(env)
	}
	for _, line := range []string{`auto_prepend_file = "/x/waf.php"`, "open_basedir=/x"} {
		os.WriteFile(filepath.Join(php, "php.ini"), []byte("[PHP]\n"+line+"\n"), 0o644)
		if env := s.phpFirstEnv(php); env != nil {
			t.Errorf("with %s: %v", line, env)
		}
	}
}
