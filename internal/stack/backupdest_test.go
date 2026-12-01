package stack

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"
)

func TestBackupRepoStrings(t *testing.T) {
	cases := []struct {
		name  string
		b     BackupSettings
		repo  string
		where string
	}{
		{"none", BackupSettings{}, "", ""},
		{"folder", BackupSettings{Dest: filepath.Join("D:", "Backups")}, filepath.Join("D:", "Backups", "OWN DevKit backups"), filepath.Join("D:", "Backups")},
		{"s3, its usual folder", BackupSettings{Kind: "s3", S3: &S3Dest{Endpoint: "https://s3.eu-central-1.amazonaws.com/", Bucket: "my-backups"}},
			"s3:https://s3.eu-central-1.amazonaws.com/my-backups/own-devkit-backups", "my-backups/own-devkit-backups on s3.eu-central-1.amazonaws.com"},
		{"s3, a folder of its own", BackupSettings{Kind: "s3", S3: &S3Dest{Endpoint: "http://127.0.0.1:9000", Bucket: "kit", Path: "/laptop/devkit/", Region: "auto"}},
			"s3:http://127.0.0.1:9000/kit/laptop/devkit", "kit/laptop/devkit on 127.0.0.1:9000"},
		{"sftp, in the home folder", BackupSettings{Kind: "sftp", SFTP: &SFTPDest{User: "backup", Host: "nas.lan", Path: "own-devkit-backups"}},
			"sftp://backup@nas.lan:22/own-devkit-backups", "backup@nas.lan:own-devkit-backups"},
		{"sftp, absolute, another port", BackupSettings{Kind: "sftp", SFTP: &SFTPDest{User: "u", Host: "10.0.0.5", Port: 2222, Path: "/srv/backups"}},
			"sftp://u@10.0.0.5:2222//srv/backups", "u@10.0.0.5:2222:/srv/backups"},
		{"s3 picked, nothing given", BackupSettings{Kind: "s3", Dest: "D:\\old"}, "", ""},
	}
	for _, c := range cases {
		if got := c.b.Repo(); got != c.repo {
			t.Errorf("%s: Repo() = %q, want %q", c.name, got, c.repo)
		}
		if got := c.b.Where(); got != c.where && !(c.where == "" && got == c.b.Dest) {
			t.Errorf("%s: Where() = %q, want %q", c.name, got, c.where)
		}
		if got := c.b.Configured(); got != (c.repo != "") {
			t.Errorf("%s: Configured() = %v", c.name, got)
		}
	}
}

func TestBackupDestChecks(t *testing.T) {
	good := []S3Dest{
		{Endpoint: "https://s3.us-east-1.amazonaws.com", Bucket: "my-backups"},
		{Endpoint: "https://s3.eu-central-003.backblazeb2.com", Bucket: "kit.backups", Path: "pc/devkit", Region: "eu-central-003"},
		{Endpoint: "https://0123abcd.r2.cloudflarestorage.com", Bucket: "devkit", Region: "auto"},
		{Endpoint: "http://192.168.1.10:9000", Bucket: "minio-bucket"},
	}
	for _, d := range good {
		if err := d.Check(); err != nil {
			t.Errorf("%+v: %v", d, err)
		}
	}
	bad := []S3Dest{
		{Endpoint: "s3.amazonaws.com", Bucket: "b-ok"},                       // no scheme
		{Endpoint: "ftp://s3.amazonaws.com", Bucket: "b-ok"},                 // not http(s)
		{Endpoint: "https://key:secret@s3.amazonaws.com", Bucket: "b-ok"},    // a secret in the address
		{Endpoint: "https://s3.amazonaws.com/b-ok", Bucket: "b-ok"},          // the bucket in the address
		{Endpoint: "https://s3.amazonaws.com?x=1", Bucket: "b-ok"},           // a query
		{Endpoint: "https://s3.amazonaws.com", Bucket: "My_Bucket"},          // not a bucket name
		{Endpoint: "https://s3.amazonaws.com", Bucket: "b-ok", Path: "../x"}, // out of its folder
		{Endpoint: "https://s3.amazonaws.com", Bucket: "b-ok", Path: "a b"},
		{Endpoint: "https://s3.amazonaws.com", Bucket: "b-ok", Region: "EU West"},
	}
	for _, d := range bad {
		if d.Check() == nil {
			t.Errorf("%+v passed", d)
		}
	}
	goodS := []SFTPDest{
		{User: "backup", Host: "nas.lan", Path: "own-devkit-backups"},
		{User: "shop_example_com", Host: "203.0.113.7", Port: 2222, Path: "backups"},
		{User: "Backup", Host: "h", Path: "/srv/own_devkit-backups.1"},
	}
	for _, d := range goodS {
		if err := d.Check(); err != nil {
			t.Errorf("%+v: %v", d, err)
		}
	}
	badS := []SFTPDest{
		{User: "-oProxyCommand=calc", Host: "h", Path: "p"}, // an ssh option, not a user
		{User: "u", Host: "-oProxyCommand=calc", Path: "p"},
		{User: "u x", Host: "h", Path: "p"},
		{User: "u", Host: "h;calc", Path: "p"},
		{User: "u", Host: "h", Path: "../../etc"},
		{User: "u", Host: "h", Path: "a/./b"},
		{User: "u", Host: "h", Path: "a\"b"},
		{User: "u", Host: "h", Path: ""},
		{User: "u", Host: "h", Path: "a b"},
		{User: "u", Host: "h", Port: 70000, Path: "p"},
	}
	for _, d := range badS {
		if d.Check() == nil {
			t.Errorf("%+v passed", d)
		}
	}
}

