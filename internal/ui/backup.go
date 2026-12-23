package ui

// Backups and Publish in the window.

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/stack"
)

func (s *Server) backupRoutes(api func(string, func(*http.Request) (any, error))) {
	api("GET /api/backup", s.backupState)
	api("POST /api/backup/settings", s.backupSettings)
	api("POST /api/backup/test", s.backupTest)
	api("POST /api/backup/forget-host", s.backupForgetHost)
	api("POST /api/backup/run", s.backupRun)
	api("POST /api/backup/restore", s.backupRestore)
	api("GET /api/backup/files", s.backupFiles)
	api("GET /api/backup/changes", s.backupChanges)
	api("GET /api/backup/password", s.backupPassword)
	api("POST /api/backup/password", s.backupSetPassword)
	api("GET /api/servercopies", s.serverCopies)
	api("POST /api/servercopies", s.serverCopyAdd)
	api("POST /api/servercopies/remove", s.serverCopyRemove)
	api("POST /api/servercopies/run", s.serverCopyRun)
	api("GET /api/servercopies/open", s.serverCopyOpen)
	api("POST /api/servercopies/kit", s.serverCopyKit)
	api("POST /api/servercopies/forget-kit", s.serverCopyForgetKit)
	api("GET /api/servercopies/snapshots", s.serverCopySnapshots)
	api("GET /api/servercopies/files", s.serverCopyFiles)
	api("POST /api/servercopies/restore", s.serverCopyRestore)
	api("GET /api/publish/servers", s.publishServers)
	api("POST /api/publish/servers", s.publishConnect)
	api("POST /api/publish/servers/remove", s.publishRemove)
	api("POST /api/publish/link", s.publishLink)
	api("GET /api/publish/{name}", s.publishState)
	api("POST /api/publish/run", s.publishRun)
}

func (s *Server) backupState(r *http.Request) (any, error) {
	s.mu.Lock()
	busy := s.busy["backup"] // first, and the settings last: a backup may end while the list is read
	s.mu.Unlock()
	snaps, err := s.stack.Snapshots(r.Context())
	set := s.stack.Settings().Backup
	out := map[string]any{"dest": set.Dest, "auto": set.Auto, "repo": s.stack.BackupRepo(), "error": explained(set.Error), "snapshots": snaps,
		"ready": s.stack.Active("restic") != "", "every": int(set.Interval() / time.Minute), "intervals": stack.BackupIntervals,
		"keep": set.Retention(), "defaultKeep": stack.DefaultRetention, "noPassword": set.NoPassword, "usage": s.stack.BackupUsage(),
		"kind": set.Kind, "configured": set.Configured(), "where": set.Where(), "busy": busy}
	// where they go, but never a secret: S3's secret key stays in the kit
	if set.S3 != nil {
		out["s3"] = set.S3
	}
	if ok, id := s.stack.S3KeysSet(); ok {
		out["s3KeyId"] = id
	}
	if set.SFTP != nil {
		out["sftp"] = set.SFTP
		out["sftpHostKey"] = s.stack.SFTPHostKey(*set.SFTP)
	}
	out["sftpPublicKey"] = s.stack.SFTPPublicKeyMade()
	if !set.Last.IsZero() {
		out["last"] = set.Last.Format(time.RFC3339)
	}
	if err != nil {
		out["listError"] = err.Error()
	}
	return out, nil
}

