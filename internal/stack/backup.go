package stack

// Backups: every project, and the kit's databases and settings, kept by
// restic in a folder you pick (another drive, a USB stick, a NAS share).
// Only what changed since the last backup is stored, and all of it is
// encrypted with a password kept in the kit (shown in Backups, to write
// down: without it the backups can't be opened). Packages a project can
// reinstall (node_modules, vendor, .venv) are left out; Run puts them back.

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/project"
)

// BackupSettings are where backups go and how often.
type BackupSettings struct {
	Dest   string    `json:"dest,omitempty"`
	Auto   bool      `json:"auto,omitempty"` // every hour while OWN DevKit is open
	Last   time.Time `json:"last,omitempty"`
	Error  string    `json:"error,omitempty"`
	Pruned time.Time `json:"pruned,omitempty"`
}

// what a project can get back by itself, so never backed up
var backupExcludes = []string{"node_modules", "vendor", ".venv", "__pycache__", ".next", ".nuxt", ".svelte-kit", ".turbo", ".cache"}

func (s *Stack) backupDir() string { return s.DataDir("backup") }

// BackupRepo is the restic repository, in the destination folder.
func (s *Stack) BackupRepo() string {
	if d := s.Settings().Backup.Dest; d != "" {
		return filepath.Join(d, "OWN DevKit backups")
	}
	return ""
}

// BackupPassword is the backups' password, made the first time: six
// groups of five letters and digits, easy to write down.
func (s *Stack) BackupPassword() (string, error) {
	f := filepath.Join(s.backupDir(), "password")
	if b, err := os.ReadFile(f); err == nil && len(strings.TrimSpace(string(b))) >= 16 {
		return strings.TrimSpace(string(b)), nil
	}
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	raw := make([]byte, 30)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	var b strings.Builder
	for i, c := range raw {
		if i > 0 && i%5 == 0 {
			b.WriteByte('-')
		}
		b.WriteByte(alphabet[int(c)%len(alphabet)])
	}
	os.MkdirAll(s.backupDir(), 0o700)
	if err := os.WriteFile(f, []byte(b.String()), 0o600); err != nil {
		return "", err
	}
	return b.String(), nil
}

func (s *Stack) resticExe() string {
	return filepath.Join(s.ToolDir("restic", s.Active("restic")), "restic"+exeSuffix)
}

func (s *Stack) resticCmd(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, s.resticExe(), args...)
	cmd.Env = withEnv(os.Environ(), []string{
		"RESTIC_REPOSITORY=" + s.BackupRepo(),
		"RESTIC_PASSWORD_FILE=" + filepath.Join(s.backupDir(), "password"),
		"RESTIC_CACHE_DIR=" + filepath.Join(s.backupDir(), "cache"),
	})
	hide(cmd)
	return cmd
}

// restic runs restic and returns what it printed (JSON on stdout).
func (s *Stack) restic(ctx context.Context, args ...string) ([]byte, error) {
	cmd := s.resticCmd(ctx, args...)
	var errb strings.Builder
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		return out, fmt.Errorf("restic %s: %s", args[0], resticErr(errb.String()+string(out)))
	}
	return out, nil
}

// resticErr is what went wrong, from what restic printed: its error lines
// when it has them (a summary line says nothing about the cause).
func resticErr(printed string) string {
	var errs []string
	for _, l := range strings.Split(printed, "\n") {
		l = strings.TrimSpace(l)
		if low := strings.ToLower(l); strings.Contains(low, "error") || strings.HasPrefix(l, "Fatal:") {
			errs = append(errs, l)
		}
	}
	if len(errs) > 0 {
		return clip(strings.Join(errs, " / "), 400)
	}
	return lastLines(printed, 2)
}