// splitLikeRestic splits a command as restic splits sftp.command
// (restic's internal/backend/shell_split.go): at spaces and backslashes
// outside quotes, the quotes themselves dropped.
func splitLikeRestic(data string) []string {
	var quote, last rune
	split := func(c rune) bool {
		if last != '\\' {
			if quote != 0 && c == quote {
				quote = 0
				return true
			}
			if quote == 0 && (c == '"' || c == '\'') {
				quote = c
				return true
			}
		}
		last = c
		if quote != 0 {
			return false
		}
		return c == '\\' || unicode.IsSpace(c)
	}
	var out []string
	start := -1
	for i, r := range data {
		if split(r) {
			if start >= 0 {
				out = append(out, data[start:i])
				start = -1
			}
		} else if start == -1 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, data[start:])
	}
	return out
}

// fakeSSH puts an ssh (and ssh-keygen) in the kit's Git, which is where
// OWN DevKit looks after Windows' own.
func fakeSSH(t *testing.T, s *Stack) string {
	t.Helper()
	t.Setenv("SystemRoot", "")
	t.Setenv("PATH", "")
	if err := s.Update(func(st *Settings) { st.Active["git"] = "2.99.0" }); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(s.ToolDir("git", "2.99.0"), "usr", "bin")
	os.MkdirAll(bin, 0o755)
	os.WriteFile(filepath.Join(s.ToolDir("git", "2.99.0"), ".own-build"), nil, 0o644)
	ssh := filepath.Join(bin, "ssh"+exeSuffix)
	os.WriteFile(ssh, []byte("not run"), 0o755)
	return ssh
}

func TestSFTPCommand(t *testing.T) {
	// a kit in a folder with spaces and an apostrophe, as on a USB stick
	root := filepath.Join(t.TempDir(), "John's stick, 2", "OWN DevKit")
	s, err := OpenAt(root, true)
	if err != nil {
		t.Fatal(err)
	}
	ssh := fakeSSH(t, s)
	d := SFTPDest{User: "backup", Host: "nas.lan", Port: 2222, Path: "own-devkit-backups"}
	cmd, err := s.sftpCommand(d, true)
	if err != nil {
		t.Fatal(err)
	}
	args := splitLikeRestic(cmd)
	want := []string{filepath.ToSlash(ssh), "-F", filepath.ToSlash(s.sshConfigFile()), "-o", "StrictHostKeyChecking=accept-new", "-p", "2222", "backup@nas.lan", "-s", "sftp"}
	if !slices.Equal(args, want) {
		t.Fatalf("restic would run %q\nwant %q", args, want)
	}
	opt, err := csv.NewReader(strings.NewReader(csvField("sftp.command=" + cmd))).Read()
	if err != nil || len(opt) != 1 || opt[0] != "sftp.command="+cmd {
		t.Fatalf("as restic's -o, the command reads as %q (%v)", opt, err)
	}
	if cmd2, _ := s.sftpCommand(d, false); !strings.Contains(cmd2, "StrictHostKeyChecking=yes") {
		t.Fatalf("after the first time, the host key must match: %s", cmd2)
	}
	conf, err := os.ReadFile(s.sshConfigFile())
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		`IdentityFile "` + filepath.ToSlash(s.sftpKeyFile()) + `"`,
		`UserKnownHostsFile "` + filepath.ToSlash(s.knownHostsFile()) + `"`,
		"IdentitiesOnly yes", "BatchMode yes", "PasswordAuthentication no",
	} {
		if !strings.Contains(string(conf), "  "+line+"\n") {
			t.Errorf("ssh_config lacks %q:\n%s", line, conf)
		}
	}
}