func (s *Server) backupSettings(r *http.Request) (any, error) {
	var a struct {
		Kind  *string          `json:"kind"` // "folder", "s3" or "sftp"
		Dest  *string          `json:"dest"`
		S3    *s3Args          `json:"s3"`
		SFTP  *stack.SFTPDest  `json:"sftp"`
		Auto  *bool            `json:"auto"`
		Every *int             `json:"every"`
		Keep  *stack.Retention `json:"keep"`
	}
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	if a.Every != nil && !slices.Contains(stack.BackupIntervals, *a.Every) {
		return nil, errors.New("pick one of the listed schedules")
	}
	if a.Keep != nil {
		if err := a.Keep.Check(); err != nil {
			return nil, err
		}
	}
	if a.Dest != nil {
		d := strings.TrimSpace(*a.Dest)
		if d != "" {
			if !filepath.IsAbs(d) {
				return nil, errors.New("give a full path, such as " + stack.ExamplePath("Backups"))
			}
			// not inside the kit itself: a backup there is lost with the kit
			if rel, err := filepath.Rel(s.stack.Root, d); err == nil && !strings.HasPrefix(rel, "..") {
				return nil, errors.New("pick a folder outside OWN DevKit's own folder, ideally on another drive")
			}
			if err := os.MkdirAll(d, 0o755); err != nil {
				return nil, err
			}
		}
		*a.Dest = d
	}
	kind := s.stack.Settings().Backup.Kind
	if a.Kind != nil {
		switch *a.Kind {
		case "folder", "":
			kind = ""
		case "s3", "sftp":
			kind = *a.Kind
		default:
			return nil, errors.New("backups go to a folder, S3-compatible storage or an SFTP server")
		}
	}
	var s3 *stack.S3Dest
	if a.S3 != nil {
		d := stack.S3Dest{Endpoint: strings.TrimRight(strings.TrimSpace(a.S3.Endpoint), "/"), Bucket: strings.TrimSpace(a.S3.Bucket),
			Path: strings.Trim(strings.TrimSpace(a.S3.Path), "/"), Region: strings.TrimSpace(a.S3.Region)}
		if d.Endpoint != "" && !strings.Contains(d.Endpoint, "://") {
			d.Endpoint = "https://" + d.Endpoint
		}
		if err := d.Check(); err != nil {
			return nil, err
		}
		// the secret is kept in the kit (dataackup), never in settings;
		// left empty, the one kept stays
		if strings.TrimSpace(a.S3.Secret) != "" {
			if err := s.stack.SetS3Keys(stack.S3Keys{KeyID: a.S3.KeyID, Secret: a.S3.Secret}); err != nil {
				return nil, err
			}
		} else if ok, id := s.stack.S3KeysSet(); !ok {
			return nil, errors.New("give the storage's access key: its ID and its secret")
		} else if k := strings.TrimSpace(a.S3.KeyID); k != "" && k != id {
			return nil, errors.New("give the secret for that access key ID too")
		}
		s3 = &d
	}
	var sftp *stack.SFTPDest
	if a.SFTP != nil {
		d := stack.SFTPDest{User: strings.TrimSpace(a.SFTP.User), Host: strings.TrimSpace(a.SFTP.Host), Port: a.SFTP.Port, Path: strings.TrimSpace(a.SFTP.Path)}
		if d.Port == 22 {
			d.Port = 0
		}
		if err := d.Check(); err != nil {
			return nil, err
		}
		sftp = &d
	}
	if kind == "s3" && s3 == nil && s.stack.Settings().Backup.S3 == nil {
		return nil, errors.New("give the bucket's details")
	}
	if kind == "sftp" {
		if sftp == nil && s.stack.Settings().Backup.SFTP == nil {
			return nil, errors.New("give the SFTP server's details")
		}
		// the kit's own key, whose public half goes on the server
		if _, err := s.stack.SFTPPublicKey(r.Context()); err != nil {
			return nil, err
		}
	}
	return nil, s.stack.Update(func(st *stack.Settings) {
		if a.Kind != nil && st.Backup.Kind != kind {
			st.Backup.Kind, st.Backup.Error = kind, ""
		}
		if a.Dest != nil {
			st.Backup.Dest = *a.Dest
		}
		if s3 != nil {
			st.Backup.S3 = s3
		}
		if sftp != nil {
			st.Backup.SFTP = sftp
		}
		if a.Auto != nil {
			st.Backup.Auto = *a.Auto
		}
		if a.Every != nil {
			st.Backup.Every = *a.Every
		}
		if a.Keep != nil {
			k := *a.Keep
			st.Backup.Keep = &k
			st.Backup.Pruned = time.Time{} // the next backup tidies by the new rule
		}
	})
}

// s3Args are a bucket's details, with its access key (kept apart).
type s3Args struct {
	stack.S3Dest
	KeyID  string `json:"keyId"`
	Secret string `json:"secret"`
}

// backupTest reaches where backups go, making the backups' repository
// there the first time (restic cat config, else restic init).
func (s *Server) backupTest(r *http.Request) (any, error) {
	return s.startJob("backup", "Testing where backups go", func(j *job, progress stack.Progress) error {
		s.mu.Lock()
		j.Step = "Reaching " + s.stack.Settings().Backup.Where()
		s.mu.Unlock()
		msg, err := s.stack.TestBackups(s.work, progress)
		s.mu.Lock()
		j.Result = map[string]string{"message": msg}
		s.mu.Unlock()
		return err
	})
}

