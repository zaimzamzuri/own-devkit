package stack

// Opening a server's backup here: a site from a copy of a Project OWN
// server's backups (servercopy.go), browsed backup by backup, and its files
// and databases brought back on this PC. The copy is encrypted with the
// keys in the server's recovery kit, which is read from the file the owner
// keeps and held in memory only while OWN DevKit runs: never written next
// to the copy it opens.
//
// A site's backup has its folder (/srv/own/sites/DOMAIN) and its
// databases' dumps (/var/lib/own/dumps/ID/NAME.sql for MariaDB, .pgsql for
// PostgreSQL, each with its user beside it: NAME.user.json holds the
// MariaDB user's name and password hash, so the site's own settings work
// here unchanged).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

const kitKind = "project-own-recovery-kit"

var (
	kitKeyRe    = regexp.MustCompile(`^[A-Za-z0-9_-]{40,64}$`)
	nativeHash  = regexp.MustCompile(`^\*[0-9A-F]{40}$`)
	serverDumps = "/var/lib/own/dumps/"
)

// kitStore is a site or app in a recovery kit: what opens its backups.
type kitStore struct {
	ID          string   `json:"id"`
	Domain      string   `json:"domain"`
	Kind        string   `json:"kind"`
	Name        string   `json:"name"` // apps: the catalogue's name
	Databases   []string `json:"databases"`
	PGDatabases []string `json:"pgDatabases"`
	Key         string   `json:"key"`
}

type recoveryKit struct {
	Kind    string     `json:"kind"`
	Version int        `json:"version"`
	Server  string     `json:"server"`
	Sites   []kitStore `json:"sites"`
	Apps    []kitStore `json:"apps"`
}

var (
	kitsMu sync.Mutex
	kits   = map[string]map[string]kitStore{} // server → store ID → its entry
)

// SetCopyKit reads a server's recovery kit, for this run only.
func (s *Stack) SetCopyKit(server string, raw []byte) (int, error) {
	if _, ok := s.copyOf(server); !ok {
		return 0, errors.New("there's no copy of that server's backups here")
	}
	var k recoveryKit
	if err := json.Unmarshal(raw, &k); err != nil || k.Kind != kitKind {
		return 0, errors.New("that isn't a Project OWN recovery kit (the .json file from the server's Backups page)")
	}
	if k.Version != 1 {
		return 0, errors.New("this recovery kit is from a newer Project OWN: update OWN DevKit")
	}
	stores := map[string]kitStore{}
	for _, x := range append(k.Sites, k.Apps...) {
		if !copyIDRe.MatchString(x.ID) || !kitKeyRe.MatchString(x.Key) {
			continue
		}
		if x.Domain == "" {
			x.Domain = x.Name
		}
		stores[x.ID] = x
	}
	if len(stores) == 0 {
		return 0, errors.New("the recovery kit has no sites or apps in it")
	}
	kitsMu.Lock()
	kits[server] = stores
	kitsMu.Unlock()
	return len(stores), nil
}

// ForgetCopyKit lets go of a server's recovery kit.
func (s *Stack) ForgetCopyKit(server string) {
	kitsMu.Lock()
	delete(kits, server)
	kitsMu.Unlock()
}

func (s *Stack) copyOf(server string) (ServerCopy, bool) {
	for _, c := range s.Settings().ServerCopies {
		if c.Server == server {
			return c, true
		}
	}
	return ServerCopy{}, false
}