func TestSFTPHostKeyPinning(t *testing.T) {
	s, _ := OpenAt(t.TempDir(), true)
	fakeSSH(t, s)
	blob := []byte("\x00\x00\x00\x0bssh-ed25519\x00\x00\x00\x20" + strings.Repeat("k", 32))
	b64 := base64.StdEncoding.EncodeToString(blob)
	sum := sha256.Sum256(blob)
	fp := "ssh-ed25519 SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
	os.MkdirAll(s.backupDir(), 0o700)
	os.WriteFile(s.knownHostsFile(), []byte("[nas.lan]:2222 ssh-ed25519 "+b64+"\nother.lan ssh-ed25519 "+b64+"\n"), 0o600)

	d := SFTPDest{User: "u", Host: "nas.lan", Port: 2222, Path: "p"}
	if got := s.SFTPHostKey(d); got != fp {
		t.Fatalf("SFTPHostKey = %q, want %q", got, fp)
	}
	if got := s.SFTPHostKey(SFTPDest{User: "u", Host: "nas.lan", Path: "p"}); got != "" {
		t.Fatalf("port 22 isn't pinned, yet got %q", got)
	}
	// pinned: restic is told to refuse any other key
	_, opts, err := s.resticRemote(BackupSettings{Kind: "sftp", SFTP: &d})
	if err != nil || len(opts) != 2 || opts[0] != "-o" {
		t.Fatalf("opts %q, %v", opts, err)
	}
	// restic reads -o's value as CSV (pflag's string slice), then splits the command
	opt, err := csv.NewReader(strings.NewReader(opts[1])).Read()
	if err != nil || len(opt) != 1 || !strings.HasPrefix(opt[0], "sftp.command=") {
		t.Fatalf("restic would read -o %s as %q (%v)", opts[1], opt, err)
	}
	args := splitLikeRestic(strings.TrimPrefix(opt[0], "sftp.command="))
	if len(args) < 4 || args[1] != "-F" || !slices.Contains(args, "StrictHostKeyChecking=yes") || args[len(args)-1] != "sftp" {
		t.Fatalf("restic would run %q", args)
	}
	if err := s.ForgetSFTPHostKey(d); err != nil {
		t.Fatal(err)
	}
	if s.SFTPHostKey(d) != "" || s.SFTPHostKey(SFTPDest{User: "u", Host: "other.lan", Path: "p"}) != fp {
		t.Fatal("Forget should drop only that server's key")
	}
	_, opts, _ = s.resticRemote(BackupSettings{Kind: "sftp", SFTP: &d})
	if !strings.Contains(opts[1], "StrictHostKeyChecking=accept-new") {
		t.Fatalf("a forgotten key is pinned again on the next connection: %q", opts)
	}
}

