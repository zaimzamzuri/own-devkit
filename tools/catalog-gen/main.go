// catalog-gen writes internal/catalog/catalog.json: the newest Windows
// builds of each tool, from the projects' own release lists, each pinned to
// a SHA-256; and with -mac, internal/catalog/catalog-mac.json (see mac.go).
// Most projects publish one; for those that don't (Python's NuGet package,
// PostgreSQL's zip, Caddy's SHA-512 list), the file is downloaded once here
// and what it was is pinned.
//
//	go run ./tools/catalog-gen            (GITHUB_TOKEN helps with rate limits)
//	go run ./tools/catalog-gen -mac
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

var client = &http.Client{Timeout: 30 * time.Minute}

func get(url string) (*http.Response, error) {
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	req.Header.Set("User-Agent", "OWN-DevKit-catalog-gen (+https://github.com/zaimzamzuri/own-devkit)")
	if strings.HasPrefix(url, "https://api.github.com/") {
		if t := os.Getenv("GITHUB_TOKEN"); t != "" {
			req.Header.Set("Authorization", "Bearer "+t)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return resp, nil
}

func getJSON(url string, v any) {
	resp, err := get(url)
	must(err)
	defer resp.Body.Close()
	must(json.NewDecoder(resp.Body).Decode(v))
}

func getText(url string) string {
	resp, err := get(url)
	must(err)
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	must(err)
	return string(b)
}

// known is each download's SHA-256 and size from trusted earlier lists
// (-prev): the catalog in the repository, and the last signed one once its
// signature checks out. Every URL hashed here names its version (a GitHub
// release's tag, a version in the path), so the same URL is the same file,
// and a daily run downloads only what's new.
var known = map[string]struct {
	sum  string
	size int64
}{}

// prev is the tools of the first -prev list, for -tolerant.
var prev = map[string][]catalog.Build{}

// hashOf downloads a file once (cached by URL) and returns its SHA-256 and size.
func hashOf(url string) (string, int64) {
	if k, ok := known[url]; ok {
		return k.sum, k.size
	}
	cache := filepath.Join(os.TempDir(), "devkit-gen-cache")
	os.MkdirAll(cache, 0o755)
	key := sha256.Sum256([]byte(url))
	path := filepath.Join(cache, hex.EncodeToString(key[:8]))
	if b, err := os.ReadFile(path + ".sum"); err == nil {
		f := strings.Fields(string(b))
		n, _ := strconv.ParseInt(f[1], 10, 64)
		return f[0], n
	}
	fmt.Fprintf(os.Stderr, "  downloading %s to pin it\n", url)
	resp, err := get(url)
	must(err)
	defer resp.Body.Close()
	h := sha256.New()
	n, err := io.Copy(h, resp.Body)
	must(err)
	sum := hex.EncodeToString(h.Sum(nil))
	os.WriteFile(path+".sum", []byte(fmt.Sprintf("%s %d\n", sum, n)), 0o644)
	return sum, n
}

// hashFile is a file's SHA-256.
func hashFile(path string) string {
	f, err := os.Open(path)
	must(err)
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	must(err)
	return hex.EncodeToString(h.Sum(nil))
}

var hex64 = regexp.MustCompile(`\b[0-9A-Fa-f]{64}\b`)

// sumFrom finds a file's hash in a SHA256SUMS-style list.
func sumFrom(list, file string) string {
	sc := bufio.NewScanner(strings.NewReader(list))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) >= 2 && strings.TrimPrefix(f[len(f)-1], "*") == file && len(f[0]) == 64 {
			return strings.ToLower(f[0])
		}
	}
	// A file with only one hash in it is that file's (Deno's are PowerShell's
	// Get-FileHash output: "Hash : ABC...").
	if all := hex64.FindAllString(list, -1); len(all) == 1 {
		return strings.ToLower(all[0])
	}
	die("no hash for %s", file)
	return ""
}

type ghRelease struct {
	TagName string `json:"tag_name"`
	Body    string `json:"body"`
	Assets  []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Size   int64  `json:"size"`
		Digest string `json:"digest"` // sha256:..., which GitHub keeps for each file
	} `json:"assets"`
}

func github(repo string) ghRelease {
	var r ghRelease
	getJSON("https://api.github.com/repos/"+repo+"/releases/latest", &r)
	return r
}

func (r ghRelease) asset(name string) (string, int64) {
	for _, a := range r.Assets {
		if a.Name == name {
			return a.URL, a.Size
		}
	}
	die("release %s has no %s", r.TagName, name)
	return "", 0
}

func line(v string, parts int) string {
	p := strings.Split(v, ".")
	if len(p) > parts {
		p = p[:parts]
	}
	return strings.Join(p, ".")
}

// ---- each tool

func php() []catalog.Build {
	var rel map[string]map[string]any
	getJSON("https://windows.php.net/downloads/releases/releases.json", &rel)
	var out []catalog.Build
	nts := regexp.MustCompile(`^nts-vs\d+-x64$`)
	for minor, r := range rel {
		v, _ := r["version"].(string)
		if catalog.Less(minor, "8.1") || strings.ContainsAny(v, "-abRC") {
			continue // PHP 8.1 and newer, like Project OWN; no pre-releases
		}
		for k, x := range r {
			if !nts.MatchString(k) {
				continue
			}
			zip := x.(map[string]any)["zip"].(map[string]any)
			path := zip["path"].(string)
			out = append(out, catalog.Build{Version: v, Line: minor, Format: "zip", SHA256: zip["sha256"].(string),
				URL:     "https://windows.php.net/downloads/releases/" + path,
				Mirrors: []string{"https://windows.php.net/downloads/releases/archives/" + path}})
		}
	}
	return out
}

func node() []catalog.Build { return nodeFor("win-x64-zip", "-win-x64.zip", "zip") }

func nodeFor(listed, ending, format string) []catalog.Build {
	var idx []struct {
		Version string   `json:"version"`
		Files   []string `json:"files"`
		LTS     any      `json:"lts"`
	}
	getJSON("https://nodejs.org/dist/index.json", &idx)
	newest := map[int]string{}
	lts := map[int]bool{}
	for _, r := range idx {
		maj, _ := strconv.Atoi(strings.Split(strings.TrimPrefix(r.Version, "v"), ".")[0])
		if !contains(r.Files, listed) || strings.Contains(r.Version, "-") {
			continue
		}
		if _, ok := newest[maj]; !ok {
			newest[maj] = r.Version // index.json is newest first
		}
		if r.LTS != false {
			lts[maj] = true
		}
	}
	var majors []int
	for m := range newest {
		majors = append(majors, m)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(majors)))
	var pick []int
	for _, m := range majors {
		if lts[m] && len(pick) < 3 {
			pick = append(pick, m)
		}
	}
	if majors[0] > pick[0] {
		pick = append([]int{majors[0]}, pick...) // the current release too
	}
	var out []catalog.Build
	for _, m := range pick {
		v := newest[m]
		file := "node-" + v + ending
		out = append(out, catalog.Build{Version: strings.TrimPrefix(v, "v"), Line: strconv.Itoa(m), Format: format, Strip: 1,
			URL: "https://nodejs.org/dist/" + v + "/" + file, SHA256: sumFrom(getText("https://nodejs.org/dist/"+v+"/SHASUMS256.txt"), file)})
	}
	return out
}

