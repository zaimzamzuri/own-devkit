package stack

// Where backups go besides a folder: S3-compatible storage (AWS S3,
// Backblaze B2, Cloudflare R2, Wasabi, MinIO...) and an SFTP server
// (any OpenSSH server, a Project OWN site's SFTP included), through
// restic's own s3: and sftp: backends.
//
// Their secrets stay in the kit, beside the backups' password, never in
// settings.json and never on a command line: S3 keys go to restic in its
// environment (AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY); for SFTP, OWN
// DevKit makes an SSH key of its own, whose public half you add to the
// server, and pins the server's host key the first time it connects.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// S3Dest is a bucket on S3-compatible storage.
type S3Dest struct {
	Endpoint string `json:"endpoint"`         // https://s3.eu-central-1.amazonaws.com, https://ACCOUNT.r2.cloudflarestorage.com
	Bucket   string `json:"bucket"`           // made by the first backup if it's not there
	Path     string `json:"path,omitempty"`   // a folder in it; "own-devkit-backups" when empty
	Region   string `json:"region,omitempty"` // when the storage needs one (R2: auto)
}

// SFTPDest is a folder on an SFTP server.
type SFTPDest struct {
	User string `json:"user"`
	Host string `json:"host"`
	Port int    `json:"port,omitempty"` // 22 when 0
	Path string `json:"path"`           // relative to the user's home, or absolute
}

// S3Keys are the access keys for S3-compatible storage.
type S3Keys struct {
	KeyID  string `json:"keyId"`
	Secret string `json:"secret"`
}

const defaultS3Path = "own-devkit-backups"

var (
	bucketRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	s3PathRe   = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*$`)
	regionRe   = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
	sshUserRe  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9._-]{0,63}$`)
	sshHostRe  = regexp.MustCompile(`^[A-Za-z0-9.-]{1,253}$`)
	sftpPathRe = regexp.MustCompile(`^/?[A-Za-z0-9._~-]+(/[A-Za-z0-9._~-]+)*$`)
)

// Configured says whether backups have somewhere to go.
func (b BackupSettings) Configured() bool {
	switch b.Kind {
	case "s3":
		return b.S3 != nil && b.S3.Endpoint != "" && b.S3.Bucket != ""
	case "sftp":
		return b.SFTP != nil && b.SFTP.Host != "" && b.SFTP.User != ""
	}
	return b.Dest != ""
}

// Remote says whether backups leave this PC (S3 or SFTP).
func (b BackupSettings) Remote() bool { return b.Kind == "s3" || b.Kind == "sftp" }

// Where is where backups go, to show.
func (b BackupSettings) Where() string {
	switch b.Kind {
	case "s3":
		if b.S3 != nil {
			u, _ := url.Parse(b.S3.Endpoint)
			host := b.S3.Endpoint
			if u != nil && u.Host != "" {
				host = u.Host
			}
			return b.S3.Bucket + "/" + b.S3.path() + " on " + host
		}
	case "sftp":
		if b.SFTP != nil {
			return b.SFTP.User + "@" + b.SFTP.Host + portSuffix(b.SFTP.Port) + ":" + b.SFTP.Path
		}
	}
	return b.Dest
}

func portSuffix(p int) string {
	if p == 0 || p == 22 {
		return ""
	}
	return ":" + strconv.Itoa(p)
}

func (d S3Dest) path() string {
	if p := strings.Trim(d.Path, "/"); p != "" {
		return p
	}
	return defaultS3Path
}

// Repo is the restic repository for these settings ("" when none).
func (b BackupSettings) Repo() string {
	switch b.Kind {
	case "s3":
		if b.S3 == nil {
			return ""
		}
		return "s3:" + strings.TrimRight(b.S3.Endpoint, "/") + "/" + b.S3.Bucket + "/" + b.S3.path()
	case "sftp":
		if b.SFTP == nil {
			return ""
		}
		// restic's URL form: sftp://user@host:port/rel is in the user's home
		// folder, sftp://user@host:port//abs is absolute. The command restic
		// runs (sftp.command) does the connecting.
		return "sftp://" + b.SFTP.User + "@" + b.SFTP.Host + ":" + strconv.Itoa(b.SFTP.port()) + "/" + b.SFTP.Path
	}
	if b.Dest != "" {
		return filepath.Join(b.Dest, "OWN DevKit backups")
	}
	return ""
}

func (d SFTPDest) port() int {
	if d.Port == 0 {
		return 22
	}
	return d.Port
}

