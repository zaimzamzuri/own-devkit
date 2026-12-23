package ui

// Projects in the window: what each one is, running and stopping it,
// cloning one from a Git URL, starting one from a template, sharing it,
// and Pulse.

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/project"
	"github.com/zaimzamzuri/own-devkit/internal/stack"
)

func (s *Server) projectRoutes(api func(string, func(*http.Request) (any, error))) {
	api("GET /api/projects", s.listProjects)
	api("POST /api/projects/run", s.runProject)
	api("POST /api/projects/stop", s.stopProject)
	api("GET /api/projects/{name}/log", s.projectLog)
	api("GET /api/projects/{name}/share", s.projectShare)
	api("POST /api/projects/share", s.setShare)
	api("POST /api/projects/clone", s.cloneProject)
	api("POST /api/projects/template", s.templateProject)
	api("GET /api/pulse", s.pulse)
}

type projectCard struct {
	project.Info
	URL        string             `json:"url"`
	State      stack.ProjectState `json:"state"`
	Git        stack.GitState     `json:"git"`
	Versions   map[string]string  `json:"versions"` // tool → the version it uses
	Network    bool               `json:"network,omitempty"`
	Public     bool               `json:"public,omitempty"`
	Busy       bool               `json:"busy,omitempty"`
	Publish    string             `json:"publish,omitempty"` // the site it publishes to
	Publishing bool               `json:"publishing,omitempty"`
}

func (s *Server) listProjects(r *http.Request) (any, error) {
	set := s.stack.Settings()
	out := []projectCard{}
	for _, in := range s.stack.ScanProjects() {
		c := projectCard{Info: in, State: s.stack.ProjectStatus(in), Git: s.stack.Git(in.Dir), Versions: map[string]string{},
			Network: set.Shares[in.Name].Network, Public: set.Shares[in.Name].Public, Publish: set.Publish[in.Name].Domain}
		if in.Twin == "" && (in.Serve != "" || in.Kind == "folder") {
			c.URL = s.stack.SiteURL(in.Name)
		}
		env, _, _ := s.stack.Env(in.Dir)
		for _, n := range in.Needs {
			if t, err := catalog.Get(n.Tool); err == nil && t.Service == nil {
				c.Versions[n.Tool] = s.versionIn(env, n.Tool)
			}
		}
		s.mu.Lock()
		c.Busy = s.busy["project:"+in.Name]
		c.Publishing = s.busy["publish:"+in.Name]
		s.mu.Unlock()
		out = append(out, c)
	}
	return out, nil
}

// versionIn is the version of a tool on an environment's PATH ("" if none).
func (s *Server) versionIn(env []string, tool string) string {
	for _, e := range env {
		if k, v, ok := strings.Cut(e, "="); ok && strings.EqualFold(k, "PATH") {
			prefix := strings.ToLower(filepath.Join(s.stack.Root, "tools", tool) + string(filepath.Separator))
			for _, p := range filepath.SplitList(v) {
				if lp := strings.ToLower(p); strings.HasPrefix(lp, prefix) {
					return strings.SplitN(p[len(prefix):], string(filepath.Separator), 2)[0]
				}
			}
		}
	}
	return ""
}

func (s *Server) info(name string) (project.Info, error) {
	dir, err := s.projectDir(name)
	if err != nil {
		return project.Info{}, err
	}
	return s.stack.DetectProject(dir), nil
}

// runProject gets a project ready (tools, database, setup) and runs it.
func (s *Server) runProject(r *http.Request) (any, error) {
	var a struct{ Name string }
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	in, err := s.info(a.Name)
	if err != nil {
		return nil, err
	}
	return s.startJob("project:"+in.Name, "Running "+in.Name, func(j *job, progress stack.Progress) error {
		return s.prepareAndRun(j, in, progress)
	})
}

func (s *Server) prepareAndRun(j *job, in project.Info, progress stack.Progress) error {
	step := func(t string) {
		s.mu.Lock()
		j.Step, j.Done, j.Total = t, 0, 0
		s.mu.Unlock()
	}
	ctx := s.work
	if err := s.stack.Prepare(ctx, in, step, progress); err != nil {
		return err
	}
	step("Starting " + in.Name)
	return s.stack.RunProject(ctx, s.stack.DetectProject(in.Dir))
}

func (s *Server) stopProject(r *http.Request) (any, error) {
	var a struct{ Name string }
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	in, err := s.info(a.Name)
	if err != nil {
		return nil, err
	}
	s.stack.StopProject(in.Name)
	return nil, nil
}

func (s *Server) projectLog(r *http.Request) (any, error) {
	in, err := s.info(r.PathValue("name"))
	if err != nil {
		return nil, err
	}
	return s.stack.ProjectLog(in), nil
}