func python() []catalog.Build {
	var idx struct {
		Versions []string `json:"versions"`
	}
	getJSON("https://api.nuget.org/v3-flatcontainer/python/index.json", &idx)
	newest := map[string]string{}
	for _, v := range idx.Versions {
		if strings.Contains(v, "-") {
			continue
		}
		l := line(v, 2)
		if cur, ok := newest[l]; !ok || catalog.Less(cur, v) {
			newest[l] = v
		}
	}
	var lines []string
	for l := range newest {
		lines = append(lines, l)
	}
	catalog.SortVersions(lines)
	var out []catalog.Build
	for _, l := range lines[:min(3, len(lines))] {
		v := newest[l]
		url := "https://api.nuget.org/v3-flatcontainer/python/" + v + "/python." + v + ".nupkg"
		sum, size := hashOf(url)
		out = append(out, catalog.Build{Version: v, Line: l, Format: "zip", Prefix: "tools/", URL: url, SHA256: sum, Size: size})
	}
	return out
}

func golang() []catalog.Build { return golangFor("windows", "amd64", ".zip", "zip") }

func golangFor(system, arch, ending, format string) []catalog.Build {
	var rel []struct {
		Version string `json:"version"`
		Stable  bool   `json:"stable"`
		Files   []struct {
			Filename, OS, Arch, SHA256, Kind string
			Size                             int64
		} `json:"files"`
	}
	getJSON("https://go.dev/dl/?mode=json", &rel)
	var out []catalog.Build
	for _, r := range rel {
		if !r.Stable || len(out) == 2 {
			continue
		}
		for _, f := range r.Files {
			if f.OS == system && f.Arch == arch && f.Kind == "archive" && strings.HasSuffix(f.Filename, ending) {
				v := strings.TrimPrefix(r.Version, "go")
				out = append(out, catalog.Build{Version: v, Line: line(v, 2), Format: format, Strip: 1, SHA256: f.SHA256, Size: f.Size,
					URL: "https://go.dev/dl/" + f.Filename})
			}
		}
	}
	return out
}

func java() []catalog.Build { return javaFor("windows", "x64", ".zip", "zip") }

func javaFor(system, arch, ending, format string) []catalog.Build {
	var out []catalog.Build
	for _, maj := range []string{"25", "21", "17"} {
		var a []struct {
			Binary struct {
				Package struct {
					Link, Checksum string
					Size           int64
				} `json:"package"`
			} `json:"binary"`
			Version struct {
				Semver string `json:"semver"`
			} `json:"version"`
			Name string `json:"release_name"` // jdk-25.0.5.1+2
		}
		getJSON("https://api.adoptium.net/v3/assets/latest/"+maj+"/hotspot?architecture="+arch+"&image_type=jdk&os="+system+"&vendor=eclipse", &a)
		for _, x := range a {
			if strings.HasSuffix(x.Binary.Package.Link, ending) {
				b := catalog.Build{Version: strings.Split(x.Version.Semver, "+")[0], Line: maj, Format: format, Strip: 1,
					URL: x.Binary.Package.Link, SHA256: x.Binary.Package.Checksum, Size: x.Binary.Package.Size}
				if system == "mac" { // a Mac bundle: the JDK is inside
					b.Strip, b.Prefix = 0, x.Name+"/Contents/Home/"
				}
				out = append(out, b)
				break
			}
		}
	}
	return out
}

func mariadb() []catalog.Build {
	var majors struct {
		Major []struct {
			ID      string `json:"release_id"`
			Status  string `json:"release_status"`
			Support string `json:"release_support_type"`
		} `json:"major_releases"`
	}
	getJSON("https://downloads.mariadb.org/rest-api/mariadb/", &majors)
	var out []catalog.Build
	for _, m := range majors.Major {
		if m.Status != "Stable" || !strings.Contains(m.Support, "Long Term") || len(out) == 2 {
			continue
		}
		var rel struct {
			Releases map[string]struct {
				Files []struct {
					Name     string `json:"file_name"`
					OS       string `json:"os"`
					URL      string `json:"file_download_url"`
					Checksum struct {
						SHA256 string `json:"sha256sum"`
					} `json:"checksum"`
				} `json:"files"`
			} `json:"releases"`
		}
		getJSON("https://downloads.mariadb.org/rest-api/mariadb/"+m.ID+"/latest/", &rel)
		for v, r := range rel.Releases {
			for _, f := range r.Files {
				if strings.HasSuffix(f.Name, "-winx64.zip") && !strings.Contains(f.Name, "debug") {
					// MariaDB's list writes http://, which OWN DevKit doesn't take from a signed list
					url := strings.Replace(f.URL, "http://", "https://", 1)
					out = append(out, catalog.Build{Version: v, Line: m.ID, Format: "zip", Strip: 1, URL: url, SHA256: f.Checksum.SHA256})
				}
			}
		}
	}
	return out
}

func postgres() []catalog.Build { return postgresFor("windows-x64") }

func postgresFor(system string) []catalog.Build {
	var vs []struct {
		Major       any  `json:"major"`
		LatestMinor any  `json:"latestMinor"`
		Supported   bool `json:"supported"`
	}
	getJSON("https://www.postgresql.org/versions.json", &vs)
	sort.Slice(vs, func(i, j int) bool { return catalog.Less(fmt.Sprint(vs[j].Major), fmt.Sprint(vs[i].Major)) })
	var out []catalog.Build
	for _, x := range vs {
		if !x.Supported || len(out) == 2 {
			continue
		}
		v := fmt.Sprintf("%v.%v", x.Major, x.LatestMinor)
		url := "https://get.enterprisedb.com/postgresql/postgresql-" + v + "-1-" + system + "-binaries.zip"
		sum, size := hashOf(url)
		out = append(out, catalog.Build{Version: v, Line: fmt.Sprint(x.Major), Format: "zip", Strip: 1, URL: url, SHA256: sum, Size: size})
	}
	return out
}

func composer() []catalog.Build {
	var vs struct {
		Stable []struct{ Version string } `json:"stable"`
	}
	getJSON("https://getcomposer.org/versions", &vs)
	v := vs.Stable[0].Version
	url := "https://getcomposer.org/download/" + v + "/composer.phar"
	return []catalog.Build{{Version: v, Line: line(v, 1), Format: "file", File: "composer.phar", URL: url,
		SHA256: strings.Fields(getText(url + ".sha256sum"))[0]}}
}

func bun() []catalog.Build {
	r := github("oven-sh/bun")
	url, size := r.asset("bun-windows-x64.zip")
	sums, _ := r.asset("SHASUMS256.txt")
	v := strings.TrimPrefix(r.TagName, "bun-v")
	return []catalog.Build{{Version: v, Line: line(v, 1), Format: "zip", Strip: 1, URL: url, Size: size, SHA256: sumFrom(getText(sums), "bun-windows-x64.zip")}}
}