// CopyStore is a site or app in a copy.
type CopyStore struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`          // its domain
	Kind        string   `json:"kind,omitempty"` // php, static, node... or an app's name
	Databases   []string `json:"databases,omitempty"`
	PGDatabases []string `json:"pgDatabases,omitempty"`
	Opens       bool     `json:"opens"` // the recovery kit has its key
}

// CopyStores lists what's in a server's copy, and whether its recovery
// kit is here (kit) to open it.
func (s *Stack) CopyStores(server string) (stores []CopyStore, kit bool, err error) {
	c, ok := s.copyOf(server)
	if !ok {
		return nil, false, errors.New("there's no copy of that server's backups here")
	}
	var st copyState
	if b, err := os.ReadFile(filepath.Join(c.Folder(), ".own-copy.json")); err == nil {
		json.Unmarshal(b, &st)
	}
	kitsMu.Lock()
	k, kit := kits[server]
	kitsMu.Unlock()
	entries, _ := os.ReadDir(c.Folder())
	stores = []CopyStore{}
	for _, e := range entries {
		if !e.IsDir() || !copyIDRe.MatchString(e.Name()) || !fileExists(filepath.Join(c.Folder(), e.Name(), "config")) {
			continue
		}
		x := CopyStore{ID: e.Name(), Label: st.Labels[e.Name()]}
		if ks, ok := k[e.Name()]; ok {
			x.Opens, x.Label, x.Kind, x.Databases, x.PGDatabases = true, ks.Domain, ks.Kind, ks.Databases, ks.PGDatabases
			if ks.Name != "" {
				x.Kind = ks.Name
			}
		}
		if x.Label == "" {
			x.Label = x.ID
		}
		stores = append(stores, x)
	}
	sort.Slice(stores, func(i, j int) bool { return stores[i].Label < stores[j].Label })
	return stores, kit, nil
}

// copyRestic runs restic on one store of a copy, read only (no locks
// written into the copy), with its key from the recovery kit.
func (s *Stack) copyRestic(ctx context.Context, server, store string, args ...string) (*exec.Cmd, error) {
	c, ok := s.copyOf(server)
	if !ok {
		return nil, errors.New("there's no copy of that server's backups here")
	}
	if !copyIDRe.MatchString(store) {
		return nil, errors.New("that isn't in the copy")
	}
	kitsMu.Lock()
	ks, ok := kits[server][store]
	kitsMu.Unlock()
	if !ok {
		return nil, errors.New("open the server's recovery kit first: its keys open the copy")
	}
	repo := filepath.Join(c.Folder(), store)
	if !fileExists(filepath.Join(repo, "config")) {
		return nil, errors.New("that isn't in the copy")
	}
	if s.Active("restic") == "" {
		t, err := catalog.Get("restic")
		if err != nil {
			return nil, err
		}
		if _, err := s.ensureTool(ctx, t, "", nil); err != nil {
			return nil, err
		}
	}
	cmd := exec.CommandContext(ctx, s.resticExe(), append([]string{"--no-lock"}, args...)...)
	cmd.Env = withEnv(os.Environ(), []string{
		"RESTIC_REPOSITORY=" + repo,
		"RESTIC_PASSWORD=" + ks.Key,
		"RESTIC_PASSWORD_FILE=",
		"RESTIC_PASSWORD_COMMAND=",
		"RESTIC_CACHE_DIR=" + filepath.Join(s.backupDir(), "cache"),
		"AWS_ACCESS_KEY_ID=",
		"AWS_SECRET_ACCESS_KEY=",
	})
	hide(cmd)
	return cmd, nil
}

func (s *Stack) copyResticOut(ctx context.Context, server, store string, args ...string) ([]byte, error) {
	cmd, err := s.copyRestic(ctx, server, store, args...)
	if err != nil {
		return nil, err
	}
	var errb strings.Builder
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		printed := errb.String() + string(out)
		if strings.Contains(printed, "wrong password") || strings.Contains(printed, "no key found") {
			return out, errors.New("the recovery kit's key doesn't open this: is it this server's kit, and the latest one?")
		}
		return out, fmt.Errorf("restic %s: %s", args[0], resticErr(printed))
	}
	return out, nil
}

// CopySnapshots lists a store's backups, newest first.
func (s *Stack) CopySnapshots(ctx context.Context, server, store string) ([]Snapshot, error) {
	out, err := s.copyResticOut(ctx, server, store, "snapshots", "--json")
	if err != nil {
		return nil, err
	}
	var raw []struct {
		ShortID string    `json:"short_id"`
		Time    time.Time `json:"time"`
		Paths   []string  `json:"paths"`
		Summary struct {
			Bytes int64 `json:"total_bytes_processed"`
			Files int   `json:"total_files_processed"`
		} `json:"summary"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, err
	}
	snaps := []Snapshot{}
	for _, r := range raw {
		snaps = append(snaps, Snapshot{ID: r.ShortID, Time: r.Time, Paths: r.Paths, Bytes: r.Summary.Bytes, Files: r.Summary.Files})
	}
	sort.Slice(snaps, func(i, j int) bool { return snaps[i].Time.After(snaps[j].Time) })
	return snaps, nil
}

// isServerDump is a database dump in a server's backup.
func isServerDump(p string) bool {
	return strings.HasPrefix(p, serverDumps) && (strings.HasSuffix(p, ".sql") || strings.HasSuffix(p, ".pgsql"))
}

// copySnap finds a backup in a store, and its site's folder and dumps
// folder as the backup has them.
func (s *Stack) copySnap(ctx context.Context, server, store, id string) (sn Snapshot, root, dumps string, err error) {
	if !snapIDRe(id) {
		return sn, "", "", errors.New("that's not a backup")
	}
	all, err := s.CopySnapshots(ctx, server, store)
	if err != nil {
		return sn, "", "", err
	}
	for _, x := range all {
		if x.ID != id {
			continue
		}
		for _, p := range x.Paths {
			if strings.HasPrefix(p+"/", serverDumps) {
				dumps = p
			} else if root == "" {
				root = p
			}
		}
		if root == "" && dumps == "" {
			return sn, "", "", errors.New("the backup is empty")
		}
		return x, root, dumps, nil
	}
	return sn, "", "", errors.New("there's no backup " + id + " of it")
}

