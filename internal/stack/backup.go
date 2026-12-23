package stack

// Backups: every project, and the kit's databases and settings, kept by
// restic in a folder you pick (another drive, a USB stick, a NAS share),
// on S3-compatible storage or on an SFTP server (backupdest.go).
// Every backup is complete, but a file that didn't change is never stored
// again, so a backup where little changed costs a few kilobytes. With a
// password (the default), all of it is encrypted with one kept in the kit
// (shown in Backups, to write down: without it the backups can't be
// opened); without one, anyone with the drive can open them. Packages a
// project can reinstall (node_modules, vendor, .venv) are left out; Run
// puts them back.

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

// BackupSettings are where backups go, how often and for how long.
type BackupSettings struct {
	// Kind is where they go: "" a folder (Dest), "s3" S3-compatible
	// storage, "sftp" an SFTP server. Keys and secrets for them are kept in
	// data\backup, never here.
	Kind       string     `json:"kind,omitempty"`
	S3         *S3Dest    `json:"s3,omitempty"`
	SFTP       *SFTPDest  `json:"sftp,omitempty"`
	Dest       string     `json:"dest,omitempty"`
	Auto       bool       `json:"auto,omitempty"`  // on a schedule while OWN DevKit is open
	Every      int        `json:"every,omitempty"` // minutes between them; 0 is an hour
	Keep       *Retention `json:"keep,omitempty"`  // nil: DefaultRetention
	NoPassword bool       `json:"noPassword,omitempty"`
	Last       time.Time  `json:"last,omitempty"`
	Error      string     `json:"error,omitempty"`
	Pruned     time.Time  `json:"pruned,omitempty"`
}

// BackupIntervals are the schedules to pick from, in minutes.
var BackupIntervals = []int{15, 30, 60, 120, 180, 360, 720, 1440}

// Interval is the time between scheduled backups.
func (b BackupSettings) Interval() time.Duration {
	if b.Every <= 0 {
		return time.Hour
	}
	return time.Duration(b.Every) * time.Minute
}

// Retention is how long backups are kept: every one of the last hours,
// then one a day, a week, a month and a year for as long as each says.
type Retention struct {
	All    bool `json:"all,omitempty"` // every backup, forever
	Hours  int  `json:"hours"`
	Days   int  `json:"days"`
	Weeks  int  `json:"weeks"`
	Months int  `json:"months"`
	Years  int  `json:"years"`
}

// DefaultRetention is every backup for a day, then one a day for two
// weeks, one a week for two months and one a month for a year.
var DefaultRetention = Retention{Hours: 24, Days: 14, Weeks: 8, Months: 12}

// Retention is the retention in use.
func (b BackupSettings) Retention() Retention {
	if b.Keep == nil {
		return DefaultRetention
	}
	return *b.Keep
}

// Check says what's wrong with a retention, if anything.
func (r Retention) Check() error {
	if r.All {
		return nil
	}
	for _, v := range []struct{ n, max int }{{r.Hours, 24 * 366}, {r.Days, 3660}, {r.Weeks, 520}, {r.Months, 1200}, {r.Years, 100}} {
		if v.n < 0 || v.n > v.max {
			return fmt.Errorf("keep: %d is out of range (0 to %d)", v.n, v.max)
		}
	}
	if r.Hours+r.Days+r.Weeks+r.Months+r.Years == 0 {
		return errors.New("keep at least some backups, or turn on Keep every backup")
	}
	return nil
}

// forgetArgs are restic's keep options for a retention (nil for All).
// The durations count back from each project's newest backup.
func (r Retention) forgetArgs() []string {
	if r.All {
		return nil
	}
	var a []string
	add := func(flag string, n int, unit string) {
		if n > 0 {
			a = append(a, flag, strconv.Itoa(n)+unit)
		}
	}
	add("--keep-within", r.Hours, "h")
	add("--keep-within-daily", r.Days, "d")
	add("--keep-within-weekly", r.Weeks*7, "d")
	add("--keep-within-monthly", r.Months, "m")
	add("--keep-within-yearly", r.Years, "y")
	return a
}

// what a project can get back by itself, so never backed up
var backupExcludes = []string{"node_modules", "vendor", ".venv", "__pycache__", ".next", ".nuxt", ".svelte-kit", ".turbo", ".cache"}

func (s *Stack) backupDir() string { return s.DataDir("backup") }