func (s *Server) projectShare(r *http.Request) (any, error) {
	in, err := s.info(r.PathValue("name"))
	if err != nil {
		return nil, err
	}
	return s.stack.ShareStatus(in.Name), nil
}

func (s *Server) setShare(r *http.Request) (any, error) {
	var a struct {
		Name    string `json:"name"`
		Network *bool  `json:"network"`
		Public  *bool  `json:"public"`
	}
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	in, err := s.info(a.Name)
	if err != nil {
		return nil, err
	}
	title := "Sharing " + in.Name
	if a.Public != nil && *a.Public {
		title = "Getting a public link for " + in.Name
	}
	return s.startJob("share:"+in.Name, title, func(j *job, progress stack.Progress) error {
		return s.stack.SetShare(s.work, in.Name, a.Network, a.Public, progress)
	})
}

// cloneProject clones a Git URL into the projects folder, then sets it up
// and runs it.
func (s *Server) cloneProject(r *http.Request) (any, error) {
	var a struct{ URL string }
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	name, err := stack.RepoName(a.URL)
	if err != nil {
		return nil, err
	}
	if _, err := s.newProjectDir(name); err != nil {
		return nil, err
	}
	return s.startJob("project:"+name, "Cloning "+name, func(j *job, progress stack.Progress) error {
		ctx := s.work
		if s.stack.Active("git") == "" {
			if t, err := catalog.Get("git"); err == nil {
				j.Step = "Getting Git"
				if _, err := s.stack.Install(ctx, t, mustNewest(t), progress); err != nil {
					return err
				}
			}
		}
		j.Step = "git clone " + a.URL
		dir, err := s.stack.Clone(ctx, a.URL, name)
		if err != nil {
			return err
		}
		return s.prepareAndRun(j, s.stack.DetectProject(dir), progress)
	})
}

func mustNewest(t catalog.Tool) catalog.Build {
	b, _ := t.Find("")
	return b
}

// templates start a project the way each framework's own docs say.
var templates = map[string]struct {
	title string
	needs []project.Need
	// args, run in the projects folder; NAME is the new project's name.
	args [][]string
	// fills is the folder of packages they fill (see project.Command.Unless).
	fills string
}{
	"laravel": {"Laravel", []project.Need{{Tool: "php", Min: "8.2"}, {Tool: "composer"}}, [][]string{{"composer", "create-project", "laravel/laravel", "NAME", "--no-interaction"}}, "vendor"},
	"next":    {"Next.js", []project.Need{{Tool: "node", Min: "20"}}, [][]string{{"npx", "--yes", "create-next-app@latest", "NAME", "--yes", "--use-npm"}}, "node_modules"},
	"django":  {"Django", []project.Need{{Tool: "python"}}, nil, ""},
	// Rails' generator compiles gems (MSYS2) and starts a Git repository,
	// whose .gitignore keeps config/master.key out of it. Rails' own
	// defaults: --skip-kamal would also comment out config/database.yml's
	// production databases, so the app couldn't be published. (Its Kamal
	// step fails on Windows with Ruby 4.0, net-ssh wanting fiddle, but
	// rails new carries on and the app runs.)
	"rails":     {"Rails", []project.Need{{Tool: "ruby"}, {Tool: "msys2"}, {Tool: "git"}}, [][]string{{"gem", "install", "rails", "--no-document"}, {"rails", "new", "NAME"}}, ""},
	"go":        {"Go", []project.Need{{Tool: "go"}}, nil, ""},
	"wordpress": {"WordPress", []project.Need{{Tool: "php"}, {Tool: "mariadb"}}, nil, ""},
	"venturi":   {"Venturi", []project.Need{{Tool: "php", Min: "8.3"}, {Tool: "mariadb"}}, nil, ""},
}