// backupForgetHost forgets the SFTP server's pinned host key, for when the
// server was set up again: the next connection pins the one it has now.
func (s *Server) backupForgetHost(r *http.Request) (any, error) {
	set := s.stack.Settings().Backup
	if set.SFTP == nil {
		return nil, errors.New("there's no SFTP server")
	}
	return nil, s.stack.ForgetSFTPHostKey(*set.SFTP)
}

func (s *Server) startBackup() (any, error) {
	return s.startJob("backup", "Backing up", func(j *job, progress stack.Progress) error {
		res, err := s.stack.BackupNow(s.work, func(t string) {
			s.mu.Lock()
			j.Step, j.Done, j.Total = t, 0, 0
			s.mu.Unlock()
		}, progress)
		s.mu.Lock()
		j.Result = res
		s.mu.Unlock()
		return err
	})
}

func (s *Server) backupRun(r *http.Request) (any, error) { return s.startBackup() }

// backupRestore brings back a project's backup, or the files and folders
// picked in it: into a new folder, or put back where they were.
func (s *Server) backupRestore(r *http.Request) (any, error) {
	var a struct {
		ID      string   `json:"id"`
		Paths   []string `json:"paths"`
		InPlace bool     `json:"inPlace"`
	}
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	if len(a.Paths) > 10000 {
		return nil, errors.New("too many picked: pick their folder instead")
	}
	return s.startJob("backup", "Restoring", func(j *job, _ stack.Progress) error {
		res, err := s.stack.Restore(s.work, a.ID, a.Paths, a.InPlace, func(t string) {
			s.mu.Lock()
			j.Step = t
			s.mu.Unlock()
		})
		s.mu.Lock()
		j.Result = res
		s.mu.Unlock()
		return err
	})
}

func (s *Server) backupFiles(r *http.Request) (any, error) {
	q := r.URL.Query()
	files, err := s.stack.SnapshotFiles(r.Context(), q.Get("id"), q.Get("path"))
	return map[string]any{"files": files}, err
}

func (s *Server) backupChanges(r *http.Request) (any, error) {
	changes, first, err := s.stack.SnapshotChanges(r.Context(), r.URL.Query().Get("id"))
	return map[string]any{"changes": changes, "first": first}, err
}

func (s *Server) backupPassword(r *http.Request) (any, error) {
	if s.stack.Settings().Backup.NoPassword {
		return nil, errors.New("the backups have no password")
	}
	pw, err := s.stack.BackupPassword()
	return map[string]string{"password": pw}, err
}

// backupSetPassword turns the backups' password on or off; with backups
// already made, restic changes the key that opens them.
func (s *Server) backupSetPassword(r *http.Request) (any, error) {
	var a struct {
		On bool `json:"on"`
	}
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	return s.startJob("backup", "Changing the password", func(j *job, _ stack.Progress) error {
		s.mu.Lock()
		j.Step = map[bool]string{true: "Giving the backups a password", false: "Taking the backups' password off"}[a.On]
		s.mu.Unlock()
		return s.stack.SetBackupPassword(s.work, a.On)
	})
}

// ---- copies of servers' backups

func (s *Server) serverCopies(r *http.Request) (any, error) {
	set := s.stack.Settings()
	servers := []string{}
	for _, x := range set.Servers {
		servers = append(servers, x.URL)
	}
	copies := set.ServerCopies
	if copies == nil {
		copies = []stack.ServerCopy{}
	}
	s.mu.Lock()
	busy := s.busy["servercopy"]
	s.mu.Unlock()
	return map[string]any{"copies": copies, "servers": servers, "busy": busy}, nil
}

func (s *Server) serverCopyAdd(r *http.Request) (any, error) {
	var a struct {
		Server   string `json:"server"`
		Dest     string `json:"dest"`
		KeepDays int    `json:"keepDays"`
		Every    int    `json:"every"`
	}
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	if err := s.stack.AddServerCopy(a.Server, a.Dest, a.KeepDays, a.Every); err != nil {
		return nil, err
	}
	return s.startServerCopy(a.Server)
}

func (s *Server) serverCopyRemove(r *http.Request) (any, error) {
	var a struct {
		Server string `json:"server"`
	}
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	return nil, s.stack.RemoveServerCopy(a.Server)
}

func (s *Server) serverCopyRun(r *http.Request) (any, error) {
	var a struct {
		Server string `json:"server"`
	}
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	return s.startServerCopy(a.Server)
}

// ---- opening a server's backup here (with its recovery kit, held in
// memory while OWN DevKit runs)

func (s *Server) serverCopyOpen(r *http.Request) (any, error) {
	stores, kit, err := s.stack.CopyStores(r.URL.Query().Get("server"))
	return map[string]any{"stores": stores, "kit": kit}, err
}

