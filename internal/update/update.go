// Package update keeps OWN DevKit itself up to date: it asks GitHub for the
// latest release, downloads that release's zip, checks it against the
// release's SHA-256 list, and puts the new program files in place of the
// old ones. Windows won't replace a program that's running, but it will
// rename it, so each old file is renamed to NAME.old first and removed at
// the next start.
package update

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/files"
)

// Repo is where OWN DevKit is released.
const Repo = "zaimzamzuri/own-devkit"

// Where GitHub is asked; tests point these at a server of their own.
var (
	API    = "https://api.github.com"
	Web    = "https://github.com"
	client = &http.Client{Timeout: 10 * time.Minute}
)

const userAgent = "OWN-DevKit (+https://github.com/zaimzamzuri/own-devkit)"

var tagRe = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// Release is the latest release.
type Release struct {
	Tag     string `json:"tag"`     // v0.3.0
	Version string `json:"version"` // 0.3.0
	URL     string `json:"url"`     // its page
	Notes   string `json:"notes,omitempty"`
	Date    string `json:"date,omitempty"`
}

// Latest asks GitHub for the latest release. GitHub's API answers only 60
// questions an hour from one address; when it's had enough, the release
// page's redirect still says which release is the latest.
func Latest(ctx context.Context) (Release, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, API+"/repos/"+Repo+"/releases/latest", nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return Release{}, fmt.Errorf("couldn't reach GitHub: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return latestFromPage(ctx)
	}
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var r struct {
		Tag  string `json:"tag_name"`
		URL  string `json:"html_url"`
		Body string `json:"body"`
		Date string `json:"published_at"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); err != nil {
		return Release{}, err
	}
	if !tagRe.MatchString(r.Tag) {
		return Release{}, fmt.Errorf("the latest release has an unexpected name %q", r.Tag)
	}
	if len(r.Body) > 4000 {
		r.Body = r.Body[:4000] + "…"
	}
	return Release{Tag: r.Tag, Version: r.Tag[1:], URL: Web + "/" + Repo + "/releases/tag/" + r.Tag, Notes: r.Body, Date: r.Date}, nil
}

func latestFromPage(ctx context.Context) (Release, error) {
	c := &http.Client{Timeout: time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, Web+"/"+Repo+"/releases/latest", nil)
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.Do(req)
	if err != nil {
		return Release{}, fmt.Errorf("couldn't reach GitHub: %w", err)
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	resp.Body.Close()
	prefix := Web + "/" + Repo + "/releases/tag/"
	loc := resp.Header.Get("Location")
	tag := strings.TrimPrefix(loc, prefix)
	if resp.StatusCode/100 != 3 || !strings.HasPrefix(loc, prefix) || !tagRe.MatchString(tag) {
		return Release{}, fmt.Errorf("GitHub's release page answered %s", resp.Status)
	}
	return Release{Tag: tag, Version: tag[1:], URL: loc}, nil
}

// Newer reports whether release is newer than the running version. A
// development build (a version such as "dev" or "0.3.0-dev") never updates.
func Newer(running, release string) bool {
	running = strings.TrimPrefix(running, "v")
	if !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(running) {
		return false
	}
	return catalog.Less(running, strings.TrimPrefix(release, "v"))
}

// Dev reports whether this is a development build, which doesn't update.
func Dev(running string) bool {
	return !regexp.MustCompile(`^v?[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(running)
}

// ZipName is the release's zip for this PC.
func ZipName(version string) string { return "OWN-DevKit-" + version + "-windows-x64.zip" }

// Download fetches a URL to a file, checked against a SHA-256. The stack's
// downloader does this; it's passed in so both use the same one.
type Download func(ctx context.Context, url, path, sha256 string, size int64, progress func(done, total int64)) error

// Fetch downloads a release's zip into dir, checks it against the
// release's SHA-256 list, and unpacks it into a new folder in dir, which it
// returns.
func Fetch(ctx context.Context, rel Release, dir string, get Download, progress func(done, total int64)) (string, error) {
	if !tagRe.MatchString(rel.Tag) {
		return "", errors.New("pick a release such as v0.3.0")
	}
	base := Web + "/" + Repo + "/releases/download/" + rel.Tag + "/"
	sums, err := small(ctx, base+"SHA256SUMS")
	if err != nil {
		return "", fmt.Errorf("couldn't get the release's SHA-256 list: %w", err)
	}
	name := ZipName(rel.Version)
	want := ""
	for _, line := range strings.Split(sums, "\n") {
		if f := strings.Fields(line); len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && len(f[0]) == 64 {
			want = strings.ToLower(f[0])
		}
	}
	if want == "" {
		return "", fmt.Errorf("the release's SHA-256 list has no %s", name)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	zipPath := filepath.Join(dir, want[:12]+"-"+name)
	if err := get(ctx, base+name, zipPath, want, 0, progress); err != nil {
		return "", err
	}
	out := filepath.Join(dir, "own-devkit-"+rel.Version)
	os.RemoveAll(out)
	if err := unpack(zipPath, out); err != nil {
		os.RemoveAll(out)
		return "", fmt.Errorf("couldn't unpack the release: %w", err)
	}
	if _, err := os.Stat(filepath.Join(out, "OWN DevKit.exe")); err != nil {
		os.RemoveAll(out)
		return "", errors.New("the release's zip has no OWN DevKit.exe")
	}
	return out, nil
}

// CatalogTag is the release that carries the signed tool list (see
// catalog/signed.go): a prerelease, never "latest", replaced each day by
// .github/workflows/catalog.yml.
const CatalogTag = "catalog"

// ErrNoCatalog means no signed tool list has been published yet.
var ErrNoCatalog = errors.New("no signed tool list has been published yet")

// FetchCatalog downloads the signed tool list and its signature. It checks
// nothing: catalog.Accept does.
func FetchCatalog(ctx context.Context) (data, sig []byte, err error) {
	base := Web + "/" + Repo + "/releases/download/" + CatalogTag + "/"
	get := func(name string, limit int64) ([]byte, error) {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+name, nil)
		req.Header.Set("User-Agent", userAgent)
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("couldn't reach GitHub: %w", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound {
			return nil, ErrNoCatalog
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("GitHub answered %s for the tool list", resp.Status)
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		if err == nil && int64(len(b)) > limit {
			err = errors.New("the tool list is too big")
		}
		return b, err
	}
	if data, err = get("catalog.json", 8<<20); err != nil {
		return nil, nil, err
	}
	if sig, err = get("catalog.json.sig", 1<<10); err != nil {
		return nil, nil, err
	}
	return data, sig, nil
}

func small(ctx context.Context, url string) (string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s answered %s", url, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return string(b), err
}

// unpack takes the files at the top of the zip (the release has no
// folders) and refuses anything else.
func unpack(archive, dir string) error {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, f := range r.File {
		name := strings.ReplaceAll(f.Name, `\`, "/")
		if strings.HasSuffix(name, "/") {
			continue
		}
		if strings.Contains(name, "/") || name == ".." || name == "." || strings.ContainsAny(name, `:*?"<>|`) {
			return fmt.Errorf("unexpected file %q in the release", f.Name)
		}
		in, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			in.Close()
			return err
		}
		_, err = io.Copy(out, io.LimitReader(in, 200<<20))
		in.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Swap puts each file from the unpacked release into the program's folder.
// The old one is renamed to NAME.old first (Windows allows that while it
// runs); if anything fails, the old files come back as they were.
func Swap(from, to string) error {
	entries, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	type moved struct{ dst, old string }
	var done []moved
	undo := func() {
		for i := len(done) - 1; i >= 0; i-- {
			os.Remove(done[i].dst)
			if done[i].old != "" {
				files.Move(done[i].old, done[i].dst)
			}
		}
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		dst := filepath.Join(to, e.Name())
		m := moved{dst: dst}
		if _, err := os.Stat(dst); err == nil {
			m.old = dst + ".old"
			os.Remove(m.old) // a previous update's
			if err := files.Move(dst, m.old); err != nil {
				undo()
				return fmt.Errorf("couldn't move the old %s aside (is the folder read-only?): %w", e.Name(), err)
			}
		}
		done = append(done, m)
		if err := copyFile(filepath.Join(from, e.Name()), dst); err != nil {
			undo()
			return fmt.Errorf("couldn't put the new %s in place: %w", e.Name(), err)
		}
	}
	return nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// Clean removes what the last update left in the program's folder: the old
// program files, which can go once the old program has quit.
func Clean(dir string) {
	old, _ := filepath.Glob(filepath.Join(dir, "*.old"))
	for i := 0; i < 20 && len(old) > 0; i++ {
		var left []string
		for _, f := range old {
			if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
				left = append(left, f)
			}
		}
		old = left
		if len(old) > 0 {
			time.Sleep(500 * time.Millisecond)
		}
	}
}
