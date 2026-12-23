package stack

// A new WordPress site, and loading a .sql file into a database.

import (
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

// NewWordPress makes a WordPress site in dir: the latest WordPress from
// wordpress.org, checked against the checksum wordpress.org publishes for
// it, with wp-config.php pointed at the kit's database server (its
// database db) and secret keys made here. Its own installer asks for the
// site's title and your account on the first visit.
func (s *Stack) NewWordPress(ctx context.Context, dir, dbTool, db string, progress Progress) error {
	var vc struct {
		Offers []struct {
			Download string `json:"download"`
			Current  string `json:"current"`
		} `json:"offers"`
	}
	if err := getJSONCtx(ctx, "https://api.wordpress.org/core/version-check/1.7/", &vc); err != nil || len(vc.Offers) == 0 {
		return fmt.Errorf("couldn't ask wordpress.org for its latest version: %v", err)
	}
	url := vc.Offers[0].Download
	if !strings.HasPrefix(url, "https://downloads.wordpress.org/") || !strings.HasSuffix(url, ".zip") {
		return errors.New("wordpress.org gave an unexpected download address")
	}
	want, err := getTextCtx(ctx, url+".sha1")
	if err != nil {
		return err
	}
	want = strings.TrimSpace(strings.Fields(want + " x")[0])
	if len(want) != 40 {
		return errors.New("wordpress.org gave no checksum for its download")
	}
	done, err := s.alone(ctx, "wordpress", nil) // another new site may be getting it
	if err != nil {
		return err
	}
	defer done()
	zip := filepath.Join(s.Root, "downloads", "wordpress-"+vc.Offers[0].Current+".zip")
	if err := fetchSHA1(ctx, url, zip, want, progress); err != nil {
		return err
	}
	defer os.Remove(zip)
	if err := unzip(zip, dir, 1, ""); err != nil {
		return fmt.Errorf("couldn't unpack WordPress: %w", err)
	}
	t, err := catalog.Get(dbTool)
	if err != nil || t.Service == nil {
		return errors.New("WordPress needs MariaDB or MySQL")
	}
	sample := readFile(filepath.Join(dir, "wp-config-sample.php"))
	if sample == "" {
		return errors.New("WordPress came without wp-config-sample.php")
	}
	return os.WriteFile(filepath.Join(dir, "wp-config.php"), []byte(wpConfig(sample, db, "127.0.0.1:"+strconv.Itoa(s.portOf(t)))), 0o644)
}

// wpConfig fills WordPress's sample settings: its database (user root, no
// password, the kit's server) and fresh secret keys.
func wpConfig(sample, db, host string) string {
	set := func(name, value string) {
		re := "define( '" + name + "', '"
		if i := strings.Index(sample, re); i >= 0 {
			j := strings.Index(sample[i+len(re):], "'")
			if j >= 0 {
				sample = sample[:i+len(re)] + value + sample[i+len(re)+j:]
			}
		}
	}
	set("DB_NAME", db)
	set("DB_USER", "root")
	set("DB_PASSWORD", "")
	set("DB_HOST", host)
	for strings.Contains(sample, "put your unique phrase here") {
		sample = strings.Replace(sample, "put your unique phrase here", wpSalt(), 1)
	}
	return sample
}

// wpSalt is 64 random characters of the kind WordPress's own key service
// gives, without the ones that would need escaping in PHP.
func wpSalt() string {
	const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@#$%^&*()-_[]{}<>~`+=,.;:/?|"
	b := make([]byte, 64)
	rand.Read(b)
	for i := range b {
		b[i] = chars[int(b[i])%len(chars)]
	}
	return string(b)
}

var httpClient = &http.Client{}

func getJSONCtx(ctx context.Context, url string, v any) error {
	text, err := getTextCtx(ctx, url)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(text), v)
}

func getTextCtx(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "OWN-DevKit")
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s answered %s", url, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return string(b), err
}

// fetchSHA1 downloads a file and checks its SHA-1 (wordpress.org
// publishes SHA-1 and MD5 only).
func fetchSHA1(ctx context.Context, url, path, want string, progress Progress) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "OWN-DevKit")
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", url, resp.Status)
	}
	os.MkdirAll(filepath.Dir(path), 0o755)
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	h := sha1.New()
	var done int64
	buf := make([]byte, 256<<10)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			f.Write(buf[:n])
			h.Write(buf[:n])
			done += int64(n)
			if progress != nil {
				progress(done, resp.ContentLength)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			os.Remove(path)
			return rerr
		}
	}
	f.Close()
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		os.Remove(path)
		return fmt.Errorf("the download isn't what wordpress.org says it is (SHA-1 %s, not %s)", got, want)
	}
	return nil
}

// ImportSQL loads a .sql file into one of the kit's databases (made first
// if it isn't there), with its server's own client. The server is started
// if it isn't running. A dump made with its database's name in it (as
// backups' are) loads into that database.
func (s *Stack) ImportSQL(ctx context.Context, dbTool, db, file string) error {
	if !dbNameRe.MatchString(db) {
		return fmt.Errorf("the database name %q has characters OWN DevKit won't use", db)
	}
	t, err := catalog.Get(dbTool)
	if err != nil || t.Service == nil || (dbTool != "mariadb" && dbTool != "mysql" && dbTool != "postgresql") {
		return errors.New("import into MariaDB, MySQL or PostgreSQL")
	}
	v := s.Active(dbTool)
	if v == "" {
		return errors.New(t.Title + " isn't in the kit")
	}
	if err := s.EnsureStarted(ctx, t); err != nil {
		return err
	}
	if err := s.createDatabase(ctx, dbTool, db); err != nil {
		return err
	}
	ctx, done, err := s.whole(ctx) // half a dump in it would be worse than none
	if err != nil {
		return err
	}
	defer done()
	bin := filepath.Join(s.ToolDir(dbTool, v), "bin")
	port := strconv.Itoa(s.portOf(t))
	var cmd *exec.Cmd
	if dbTool == "postgresql" {
		cmd = exec.CommandContext(ctx, filepath.Join(bin, "psql"+exeSuffix), "-U", "postgres", "-h", "127.0.0.1", "-p", port, "-d", db, "-v", "ON_ERROR_STOP=1", "-q", "-f", file)
	} else {
		in, err := os.Open(file)
		if err != nil {
			return err
		}
		defer in.Close()
		cmd = exec.CommandContext(ctx, s.sqlClient(dbTool), "-u", "root", "-h", "127.0.0.1", "-P", port, "--default-character-set=utf8mb4", db)
		cmd.Stdin = in
	}
	hide(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("the import stopped: %s", lastLines(string(out), 3))
	}
	os.Remove(s.cutFile(dbTool, db))
	return nil
}