// readyBackups gets restic and the repository ready.
func (s *Stack) readyBackups(ctx context.Context, progress Progress) error {
	if s.BackupRepo() == "" {
		return errors.New("pick where backups go first: another drive, a USB stick or a shared folder")
	}
	if s.Active("restic") == "" {
		t, err := catalog.Get("restic")
		if err != nil {
			return err
		}
		if _, err := s.ensureTool(ctx, t, "", progress); err != nil {
			return err
		}
	}
	if _, err := s.BackupPassword(); err != nil {
		return err
	}
	if fileExists(filepath.Join(s.BackupRepo(), "config")) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.BackupRepo()), 0o755); err != nil {
		return fmt.Errorf("can't use %s: %w", s.Settings().Backup.Dest, err)
	}
	_, err := s.restic(ctx, "init")
	return err
}

// dumpDatabases saves every database of the running database servers
// into the kit (data\backup\dumps), keyed "mariadb/shop".
func (s *Stack) dumpDatabases(ctx context.Context) (map[string]string, []string) {
	dumps, notes := map[string]string{}, []string{}
	dir := filepath.Join(s.backupDir(), "dumps")
	os.RemoveAll(dir)
	for _, tool := range []string{"mariadb", "postgresql"} {
		t, err := catalog.Get(tool)
		if err != nil || s.Active(tool) == "" {
			continue
		}
		if !s.ours(t) {
			notes = append(notes, t.Title+" isn't running, so its databases weren't saved this time")
			continue
		}
		os.MkdirAll(filepath.Join(dir, tool), 0o755)
		bin := filepath.Join(s.ToolDir(tool, s.Active(tool)), "bin")
		port := strconv.Itoa(s.portOf(t))
		for _, db := range s.databases(ctx, tool, bin, port) {
			file := filepath.Join(dir, tool, db+".sql")
			var cmd *exec.Cmd
			if tool == "mariadb" {
				dump := filepath.Join(bin, "mariadb-dump"+exeSuffix)
				if !fileExists(dump) {
					dump = filepath.Join(bin, "mysqldump"+exeSuffix)
				}
				cmd = exec.CommandContext(ctx, dump, "-u", "root", "-h", "127.0.0.1", "-P", port, "--single-transaction", "--routines", "--events", "--skip-dump-date", "--databases", db, "--result-file="+file)
			} else {
				cmd = exec.CommandContext(ctx, filepath.Join(bin, "pg_dump"+exeSuffix), "-U", "postgres", "-h", "127.0.0.1", "-p", port, "-f", file, db)
			}
			hide(cmd)
			if out, err := cmd.CombinedOutput(); err != nil {
				notes = append(notes, fmt.Sprintf("%s's database %s couldn't be saved: %s", t.Title, db, lastLines(string(out), 1)))
				continue
			}
			dumps[tool+"/"+db] = file
		}
	}
	return dumps, notes
}

// databases are a server's own databases (not its system ones).
func (s *Stack) databases(ctx context.Context, tool, bin, port string) []string {
	var cmd *exec.Cmd
	if tool == "mariadb" {
		client := filepath.Join(bin, "mariadb"+exeSuffix)
		if !fileExists(client) {
			client = filepath.Join(bin, "mysql"+exeSuffix)
		}
		cmd = exec.CommandContext(ctx, client, "-u", "root", "-h", "127.0.0.1", "-P", port, "-N", "-e", "SHOW DATABASES")
	} else {
		cmd = exec.CommandContext(ctx, filepath.Join(bin, "psql"+exeSuffix), "-U", "postgres", "-h", "127.0.0.1", "-p", port, "-d", "postgres", "-tAc",
			"SELECT datname FROM pg_database WHERE NOT datistemplate AND datname <> 'postgres'")
	}
	hide(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var dbs []string
	for _, l := range strings.Split(string(out), "\n") {
		l = strings.TrimSpace(l)
		switch l {
		case "", "information_schema", "performance_schema", "mysql", "sys":
			continue
		}
		if dbNameRe.MatchString(l) {
			dbs = append(dbs, l)
		}
	}
	return dbs
}

// BackupResult is how a backup went.
type BackupResult struct {
	Projects  int      `json:"projects"`
	Databases int      `json:"databases"`
	Added     int64    `json:"added"` // bytes new to the backup
	Notes     []string `json:"notes,omitempty"`
}

type resticSummary struct {
	Type      string `json:"message_type"`
	DataAdded int64  `json:"data_added"`
	ID        string `json:"snapshot_id"`
}

// backupPaths backs some paths up as one snapshot, tagged. Every snapshot
// of one backup gets the backup's start time (whole seconds), which is how
// the window tells backups apart; tags can't carry it, since old
// snapshots are tidied per tag.
func (s *Stack) backupPaths(ctx context.Context, at time.Time, tag string, paths ...string) (resticSummary, error) {
	args := []string{"backup", "--json", "--tag", "own-devkit", "--tag", tag, "--host", "own-devkit", "--exclude-caches",
		"--time", at.Local().Format("2006-01-02 15:04:05")}
	for _, x := range backupExcludes {
		args = append(args, "--exclude", x)
	}
	out, err := s.restic(ctx, append(args, paths...)...)
	var sum resticSummary
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var m resticSummary
		if json.Unmarshal(sc.Bytes(), &m) == nil && m.Type == "summary" {
			sum = m
		}
	}
	return sum, err
}