func (s *Server) serverCopyKit(r *http.Request) (any, error) {
	var a struct {
		Server string `json:"server"`
		Kit    string `json:"kit"` // the recovery kit file's contents
	}
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	if len(a.Kit) > 4<<20 {
		return nil, errors.New("that file is too big to be a recovery kit")
	}
	if _, err := s.stack.SetCopyKit(a.Server, []byte(a.Kit)); err != nil {
		return nil, err
	}
	stores, kit, err := s.stack.CopyStores(a.Server)
	return map[string]any{"stores": stores, "kit": kit}, err
}

func (s *Server) serverCopyForgetKit(r *http.Request) (any, error) {
	var a struct {
		Server string `json:"server"`
	}
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	s.stack.ForgetCopyKit(a.Server)
	return nil, nil
}

func (s *Server) serverCopySnapshots(r *http.Request) (any, error) {
	q := r.URL.Query()
	snaps, err := s.stack.CopySnapshots(r.Context(), q.Get("server"), q.Get("store"))
	return map[string]any{"snapshots": snaps}, err
}

func (s *Server) serverCopyFiles(r *http.Request) (any, error) {
	q := r.URL.Query()
	files, err := s.stack.CopyFiles(r.Context(), q.Get("server"), q.Get("store"), q.Get("id"), q.Get("path"))
	return map[string]any{"files": files}, err
}

func (s *Server) serverCopyRestore(r *http.Request) (any, error) {
	var a struct {
		Server string   `json:"server"`
		Store  string   `json:"store"`
		ID     string   `json:"id"`
		Paths  []string `json:"paths"`
		Load   bool     `json:"load"` // load its databases into the database servers here
	}
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	if len(a.Paths) > 10000 {
		return nil, errors.New("too many picked: pick their folder instead")
	}
	return s.startJob("Restoring from the copy", "Bringing it back", func(j *job, _ stack.Progress) error {
		res, err := s.stack.CopyRestore(s.work, a.Server, a.Store, a.ID, a.Paths, a.Load, func(t string) {
			s.mu.Lock()
			j.Step = t
			s.mu.Unlock()
		})
		s.mu.Lock()
		j.Result = res
		s.mu.Unlock()
		return err
	})
}

func (s *Server) startServerCopy(server string) (any, error) {
	return s.startJob("servercopy", "Copying the server's backups", func(j *job, progress stack.Progress) error {
		res, err := s.stack.CopyServerBackups(s.work, server, func(t string) {
			s.mu.Lock()
			j.Step, j.Done, j.Total = t, 0, 0
			s.mu.Unlock()
		}, progress)
		s.mu.Lock()
		j.Result = res
		s.mu.Unlock()
		return err
	})
}

// backupTrouble says so while backups, or copies of servers' backups, don't
// work: the window's menu and the tray show it, not only the Backups page.
func backupTrouble(set stack.Settings) string {
	if set.Backup.Error != "" {
		return "The last backup failed"
	}
	for _, c := range set.ServerCopies {
		if c.Error != "" {
			return "Copying a server's backups failed"
		}
	}
	return ""
}

// backupLoop backs up on its schedule while the window is open, when
// that's on.
func (s *Server) backupLoop(ctx context.Context) {
	var tried time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
		set := s.stack.Settings().Backup
		s.mu.Lock()
		busy := s.busy["backup"]
		s.mu.Unlock()
		// one that failed (a server out of reach) is tried again after a
		// while, not every minute
		if set.Auto && set.Configured() && !busy && time.Since(set.Last) >= set.Interval()-30*time.Second &&
			time.Since(tried) >= min(set.Interval(), 15*time.Minute) {
			if set.Remote() {
				tried = time.Now()
				s.startBackup()
			} else if _, err := os.Stat(set.Dest); err == nil { // the drive is here
				tried = time.Now()
				s.startBackup()
			}
		}
		// copies of servers' backups, each on its own schedule, when its
		// drive is here (one that failed is tried again after an hour)
		for _, c := range s.stack.Settings().ServerCopies {
			due := time.Since(c.Last) >= c.Interval()
			if c.Error != "" {
				due = time.Since(c.Last) >= min(c.Interval(), time.Hour)
			}
			if _, err := os.Stat(c.Dest); err != nil || !due {
				continue
			}
			s.startServerCopy(c.Server) // busy: next minute
			break
		}
	}
}

// ---- Publish