func TestS3KeysStayOutOfSettingsAndCommandLine(t *testing.T) {
	s, _ := OpenAt(t.TempDir(), true)
	const id, secret = "AKIAEXAMPLEKEYID0001", "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
	if err := s.SetS3Keys(S3Keys{KeyID: " " + id + " ", Secret: secret + "\n"}); err != nil {
		t.Fatal(err)
	}
	if ok, got := s.S3KeysSet(); !ok || got != id {
		t.Fatalf("S3KeysSet = %v %q", ok, got)
	}
	if err := s.Update(func(st *Settings) {
		st.Backup.Kind = "s3"
		st.Backup.S3 = &S3Dest{Endpoint: "http://127.0.0.1:9000", Bucket: "kit", Region: "us-east-1"}
	}); err != nil {
		t.Fatal(err)
	}
	set, _ := os.ReadFile(filepath.Join(s.Root, "settings.json"))
	if strings.Contains(string(set), secret) || strings.Contains(string(set), id) {
		t.Fatalf("settings.json has the key:\n%s", set)
	}
	if !strings.Contains(string(set), `"kind": "s3"`) && !strings.Contains(string(set), `"kind":"s3"`) {
		t.Fatalf("settings.json lacks the kind:\n%s", set)
	}
	kept, err := os.ReadFile(filepath.Join(s.Root, "data", "backup", "s3-keys.json"))
	if err != nil || !strings.Contains(string(kept), secret) {
		t.Fatalf("the keys aren't kept in data/backup: %v", err)
	}

	cmd := s.resticCmd(context.Background(), "cat", "config")
	if strings.Contains(strings.Join(cmd.Args, " "), secret) || strings.Contains(strings.Join(cmd.Args, " "), id) {
		t.Fatalf("the key is on restic's command line: %q", cmd.Args)
	}
	env := map[string]string{}
	for _, kv := range cmd.Env {
		k, v, _ := strings.Cut(kv, "=")
		env[k] = v
	}
	if env["AWS_ACCESS_KEY_ID"] != id || env["AWS_SECRET_ACCESS_KEY"] != secret || env["AWS_DEFAULT_REGION"] != "us-east-1" ||
		env["RESTIC_REPOSITORY"] != "s3:http://127.0.0.1:9000/kit/own-devkit-backups" {
		t.Fatalf("restic's environment: %v", env)
	}
	// nothing from this PC's own AWS setup sneaks in
	for _, k := range []string{"AWS_SESSION_TOKEN", "AWS_PROFILE", "AWS_SHARED_CREDENTIALS_FILE"} {
		if v, ok := env[k]; !ok || v != "" {
			t.Errorf("%s should be set empty, is %q (set: %v)", k, v, ok)
		}
	}

	// a folder again: no keys go to restic at all
	s.Update(func(st *Settings) { st.Backup.Kind, st.Backup.Dest = "", t.TempDir() })
	t.Setenv("AWS_SECRET_ACCESS_KEY", "from-the-pc")
	for _, kv := range s.resticCmd(context.Background(), "snapshots").Env {
		if strings.HasPrefix(kv, "AWS_ACCESS_KEY_ID=") && kv != "AWS_ACCESS_KEY_ID=" || strings.HasPrefix(kv, "AWS_SECRET_ACCESS_KEY=") && kv != "AWS_SECRET_ACCESS_KEY=" {
			t.Fatalf("a folder's restic got %s", kv)
		}
	}

	for _, bad := range []S3Keys{{KeyID: id}, {Secret: secret}, {KeyID: id, Secret: "a\nb"}} {
		if s.SetS3Keys(bad) == nil {
			t.Errorf("%+v was kept", bad)
		}
	}
}

func TestRemoteRepoReady(t *testing.T) {
	s, _ := OpenAt(t.TempDir(), true)
	os.MkdirAll(s.ToolDir("restic", "0.18.1"), 0o755)
	os.WriteFile(filepath.Join(s.ToolDir("restic", "0.18.1"), ".own-build"), nil, 0o644)
	s.Update(func(st *Settings) {
		st.Active["restic"] = "0.18.1"
		st.Backup.Kind = "sftp"
		st.Backup.SFTP = &SFTPDest{User: "u", Host: "h", Path: "a"}
	})
	if s.repoReady() {
		t.Fatal("ready before restic ever answered")
	}
	os.MkdirAll(s.backupDir(), 0o700)
	os.WriteFile(s.remoteReadyFile(), []byte(s.BackupRepo()), 0o600)
	if !s.repoReady() {
		t.Fatal("not ready after restic answered")
	}
	// another folder on the server: a repository restic hasn't opened yet
	s.Update(func(st *Settings) { st.Backup.SFTP = &SFTPDest{User: "u", Host: "h", Path: "b"} })
	if s.repoReady() {
		t.Fatal("ready for a folder restic never opened")
	}
}

func TestRemoteHints(t *testing.T) {
	sftp := BackupSettings{Kind: "sftp", SFTP: &SFTPDest{User: "u", Host: "nas.lan", Path: "p"}}
	s3 := BackupSettings{Kind: "s3", S3: &S3Dest{Endpoint: "https://x", Bucket: "bkt"}}
	cases := []struct {
		b       BackupSettings
		printed string
		want    string
	}{
		{sftp, "u@nas.lan: Permission denied (publickey).\nFatal: unable to open repository", "didn't accept OWN DevKit's key"},
		{sftp, "Host key verification failed.\nFatal: unable to open repository", "isn't the one pinned"},
		{s3, "Fatal: unable to open config file: Stat: The Access Key Id you provided does not exist in our records. (InvalidAccessKeyId)", "didn't accept the access key"},
		{s3, "Fatal: ... SignatureDoesNotMatch", "didn't accept the access key"},
		{BackupSettings{Dest: `D:\b`}, "Permission denied", ""},
		{sftp, "Fatal: wrong password or no key found", ""},
	}
	for _, c := range cases {
		got := remoteHint(c.b, c.printed)
		if c.want == "" && got != "" || c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%q: got %q, want %q", c.printed, got, c.want)
		}
	}
}