// BackupNow backs every project up, then the kit's databases and settings.
func (s *Stack) BackupNow(ctx context.Context, step func(string), progress Progress) (res BackupResult, err error) {
	defer func() {
		s.Update(func(st *Settings) {
			if err != nil {
				st.Backup.Error = err.Error()
				return
			}
			st.Backup.Last, st.Backup.Error = time.Now().UTC(), ""
		})
	}()
	at := time.Now()
	step("Getting backups ready")
	if err := s.readyBackups(ctx, progress); err != nil {
		return res, err
	}
	step("Saving the databases")
	dumps, notes := s.dumpDatabases(ctx)
	res.Databases, res.Notes = len(dumps), notes
	for _, in := range project.Scan(s.Settings().Projects) {
		if in.Kind == "empty" {
			continue
		}
		step("Backing up " + in.Name)
		paths := []string{in.Dir}
		if f, ok := dumps[in.DBTool+"/"+in.Database]; ok && in.Database != "" {
			paths = append(paths, f) // its database goes with it
		}
		sum, err := s.backupPaths(ctx, at, "project:"+in.Name, paths...)
		if err != nil {
			return res, err
		}
		res.Projects++
		res.Added += sum.DataAdded
	}
	step("Backing up the kit's databases and settings")
	kit := []string{filepath.Join(s.Root, "settings.json")}
	for _, p := range []string{filepath.Join(s.backupDir(), "dumps"), filepath.Join(s.Root, "data", "git"), filepath.Join(s.Root, "data", "home", "config")} {
		if fileExists(p) {
			kit = append(kit, p)
		}
	}
	sum, err := s.backupPaths(ctx, at, "kit", kit...)
	if err != nil {
		return res, err
	}
	res.Added += sum.DataAdded
	if time.Since(s.Settings().Backup.Pruned) > 24*time.Hour {
		step("Tidying old backups (hourly for a day, daily for two weeks, weekly for two months, monthly for a year)")
		if _, err := s.restic(ctx, "forget", "--tag", "own-devkit", "--group-by", "tags", "--keep-hourly", "24", "--keep-daily", "14",
			"--keep-weekly", "8", "--keep-monthly", "12", "--prune"); err == nil {
			s.Update(func(st *Settings) { st.Backup.Pruned = time.Now().UTC() })
		}
	}
	return res, nil
}

// Snapshot is one backup of a project, or of the kit.
type Snapshot struct {
	ID      string    `json:"id"`
	Time    time.Time `json:"time"`
	Project string    `json:"project,omitempty"` // "" for the kit
	Paths   []string  `json:"paths"`
	Added   int64     `json:"added"`
	Files   int       `json:"files"`
	Changed int       `json:"changed"` // files new or changed since the backup before
}