func deno() []catalog.Build {
	r := github("denoland/deno")
	url, size := r.asset("deno-x86_64-pc-windows-msvc.zip")
	sum, _ := r.asset("deno-x86_64-pc-windows-msvc.zip.sha256sum")
	v := strings.TrimPrefix(r.TagName, "v")
	return []catalog.Build{{Version: v, Line: line(v, 1), Format: "zip", URL: url, Size: size, SHA256: sumFrom(getText(sum), "deno-x86_64-pc-windows-msvc.zip")}}
}

func mailpit() []catalog.Build {
	r := github("axllent/mailpit")
	url, _ := r.asset("mailpit-windows-amd64.zip")
	sum, size := hashOf(url) // not every release has a checksums.txt
	v := strings.TrimPrefix(r.TagName, "v")
	return []catalog.Build{{Version: v, Line: line(v, 1), Format: "zip", URL: url, Size: size, SHA256: sum}}
}

func caddy() []catalog.Build {
	r := github("caddyserver/caddy")
	v := strings.TrimPrefix(r.TagName, "v")
	url, _ := r.asset("caddy_" + v + "_windows_amd64.zip")
	sum, size := hashOf(url) // Caddy publishes SHA-512 sums
	return []catalog.Build{{Version: v, Line: line(v, 1), Format: "zip", URL: url, Size: size, SHA256: sum}}
}

// restic keeps backups: only what changed, encrypted.
func restic() []catalog.Build {
	r := github("restic/restic")
	v := strings.TrimPrefix(r.TagName, "v")
	name := "restic_" + v + "_windows_amd64.zip"
	url, size := r.asset(name)
	sums, _ := r.asset("SHA256SUMS")
	return []catalog.Build{{Version: v, Line: line(v, 2), Format: "zip", URL: url, Size: size, SHA256: sumFrom(getText(sums), name)}}
}

// cloudflared makes public links (Cloudflare quick tunnels).
func cloudflared() []catalog.Build {
	r := github("cloudflare/cloudflared")
	url, size := r.asset("cloudflared-windows-amd64.exe")
	sum := ""
	if h := regexp.MustCompile(`cloudflared-windows-amd64.exe:s*([0-9a-fA-F]{64})`).FindStringSubmatch(r.Body); h != nil {
		sum = strings.ToLower(h[1])
	} else {
		sum, _ = hashOf(url)
	}
	return []catalog.Build{{Version: r.TagName, Line: line(r.TagName, 1), Format: "file", File: "cloudflared.exe", URL: url, Size: size, SHA256: sum}}
}

// ---- editors

func vscode() []catalog.Build {
	var r struct {
		URL     string `json:"url"`
		Version string `json:"productVersion"`
		SHA256  string `json:"sha256hash"`
	}
	getJSON("https://update.code.visualstudio.com/api/update/win32-x64-archive/stable/latest", &r)
	return []catalog.Build{{Version: r.Version, Line: line(r.Version, 2), Format: "zip", URL: r.URL, SHA256: r.SHA256}}
}

func vscodium() []catalog.Build {
	r := github("VSCodium/vscodium")
	name := "VSCodium-win32-x64-" + r.TagName + ".zip"
	url, size := r.asset(name)
	sum, _ := r.asset(name + ".sha256")
	return []catalog.Build{{Version: r.TagName, Line: line(r.TagName, 2), Format: "zip", URL: url, Size: size, SHA256: sumFrom(getText(sum), name)}}
}

func sublime() []catalog.Build {
	page := getText("https://www.sublimetext.com/download_thanks?target=win-x64")
	m := regexp.MustCompile(`https://download\.sublimetext\.com/sublime_text_build_(\d+)_x64\.zip`).FindStringSubmatch(page)
	if m == nil {
		die("sublime: no download link on its page")
	}
	sum, size := hashOf(m[0]) // no published hash
	return []catalog.Build{{Version: m[1], Line: m[1][:1], Format: "zip", URL: m[0], Size: size, SHA256: sum}}
}

func notepadpp() []catalog.Build {
	r := github("notepad-plus-plus/notepad-plus-plus")
	v := strings.TrimPrefix(r.TagName, "v")
	name := "npp." + v + ".portable.x64.zip"
	url, size := r.asset(name)
	sums, _ := r.asset("npp." + v + ".checksums.sha256")
	return []catalog.Build{{Version: v, Line: line(v, 1), Format: "zip", URL: url, Size: size, SHA256: sumFrom(getText(sums), name)}}
}

func neovim() []catalog.Build {
	r := github("neovim/neovim")
	url, _ := r.asset("nvim-win64.zip")
	sum, size := hashOf(url)
	v := strings.TrimPrefix(r.TagName, "v")
	return []catalog.Build{{Version: v, Line: line(v, 2), Format: "zip", Strip: 1, URL: url, Size: size, SHA256: sum}}
}

// jetbrains is one JetBrains IDE's newest release, from JetBrains' own list.
func jetbrains(code string) []catalog.Build {
	var r map[string][]struct {
		Version   string `json:"version"`
		Downloads map[string]struct {
			Link     string `json:"link"`
			Size     int64  `json:"size"`
			Checksum string `json:"checksumLink"`
		} `json:"downloads"`
	}
	getJSON("https://data.services.jetbrains.com/products/releases?code="+code+"&latest=true&type=release", &r)
	if len(r[code]) == 0 {
		return nil
	}
	x := r[code][0]
	z, ok := x.Downloads["windowsZip"]
	if !ok {
		return nil
	}
	return []catalog.Build{{Version: x.Version, Line: line(x.Version, 2), Format: "zip", URL: z.Link, Size: z.Size,
		SHA256: strings.ToLower(strings.Fields(getText(z.Checksum))[0])}}
}

func git() []catalog.Build {
	r := github("git-for-windows/git")
	m := regexp.MustCompile(`^MinGit-([0-9.]+)-64-bit\.zip$`)
	for _, a := range r.Assets {
		if v := m.FindStringSubmatch(a.Name); v != nil {
			sum := ""
			// the release notes list each file's SHA-256
			if h := regexp.MustCompile(regexp.QuoteMeta(a.Name) + `\s*\|\s*([0-9a-fA-F]{64})`).FindStringSubmatch(r.Body); h != nil {
				sum = strings.ToLower(h[1])
			} else {
				sum, _ = hashOf(a.URL)
			}
			return []catalog.Build{{Version: v[1], Line: line(v[1], 1), Format: "zip", URL: a.URL, Size: a.Size, SHA256: sum}}
		}
	}
	die("git: no MinGit in %s", r.TagName)
	return nil
}

// ---- the catalog

// ---- databases' companions: a cache, SQLite's command line, and two
// database browsers that OWN DevKit serves at NAME.localhost

func adminer() []catalog.Build {
	r := github("vrana/adminer")
	v := strings.TrimPrefix(r.TagName, "v")
	url, _ := r.asset("adminer-" + v + "-en.php")
	sum, size := hashOf(url) // no checksums published
	return []catalog.Build{{Version: v, Line: line(v, 1), Format: "file", File: "adminer.php", URL: url, Size: size, SHA256: sum}}
}