// BackupRepo is the restic repository: in the destination folder, a
// bucket, or a folder on an SFTP server.
func (s *Stack) BackupRepo() string { return s.Settings().Backup.Repo() }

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
	return s.resticWith(ctx, s.Settings().Backup.NoPassword, args...)
}

// resticWith runs restic with the backups' password, or with none: a
// repository without one wants --insecure-no-password on every command.
func (s *Stack) resticWith(ctx context.Context, noPassword bool, args ...string) *exec.Cmd {
	pw := filepath.Join(s.backupDir(), "password")
	args = append([]string(nil), args...)
	if noPassword {
		args, pw = append(args, "--insecure-no-password"), ""
	}
	set := s.Settings().Backup
	// remote backups: S3 keys in restic's environment, never on its command
	// line; the SFTP command as an option (an error shows when restic runs)
	remoteEnv, opts, _ := s.resticRemote(set)
	cmd := exec.CommandContext(ctx, s.resticExe(), append(args, opts...)...)
	cmd.Env = withEnv(os.Environ(), append([]string{
		"RESTIC_REPOSITORY=" + set.Repo(),
		"RESTIC_PASSWORD_FILE=" + pw,
		"RESTIC_PASSWORD=",
		"RESTIC_PASSWORD_COMMAND=",
		"RESTIC_CACHE_DIR=" + filepath.Join(s.backupDir(), "cache"),
		"AWS_ACCESS_KEY_ID=",
		"AWS_SECRET_ACCESS_KEY=",
	}, remoteEnv...))
	hide(cmd)
	return cmd
}

// SetBackupPassword turns the backups' password on or off. With one, the
// backups can be opened only with it; without, by anyone who has their
// drive. Backups already made stay: restic re-wraps the key that opens
// them, so nothing is copied or re-encrypted.
func (s *Stack) SetBackupPassword(ctx context.Context, on bool) error {
	if on == !s.Settings().Backup.NoPassword {
		return nil
	}
	ctx, done, err := s.whole(ctx) // ended in between, only one of the two opens them, and which?
	if err != nil {
		return err
	}
	defer done()
	pwFile := filepath.Join(s.backupDir(), "password")
	opens := func(noPassword bool) bool {
		return s.resticWith(ctx, noPassword, "cat", "config", "--no-lock").Run() == nil
	}
	// changed: only the new way opens them, also when the change went wrong
	// after that, or was cut short last time
	changed := func() bool { return (!on || fileExists(pwFile)) && !opens(on) && opens(!on) }
	if s.repoReady() && !changed() {
		args := []string{"key", "passwd", "--new-insecure-no-password"}
		stamp := time.Now().Format("20060102-150405")
		if on {
			// a new password, never one shown before it was turned off (that
			// one is set aside, not deleted)
			os.Rename(pwFile, pwFile+".before-"+stamp)
			if _, err := s.BackupPassword(); err != nil {
				return err
			}
			args = []string{"key", "passwd", "--new-password-file", pwFile}
		}
		// the way in that works now: none when turning one on, and the
		// password when taking it off
		s.resticWith(ctx, on, "unlock").Run() // locks left by a restic stopped halfway
		cmd := s.resticWith(ctx, on, append(args, "--retry-lock", "1m")...)
		if out, err := cmd.CombinedOutput(); err != nil && !changed() {
			if on { // set aside too: should it open them after all, nobody could tell it again
				os.Rename(pwFile, pwFile+".new-"+stamp)
				os.Rename(pwFile+".before-"+stamp, pwFile)
			}
			if !changed() { // (the change cut short last time, still under way then, isn't any more)
				return fmt.Errorf("restic key passwd: %s", resticErr(string(out)))
			}
		}
	}
	if err := s.Update(func(st *Settings) { st.Backup.NoPassword = !on }); err != nil {
		return err
	}
	if !on {
		os.Remove(pwFile)
	}
	return nil
}

