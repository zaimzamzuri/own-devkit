package stack

// A project's Git state for its card (branch, ahead or behind, changed
// files), and cloning a project from a Git URL. Git is the kit's own when
// it's installed, else the PC's.

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// GitState is a project's Git state.
type GitState struct {
	Repo    bool   `json:"repo"`
	Branch  string `json:"branch,omitempty"`
	Ahead   int    `json:"ahead,omitempty"`
	Behind  int    `json:"behind,omitempty"`
	Changed int    `json:"changed,omitempty"`
	// Upstream: the branch has one on a remote (a new branch hasn't yet)
	Upstream bool `json:"upstream,omitempty"`
}

var (
	gitMu    sync.Mutex
	gitCache = map[string]struct {
		st GitState
		at time.Time
	}{}
)

// git is the git program: the kit's, else the PC's.
func (s *Stack) git() (string, error) {
	if v := s.Active("git"); v != "" {
		p := filepath.Join(s.ToolDir("git", v), "cmd", "git"+exeSuffix)
		if fileExists(p) {
			return p, nil
		}
	}
	return exec.LookPath("git")
}

// Git is a project's Git state, looked at most every 10 seconds.
func (s *Stack) Git(dir string) GitState {
	gitMu.Lock()
	if c, ok := gitCache[dir]; ok && time.Since(c.at) < 10*time.Second {
		gitMu.Unlock()
		return c.st
	}
	gitMu.Unlock()
	st := GitState{}
	if fileExists(filepath.Join(dir, ".git")) {
		st.Repo = true
		if g, err := s.git(); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, g, "-C", dir, "status", "--porcelain=v1", "--branch")
			hide(cmd)
			if out, err := cmd.Output(); err == nil {
				st = parseGitStatus(string(out))
			}
		}
	}
	gitMu.Lock()
	gitCache[dir] = struct {
		st GitState
		at time.Time
	}{st, time.Now()}
	gitMu.Unlock()
	return st
}

var aheadRe, behindRe = regexp.MustCompile(`ahead (\d+)`), regexp.MustCompile(`behind (\d+)`)

func parseGitStatus(out string) GitState {
	st := GitState{Repo: true}
	for i, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if i == 0 && strings.HasPrefix(line, "## ") {
			head := strings.TrimPrefix(strings.TrimPrefix(line, "## "), "No commits yet on ")
			branch, rest, _ := strings.Cut(head, "...")
			if b, _, ok := strings.Cut(branch, " "); ok {
				branch = b
			}
			st.Branch = branch
			st.Upstream = strings.Contains(head, "...")
			if m := aheadRe.FindStringSubmatch(rest + head); m != nil {
				st.Ahead, _ = strconv.Atoi(m[1])
			}
			if m := behindRe.FindStringSubmatch(rest + head); m != nil {
				st.Behind, _ = strconv.Atoi(m[1])
			}
			continue
		}
		if strings.TrimSpace(line) != "" {
			st.Changed++
		}
	}
	return st
}

// RepoName is the folder a Git URL clones into: …/shop.git → shop.
func RepoName(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "-") {
		return "", errors.New("that's not a Git address")
	}
	path := raw
	if u, err := url.Parse(raw); err == nil && (u.Scheme == "https" || u.Scheme == "http" || u.Scheme == "ssh" || u.Scheme == "git") {
		path = u.Path
	} else if m := regexp.MustCompile(`^[\w.-]+@[\w.-]+:(.+)$`).FindStringSubmatch(raw); m != nil {
		path = m[1] // git@github.com:you/shop.git
	} else {
		return "", errors.New("paste an https:// or git@ address from GitHub, GitLab or the like")
	}
	name := strings.TrimSuffix(filepath.Base(strings.TrimRight(path, "/")), ".git")
	if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,60}$`).MatchString(name) {
		return "", fmt.Errorf("can't make a folder name from %q", raw)
	}
	return name, nil
}

// Clone clones a Git URL into the projects folder.
func (s *Stack) Clone(ctx context.Context, raw, name string) (string, error) {
	g, err := s.git()
	if err != nil {
		return "", errors.New("Git isn't here: add Git (under Tools) first")
	}
	dir := s.ProjectDir(name)
	if fileExists(dir) {
		return "", fmt.Errorf("there's already a project called %s", name)
	}
	os.MkdirAll(s.Settings().Projects, 0o755)
	cmd := exec.CommandContext(ctx, g, "clone", "--", strings.TrimSpace(raw), dir)
	env, _, _ := s.Env(s.Settings().Projects)
	cmd.Env = withEnv(env, []string{"GIT_TERMINAL_PROMPT=0"}) // a private repo fails instead of waiting for a password
	hide(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		os.RemoveAll(dir)
		return "", fmt.Errorf("git clone didn't work: %s", gitSays(string(out)))
	}
	return dir, nil
}

// GitIdentity is the name and email commits are made with: the kit's own
// in a portable kit, the PC's otherwise.
func (s *Stack) GitIdentity() (name, email string) {
	g, err := s.git()
	if err != nil {
		return "", ""
	}
	get := func(key string) string {
		cmd := exec.Command(g, "config", "--global", key)
		env, _, _ := s.Env(s.Root)
		cmd.Env = env
		hide(cmd)
		out, _ := cmd.Output()
		return strings.TrimSpace(string(out))
	}
	return get("user.name"), get("user.email")
}

// SetGitIdentity sets the name and email commits are made with.
func (s *Stack) SetGitIdentity(name, email string) error {
	g, err := s.git()
	if err != nil {
		return errors.New("Git isn't here: add Git first")
	}
	if strings.ContainsAny(name+email, "\n\r") || len(name) > 200 || len(email) > 200 {
		return errors.New("that name or email won't do")
	}
	env, _, _ := s.Env(s.Root)
	for k, v := range map[string]string{"user.name": name, "user.email": email} {
		if v == "" {
			continue
		}
		cmd := exec.Command(g, "config", "--global", k, v)
		cmd.Env = env
		hide(cmd)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git config: %s", lastLines(string(out), 2))
		}
	}
	return nil
}

// gitLoginRe is what Git, SSH and the Git hosts say when it's about the
// login (GitHub says a private repository isn't found).
var gitLoginRe = regexp.MustCompile(`(?i)permission denied|authenticat|could not read (username|password)|access denied|credentials|host key|not found|\b40[13]\b`)

// gitSays is what went wrong, in the words of Git and SSH, without what
// they add to every failure: the last line is most often "and the
// repository exists.".
func gitSays(out string) string {
	var say []string
	for _, l := range strings.Split(stripANSI(out), "\n") {
		l = strings.TrimSpace(l)
		always := false
		for _, p := range []string{"hint:", "To ", "Cloning into ", "Warning: Permanently added", "Please make sure you have the correct access rights",
			"and the repository exists.", "fatal: Could not read from remote repository.", "error: failed to push some refs"} {
			always = always || strings.HasPrefix(l, p)
		}
		if l != "" && !always {
			say = append(say, l)
		}
	}
	if len(say) == 0 {
		return lastLines(out, 2)
	}
	return strings.TrimSuffix(lastLines(strings.Join(say, "\n"), 2), ".")
}