// maxPHPLine is the newest PHP line a constraint such as ">=7.2,<8.4"
// allows ("8.3"), or "" when it allows any.
func maxPHPLine(c string) string {
	for _, part := range strings.Split(c, ",") {
		part = strings.TrimSpace(part)
		if v, ok := strings.CutPrefix(part, "<="); ok {
			return line(strings.TrimSpace(v), 2)
		}
		if v, ok := strings.CutPrefix(part, "<"); ok {
			p := strings.Split(strings.TrimSpace(v), ".")
			if len(p) >= 2 {
				major, _ := strconv.Atoi(p[0])
				minor, err := strconv.Atoi(p[1])
				if err == nil && minor > 0 {
					return fmt.Sprintf("%d.%d", major, minor-1)
				}
			}
		}
	}
	return ""
}

func phpmyadmin() []catalog.Build {
	var vj struct {
		Version  string `json:"version"`
		Releases []struct {
			Version string `json:"version"`
			PHP     string `json:"php_versions"`
		} `json:"releases"`
	}
	getJSON("https://www.phpmyadmin.net/home_page/version.json", &vj)
	v, php := vj.Version, ""
	for _, r := range vj.Releases {
		if r.Version == v {
			php = maxPHPLine(r.PHP)
		}
	}
	name := "phpMyAdmin-" + v + "-english.zip"
	url := "https://files.phpmyadmin.net/phpMyAdmin/" + v + "/" + name
	return []catalog.Build{{Version: v, Line: line(v, 2), Format: "zip", Strip: 1, URL: url, SHA256: sumFrom(getText(url+".sha256"), name), PHP: php}}
}

// dotnetChannel is the .NET line Garnet's Windows build is made for (its
// zip's net10.0 folder): that build needs the runtime, it doesn't bring it.
const dotnetChannel = "10.0"

// dotnet is Microsoft's .NET runtime, from its own release list.
func dotnet() []catalog.Build { return dotnetFor("dotnet-runtime-win-x64.zip", "zip") }

func dotnetFor(file, format string) []catalog.Build {
	var rel struct {
		Releases []struct {
			Runtime *struct {
				Version string `json:"version"`
				Files   []struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				} `json:"files"`
			} `json:"runtime"`
		} `json:"releases"`
	}
	getJSON("https://builds.dotnet.microsoft.com/dotnet/release-metadata/"+dotnetChannel+"/releases.json", &rel)
	for _, r := range rel.Releases {
		if r.Runtime == nil {
			continue
		}
		for _, f := range r.Runtime.Files {
			if f.Name == file {
				sum, size := hashOf(f.URL) // Microsoft publishes SHA-512
				return []catalog.Build{{Version: r.Runtime.Version, Line: dotnetChannel, Format: format, URL: f.URL, Size: size, SHA256: sum}}
			}
		}
	}
	die(".NET %s: no %s", dotnetChannel, file)
	return nil
}

func garnet() []catalog.Build {
	r := github("microsoft/garnet")
	v := strings.TrimPrefix(r.TagName, "v")
	url, _ := r.asset("win-x64-based-readytorun.zip")
	sum, size := hashOf(url) // no checksums published
	// it runs on the .NET runtime (the dotnet tool), which the kit adds with it
	return []catalog.Build{{Version: v, Line: line(v, 1), Format: "zip", Strip: 1, URL: url, Size: size, SHA256: sum}}
}

func sqlite() []catalog.Build { return sqliteFor("win-x64") }

func sqliteFor(system string) []catalog.Build {
	re := regexp.MustCompile(`PRODUCT,([0-9.]+),([0-9]{4}/sqlite-tools-` + system + `-[0-9]+\.zip),([0-9]+),`)
	m := re.FindStringSubmatch(getText("https://sqlite.org/download.html"))
	if m == nil {
		die("sqlite.org: no %s tools zip in the download list", system)
	}
	url := "https://sqlite.org/" + m[2]
	sum, size := hashOf(url) // sqlite.org publishes SHA3-256
	return []catalog.Build{{Version: m[1], Line: line(m[1], 1), Format: "zip", URL: url, Size: size, SHA256: sum}}
}

// sevenzip is 7-Zip's small extractor, for downloads that come as .7z.
func sevenzip() []catalog.Build {
	r := github("ip7z/7zip")
	v := r.TagName
	url, size := r.asset("7zr.exe")
	sum, _ := hashOf(url) // 7-Zip publishes no checksum list
	return []catalog.Build{{Version: v, Line: line(v, 1), Format: "file", File: "7zr.exe", URL: url, Size: size, SHA256: sum}}
}

// ruby is RubyInstaller's builds, the Windows Ruby the Ruby community
// uses: the newest of each line it still makes.
func ruby() []catalog.Build {
	var rels []ghRelease
	getJSON("https://api.github.com/repos/oneclick/rubyinstaller2/releases?per_page=40", &rels)
	seen := map[string]bool{}
	var out []catalog.Build
	re := regexp.MustCompile(`^RubyInstaller-(\d+\.\d+)\.(\d+)-(\d+)$`)
	for _, r := range rels {
		m := re.FindStringSubmatch(r.TagName)
		if m == nil || seen[m[1]] || len(out) == 2 {
			continue
		}
		seen[m[1]] = true
		v := m[1] + "." + m[2]
		url, size := r.asset("rubyinstaller-" + v + "-" + m[3] + "-x64.7z")
		sum, _ := hashOf(url) // signed (.asc), with no SHA-256 list
		out = append(out, catalog.Build{Version: v, Line: m[1], Format: "7z", Strip: 1, URL: url, Size: size, SHA256: sum})
	}
	return out
}