// CheckS3 checks a bucket's settings.
func (d S3Dest) Check() error {
	u, err := url.Parse(d.Endpoint)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" {
		return errors.New("the endpoint is the storage's address, such as https://s3.eu-central-1.amazonaws.com")
	}
	if !bucketRe.MatchString(d.Bucket) {
		return errors.New("a bucket's name is 3 to 63 lower-case letters, digits, dots and hyphens")
	}
	if p := strings.Trim(d.Path, "/"); d.Path != "" && (!s3PathRe.MatchString(p) || hasDotDot(p)) {
		return errors.New("the folder in the bucket is letters, digits, dots, hyphens and underscores, with / between")
	}
	if d.Region != "" && !regionRe.MatchString(d.Region) {
		return errors.New("a region is such as eu-central-1, or auto")
	}
	return nil
}

// Check checks an SFTP server's settings.
func (d SFTPDest) Check() error {
	if !sshUserRe.MatchString(d.User) {
		return errors.New("give the user name the server knows you by")
	}
	if !sshHostRe.MatchString(d.Host) || strings.HasPrefix(d.Host, "-") {
		return errors.New("give the server's name or address, such as backup.example.com")
	}
	if d.Port < 0 || d.Port > 65535 {
		return errors.New("the port is 1 to 65535 (22 when it's the usual one)")
	}
	if !sftpPathRe.MatchString(d.Path) || hasDotDot(d.Path) {
		return errors.New("give a folder on the server, such as own-devkit-backups (in your home folder) or /srv/backups: letters, digits, dots, hyphens and underscores, with / between")
	}
	return nil
}

func hasDotDot(p string) bool {
	for _, part := range strings.Split(p, "/") {
		if part == "." || part == ".." {
			return true
		}
	}
	return false
}

// ---- secrets, in data\backup

func (s *Stack) s3KeysFile() string     { return filepath.Join(s.backupDir(), "s3-keys.json") }
func (s *Stack) sftpKeyFile() string    { return filepath.Join(s.backupDir(), "sftp_ed25519") }
func (s *Stack) knownHostsFile() string { return filepath.Join(s.backupDir(), "known_hosts") }
func (s *Stack) sshConfigFile() string  { return filepath.Join(s.backupDir(), "ssh_config") }
func (s *Stack) remoteReadyFile() string {
	return filepath.Join(s.backupDir(), "remote-ready")
}

// S3KeysSet says whether access keys are kept, and the key's ID (not
// secret: it names the key) to show.
func (s *Stack) S3KeysSet() (bool, string) {
	k, err := s.s3Keys()
	if err != nil {
		return false, ""
	}
	return true, k.KeyID
}

func (s *Stack) s3Keys() (S3Keys, error) {
	var k S3Keys
	b, err := os.ReadFile(s.s3KeysFile())
	if err != nil {
		return k, errors.New("give the storage's access key first")
	}
	if err := json.Unmarshal(b, &k); err != nil || k.KeyID == "" || k.Secret == "" {
		return k, errors.New("give the storage's access key first")
	}
	return k, nil
}

// SetS3Keys keeps the access keys for S3-compatible storage in the kit.
func (s *Stack) SetS3Keys(k S3Keys) error {
	k.KeyID, k.Secret = strings.TrimSpace(k.KeyID), strings.TrimSpace(k.Secret)
	if k.KeyID == "" || k.Secret == "" || len(k.KeyID) > 200 || len(k.Secret) > 400 || strings.ContainsAny(k.KeyID+k.Secret, "\r\n\x00") {
		return errors.New("give both the access key ID and its secret")
	}
	os.MkdirAll(s.backupDir(), 0o700)
	b, _ := json.Marshal(k)
	return os.WriteFile(s.s3KeysFile(), b, 0o600)
}

// ---- SFTP: the kit's own SSH key, and the server's pinned host key

// sshProgram is the ssh to reach an SFTP server with: Windows' own
// OpenSSH, else the one that comes with the kit's Git.
func (s *Stack) sshProgram() (string, error) {
	if win := os.Getenv("SystemRoot"); win != "" {
		if p := filepath.Join(win, "System32", "OpenSSH", "ssh.exe"); fileExists(p) {
			return p, nil
		}
	}
	if v := s.Active("git"); v != "" {
		if p := filepath.Join(s.ToolDir("git", v), "usr", "bin", "ssh"+exeSuffix); fileExists(p) {
			return p, nil
		}
	}
	if p, err := exec.LookPath("ssh"); err == nil {
		return p, nil
	}
	return "", errors.New("backing up to an SFTP server needs ssh: Windows' OpenSSH (Settings, System, Optional features) or Git in My kit")
}

