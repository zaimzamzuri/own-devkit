package stack

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestServerOpen opens a store laid out as a Project OWN server's backup
// (a site's folder and its database's dump), made with the restic on this
// machine: the recovery kit read, the site and its backups listed, folders
// and the database browsed, and its files and dump brought back.
func TestServerOpen(t *testing.T) {
	restic, err := exec.LookPath("restic")
	if err != nil {
		t.Skip("needs restic")
	}
	s, err := OpenAt(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	// the kit's restic: the one on this machine
	bin := s.ToolDir("restic", "0.0.0-test")
	os.MkdirAll(bin, 0o755)
	os.WriteFile(filepath.Join(bin, ".own-build"), []byte("test"), 0o644)
	if err := os.Symlink(restic, filepath.Join(bin, "restic"+exeSuffix)); err != nil {
		t.Skip("can't link restic here")
	}
	dest, projects := t.TempDir(), t.TempDir()
	const server, id, key = "https://srv.example.com:8443", "shopsite1234", "k3y-k3y-k3y-k3y-k3y-k3y-k3y-k3y-k3y-k3y-k3y-"
	s.Update(func(st *Settings) {
		st.Active["restic"] = "0.0.0-test"
		st.Projects = projects
		st.ServerCopies = []ServerCopy{{Server: server, Dest: dest}}
	})
	c, _ := s.copyOf(server)

	// a server's backup: /srv/own/sites/shop.example.com and its dump
	src := t.TempDir()
	site := filepath.Join(src, "srv", "own", "sites", "shop.example.com")
	dumps := filepath.Join(src, "var", "lib", "own", "dumps", id)
	os.MkdirAll(filepath.Join(site, "public", "css"), 0o755)
	os.MkdirAll(dumps, 0o755)
	os.WriteFile(filepath.Join(site, "public", "index.php"), []byte("<?php echo 'shop';"), 0o644)
	os.WriteFile(filepath.Join(site, "public", "css", "app.css"), []byte("body{}"), 0o644)
	os.WriteFile(filepath.Join(site, ".env"), []byte("DB=shop_wp"), 0o644)
	os.WriteFile(filepath.Join(dumps, "shop_wp.sql"), []byte("CREATE TABLE t (a int);"), 0o600)
	os.WriteFile(filepath.Join(dumps, "shop_wp.user.json"), []byte(`{"user":"shop_wp","hash":"*0123456789ABCDEF0123456789ABCDEF01234567"}`), 0o600)
	old := serverDumps
	serverDumps = filepath.ToSlash(filepath.Join(src, "var", "lib", "own", "dumps")) + "/"
	defer func() { serverDumps = old }()
	repo := filepath.Join(c.Folder(), id)
	env := append(os.Environ(), "RESTIC_REPOSITORY="+repo, "RESTIC_PASSWORD="+key, "RESTIC_CACHE_DIR="+t.TempDir())
	for _, args := range [][]string{{"init"}, {"backup", "--quiet", site, dumps}} {
		cmd := exec.Command(restic, args...)
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("restic %s: %v %s", args[0], err, out)
		}
	}
	os.WriteFile(filepath.Join(c.Folder(), ".own-copy.json"), []byte(`{"labels":{"`+id+`":"shop.example.com"}}`), 0o600)
	ctx := context.Background()

	// without the kit: listed by name, not opened
	stores, kit, err := s.CopyStores(server)
	if err != nil || kit || len(stores) != 1 || stores[0].Label != "shop.example.com" || stores[0].Opens {
		t.Fatalf("before the kit: %+v %v %v", stores, kit, err)
	}
	if _, err := s.CopySnapshots(ctx, server, id); err == nil || !strings.Contains(err.Error(), "recovery kit") {
		t.Errorf("opened without the kit: %v", err)
	}
	// not a kit, a kit with nothing usable, a wrong key
	for _, bad := range []string{`{"kind":"something"}`, `{"kind":"project-own-recovery-kit","version":1,"sites":[{"id":"../../etc","key":"` + key + `"}]}`} {
		if _, err := s.SetCopyKit(server, []byte(bad)); err == nil {
			t.Errorf("took %s", bad)
		}
	}
	wrong, _ := json.Marshal(map[string]any{"kind": kitKind, "version": 1, "sites": []any{map[string]any{"id": id, "domain": "shop.example.com", "kind": "php", "key": strings.Repeat("x", 44)}}})
	if _, err := s.SetCopyKit(server, wrong); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CopySnapshots(ctx, server, id); err == nil || !strings.Contains(err.Error(), "doesn't open") {
		t.Errorf("a wrong key: %v", err)
	}
	good, _ := json.Marshal(map[string]any{"kind": kitKind, "version": 1, "sites": []any{map[string]any{"id": id, "domain": "shop.example.com", "kind": "php", "databases": []string{"shop_wp"}, "key": key}}})
	if _, err := s.SetCopyKit(server, good); err != nil {
		t.Fatal(err)
	}
	stores, kit, _ = s.CopyStores(server)
	if !kit || !stores[0].Opens || stores[0].Kind != "php" || len(stores[0].Databases) != 1 {
		t.Fatalf("with the kit: %+v", stores)
	}
	snaps, err := s.CopySnapshots(ctx, server, id)
	if err != nil || len(snaps) != 1 || snaps[0].Files == 0 {
		t.Fatalf("snapshots: %+v %v", snaps, err)
	}
	sn := snaps[0].ID
	top, err := s.CopyFiles(ctx, server, id, sn, "")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range top {
		names = append(names, f.Name)
	}
	if strings.Join(names, ",") != "public,.env,shop_wp.sql" || !top[2].DB || top[2].Path != serverDumps+id+"/shop_wp.sql" {
		t.Fatalf("top = %v (%+v)", names, top)
	}
	pub, _ := s.CopyFiles(ctx, server, id, sn, "public")
	if len(pub) != 2 || !pub[0].Dir || pub[1].Name != "index.php" {
		t.Errorf("public = %+v", pub)
	}
	if _, err := s.CopyFiles(ctx, server, id, "zzzz", ""); err == nil {
		t.Error("a made-up backup listed")
	}

	// all of it: the files as a new project, the dump kept (not loaded: no MariaDB here)
	res, err := s.CopyRestore(ctx, server, id, sn, nil, false, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if res.Dir != filepath.Join(projects, "shop.example.com") || !strings.Contains(res.Note, "dumps are in") {
		t.Errorf("restored %+v", res)
	}
	if b, _ := os.ReadFile(filepath.Join(res.Dir, "public", "index.php")); string(b) != "<?php echo 'shop';" {
		t.Errorf("index.php = %q", b)
	}
	matches, _ := filepath.Glob(filepath.Join(s.backupDir(), "restored", "shop.example.com-*", "shop_wp.sql"))
	if len(matches) != 1 {
		t.Errorf("the dump: %v", matches)
	}
	// one file, into a second folder beside the first
	site2 := filepath.ToSlash(site)
	res, err = s.CopyRestore(ctx, server, id, sn, []string{site2 + "/public/css"}, false, func(string) {})
	if err != nil || res.Dir != filepath.Join(projects, "shop.example.com-2") {
		t.Fatalf("picked: %+v %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(res.Dir, "public", "css", "app.css")); err != nil {
		t.Error("the picked folder isn't there")
	}
	if _, err := os.Stat(filepath.Join(res.Dir, ".env")); err == nil {
		t.Error("more than was picked came back")
	}
	if _, err := s.CopyRestore(ctx, server, id, sn, []string{"/etc/passwd"}, false, func(string) {}); err == nil {
		t.Error("a path outside the backup was taken")
	}
	// forgotten: closed again
	s.ForgetCopyKit(server)
	if _, err := s.CopySnapshots(ctx, server, id); err == nil {
		t.Error("still open after forgetting the kit")
	}
	// nothing was written into the copy (no locks)
	if e, _ := os.ReadDir(filepath.Join(repo, "locks")); len(e) != 0 {
		t.Errorf("locks left in the copy: %d", len(e))
	}
}