// msys2 is MSYS2's base system, from its own releases on GitHub, with the
// SHA-256 GitHub keeps for the file (MSYS2 publishes one beside it too).
// It comes as .tar.xz, which OWN DevKit unpacks itself.
func msys2() []catalog.Build {
	var rels []ghRelease
	getJSON("https://api.github.com/repos/msys2/msys2-installer/releases?per_page=10", &rels)
	var r ghRelease
	for _, x := range rels { // the newest dated release, not the nightly
		if regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`).MatchString(x.TagName) && x.TagName > r.TagName {
			r = x
		}
	}
	day := strings.ReplaceAll(r.TagName, "-", "") // 2026-11-20
	name := "msys2-base-x86_64-" + day + ".tar.xz"
	for _, a := range r.Assets {
		if a.Name == name {
			sum := strings.TrimPrefix(a.Digest, "sha256:")
			if len(sum) != 64 {
				sum = strings.Fields(getText(a.URL + ".sha256"))[0]
			}
			v := strings.ReplaceAll(r.TagName, "-", ".")
			return []catalog.Build{{Version: v, Line: line(v, 1), Format: "tar.xz", Strip: 1, URL: a.URL, Size: a.Size, SHA256: sum}}
		}
	}
	die("MSYS2 release %s has no %s", r.TagName, name)
	return nil
}

// mysql is Oracle's MySQL, its long-term-support lines, from its own
// download site (the version from the server's tags on GitHub).
func mysql() []catalog.Build { return mysqlFor("zip", "winx64.zip") }

// mysqlFor tries each ending in turn: the first there is.
func mysqlFor(format string, endings ...string) []catalog.Build {
	var out []catalog.Build
	for _, l := range []string{"8.4", "9.7"} {
		var refs []struct {
			Ref string `json:"ref"`
		}
		getJSON("https://api.github.com/repos/mysql/mysql-server/git/matching-refs/tags/mysql-"+l+".", &refs)
		best := ""
		for _, r := range refs {
			v := strings.TrimPrefix(r.Ref, "refs/tags/mysql-")
			if strings.Count(v, ".") == 2 && (best == "" || catalog.Less(best, v)) { // 8.4.13, not 8.4.13.1
				best = v
			}
		}
		if best == "" {
			continue
		}
		url := ""
		for i, e := range endings {
			url = "https://cdn.mysql.com/Downloads/MySQL-" + l + "/mysql-" + best + "-" + e
			if _, ok := known[url]; ok || i == len(endings)-1 || there(url) {
				break
			}
		}
		sum, size := hashOf(url) // MySQL publishes MD5 only
		out = append(out, catalog.Build{Version: best, Line: l, Format: format, Strip: 1, URL: url, Size: size, SHA256: sum})
	}
	return out
}

// there says whether a file is on its server.
func there(url string) bool {
	resp, err := client.Head(url)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == 200
}

var xdebugRe = regexp.MustCompile(`SHA256:&nbsp;([0-9a-f]{64})" href='/files/(php_xdebug-(\d+\.\d+\.\d+)-(\d+\.\d+)-nts-vs\d+-x86_64\.dll)'`)

// xdebug is Xdebug's own Windows builds, one per PHP line (non-thread-safe,
// x64, as the kit's PHP), the newest stable release each, with the
// SHA-256 xdebug.org publishes beside it.
func xdebug() []catalog.Build {
	best := map[string][]string{} // PHP line: version, file, sum
	for _, m := range xdebugRe.FindAllStringSubmatch(getText("https://xdebug.org/download"), -1) {
		if cur, ok := best[m[4]]; !ok || catalog.Less(cur[0], m[3]) {
			best[m[4]] = []string{m[3], m[2], m[1]}
		}
	}
	var out []catalog.Build
	for l, b := range best {
		if catalog.Less(l, "8.1") {
			continue
		}
		out = append(out, catalog.Build{Version: b[0] + "-php" + l, Line: l, Format: "file", File: "php_xdebug.dll", URL: "https://xdebug.org/files/" + b[1], SHA256: b[2]})
	}
	return out
}

var apacheRe = regexp.MustCompile(`/download/(VS\d+)/binaries/(httpd-(2\.4\.\d+)-\d+-[Ww]in64-VS\d+\.zip)"`)

// apache is Apache Lounge's Windows build of the Apache HTTP Server, the
// one the Apache project points Windows people to, with its SHA-256.
func apache() []catalog.Build {
	m := apacheRe.FindStringSubmatch(getText("https://www.apachelounge.com/download/"))
	if m == nil {
		die("apachelounge.com: no Win64 httpd zip on the download page")
	}
	url := "https://www.apachelounge.com/download/" + m[1] + "/binaries/" + m[2]
	sum := regexp.MustCompile(`SHA256-Checksum for: ` + regexp.QuoteMeta(m[2]) + `:\s*([0-9A-Fa-f]{64})`).FindStringSubmatch(getText(url + ".txt"))
	if sum == nil {
		die("apachelounge.com: no SHA-256 for %s", m[2])
	}
	return []catalog.Build{{Version: m[3], Line: "2.4", Format: "zip", Strip: 1, URL: url, SHA256: strings.ToLower(sum[1])}}
}

// extras are the tools added since v0.7, in order, after PostgreSQL; with
// -only they're fetched alone and put into the catalog there is.
var extras = []struct {
	name string
	tool func() catalog.Tool
}{
	{"ruby", func() catalog.Tool {
		return catalog.Tool{Name: "ruby", Title: "Ruby", Kind: "language", License: "Ruby or BSD-2-Clause", Homepage: "https://rubyinstaller.org",
			Description: "Ruby from RubyInstaller, the Windows build the Ruby community uses, with gem and Bundler. For Rails, Sinatra and any Rack app. Gems with C code in them are compiled with MSYS2, which OWN DevKit adds for the Ruby projects that need it.",
			Bin:         []string{"bin"}, Versions: vers("ruby", ruby)}
	}},
	{"msys2", func() catalog.Tool {
		return catalog.Tool{Name: "msys2", Title: "MSYS2", Kind: "tool", License: "BSD-3-Clause, and each package its own", Homepage: "https://www.msys2.org",
			Description: "The compilers and build tools Ruby's gems with C code in them are built with (Rails' puma, bootsnap and more), set up as RubyInstaller's ridk install does: MSYS2's UCRT64 GCC, make and friends. Ruby finds it in the kit; it isn't put on PATH.",
			Bin:         []string{}, Versions: vers("msys2", msys2)}
	}},
	{"mysql", func() catalog.Tool {
		return catalog.Tool{Name: "mysql", Title: "MySQL", Kind: "database", License: "GPL-2.0", Homepage: "https://dev.mysql.com",
			Description: "Oracle's MySQL, for apps that need MySQL itself rather than MariaDB. User root, no password, on this PC only. On 3306 like MariaDB: give one of them another port to run both.",
			Bin:         []string{"bin"}, Service: &catalog.Service{Port: 3306, Note: "Host 127.0.0.1, port {port}, user root, no password"}, Versions: vers("mysql", mysql)}
	}},
	{"xdebug", func() catalog.Tool {
		return catalog.Tool{Name: "xdebug", Title: "Xdebug", Kind: "tool", License: "Xdebug License", Homepage: "https://xdebug.org", Needs: []string{"php"},
			Description: "PHP's step debugger. Turned on for a PHP version (in My kit, or a project's Run tab), every request stops at your breakpoints in whatever listens on port 9003, such as VS Code's PHP Debug.",
			Bin:         []string{}, Versions: vers("xdebug", xdebug)}
	}},
	{"apache", func() catalog.Tool {
		return catalog.Tool{Name: "apache", Title: "Apache", Kind: "server", License: "Apache-2.0", Homepage: "https://httpd.apache.org",
			Description: "The Apache HTTP Server, Apache Lounge's Windows build. Turned on in Settings, it serves PHP projects so their .htaccess rules work (WordPress permalinks, older PHP apps), with Caddy still in front for NAME.localhost, HTTPS and sharing. Needs Microsoft's Visual C++ runtime, as PHP does.",
			Bin:         []string{}, Versions: vers("apache", apache)}
	}},
	{"7zip", func() catalog.Tool {
		return catalog.Tool{Name: "7zip", Title: "7-Zip extractor", Kind: "tool", License: "LGPL-2.1", Homepage: "https://7-zip.org",
			Description: "7-Zip's small extractor (7zr), for downloads that come as .7z, such as Ruby. Fetched when one needs it.",
			Bin:         []string{}, Versions: vers("7zip", sevenzip)}
	}},
	{"dotnet", func() catalog.Tool {
		return catalog.Tool{Name: "dotnet", Title: ".NET Runtime", Kind: "tool", License: "MIT", Homepage: "https://dotnet.microsoft.com",
			Description: "Microsoft's .NET runtime, which .NET apps such as Garnet run on. It's added with them, stays in the kit, and changes nothing on the PC.",
			Bin:         []string{}, Versions: vers("dotnet", dotnet)}
	}},
	{"garnet", func() catalog.Tool {
		return catalog.Tool{Name: "garnet", Title: "Garnet", Kind: "database", License: "MIT", Homepage: "https://microsoft.github.io/garnet/",
			Description: "Microsoft's Redis-compatible cache store: Redis clients, and Laravel's cache, queues and sessions, talk to it as to Redis. On this PC only, kept in memory.",
			Bin:         []string{}, Needs: []string{"dotnet"}, Service: &catalog.Service{Port: 6379, Note: "Host 127.0.0.1, port {port}, no password (Redis' protocol)"}, Versions: vers("garnet", garnet)}
	}},
	{"sqlite", func() catalog.Tool {
		return catalog.Tool{Name: "sqlite", Title: "SQLite", Kind: "database", License: "Public domain", Homepage: "https://sqlite.org",
			Description: "SQLite's command line (sqlite3), to open and query SQLite databases. PHP and Python have SQLite built in already.",
			Bin:         []string{""}, Versions: vers("sqlite", sqlite)}
	}},
	{"adminer", func() catalog.Tool {
		return catalog.Tool{Name: "adminer", Title: "Adminer", Kind: "tool", License: "Apache-2.0 or GPL-2.0", Homepage: "https://www.adminer.org", Needs: []string{"php"},
			Description: "A database browser in one PHP file, for MariaDB, PostgreSQL and SQLite. OWN DevKit serves it at adminer.localhost, signed in to the kit's databases.",
			Bin:         []string{}, Versions: vers("adminer", adminer)}
	}},
	{"phpmyadmin", func() catalog.Tool {
		return catalog.Tool{Name: "phpmyadmin", Title: "phpMyAdmin", Kind: "tool", License: "GPL-2.0", Homepage: "https://www.phpmyadmin.net", Needs: []string{"php"},
			Description: "The classic MariaDB and MySQL manager. OWN DevKit serves it at phpmyadmin.localhost, signed in to the kit's MariaDB, on the newest PHP it supports.",
			Bin:         []string{}, Versions: vers("phpmyadmin", phpmyadmin)}
	}},
	{"wpcli", func() catalog.Tool {
		return catalog.Tool{Name: "wpcli", Title: "WP-CLI", Kind: "tool", License: "MIT", Homepage: "https://wp-cli.org", Needs: []string{"php"},
			Description: "WordPress's command line: wp, in a project's terminal. OWN DevKit uses it too, to move a WordPress site's database to and from your server: it changes the site's address everywhere in the database, PHP's serialized settings included.",
			Bin:         []string{""}, Versions: wpcli()}
	}},
}

// wpcli is WP-CLI's phar from its GitHub releases, with the SHA-256 it
// publishes beside it.
func wpcli() []catalog.Build {
	r := github("wp-cli/wp-cli")
	v := strings.TrimPrefix(r.TagName, "v")
	name := "wp-cli-" + v + ".phar"
	for _, a := range r.Assets {
		if a.Name == name {
			sum := strings.TrimPrefix(a.Digest, "sha256:")
			if len(sum) != 64 {
				sum = strings.Fields(getText(a.URL + ".sha256"))[0]
			}
			return []catalog.Build{{Version: v, Line: line(v, 1), Format: "file", File: "wp-cli.phar", URL: a.URL, Size: a.Size, SHA256: sum}}
		}
	}
	die("WP-CLI release %s has no %s", r.TagName, name)
	return nil
}

// addExtras puts the extras (all, or the ones named) into a catalog's
// tools: in place of an older entry, or after PostgreSQL.
func addExtras(tools []catalog.Tool, names map[string]bool) []catalog.Tool {
	at := len(tools)
	for i, t := range tools {
		if t.Name == "postgresql" {
			at = i + 1
		}
	}
	for _, x := range extras {
		if names != nil && !names[x.name] {
			continue
		}
		t := x.tool()
		replaced := false
		for i := range tools {
			if tools[i].Name == t.Name {
				tools[i], replaced = t, true
			}
		}
		if !replaced {
			tools = append(tools[:at], append([]catalog.Tool{t}, tools[at:]...)...)
			at++
		} else {
			for i := range tools {
				if tools[i].Name == t.Name {
					at = i + 1
				}
			}
		}
	}
	return tools
}

// outPath is where the list is written.
var outPath = flag.String("out", winList, "where to write the list")

const (
	winList = "internal/catalog/catalog.json"
	macList = "internal/catalog/catalog-mac.json"
)

func main() {
	defer func() {
		if r := recover(); r != nil {
			if msg, ok := r.(fatal); ok {
				fmt.Fprintln(os.Stderr, "catalog-gen:", string(msg))
				os.Exit(1)
			}
			panic(r)
		}
	}()
	only := flag.String("only", "", "fetch only these tools (comma-separated) and put them into the catalog.json there is, leaving the others as they are")
	prevLists := flag.String("prev", "", "trusted earlier lists (comma-separated): their SHA-256s are reused for the same URLs, and with -tolerant their versions stand in for a tool whose source fails")
	flag.BoolVar(&tolerant, "tolerant", false, "keep a tool's earlier versions (from the first -prev list) when its source fails")
	check := flag.String("verify", "", "check a signed list (FILE and FILE.sig) as OWN DevKit would, and show what it changes")
	mac := flag.Bool("mac", false, "write the Mac's list, internal/catalog/catalog-mac.json")
	flag.StringVar(&ownDir, "own-builds", "", "with -mac: a folder with PHP and MariaDB builds that aren't on their releases yet")
	flag.Parse()
	if *check != "" {
		verify(*check)
		return
	}
	usePrev(*prevLists)
	if *mac {
		if *outPath == winList {
			*outPath = macList
		}
		write(macCatalog())
		return
	}
	if *only != "" {
		names := map[string]bool{}
		for _, n := range strings.Split(*only, ",") {
			names[strings.TrimSpace(n)] = true
		}
		var cur catalog.Catalog
		b, err := os.ReadFile(winList)
		must(err)
		must(json.Unmarshal(b, &cur))
		cur.Tools = addExtras(cur.Tools, names)
		cur.Generated = time.Now().UTC().Format(time.RFC3339)
		write(cur)
		return
	}
	tools := []catalog.Tool{
		{Name: "php", Title: "PHP", Kind: "language", License: "PHP License", Homepage: "https://windows.php.net",
			Description: "For WordPress, Laravel and any PHP app. Comes with php.ini set up for development and the usual extensions on (curl, mbstring, openssl, pdo_mysql, mysqli, pdo_pgsql, sqlite3, intl, gd, zip, fileinfo, sodium).",
			Bin:         []string{""}, Versions: vers("php", php)},
		{Name: "composer", Title: "Composer", Kind: "tool", License: "MIT", Homepage: "https://getcomposer.org", Needs: []string{"php"},
			Description: "PHP's package manager.", Bin: []string{""}, Versions: vers("composer", composer)},
		{Name: "node", Title: "Node.js", Kind: "language", License: "MIT", Homepage: "https://nodejs.org",
			Description: "JavaScript on the server, with npm and npx. The long-term-support lines and the current one.",
			Bin:         []string{""}, Versions: vers("node", node)},
		{Name: "bun", Title: "Bun", Kind: "language", License: "MIT", Homepage: "https://bun.sh",
			Description: "A fast JavaScript and TypeScript runtime, package manager and test runner.", Bin: []string{""}, Versions: vers("bun", bun)},
		{Name: "deno", Title: "Deno", Kind: "language", License: "MIT", Homepage: "https://deno.com",
			Description: "TypeScript and JavaScript, secure by default.", Bin: []string{""}, Versions: vers("deno", deno)},
		{Name: "python", Title: "Python", Kind: "language", License: "PSF", Homepage: "https://www.python.org",
			Description: "With pip. Each version is a full Python, from the Python project's own NuGet package.",
			Bin:         []string{"", "Scripts"}, Versions: vers("python", python)},
		{Name: "go", Title: "Go", Kind: "language", License: "BSD-3-Clause", Homepage: "https://go.dev",
			Description: "The Go toolchain.", Bin: []string{"bin"}, Versions: vers("go", golang)},
		{Name: "java", Title: "Java (Temurin)", Kind: "language", License: "GPL-2.0 with Classpath Exception", Homepage: "https://adoptium.net",
			Description: "The Eclipse Temurin JDK, long-term-support versions.", Bin: []string{"bin"}, Versions: vers("java", java)},
		{Name: "mariadb", Title: "MariaDB", Kind: "database", License: "GPL-2.0", Homepage: "https://mariadb.org",
			Description: "The MySQL-compatible database. User root, no password, on this PC only.",
			Bin:         []string{"bin"}, Service: &catalog.Service{Port: 3306, Note: "Host 127.0.0.1, port {port}, user root, no password"}, Versions: vers("mariadb", mariadb)},
		{Name: "postgresql", Title: "PostgreSQL", Kind: "database", License: "PostgreSQL", Homepage: "https://www.postgresql.org",
			Description: "The advanced open-source database. User postgres, no password, on this PC only.",
			Bin:         []string{"bin"}, Service: &catalog.Service{Port: 5432, Note: "Host 127.0.0.1, port {port}, user postgres, no password"}, Versions: vers("postgresql", postgres)},
		{Name: "mailpit", Title: "Mailpit", Kind: "server", License: "MIT", Homepage: "https://mailpit.axllent.org",
			Description: "Catches every email your apps send, in an inbox in your browser, so nothing reaches real people.",
			Bin:         []string{""}, Service: &catalog.Service{Port: 1025, UI: "http://127.0.0.1:{inbox}", Note: "SMTP on 127.0.0.1:{port}, no login; the inbox at http://127.0.0.1:{inbox}"}, Versions: vers("mailpit", mailpit)},
		{Name: "git", Title: "Git", Kind: "tool", License: "GPL-2.0", Homepage: "https://gitforwindows.org",
			Description: "Git for Windows (MinGit, the part apps bundle). In a portable kit, your name, email and settings stay in the kit.",
			Bin:         []string{"cmd"}, Versions: vers("git", git)},
		{Name: "cloudflared", Title: "cloudflared", Kind: "tool", License: "Apache-2.0", Homepage: "https://github.com/cloudflare/cloudflared",
			Description: "Cloudflare's tunnel, for a project's public link: no account, no router settings. Installed when you first share a project publicly.",
			Bin:         []string{""}, Versions: vers("cloudflared", cloudflared)},
		{Name: "restic", Title: "restic", Kind: "tool", License: "BSD-2-Clause", Homepage: "https://restic.net",
			Description: "Backups that keep only what changed, encrypted. OWN DevKit's backups use it; it's fetched the first time you turn them on.",
			Bin:         []string{""}, Versions: vers("restic", restic)},
		{Name: "caddy", Title: "Caddy", Kind: "server", License: "Apache-2.0", Homepage: "https://caddyserver.com",
			Description: "Optional web server: serves each folder in your projects folder at http://NAME.localhost, with PHP. Skip it if you use each framework's own dev server.",
			Bin:         []string{""}, Service: &catalog.Service{Port: 80, UI: "http://localhost", Note: "Each project at http://NAME.localhost (port {port})"}, Versions: vers("caddy", caddy)},
	}
	// Editors and IDEs, kept portable: settings and extensions stay in the kit.
	editors := []catalog.Tool{
		{Name: "vscode", Title: "VS Code", Kind: "editor", License: "Microsoft Software License (free)", Homepage: "https://code.visualstudio.com",
			Description: "Microsoft's editor, in portable mode: your extensions, settings and keyboard shortcuts stay in the kit, and move along when you change version.",
			Bin:         []string{"bin"}, Editor: &catalog.Editor{Exe: "Code.exe", Data: "data"}, Versions: vers("vscode", vscode)},
		{Name: "vscodium", Title: "VSCodium", Kind: "editor", License: "MIT", Homepage: "https://vscodium.com",
			Description: "VS Code built from its open-source code, without Microsoft's telemetry; extensions come from Open VSX. Portable, like VS Code.",
			Bin:         []string{"bin"}, Editor: &catalog.Editor{Exe: "VSCodium.exe", Data: "data"}, Versions: vers("vscodium", vscodium)},
		{Name: "sublime", Title: "Sublime Text", Kind: "editor", License: "Proprietary (free to evaluate)", Homepage: "https://www.sublimetext.com",
			Description: "Fast and light. The portable build keeps its packages and settings in its Data folder, which moves along when you change version.",
			Bin:         []string{""}, Editor: &catalog.Editor{Exe: "sublime_text.exe", Data: "Data"}, Versions: vers("sublime", sublime)},
		{Name: "notepadpp", Title: "Notepad++", Kind: "editor", License: "GPL-3.0", Homepage: "https://notepad-plus-plus.org",
			Description: "The classic Windows editor, portable build: settings and plugins stay in its folder.",
			Bin:         []string{""}, Editor: &catalog.Editor{Exe: "notepad++.exe"}, Versions: vers("notepadpp", notepadpp)},
		{Name: "neovim", Title: "Neovim", Kind: "editor", License: "Apache-2.0 and Vim", Homepage: "https://neovim.io",
			Description: "Vim, extended. Your init.lua and plugins stay in the kit (OWN DevKit's terminals point Neovim there).",
			Bin:         []string{"bin"}, Editor: &catalog.Editor{Exe: "bin/nvim.exe", Terminal: true}, Versions: vers("neovim", neovim)},
	}
	for _, jb := range []struct{ code, name, title, exe, desc string }{
		{"PS", "phpstorm", "PhpStorm", "phpstorm64.exe", "JetBrains' PHP IDE. Needs a JetBrains licence (30-day trial)."},
		{"WS", "webstorm", "WebStorm", "webstorm64.exe", "JetBrains' JavaScript and TypeScript IDE. Free for non-commercial use."},
		{"PCP", "pycharm", "PyCharm", "pycharm64.exe", "JetBrains' Python IDE."},
		{"IIU", "intellij", "IntelliJ IDEA", "idea64.exe", "JetBrains' Java and Kotlin IDE."},
		{"GO", "goland", "GoLand", "goland64.exe", "JetBrains' Go IDE. Needs a JetBrains licence (30-day trial)."},
	} {
		v := vers(jb.name, func() []catalog.Build { return jetbrains(jb.code) })
		if len(v) == 0 {
			fmt.Fprintf(os.Stderr, "  %s: no Windows zip, left out\n", jb.title)
			continue
		}
		editors = append(editors, catalog.Tool{Name: jb.name, Title: jb.title, Kind: "editor", License: "Proprietary (JetBrains)", Homepage: "https://www.jetbrains.com",
			Description: jb.desc + " Its settings, plugins and caches stay in the kit.",
			Bin:         []string{"bin"}, Editor: &catalog.Editor{Exe: "bin/" + jb.exe}, Versions: v})
	}
	tools = append(tools, editors...)
	tools = addExtras(tools, nil)
	write(catalog.Catalog{Generated: time.Now().UTC().Format(time.RFC3339), Tools: tools, CACert: caCert()})
}

// caCert is Mozilla's list of trusted certificates, for PHP, from curl.se.
// It pins the newest dated copy (cacert-2026-12-03.pem), which never
// changes: cacert.pem itself is replaced by each new list, so its pinned
// SHA-256 stopped matching the day curl.se published one, and PHP was
// installed with no list (every HTTPS request from PHP failed).
func caCert() *catalog.Build {
	newest := newestCACert(getText("https://curl.se/docs/caextract.html"))
	if newest == "" {
		must(fmt.Errorf("curl.se's page lists no cacert-YYYY-MM-DD.pem"))
	}
	file := "cacert-" + newest + ".pem"
	sum := sumFrom(getText("https://curl.se/ca/"+file+".sha256"), file)
	if sum == "" {
		must(fmt.Errorf("no SHA-256 for %s", file))
	}
	return &catalog.Build{Version: newest, Format: "file", File: "cacert.pem", URL: "https://curl.se/ca/" + file, SHA256: sum}
}

var caDated = regexp.MustCompile(`cacert-(\d{4}-\d{2}-\d{2})\.pem`)

// newestCACert is the date of the newest dated list a page names.
func newestCACert(page string) string {
	newest := ""
	for _, m := range caDated.FindAllStringSubmatch(page, -1) {
		if m[1] > newest {
			newest = m[1]
		}
	}
	return newest
}

// write checks a catalog (every tool has versions, every version a
// SHA-256) and writes it, newest versions first.
func write(out catalog.Catalog) {
	for i := range out.Tools {
		sort.Slice(out.Tools[i].Versions, func(a, b int) bool {
			return catalog.Less(out.Tools[i].Versions[b].Version, out.Tools[i].Versions[a].Version)
		})
		if len(out.Tools[i].Versions) == 0 {
			die("%s: no versions found", out.Tools[i].Name)
		}
		for _, b := range out.Tools[i].Versions {
			if !catalog.Usable(b) {
				die("%s %s: OWN DevKit wouldn't take this from a signed list (format %q, SHA-256 %q, %s %v)", out.Tools[i].Name, b.Version, b.Format, b.SHA256, b.URL, b.Mirrors)
			}
		}
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	must(os.MkdirAll(filepath.Dir(*outPath), 0o755))
	must(os.WriteFile(*outPath, append(b, '\n'), 0o644))
	for _, t := range out.Tools {
		var vs []string
		for _, b := range t.Versions {
			vs = append(vs, b.Version)
		}
		fmt.Printf("%-11s %s\n", t.Name, strings.Join(vs, ", "))
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func must(err error) {
	if err != nil {
		die("%v", err)
	}
}

// fatal is a run that can't go on; main reports it, and vers can stand in
// a tool's earlier versions for it (-tolerant).
type fatal string

func die(f string, a ...any) {
	panic(fatal(fmt.Sprintf(f, a...)))
}

// tolerant: a tool whose source fails keeps its versions from the first
// -prev list, so one site being down doesn't hold back every other tool.
var tolerant bool

// vers fetches a tool's versions.
func vers(name string, fetch func() []catalog.Build) (out []catalog.Build) {
	if !tolerant {
		return fetch()
	}
	defer func() {
		if r := recover(); r != nil {
			msg, ok := r.(fatal)
			if !ok {
				panic(r)
			}
			if len(prev[name]) == 0 {
				panic(fatal(fmt.Sprintf("%s: %s (and no earlier versions to keep)", name, msg)))
			}
			fmt.Fprintf(os.Stderr, "catalog-gen: %s: %s; keeping its earlier versions\n", name, msg)
			if os.Getenv("GITHUB_ACTIONS") == "true" {
				fmt.Printf("::warning::%s: %s; kept its earlier versions\n", name, msg)
			}
			out = prev[name]
		}
	}()
	return fetch()
}

// usePrev reads trusted earlier lists (comma-separated paths); for
// -tolerant, a tool's versions come from the first list that has it.
func usePrev(paths string) {
	for _, p := range strings.Split(paths, ",") {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		var c catalog.Catalog
		b, err := os.ReadFile(p)
		must(err)
		must(json.Unmarshal(b, &c))
		builds := []catalog.Build{}
		for _, t := range c.Tools {
			builds = append(builds, t.Versions...)
			if len(prev[t.Name]) == 0 {
				prev[t.Name] = t.Versions
			}
		}
		for _, b := range builds {
			if len(b.SHA256) == 64 {
				known[b.URL] = struct {
					sum  string
					size int64
				}{b.SHA256, b.Size}
			}
		}
	}
}

// verify checks a signed list (FILE and FILE.sig) as OWN DevKit would, and
// says which tools it moves on from the built-in list.
func verify(file string) {
	data, err := os.ReadFile(file)
	must(err)
	sig, err := os.ReadFile(file + ".sig")
	must(err)
	var about struct{ Platform string }
	must(json.Unmarshal(data, &about))
	list := winList
	if about.Platform != "" {
		list = macList
	}
	builtin, err := os.ReadFile(list)
	must(err)
	must(catalog.For(builtin))
	if err := catalog.Accept(data, sig); err != nil {
		die("%s: %v", file, err)
	}
	newer := catalog.All()
	fmt.Printf("%s: signature checks out; OWN DevKit takes it (list of %s)\n", file, newer.Generated)
	old := map[string]string{}
	for _, t := range catalog.Builtin().Tools {
		var vs []string
		for _, b := range t.Versions {
			vs = append(vs, b.Version)
		}
		old[t.Name] = strings.Join(vs, ", ")
	}
	for _, t := range newer.Tools {
		var vs []string
		for _, b := range t.Versions {
			vs = append(vs, b.Version)
		}
		if now := strings.Join(vs, ", "); now != old[t.Name] {
			fmt.Printf("  %-11s %s  (was %s)\n", t.Name, now, old[t.Name])
		}
	}
}