var (
	sitesMu    sync.Mutex
	sitesCache = map[string]struct {
		sites []stack.PanelSite
		err   string
		at    time.Time
	}{}
)

func (s *Server) publishServers(r *http.Request) (any, error) {
	type view struct {
		URL   string            `json:"url"`
		Sites []stack.PanelSite `json:"sites"`
		Error string            `json:"error,omitempty"`
	}
	out := []view{}
	for _, srv := range s.stack.Settings().Servers {
		sitesMu.Lock()
		c, ok := sitesCache[srv.URL]
		sitesMu.Unlock()
		if !ok || time.Since(c.at) > time.Minute {
			ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
			sites, err := stack.PanelSites(ctx, srv)
			cancel()
			c.sites, c.err, c.at = sites, "", time.Now()
			if err != nil {
				c.err = err.Error()
			}
			sitesMu.Lock()
			sitesCache[srv.URL] = c
			sitesMu.Unlock()
		}
		out = append(out, view{URL: srv.URL, Sites: c.sites, Error: c.err})
	}
	return out, nil
}

func (s *Server) publishConnect(r *http.Request) (any, error) {
	var a struct{ URL, Token, Pin string }
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	sites, err := s.stack.ConnectServer(r.Context(), a.URL, a.Token, a.Pin)
	var u *stack.UntrustedError
	if errors.As(err, &u) {
		return map[string]any{"untrusted": true, "fingerprint": stack.PrettyFingerprint(u.Fingerprint)}, nil
	}
	if err != nil {
		return nil, err
	}
	sitesMu.Lock()
	sitesCache = map[string]struct {
		sites []stack.PanelSite
		err   string
		at    time.Time
	}{}
	sitesMu.Unlock()
	return map[string]any{"sites": sites}, nil
}

func (s *Server) publishRemove(r *http.Request) (any, error) {
	var a struct{ URL string }
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	return nil, s.stack.Update(func(st *stack.Settings) {
		var keep []stack.PublishServer
		for _, x := range st.Servers {
			if x.URL != a.URL {
				keep = append(keep, x)
			}
		}
		st.Servers = keep
		for p, l := range st.Publish {
			if l.Server == a.URL {
				delete(st.Publish, p)
			}
		}
	})
}

func (s *Server) publishLink(r *http.Request) (any, error) {
	var a struct{ Project, Server, Site string }
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	in, err := s.info(a.Project)
	if err != nil {
		return nil, err
	}
	if a.Site == "" { // unlink
		return nil, s.stack.Update(func(st *stack.Settings) { delete(st.Publish, in.Name) })
	}
	srv, ok := s.stack.ServerFor(a.Server)
	if !ok {
		return nil, errors.New("connect that server first")
	}
	sites, err := stack.PanelSites(r.Context(), srv)
	if err != nil {
		return nil, err
	}
	for _, x := range sites {
		if x.ID == a.Site {
			return nil, s.stack.Update(func(st *stack.Settings) {
				if st.Publish == nil {
					st.Publish = map[string]stack.PublishLink{}
				}
				st.Publish[in.Name] = stack.PublishLink{Server: srv.URL, Site: x.ID, Domain: x.Domain}
			})
		}
	}
	return nil, errors.New("the server has no such site for this token")
}

func (s *Server) publishState(r *http.Request) (any, error) {
	in, err := s.info(r.PathValue("name"))
	if err != nil {
		return nil, err
	}
	out := map[string]any{"git": s.stack.Git(in.Dir)}
	link, ok := s.stack.Settings().Publish[in.Name]
	if !ok {
		return out, nil
	}
	out["link"] = link
	if srv, ok := s.stack.ServerFor(link.Server); ok {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		d, err := stack.Deploy(ctx, srv, link.Site)
		if err != nil {
			out["error"] = explained(err.Error())
		} else {
			if len(d.History) > 6 {
				d.History = d.History[:6]
			}
			out["deploy"] = d
		}
	}
	return out, nil
}

func (s *Server) publishRun(r *http.Request) (any, error) {
	var a struct{ Name string }
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	in, err := s.info(a.Name)
	if err != nil {
		return nil, err
	}
	return s.startJob("publish:"+in.Name, "Publishing "+in.Name, func(j *job, _ stack.Progress) error {
		u, err := s.stack.Publish(s.work, in.Name, func(t string) {
			s.mu.Lock()
			j.Step = t
			s.mu.Unlock()
		})
		s.mu.Lock()
		j.Result = map[string]string{"url": u}
		s.mu.Unlock()
		return err
	})
}