func (s *Server) templateProject(r *http.Request) (any, error) {
	var a struct{ Name, Template string }
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	tpl, ok := templates[a.Template]
	if !ok {
		return nil, errors.New("pick a template")
	}
	dir, err := s.newProjectDir(a.Name)
	if err != nil {
		return nil, err
	}
	name := filepath.Base(dir)
	return s.startJob("project:"+name, "Making "+name+" ("+tpl.title+")", func(j *job, progress stack.Progress) (err error) {
		defer func() {
			if err == nil {
				return
			}
			// what was cut short is finished by Run; with no project in it yet,
			// the folder goes, and its name is free again
			if k := project.Detect(dir).Kind; k == "folder" || k == "empty" {
				os.RemoveAll(dir)
			}
		}()
		ctx := s.work
		root := s.stack.Settings().Projects
		os.MkdirAll(root, 0o755)
		// the tools it needs, in a stand-in project in the projects folder
		host := project.Info{Name: name, Dir: root, Needs: tpl.needs}
		if err := s.stack.Prepare(ctx, host, func(t string) { j.Step = t }, progress); err != nil {
			return err
		}
		switch a.Template {
		case "django":
			os.MkdirAll(dir, 0o755)
			in := project.Info{Name: name, Dir: dir}
			for _, c := range []project.Command{
				{Show: "python -m venv .venv", Args: []string{"python", "-m", "venv", ".venv"}},
				{Show: "pip install django", Args: []string{"{python}", "-m", "pip", "install", "django"}},
				{Show: "django-admin startproject", Args: []string{"{python}", "-m", "django", "startproject", siteModule(name), "."}},
			} {
				j.Step = c.Show
				if err := s.stack.RunIn(ctx, in, c); err != nil {
					return err
				}
			}
			os.WriteFile(filepath.Join(dir, "requirements.txt"), []byte("django\n"), 0o644)
		case "wordpress":
			j.Step = "Getting WordPress from wordpress.org"
			dbTool := "mariadb"
			if s.stack.Active("mariadb") == "" && s.stack.Active("mysql") != "" {
				dbTool = "mysql"
			}
			if err := s.stack.NewWordPress(ctx, dir, dbTool, project.DBName(name), progress); err != nil {
				os.RemoveAll(dir)
				return err
			}
		case "venturi":
			j.Step = "Getting Venturi from its GitHub releases"
			if err := s.stack.NewVenturi(ctx, dir, progress); err != nil {
				os.RemoveAll(dir)
				return err
			}
		case "go":
			newGo(dir, name)
		default:
			for _, args := range tpl.args {
				full := make([]string, len(args))
				for i, x := range args {
					full[i] = strings.ReplaceAll(x, "NAME", name)
				}
				j.Step = strings.Join(full, " ")
				if err := s.stack.RunIn(ctx, project.Info{Name: name, Dir: root}, project.Command{Show: j.Step, Args: full, Unless: tpl.fills}); err != nil {
					return err
				}
			}
			if a.Template == "laravel" {
				if err := s.stack.NewLaravel(dir); err != nil {
					return err
				}
			}
		}
		return s.prepareAndRun(j, s.stack.DetectProject(dir), progress)
	})
}

// siteModule is a name Python and Go accept: my-shop → my_shop.
func siteModule(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' && b.Len() > 0 {
			b.WriteRune(r)
		} else if b.Len() > 0 {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "app"
	}
	return strings.TrimRight(b.String(), "_")
}

func newGo(dir, name string) {
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/"+siteModule(name)+"\n\ngo 1.26\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "main.go"), []byte(goHello), 0o644)
}

const goHello = `package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
)

func main() {
	port := os.Getenv("PORT") // OWN DevKit gives each project its own
	if port == "" {
		port = "8080"
	}
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "Hello from Go")
	})
	log.Printf("listening on 127.0.0.1:%s", port)
	log.Fatal(http.ListenAndServe("127.0.0.1:"+port, nil))
}
`

func (s *Server) pulse(r *http.Request) (any, error) {
	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	return s.stack.Pulse().Since(since), nil
}

// SetLook tells the window around the page what the page wears, so its title
// bar matches: the look the owner picked ("light", "dark", or "" to follow
// the system), and whether that's dark now. The app sets it. Mica: the
// window is Windows 11's Mica, so the page lets it show.
var (
	SetLook func(look string, dark bool)
	Mica    bool
)

func (s *Server) kitRoutes(api func(string, func(*http.Request) (any, error))) {
	api("GET /api/git/identity", func(r *http.Request) (any, error) {
		name, email := s.stack.GitIdentity()
		return map[string]string{"name": name, "email": email}, nil
	})
	api("POST /api/git/identity", func(r *http.Request) (any, error) {
		var a struct{ Name, Email string }
		if err := decode(r, &a); err != nil {
			return nil, err
		}
		return nil, s.stack.SetGitIdentity(strings.TrimSpace(a.Name), strings.TrimSpace(a.Email))
	})
	api("POST /api/window", func(r *http.Request) (any, error) {
		var a struct {
			Look *string // a new choice, which is kept
			Dark bool
		}
		if err := decode(r, &a); err != nil {
			return nil, err
		}
		if a.Look != nil {
			if !slices.Contains([]string{"", "light", "dark"}, *a.Look) {
				return nil, errors.New("pick light, dark or automatic")
			}
			if err := s.stack.Update(func(st *stack.Settings) { st.Look = *a.Look }); err != nil {
				return nil, err
			}
		}
		if SetLook != nil {
			SetLook(s.stack.Settings().Look, a.Dark)
		}
		return nil, nil
	})
}