// restic runs restic and returns what it printed (JSON on stdout). When
// another restic has the backups to itself, it waits for that one. One that
// was stopped halfway (the computer switched off, the drive taken out) keeps
// them locked for good, though: such a lock is taken away first.
func (s *Stack) restic(ctx context.Context, args ...string) ([]byte, error) {
	var errb strings.Builder
	run := func(args ...string) ([]byte, error) {
		cmd := s.resticCmd(ctx, args...)
		errb.Reset()
		cmd.Stderr = &errb
		return cmd.Output()
	}
	out, err := run(args...)
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 11 { // restic's code for "locked"
		s.resticCmd(ctx, "unlock").Run()
		out, err = run(append(args[:len(args):len(args)], "--retry-lock", "1m")...)
	}
	if err != nil {
		printed := errb.String() + string(out)
		if hint := remoteHint(s.Settings().Backup, printed); hint != "" {
			return out, fmt.Errorf("%s (restic %s: %s)", hint, args[0], resticErr(printed))
		}
		return out, fmt.Errorf("restic %s: %s", args[0], resticErr(printed))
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
	if !s.Settings().Backup.Configured() || s.BackupRepo() == "" {
		return errors.New("pick where backups go first: a folder (another drive, a USB stick, a shared folder), S3-compatible storage or an SFTP server")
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
	if !s.Settings().Backup.NoPassword {
		if _, err := s.BackupPassword(); err != nil {
			return err
		}
	}
	if s.Settings().Backup.Remote() {
		return s.readyRemote(ctx)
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
	for _, tool := range []string{"mariadb", "mysql", "postgresql"} {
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
			if tool == "mariadb" || tool == "mysql" {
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
	if tool == "mariadb" || tool == "mysql" {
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
func (s *Stack) backupPaths(ctx context.Context, at time.Time, tags []string, paths ...string) (resticSummary, error) {
	args := []string{"backup", "--json", "--tag", "own-devkit", "--host", "own-devkit", "--exclude-caches",
		"--time", at.Local().Format("2006-01-02 15:04:05")}
	for _, t := range tags {
		args = append(args, "--tag", t)
	}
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
		if err != nil && ctx.Err() != nil {
			err = errors.New("OWN DevKit was quit before it was done")
		}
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
	for _, in := range s.ScanProjects() {
		if in.Kind == "empty" {
			continue
		}
		step("Backing up " + in.Name)
		paths := []string{in.Dir}
		if f, ok := dumps[in.DBTool+"/"+in.Database]; ok && in.Database != "" {
			paths = append(paths, f) // its database goes with it
		}
		sum, err := s.backupPaths(ctx, at, []string{"project:" + in.Name}, paths...)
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
	sum, err := s.backupPaths(ctx, at, []string{"kit"}, kit...)
	if err != nil {
		return res, err
	}
	res.Added += sum.DataAdded
	set := s.Settings().Backup
	if keep := set.Retention(); !keep.All && time.Since(set.Pruned) > 24*time.Hour {
		step("Tidying old backups")
		// tidying needs the backups to itself: clear locks left by a restic
		// stopped halfway (only those), and wait a while for one in use
		s.restic(ctx, "unlock")
		args := append([]string{"forget", "--retry-lock", "1m", "--tag", "own-devkit", "--group-by", "tags"}, keep.forgetArgs()...)
		if _, err := s.restic(ctx, append(args, "--prune")...); err == nil {
			s.Update(func(st *Settings) { st.Backup.Pruned = time.Now().UTC() })
		}
	}
	return res, nil
}

var usage struct {
	sync.Mutex
	repo    string
	at      time.Time
	n       int64
	running bool
}

// BackupUsage is the room all the backups take on their drive, or, for
// remote backups, what restic stores there (asked in the background: 0
// until it has answered).
func (s *Stack) BackupUsage() int64 {
	repo := s.BackupRepo()
	if !s.repoReady() {
		return 0
	}
	usage.Lock()
	defer usage.Unlock()
	if usage.repo == repo && usage.at.After(s.Settings().Backup.Last) && (time.Since(usage.at) < 10*time.Minute || s.Settings().Backup.Remote()) {
		return usage.n
	}
	if s.Settings().Backup.Remote() {
		if !usage.running {
			usage.running = true
			go s.remoteUsage(repo)
		}
		if usage.repo == repo {
			return usage.n
		}
		return 0
	}
	var n int64
	filepath.WalkDir(repo, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if i, err := d.Info(); err == nil {
				n += i.Size()
			}
		}
		return nil
	})
	usage.repo, usage.at, usage.n = repo, time.Now(), n
	return n
}

// remoteUsage asks restic what remote backups store, without locking them.
func (s *Stack) remoteUsage(repo string) {
	at := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out, err := s.restic(ctx, "stats", "--mode", "raw-data", "--json", "--no-lock")
	var st struct {
		Size int64 `json:"total_size"`
	}
	usage.Lock()
	defer usage.Unlock()
	usage.running = false
	if s.BackupRepo() != repo {
		return
	}
	if err != nil || json.Unmarshal(out, &st) != nil {
		// not asked again until the next backup
		if usage.repo != repo {
			usage.n = 0
		}
		usage.repo, usage.at = repo, at
		return
	}
	usage.repo, usage.at, usage.n = repo, at, st.Size
}

// Snapshot is one backup of a project, or of the kit.
type Snapshot struct {
	ID      string    `json:"id"`
	Time    time.Time `json:"time"`
	Project string    `json:"project,omitempty"` // "" for the kit
	Paths   []string  `json:"paths"`
	Added   int64     `json:"added"` // what it stored: only what changed, compressed
	Bytes   int64     `json:"bytes"` // the size of everything in it
	Files   int       `json:"files"`
	Changed int       `json:"changed"`          // files new or changed since the backup before
	Before  bool      `json:"before,omitempty"` // made just before files were put back
}

// Snapshots lists the backups, newest first.
func (s *Stack) Snapshots(ctx context.Context) ([]Snapshot, error) {
	if !s.repoReady() {
		return []Snapshot{}, nil
	}
	out, err := s.restic(ctx, "snapshots", "--json", "--tag", "own-devkit", "--no-lock") // (there while old ones are tidied, too)
	if err != nil {
		return nil, err
	}
	var raw []struct {
		ShortID string    `json:"short_id"`
		Time    time.Time `json:"time"`
		Tags    []string  `json:"tags"`
		Paths   []string  `json:"paths"`
		Summary struct {
			DataAdded       int64 `json:"data_added"`
			DataAddedPacked int64 `json:"data_added_packed"`
			Bytes           int64 `json:"total_bytes_processed"`
			Files           int   `json:"total_files_processed"`
			FilesNew        int   `json:"files_new"`
			FilesChanged    int   `json:"files_changed"`
		} `json:"summary"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, err
	}
	snaps := []Snapshot{}
	for _, r := range raw {
		sn := Snapshot{ID: r.ShortID, Time: r.Time, Paths: r.Paths, Added: r.Summary.DataAddedPacked, Bytes: r.Summary.Bytes,
			Files: r.Summary.Files, Changed: r.Summary.FilesNew + r.Summary.FilesChanged}
		if sn.Added == 0 {
			sn.Added = r.Summary.DataAdded
		}
		for _, t := range r.Tags {
			if p, ok := strings.CutPrefix(t, "project:"); ok {
				sn.Project = p
			}
			if t == "before-restore" {
				sn.Before = true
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

func isSQL(p string) bool { return strings.HasSuffix(strings.ToLower(p), ".sql") }

// projectSnap finds a project's backup, and the project's folder in it as
// the backup has it (/C/kit/www/shop); all is every backup, newest first.
func (s *Stack) projectSnap(ctx context.Context, id string) (sn Snapshot, root string, all []Snapshot, err error) {
	if !snapIDRe(id) {
		return sn, "", nil, errors.New("that's not a backup")
	}
	if all, err = s.Snapshots(ctx); err != nil {
		return sn, "", nil, err
	}
	for _, x := range all {
		if x.ID != id || x.Project == "" {
			continue
		}
		for _, p := range x.Paths {
			if !isSQL(p) {
				return x, snapPath(p), all, nil
			}
		}
		return sn, "", nil, errors.New("the backup doesn't have the project's folder")
	}
	return sn, "", nil, errors.New("there's no project backup " + id)
}

// SnapFile is a file or folder in a backup.
type SnapFile struct {
	Name   string    `json:"name"` // in a list of changes, its path in the project
	Path   string    `json:"path"` // as the backup has it: /C/kit/www/shop/public
	Dir    bool      `json:"dir,omitempty"`
	DB     bool      `json:"db,omitempty"` // the project's database, as a .sql file
	Size   int64     `json:"size"`
	MTime  time.Time `json:"mtime"`
	Change string    `json:"change,omitempty"` // + new, M changed, - gone (in a list of changes)
}

const maxListed = 5000

// SnapshotFiles lists one folder of a project's backup: sub is a path in
// the project ("" for its top, "public/css"). The top also lists the
// project's database, when the backup has it.
func (s *Stack) SnapshotFiles(ctx context.Context, id, sub string) ([]SnapFile, error) {
	sn, root, _, err := s.projectSnap(ctx, id)
	if err != nil {
		return nil, err
	}
	dir := root
	if sub = strings.Trim(path.Clean("/"+filepath.ToSlash(sub)), "/"); sub != "" {
		dir += "/" + sub
	}
	filters := []string{dir}
	if sub == "" {
		for _, p := range sn.Paths {
			if isSQL(p) {
				filters = append(filters, snapPath(p))
			}
		}
	}
	out, err := s.restic(ctx, append([]string{"ls", "--json", sn.ID}, filters...)...)
	if err != nil {
		return nil, err
	}
	return lsFiles(out, dir, sub == "", isSQL), nil
}

// lsFiles reads restic ls --json of one folder: its entries, and at the
// top, the database files the listing also asked for (isDB).
func lsFiles(out []byte, dir string, top bool, isDB func(string) bool) []SnapFile {
	files := []SnapFile{}
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() && len(files) < maxListed {
		var n struct {
			Name, Type, Path string
			Size             int64
			Mtime            time.Time `json:"mtime"`
		}
		if json.Unmarshal(sc.Bytes(), &n) != nil || n.Type == "" || n.Path == dir {
			continue
		}
		f := SnapFile{Name: n.Name, Path: n.Path, Dir: n.Type == "dir", Size: n.Size, MTime: n.Mtime}
		if !strings.HasPrefix(n.Path, dir+"/") {
			if !top || !isDB(n.Path) || n.Type != "file" {
				continue // a folder above the database's file, not in the project
			}
			f.DB = true
		}
		files = append(files, f)
	}
	sort.SliceStable(files, func(i, j int) bool {
		a, b := files[i], files[j]
		if a.DB != b.DB {
			return b.DB
		}
		if a.Dir != b.Dir {
			return a.Dir
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return files
}

// SnapshotChanges are the files a project's backup found new, changed or
// gone since the project's backup before it; first is true when there was
// none before (everything in it was new).
func (s *Stack) SnapshotChanges(ctx context.Context, id string) (changes []SnapFile, first bool, err error) {
	sn, root, all, err := s.projectSnap(ctx, id)
	if err != nil {
		return nil, false, err
	}
	prev := ""
	for _, x := range all { // newest first: the first older one of this project
		if x.Project == sn.Project && x.Time.Before(sn.Time) {
			prev = x.ID
			break
		}
	}
	if prev == "" {
		return []SnapFile{}, true, nil
	}
	out, err := s.restic(ctx, "diff", "--json", prev, sn.ID)
	if err != nil {
		return nil, false, err
	}
	changes = []SnapFile{}
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() && len(changes) < maxListed {
		var c struct {
			Type     string `json:"message_type"`
			Path     string `json:"path"`
			Modifier string `json:"modifier"`
		}
		if json.Unmarshal(sc.Bytes(), &c) != nil || c.Type != "change" {
			continue
		}
		if c.Modifier != "+" && c.Modifier != "-" && c.Modifier != "M" && c.Modifier != "T" {
			continue // metadata only
		}
		p := strings.TrimSuffix(c.Path, "/")
		f := SnapFile{Path: p, Dir: strings.HasSuffix(c.Path, "/"), Change: c.Modifier}
		if f.Change == "T" {
			f.Change = "M"
		}
		switch {
		case strings.HasPrefix(p, root+"/"):
			f.Name = strings.TrimPrefix(p, root+"/")
		case isSQL(p):
			f.Name, f.DB = path.Base(p), true
		default:
			continue
		}
		changes = append(changes, f)
	}
	return changes, false, nil
}

// globSafe makes a path a restic pattern for only that path: restic reads
// * ? [ ] as wildcards and $NAME as a variable in a pattern file, so those
// match "any one character" instead.
func globSafe(rel string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '*', '[', ']', '$', '\\':
			return '?'
		}
		return r
	}, rel)
}

// freeDir is dir, or dir-2, dir-3... when that's taken.
func freeDir(dir string) string {
	for i, d := 2, dir; ; i++ {
		if _, err := os.Stat(d); errors.Is(err, fs.ErrNotExist) {
			return d
		}
		d = fmt.Sprintf("%s-%d", dir, i)
	}
}

// RestoreResult is what a restore brought back, and where.
type RestoreResult struct {
	Dir   string `json:"dir"`
	Name  string `json:"name"`
	Count int    `json:"count"`
	Note  string `json:"note,omitempty"`
}

// Restore brings files and folders of a project's backup back (paths as
// the backup has them), or all of it when paths is empty. Into a new
// folder beside the project (www\shop-restored-2026-12-01-0900), or put
// back into the project itself: then the project is backed up as it is
// first, so what's replaced stays in History too, and files made since
// stay. A database comes back as a .sql file in the kit, to import.
func (s *Stack) Restore(ctx context.Context, id string, paths []string, inPlace bool, step func(string)) (res RestoreResult, err error) {
	sn, root, _, err := s.projectSnap(ctx, id)
	if err != nil {
		return res, err
	}
	sqls := map[string]bool{}
	for _, p := range sn.Paths {
		if isSQL(p) {
			sqls[snapPath(p)] = true
		}
	}
	whole := len(paths) == 0
	if whole && inPlace {
		return res, errors.New("pick what to put back")
	}
	var patterns, dbs []string
	for _, p := range paths {
		if !strings.HasPrefix(p, "/") || strings.Contains(p, "\x00") || strings.Contains(p, "\n") || strings.Contains(p, "\r") {
			return res, errors.New("that isn't in this backup")
		}
		p = path.Clean(p)
		switch {
		case sqls[p]:
			dbs = append(dbs, p)
		case p == root:
			whole = true
		case strings.HasPrefix(p, root+"/"):
			patterns = append(patterns, globSafe(strings.TrimPrefix(p, root)))
		default:
			return res, fmt.Errorf("%s isn't in this backup", p)
		}
	}
	if len(paths) == 0 {
		for p := range sqls {
			dbs = append(dbs, p)
		}
	}
	files := whole || len(patterns) > 0
	stamp := sn.Time.Local().Format("2006-01-02-1504")
	res.Count = len(paths)
	if inPlace {
		res.Dir = filepath.Join(s.Settings().Projects, sn.Project)
		if st, err := os.Stat(res.Dir); err != nil || !st.IsDir() {
			return res, fmt.Errorf("%s isn't in the projects folder any more: restore to a new folder instead", sn.Project)
		}
		if files {
			step("Backing up " + sn.Project + " as it is now, first")
			if _, err := s.backupPaths(ctx, time.Now(), []string{"project:" + sn.Project, "before-restore"}, res.Dir); err != nil {
				return res, err
			}
		}
		var done func()
		if ctx, done, err = s.whole(ctx); err != nil { // a project that's half of then and half of now runs like neither
			return res, err
		}
		defer done()
	} else {
		res.Dir = freeDir(filepath.Join(s.Settings().Projects, fmt.Sprintf("%s-restored-%s", sn.Project, stamp)))
	}
	res.Name = filepath.Base(res.Dir)
	if files {
		step("Restoring from the backup of " + sn.Time.Local().Format("2 Jan 2006, 15:04"))
		// Only the project folder's contents, straight into the target:
		// restoring whole paths would also set C:\Users and the like, which
		// Windows refuses.
		args := []string{"restore", sn.ID + ":" + root, "--target", res.Dir}
		if !whole {
			list := filepath.Join(s.backupDir(), "restore-paths.txt")
			if err := os.WriteFile(list, []byte(strings.Join(patterns, "\n")+"\n"), 0o600); err != nil {
				return res, err
			}
			defer os.Remove(list)
			args = append(args, "--include-file", list)
		}
		if _, err := s.restic(ctx, args...); err != nil {
			if !inPlace {
				os.RemoveAll(res.Dir)
			}
			return res, err
		}
	}
	sort.Strings(dbs)
	var saved []string
	for _, p := range dbs {
		step("Getting the database back")
		keep := filepath.Join(s.backupDir(), "restored", fmt.Sprintf("%s-%s", sn.Project, stamp))
		os.MkdirAll(keep, 0o755)
		file := filepath.Join(keep, path.Base(p))
		out, err := os.Create(file)
		if err != nil {
			return res, err
		}
		cmd := s.resticCmd(ctx, "dump", "--retry-lock", "1m", sn.ID, p)
		cmd.Stdout = out
		err = cmd.Run()
		out.Close()
		if err != nil {
			os.Remove(file)
			return res, fmt.Errorf("its database couldn't be read from the backup: %w", err)
		}
		saved = append(saved, file)
	}
	if len(saved) > 0 {
		res.Note = "Its database, as it was, is in " + strings.Join(saved, ", ") + ": import it when you want it back."
		if !files {
			res.Dir = filepath.Dir(saved[0])
			res.Name = filepath.Base(res.Dir)
		}
	}
	return res, nil
}