// SFTPPublicKey is the public half of the kit's own SSH key, made the
// first time: add it to the server's authorized_keys for that user.
func (s *Stack) SFTPPublicKey(ctx context.Context) (string, error) {
	key := s.sftpKeyFile()
	if pub := s.SFTPPublicKeyMade(); pub != "" && fileExists(key) {
		return pub, nil
	}
	ssh, err := s.sshProgram()
	if err != nil {
		return "", err
	}
	keygen := filepath.Join(filepath.Dir(ssh), "ssh-keygen"+exeSuffix)
	if !fileExists(keygen) {
		return "", errors.New("ssh-keygen isn't beside " + ssh)
	}
	os.MkdirAll(s.backupDir(), 0o700)
	os.Remove(key)
	os.Remove(key + ".pub")
	host, _ := os.Hostname()
	cmd := exec.CommandContext(ctx, keygen, "-q", "-t", "ed25519", "-N", "", "-C", "own-devkit-backups@"+host, "-f", key)
	hide(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("couldn't make an SSH key: %s", lastLines(string(out), 2))
	}
	b, err := os.ReadFile(key + ".pub")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

// SFTPPublicKeyMade is the public half of the kit's SSH key, when made.
func (s *Stack) SFTPPublicKeyMade() string {
	b, err := os.ReadFile(s.sftpKeyFile() + ".pub")
	if err != nil || !strings.HasPrefix(string(b), "ssh-") {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// sftpCommand is what restic runs to reach the SFTP server: ssh with a
// config of the kit's own (its key, the server's pinned host key, no
// prompts, and none of the user's own ssh config). restic splits the
// command at spaces and backslashes outside double quotes, so paths are
// quoted, with / for \.
func (s *Stack) sftpCommand(d SFTPDest, firstTime bool) (string, error) {
	ssh, err := s.sshProgram()
	if err != nil {
		return "", err
	}
	os.MkdirAll(s.backupDir(), 0o700)
	if err := os.WriteFile(s.sshConfigFile(), []byte(sshConfig(s.sftpKeyFile(), s.knownHostsFile())), 0o600); err != nil {
		return "", err
	}
	strict := "yes"
	if firstTime {
		strict = "accept-new"
	}
	return strings.Join([]string{quoteArg(ssh), "-F", quoteArg(s.sshConfigFile()), "-o", "StrictHostKeyChecking=" + strict,
		"-p", strconv.Itoa(d.port()), d.User + "@" + d.Host, "-s", "sftp"}, " "), nil
}

// csvField quotes an option for restic's -o, which reads its value as a
// line of CSV (so a quote in it would be refused, and a comma would split
// it): in quotes, with each quote doubled.
func csvField(v string) string { return `"` + strings.ReplaceAll(v, `"`, `""`) + `"` }

func quoteArg(p string) string { return `"` + filepath.ToSlash(p) + `"` }

// sshConfig is the kit's own ssh config for backups.
func sshConfig(key, knownHosts string) string {
	return strings.Join([]string{
		"# Made by OWN DevKit for backups to an SFTP server; made again each time.",
		"Host *",
		"  IdentityFile " + quoteArg(key),
		"  IdentitiesOnly yes",
		"  UserKnownHostsFile " + quoteArg(knownHosts),
		"  BatchMode yes",
		"  PasswordAuthentication no",
		"  KbdInteractiveAuthentication no",
		"  ConnectTimeout 20",
		"  ServerAliveInterval 60",
		"  ServerAliveCountMax 3",
	}, "\n") + "\n"
}

// SFTPHostKey is the server's host key as pinned, its SHA-256 fingerprint
// as ssh shows it ("" before the first connection).
func (s *Stack) SFTPHostKey(d SFTPDest) string {
	b, err := os.ReadFile(s.knownHostsFile())
	if err != nil {
		return ""
	}
	name := d.Host
	if d.port() != 22 {
		name = "[" + d.Host + "]:" + strconv.Itoa(d.port())
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		for _, h := range strings.Split(f[0], ",") {
			if h == name {
				raw, err := base64.StdEncoding.DecodeString(f[2])
				if err != nil {
					return ""
				}
				sum := sha256.Sum256(raw)
				return f[1] + " SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
			}
		}
	}
	return ""
}

// resticRemote is what restic is told for remote backups: the S3 keys in
// its environment, or the SFTP command as an option.
func (s *Stack) resticRemote(b BackupSettings) (env, opts []string, err error) {
	switch b.Kind {
	case "s3":
		k, err := s.s3Keys()
		if err != nil {
			return nil, nil, err
		}
		env = []string{"AWS_ACCESS_KEY_ID=" + k.KeyID, "AWS_SECRET_ACCESS_KEY=" + k.Secret, "AWS_SESSION_TOKEN=", "AWS_PROFILE=", "AWS_SHARED_CREDENTIALS_FILE="}
		if b.S3 != nil && b.S3.Region != "" {
			env = append(env, "AWS_DEFAULT_REGION="+b.S3.Region)
		}
	case "sftp":
		if b.SFTP == nil {
			return nil, nil, errors.New("set the SFTP server up first")
		}
		first := s.SFTPHostKey(*b.SFTP) == ""
		cmd, err := s.sftpCommand(*b.SFTP, first)
		if err != nil {
			return nil, nil, err
		}
		opts = []string{"-o", csvField("sftp.command=" + cmd)}
	}
	return env, opts, nil
}

// repoReady says whether the repository is there: a folder's config file,
// or, for remote backups, one that answered for these very settings.
func (s *Stack) repoReady() bool {
	b := s.Settings().Backup
	repo := b.Repo()
	if repo == "" || s.Active("restic") == "" {
		return false
	}
	if !b.Remote() {
		return fileExists(filepath.Join(repo, "config"))
	}
	got, err := os.ReadFile(s.remoteReadyFile())
	return err == nil && string(got) == repo
}

// readyRemote opens remote backups, or makes them the first time.
func (s *Stack) readyRemote(ctx context.Context) error {
	b := s.Settings().Backup
	if s.repoReady() {
		return nil
	}
	if b.Kind == "s3" {
		if err := b.S3.Check(); err != nil {
			return err
		}
	}
	if b.Kind == "sftp" {
		if err := b.SFTP.Check(); err != nil {
			return err
		}
		if _, err := s.SFTPPublicKey(ctx); err != nil {
			return err
		}
	}
	cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := s.resticCmd(cctx, "cat", "config", "--no-lock")
	out, err := cmd.CombinedOutput()
	if err != nil {
		var ee *exec.ExitError
		missing := errors.As(err, &ee) && ee.ExitCode() == 10
		low := strings.ToLower(string(out))
		if !missing && !strings.Contains(low, "does not exist") && !strings.Contains(low, "unable to open config file") {
			return remoteErr(b, string(out))
		}
		if _, err := s.restic(ctx, "init"); err != nil {
			return remoteErr(b, err.Error())
		}
	}
	return os.WriteFile(s.remoteReadyFile(), []byte(b.Repo()), 0o600)
}

// remoteErr says what went wrong reaching remote backups, plainly.
func remoteErr(b BackupSettings, printed string) error {
	if hint := remoteHint(b, printed); hint != "" {
		return fmt.Errorf("%s (%s)", hint, resticErr(printed))
	}
	return errors.New(resticErr(printed))
}

// remoteHint says plainly why a remote destination refused, when what
// restic (and ssh) printed shows it.
func remoteHint(b BackupSettings, printed string) string {
	low := strings.ToLower(printed)
	switch {
	case b.Kind == "sftp" && b.SFTP != nil && strings.Contains(low, "permission denied"):
		return fmt.Sprintf("the server didn't accept OWN DevKit's key: add its public key to %s's authorized_keys on %s", b.SFTP.User, b.SFTP.Host)
	case b.Kind == "sftp" && b.SFTP != nil && strings.Contains(low, "host key verification failed"):
		return fmt.Sprintf("%s's host key isn't the one pinned the first time: if the server was set up again, Forget its key, then Test it", b.SFTP.Host)
	case b.Kind == "s3" && (strings.Contains(low, "access denied") || strings.Contains(low, "invalidaccesskeyid") || strings.Contains(low, "signaturedoesnotmatch")):
		return "the storage didn't accept the access key: check its ID and secret, and that it may read and write the bucket"
	}
	return ""
}

// ForgetSFTPHostKey forgets a server's pinned host key, so the next
// connection pins the one it has now.
func (s *Stack) ForgetSFTPHostKey(d SFTPDest) error {
	b, err := os.ReadFile(s.knownHostsFile())
	if err != nil {
		return nil
	}
	name := d.Host
	if d.port() != 22 {
		name = "[" + d.Host + "]:" + strconv.Itoa(d.port())
	}
	var keep []string
	for _, line := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		f := strings.Fields(line)
		if len(f) > 0 && strings.Contains(","+f[0]+",", ","+name+",") {
			continue
		}
		keep = append(keep, line)
	}
	os.Remove(s.remoteReadyFile())
	return os.WriteFile(s.knownHostsFile(), []byte(strings.Join(keep, "\n")+"\n"), 0o600)
}

// TestBackups reaches the backups' destination, making the repository the
// first time, and says what's there.
func (s *Stack) TestBackups(ctx context.Context, progress Progress) (string, error) {
	if s.Settings().Backup.Remote() {
		os.Remove(s.remoteReadyFile()) // ask restic again, not the note that it answered once
	}
	if err := s.readyBackups(ctx, progress); err != nil {
		return "", err
	}
	snaps, err := s.Snapshots(ctx)
	if err != nil {
		return "", err
	}
	// reached: an error from a backup that couldn't reach it is history
	s.Update(func(st *Settings) { st.Backup.Error = "" })
	b := s.Settings().Backup
	where := b.Where()
	if len(snaps) == 0 {
		return "Ready: backups go to " + where + ".", nil
	}
	return fmt.Sprintf("Ready: %s has %d backups of OWN DevKit's.", where, len(snaps)), nil
}