// Snapshots lists the backups, newest first.
func (s *Stack) Snapshots(ctx context.Context) ([]Snapshot, error) {
	if s.BackupRepo() == "" || s.Active("restic") == "" || !fileExists(filepath.Join(s.BackupRepo(), "config")) {
		return []Snapshot{}, nil
	}
	out, err := s.restic(ctx, "snapshots", "--json", "--tag", "own-devkit")
	if err != nil {
		return nil, err
	}
	var raw []struct {
		ShortID string    `json:"short_id"`
		Time    time.Time `json:"time"`
		Tags    []string  `json:"tags"`
		Paths   []string  `json:"paths"`
		Summary struct {
			DataAdded    int64 `json:"data_added"`
			Files        int   `json:"total_files_processed"`
			FilesNew     int   `json:"files_new"`
			FilesChanged int   `json:"files_changed"`
		} `json:"summary"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, err
	}
	snaps := []Snapshot{}
	for _, r := range raw {
		sn := Snapshot{ID: r.ShortID, Time: r.Time, Paths: r.Paths, Added: r.Summary.DataAdded, Files: r.Summary.Files,
			Changed: r.Summary.FilesNew + r.Summary.FilesChanged}
		for _, t := range r.Tags {
			if p, ok := strings.CutPrefix(t, "project:"); ok {
				sn.Project = p
			}
		}
		snaps = append(snaps, sn)
	}
	sort.Slice(snaps, func(i, j int) bool { return snaps[i].Time.After(snaps[j].Time) })
	return snaps, nil
}

var snapIDRe = func(id string) bool {
	if len(id) < 6 || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// snapPath is a path as restic keeps it in a snapshot: C:\kit\www\shop
// is /C/kit/www/shop.
func snapPath(orig string) string {
	vol := filepath.VolumeName(orig)
	if len(vol) == 2 && vol[1] == ':' {
		return "/" + vol[:1] + filepath.ToSlash(orig[2:])
	}
	return filepath.ToSlash(orig)
}

// RestoreProject brings a project back as it was in a backup, beside the
// one there now (never over it): www\shop-restored-2026-12-01-0900. Its
// database, if it was saved with it, is put in the kit's backup folder.
func (s *Stack) RestoreProject(ctx context.Context, id string) (dir, note string, err error) {
	if !snapIDRe(id) {
		return "", "", errors.New("that's not a backup")
	}
	snaps, err := s.Snapshots(ctx)
	if err != nil {
		return "", "", err
	}
	var sn *Snapshot
	for i := range snaps {
		if snaps[i].ID == id {
			sn = &snaps[i]
		}
	}
	if sn == nil || sn.Project == "" || len(sn.Paths) == 0 {
		return "", "", errors.New("there's no project backup " + id)
	}
	projectDir := ""
	for _, p := range sn.Paths {
		if !strings.HasSuffix(strings.ToLower(p), ".sql") {
			projectDir = p
		}
	}
	if projectDir == "" {
		return "", "", errors.New("the backup didn't have the project's folder")
	}
	name := fmt.Sprintf("%s-restored-%s", sn.Project, sn.Time.Local().Format("2006-01-02-1504"))
	dir = filepath.Join(s.Settings().Projects, name)
	if fileExists(dir) {
		return "", "", fmt.Errorf("%s is already there", name)
	}
	// Only the folder's contents, straight into the new folder: restoring
	// the whole path would also set C:\Users and the like, which Windows
	// refuses.
	if _, err := s.restic(ctx, "restore", id+":"+snapPath(projectDir), "--target", dir); err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	for _, p := range sn.Paths {
		if !strings.HasSuffix(strings.ToLower(p), ".sql") {
			continue
		}
		keep := filepath.Join(s.backupDir(), "restored", name)
		os.MkdirAll(keep, 0o755)
		file := filepath.Join(keep, filepath.Base(p))
		out, err := os.Create(file)
		if err != nil {
			continue
		}
		cmd := s.resticCmd(ctx, "dump", id, snapPath(p))
		cmd.Stdout = out
		err = cmd.Run()
		out.Close()
		if err != nil {
			os.Remove(file)
			continue
		}
		note = "Its database, as it was, is in " + file + ": import it when you want it back."
	}
	return dir, note, nil
}