// CopyFiles lists one folder of a store's backup (sub is a path in the
// site's folder, "" for its top, which also lists the databases).
func (s *Stack) CopyFiles(ctx context.Context, server, store, id, sub string) ([]SnapFile, error) {
	sn, root, dumps, err := s.copySnap(ctx, server, store, id)
	if err != nil {
		return nil, err
	}
	sub = strings.Trim(path.Clean("/"+filepath.ToSlash(sub)), "/")
	if root == "" {
		root = "/-" // only databases
	}
	dir := root
	if sub != "" {
		dir += "/" + sub
	}
	filters := []string{}
	if root != "/-" {
		filters = append(filters, dir)
	}
	if sub == "" && dumps != "" {
		filters = append(filters, dumps)
	}
	if len(filters) == 0 {
		return []SnapFile{}, nil
	}
	out, err := s.copyResticOut(ctx, server, store, append([]string{"ls", "--json", sn.ID}, filters...)...)
	if err != nil {
		return nil, err
	}
	return lsFiles(out, dir, sub == "", isServerDump), nil
}

// CopyRestore brings a store's backup back here: its files (or those
// picked, paths as the backup has them) as a new project, and its
// databases saved as files and, with load, loaded into the database
// servers here, with their users and passwords as on the server.
func (s *Stack) CopyRestore(ctx context.Context, server, store, id string, paths []string, load bool, step func(string)) (res RestoreResult, err error) {
	sn, root, _, err := s.copySnap(ctx, server, store, id)
	if err != nil {
		return res, err
	}
	stores, _, _ := s.CopyStores(server)
	label := store
	for _, x := range stores {
		if x.ID == store {
			label = x.Label
		}
	}
	safe := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, label)
	whole := len(paths) == 0
	var patterns, dbs []string
	for _, p := range paths {
		if !strings.HasPrefix(p, "/") || strings.ContainsAny(p, "\x00\r\n") {
			return res, errors.New("that isn't in this backup")
		}
		p = path.Clean(p)
		switch {
		case isServerDump(p):
			dbs = append(dbs, p)
		case root != "" && p == root:
			whole = true
		case root != "" && strings.HasPrefix(p, root+"/"):
			patterns = append(patterns, globSafe(strings.TrimPrefix(p, root)))
		default:
			return res, fmt.Errorf("%s isn't in this backup", p)
		}
	}
	if len(paths) == 0 {
		for _, p := range sn.Paths {
			if strings.HasPrefix(p+"/", serverDumps) {
				files, err := s.CopyFiles(ctx, server, store, id, "")
				if err != nil {
					return res, err
				}
				for _, f := range files {
					if f.DB {
						dbs = append(dbs, f.Path)
					}
				}
			}
		}
	}
	files := root != "" && (whole || len(patterns) > 0)
	stamp := sn.Time.Local().Format("2006-01-02-1504")
	res.Count = len(paths)
	var notes []string
	if files {
		res.Dir = freeDir(filepath.Join(s.Settings().Projects, safe))
		res.Name = filepath.Base(res.Dir)
		step("Restoring " + label + " as it was on " + sn.Time.Local().Format("2 Jan 2006, 15:04"))
		args := []string{"restore", sn.ID + ":" + root, "--target", res.Dir}
		if !whole {
			list := filepath.Join(s.backupDir(), "restore-paths.txt")
			os.MkdirAll(s.backupDir(), 0o700)
			if err := os.WriteFile(list, []byte(strings.Join(patterns, "\n")+"\n"), 0o600); err != nil {
				return res, err
			}
			defer os.Remove(list)
			args = append(args, "--include-file", list)
		}
		if out, err := s.copyResticOut(ctx, server, store, args...); err != nil {
			switch {
			case !dirHasFiles(res.Dir):
				os.RemoveAll(res.Dir)
				return res, err
			case strings.Contains(string(out)+err.Error(), "symlink"):
				// links on a Linux server (a Git deploy's current release)
				// need Windows' Developer Mode to be made here
				notes = append(notes, "Links in it weren't made: Windows makes them only in Developer Mode (Settings, System, For developers).")
			default:
				// a name Windows doesn't allow (such as one with a colon in it)
				notes = append(notes, "Some files couldn't be made on Windows: "+err.Error())
			}
		}
	}
	sort.Strings(dbs)
	if len(dbs) > 0 {
		keep := filepath.Join(s.backupDir(), "restored", fmt.Sprintf("%s-%s", safe, stamp))
		os.MkdirAll(keep, 0o755)
		var saved, loaded []string
		for _, p := range dbs {
			name := strings.TrimSuffix(strings.TrimSuffix(path.Base(p), ".sql"), ".pgsql")
			step("Getting the database " + name + " back")
			file := filepath.Join(keep, path.Base(p))
			if err := s.copyDump(ctx, server, store, sn.ID, p, file); err != nil {
				return res, fmt.Errorf("the database %s couldn't be read from the backup: %w", name, err)
			}
			saved = append(saved, file)
			if !load {
				continue
			}
			tool := "mariadb"
			if strings.HasSuffix(p, ".pgsql") {
				tool = "postgresql"
			} else if s.Active("mariadb") == "" && s.Active("mysql") != "" {
				tool = "mysql"
			}
			if s.Active(tool) == "" {
				notes = append(notes, fmt.Sprintf("%s isn't loaded: add %s to the kit (Tools), then import %s.", name, map[string]string{"mariadb": "MariaDB", "mysql": "MariaDB", "postgresql": "PostgreSQL"}[tool], file))
				continue
			}
			step("Loading " + name + " into " + map[string]string{"mariadb": "MariaDB", "mysql": "MySQL", "postgresql": "PostgreSQL"}[tool])
			if err := s.ImportSQL(ctx, tool, name, file); err != nil {
				notes = append(notes, fmt.Sprintf("%s didn't load: %v", name, err))
				continue
			}
			if tool != "postgresql" {
				userFile := filepath.Join(keep, name+".user.json")
				if s.copyDump(ctx, server, store, sn.ID, strings.TrimSuffix(p, ".sql")+".user.json", userFile) == nil {
					if err := s.addDBUser(ctx, tool, name, userFile); err != nil {
						notes = append(notes, fmt.Sprintf("%s's user wasn't made: %v", name, err))
					}
				}
			}
			loaded = append(loaded, name)
		}
		if len(loaded) > 0 {
			notes = append(notes, fmt.Sprintf("Loaded %s here, with %s user and password as on the server, so its settings work unchanged.", strings.Join(loaded, ", "), map[bool]string{true: "its", false: "their"}[len(loaded) == 1]))
		}
		notes = append(notes, "The database dumps are in "+keep+".")
		if !files {
			res.Dir, res.Name = keep, filepath.Base(keep)
		}
	}
	res.Note = strings.Join(notes, " ")
	return res, nil
}

// copyDump writes one file of a store's backup to file.
func (s *Stack) copyDump(ctx context.Context, server, store, snap, p, file string) error {
	cmd, err := s.copyRestic(ctx, server, store, "dump", snap, p)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(file, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	var errb strings.Builder
	cmd.Stdout, cmd.Stderr = out, &errb
	err = cmd.Run()
	out.Close()
	if err != nil {
		os.Remove(file)
		return fmt.Errorf("%s", resticErr(errb.String()))
	}
	return nil
}

// addDBUser makes a database's user, as the server had it (its name, the
// database's, and its password hash), limited to that database. The file
// comes from a backup, so it's checked strictly.
func (s *Stack) addDBUser(ctx context.Context, tool, db, file string) error {
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var u struct {
		User string `json:"user"`
		Hash string `json:"hash"`
	}
	if err := json.Unmarshal(b, &u); err != nil || u.User != db || !dbNameRe.MatchString(u.User) || !nativeHash.MatchString(u.Hash) {
		return errors.New("its user in the backup isn't one OWN DevKit can make")
	}
	t, err := catalog.Get(tool)
	if err != nil {
		return err
	}
	bin := filepath.Join(s.ToolDir(tool, s.Active(tool)), "bin")
	client := filepath.Join(bin, "mariadb"+exeSuffix)
	if !fileExists(client) {
		client = filepath.Join(bin, "mysql"+exeSuffix)
	}
	var sql strings.Builder
	for _, host := range []string{"localhost", "127.0.0.1"} {
		fmt.Fprintf(&sql, "CREATE USER IF NOT EXISTS '%s'@'%s' IDENTIFIED BY PASSWORD '%s'; GRANT ALL ON `%s`.* TO '%s'@'%s';", u.User, host, u.Hash, db, u.User, host)
	}
	return s.run(ctx, tool, client, "-u", "root", "-h", "127.0.0.1", "-P", fmt.Sprint(s.portOf(t)), "-e", sql.String())
}

func dirHasFiles(dir string) bool {
	e, err := os.ReadDir(dir)
	return err == nil && len(e) > 0
}
