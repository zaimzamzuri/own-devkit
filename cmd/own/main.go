// own is OWN DevKit's command line: the same stack as the window.
//
//	own list                    what's installed, in use and on PATH
//	own add php 8.4             install a version (the newest 8.4)
//	own use php 8.3             switch the version in use
//	own remove php 8.3.30       remove a version
//	own path php on             put PHP on PATH for every new terminal (off to undo)
//	own start mariadb caddy     start, stop or restart services
//	own status                  which services are running
//	own shell                   a shell with this folder's own.toml versions first on PATH
//	own env                     the PATH that own shell would use, to paste into scripts
//	own run php artisan migrate run one command with the kit's tools and settings
//	own code [folder]           open a folder in your editor, with the stack on its PATH
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/stack"
	"github.com/zaimzamzuri/own-devkit/internal/update"
)

var version = "dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		complain(err)
		os.Exit(1)
	}
}

// complain says what went wrong, and the command that helps when there is one.
func complain(err error) {
	fmt.Fprintln(os.Stderr, "own:", err)
	var p *stack.PortTaken
	if errors.As(err, &p) && p.Free != 0 && !p.HTTPS {
		fmt.Fprintf(os.Stderr, "Port %[2]d is free: own port %[1]s %[2]d, then own start %[1]s\n", p.Tool, p.Free)
	}
}

func run(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(usage)
		return nil
	}
	if args[0] == "version" || args[0] == "--version" {
		fmt.Println("OWN DevKit", version)
		return nil
	}
	st, err := stack.Open()
	if err != nil {
		return err
	}
	st.FreshList = update.FreshList(st.KeepCatalog)
	defer func() {
		for _, n := range st.TakeNotes() {
			fmt.Println(n)
		}
	}()
	ctx := context.Background()
	tool := func() (catalog.Tool, error) {
		if len(args) < 2 {
			return catalog.Tool{}, fmt.Errorf("which tool? (own list shows them)")
		}
		return catalog.Get(strings.ToLower(args[1]))
	}
	arg := func(i int) string {
		if len(args) > i {
			return args[i]
		}
		return ""
	}
	switch args[0] {
	case "list", "ls":
		return list(st)
	case "add", "install":
		t, err := tool()
		if err != nil {
			return err
		}
		b, err := t.Find(arg(2))
		if err != nil {
			return err
		}
		fmt.Printf("Installing %s %s from %s\n", t.Title, b.Version, hostOf(b.URL))
		b, err = st.Install(ctx, t, b, bar)
		fmt.Println()
		if err != nil {
			return err
		}
		fmt.Printf("%s %s is installed. In use: %s\n", t.Title, b.Version, st.Active(t.Name))
		if !st.Settings().Path[t.Name] {
			fmt.Printf("To use it in every terminal: own path %s on\n", t.Name)
		}
	case "use":
		t, err := tool()
		if err != nil {
			return err
		}
		v := st.Match(t.Name, arg(2))
		if v == "" {
			return fmt.Errorf("%s %s isn't installed (own add %s %s)", t.Title, arg(2), t.Name, arg(2))
		}
		if err := st.Switch(ctx, t, v); err != nil {
			return err
		}
		fmt.Printf("Now using %s %s\n", t.Title, v)
	case "remove", "rm":
		t, err := tool()
		if err != nil {
			return err
		}
		v := st.Match(t.Name, arg(2))
		if v == "" || arg(2) == "" {
			return fmt.Errorf("which version of %s? installed: %s", t.Title, strings.Join(st.Installed(t.Name), ", "))
		}
		if err := st.Remove(t, v); err != nil {
			return err
		}
		fmt.Printf("Removed %s %s\n", t.Title, v)
	case "path":
		t, err := tool()
		if err != nil {
			return err
		}
		on := arg(2) != "off"
		if err := st.SetPath(t, on); err != nil {
			return err
		}
		if on {
			fmt.Printf("%s is on PATH for new terminals: %s\n", t.Title, strings.Join(st.PathEntries(t), string(os.PathListSeparator)))
		} else {
			fmt.Printf("%s is off PATH\n", t.Title)
		}
	case "start", "stop", "restart":
		if len(args) < 2 {
			return errors.New("which services? (own status shows them)")
		}
		if args[0] == "stop" && args[1] == "all" {
			st.StopEverything(ctx)
			fmt.Println("Everything is stopped: projects, their shares and services")
			return nil
		}
		var services []catalog.Tool
		for _, name := range args[1:] {
			t, err := catalog.Get(strings.ToLower(name))
			if err != nil {
				return err
			}
			services = append(services, t)
		}
		var failed error
		for _, t := range services { // the others go on when one can't
			var err error
			switch args[0] {
			case "start":
				err = st.EnsureStarted(ctx, t)
			case "stop":
				err = st.Stop(ctx, t)
			case "restart":
				err = st.Restart(ctx, t)
			}
			if err != nil {
				if failed != nil {
					complain(failed)
				}
				failed = err
				continue
			}
			fmt.Printf("%s: %s\n", t.Title, map[bool]string{true: "running. " + st.State(t).Note, false: "stopped"}[st.State(t).Running])
		}
		return failed
	case "port":
		t, err := tool()
		if err != nil {
			return err
		}
		if arg(2) == "" && t.Service != nil {
			fmt.Printf("%s uses port %d\n", t.Title, st.State(t).Port)
			return nil
		}
		var p int
		fmt.Sscan(arg(2), &p)
		if err := st.SetPort(t, p); err != nil {
			return err
		}
		fmt.Printf("%s will use port %d from its next start\n", t.Title, p)
	case "status":
		for _, t := range catalog.All().Tools {
			if t.Service != nil && st.Active(t.Name) != "" {
				s := st.State(t)
				fmt.Printf("%-11s %-8s port %d  %s\n", t.Name, map[bool]string{true: "running", false: "stopped"}[s.Running], s.Port, s.Note)
			}
		}
	case "shell":
		dir, _ := os.Getwd()
		if arg(1) != "" {
			dir = arg(1)
		}
		env, notes, err := st.Env(dir)
		if err != nil {
			return err
		}
		for _, n := range notes {
			fmt.Println(n)
		}
		fmt.Println("A shell with your stack first on PATH; exit to leave it.")
		return stack.Become(st.Shell(dir, env))
	case "run", "exec":
		if len(args) < 2 {
			return fmt.Errorf("run what? own run php artisan migrate")
		}
		dir, _ := os.Getwd()
		env, _, err := st.Env(dir)
		if err != nil {
			return err
		}
		// find the program on the kit's PATH, not this process's
		prog := args[1]
		for _, e := range env {
			if k, v, ok := strings.Cut(e, "="); ok && strings.EqualFold(k, "PATH") {
				os.Setenv("PATH", v)
			}
		}
		p, err := stack.LookPath(prog)
		if err != nil {
			return fmt.Errorf("%s isn't in your kit, or anywhere else on PATH (own list shows what you can add)", prog)
		}
		prog = p
		cmd := exec.Command(prog, args[2:]...)
		stack.Batch(cmd)
		cmd.Env = env
		if err := stack.Become(cmd); err != nil {
			if x, ok := err.(*exec.ExitError); ok {
				os.Exit(x.ExitCode())
			}
			return err
		}
	case "code", "edit":
		dir, _ := os.Getwd()
		if arg(1) != "" {
			dir = arg(1)
		}
		t, ok := st.Editor()
		if !ok {
			if runtime.GOOS == "darwin" {
				return fmt.Errorf("no editor found in Applications: get one, such as VS Code, and own code opens folders in it")
			}
			return fmt.Errorf("no editor found, on this PC or in the kit: own add vscode (or vscodium, sublime, neovim, phpstorm…)")
		}
		exe, err := st.EditorExe(t)
		if err != nil {
			return err
		}
		env, _, err := st.Env(dir)
		if err != nil {
			return err
		}
		if dir, err = filepath.Abs(dir); err != nil {
			return err
		}
		cmd := st.EditorCommand(t, exe, dir, env)
		if t.Editor.Terminal { // Neovim: right here, in this terminal
			return stack.Become(cmd)
		}
		fmt.Printf("Opening %s in %s\n", dir, t.Title)
		return cmd.Start()
	case "env":
		dir, _ := os.Getwd()
		env, _, err := st.Env(dir)
		if err != nil {
			return err
		}
		for _, e := range env {
			if k, v, ok := strings.Cut(e, "="); ok && strings.EqualFold(k, "PATH") {
				if runtime.GOOS == "windows" {
					fmt.Printf("set PATH=%s\n", v)
				} else {
					fmt.Printf("export PATH=%q\n", v)
				}
			}
		}
	case "where", "root":
		fmt.Println(st.Root)
	case "preset", "presets":
		if arg(1) == "" {
			for _, p := range catalog.Presets {
				fmt.Printf("%-16s %s\n", p.ID, p.Description)
			}
			return nil
		}
		p, ok := catalog.GetPreset(arg(1))
		if !ok {
			return fmt.Errorf("no stack called %q (own preset lists them)", arg(1))
		}
		var wants []want
		for _, pt := range p.Tools {
			t, _ := catalog.Get(pt.Name)
			wants = append(wants, want{t, pt.Line, false})
		}
		return setUp(ctx, st, wants, p.Start)
	case "stack":
		switch arg(1) {
		case "save":
			out := arg(2)
			if out == "" {
				out = "own-stack.json"
			}
			b, _ := json.MarshalIndent(st.Export(), "", "  ")
			if err := os.WriteFile(out, append(b, '\n'), 0o644); err != nil {
				return err
			}
			fmt.Printf("Saved %s: a teammate loads it with own stack load %s\n", out, out)
		case "load":
			b, err := os.ReadFile(arg(2))
			if err != nil {
				return fmt.Errorf("which stack file? (own stack load own-stack.json)")
			}
			f, err := stack.ParseStackFile(b)
			if err != nil {
				return err
			}
			var wants []want
			for name, v := range f.Tools {
				t, _ := catalog.Get(name)
				wants = append(wants, want{t, v, true})
			}
			return setUp(ctx, st, wants, f.Services)
		default:
			return fmt.Errorf("own stack save [FILE], or own stack load FILE")
		}
	case "add-local":
		t, err := tool()
		if err != nil {
			return err
		}
		if arg(2) == "" || arg(3) == "" {
			return fmt.Errorf("own add-local %s VERSION FOLDER-OR-ARCHIVE", t.Name)
		}
		if err := st.AddLocal(t, arg(2), arg(3)); err != nil {
			return err
		}
		fmt.Printf("Your %s %s is added. In use: %s\n", t.Title, arg(2), st.Active(t.Name))
	case "catalog":
		if arg(1) == "update" {
			err := st.FreshList(ctx)
			switch {
			case errors.Is(err, catalog.ErrNotNewer):
				fmt.Println("The tool list in use is the newest.")
			case err != nil:
				return err
			default:
				fmt.Println("Took the newer tool list.")
			}
		}
		from := "the one this OWN DevKit came with"
		if catalog.Updated() {
			from = "signed, newer than the one this OWN DevKit came with"
		}
		fmt.Printf("Tool list of %s (%s).\n", catalog.All().Generated, from)
		if !catalog.Signing() {
			fmt.Println("This OWN DevKit has no key to check signed tool lists with, so it uses its own.")
		}
		return nil
	case "ext":
		v := st.Active("php")
		if v == "" {
			return fmt.Errorf("install PHP first")
		}
		if arg(1) == "on" || arg(1) == "off" {
			if err := st.SetExtension(v, arg(2), arg(1) == "on"); err != nil {
				return err
			}
			fmt.Printf("%s is %s in PHP %s\n", arg(2), arg(1), v)
			return nil
		}
		exts, err := st.Extensions(v)
		if err != nil {
			return err
		}
		for _, x := range exts {
			fmt.Printf("%s %s\n", map[bool]string{true: "on ", false: "off"}[x.On], x.Name)
		}
	default:
		return fmt.Errorf("unknown command %q (own help)", args[0])
	}
	return nil
}

type want struct {
	tool    catalog.Tool
	version string
	use     bool
}

// setUp installs what's missing and starts the services.
func setUp(ctx context.Context, st *stack.Stack, wants []want, start []string) error {
	for _, w := range wants {
		v := st.Match(w.tool.Name, w.version)
		if v == "" {
			b, err := w.tool.Find(w.version)
			if err != nil {
				return err
			}
			fmt.Printf("Installing %s %s\n", w.tool.Title, b.Version)
			b, err = st.Install(ctx, w.tool, b, bar)
			fmt.Println()
			if err != nil {
				return err
			}
			v = b.Version
		}
		if w.use && st.Active(w.tool.Name) != v {
			if err := st.Switch(ctx, w.tool, v); err != nil {
				return err
			}
		}
	}
	for _, name := range start {
		t, _ := catalog.Get(name)
		st.Update(func(s *stack.Settings) { s.Autostart[name] = true })
		if st.State(t).Running {
			continue
		}
		if err := st.Start(ctx, t); err != nil {
			fmt.Printf("%s didn't start: %v\n", t.Title, err)
		} else {
			fmt.Printf("%s: running. %s\n", t.Title, st.State(t).Note)
		}
	}
	return nil
}

func list(st *stack.Stack) error {
	set := st.Settings()
	fmt.Printf("OWN DevKit %s · %s%s · tool list of %s\n\n", version, st.Root, map[bool]string{true: " (portable)", false: ""}[st.Portable], catalog.All().Generated)
	for _, t := range catalog.All().Tools {
		inst := st.Installed(t.Name)
		active := st.Active(t.Name)
		var avail []string
		for _, b := range t.Versions {
			if !contains(inst, b.Version) {
				avail = append(avail, b.Line)
			}
		}
		mark := " "
		if active != "" {
			mark = "*"
		}
		line := fmt.Sprintf("%s %-11s", mark, t.Name)
		if active != "" {
			line += fmt.Sprintf(" %-10s", active)
			if set.Path[t.Name] {
				line += " on PATH"
			}
			if len(inst) > 1 {
				line += "  also " + strings.Join(without(inst, active), ", ")
			}
		} else {
			line += fmt.Sprintf(" %-10s", "-")
		}
		if len(avail) > 0 {
			line += "  (can add " + strings.Join(avail, ", ") + ")"
		}
		fmt.Println(line)
	}
	fmt.Println("\n* installed. own add TOOL VERSION, own use TOOL VERSION, own path TOOL on")
	return nil
}

var lastBar time.Time

// bar draws a download's progress on one line.
func bar(done, total int64) {
	if time.Since(lastBar) < 150*time.Millisecond && done != total {
		return
	}
	lastBar = time.Now()
	if total <= 0 {
		fmt.Printf("\r  %.1f MB", float64(done)/(1<<20))
		return
	}
	n := int(30 * done / total)
	fmt.Printf("\r  [%s%s] %3d%%  %.1f of %.1f MB", strings.Repeat("#", n), strings.Repeat(".", 30-n), 100*done/total, float64(done)/(1<<20), float64(total)/(1<<20))
}

func hostOf(u string) string {
	u = strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	return strings.SplitN(u, "/", 2)[0]
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func without(l []string, s string) []string {
	var out []string
	for _, x := range l {
		if x != s {
			out = append(out, x)
		}
	}
	return out
}

const usage = `OWN DevKit: your web dev stack, on your own computer. Pick only what you need.

  own list                    what's installed, in use and on PATH
  own add TOOL [VERSION]      install a version: own add php 8.4, own add node 22
  own use TOOL VERSION        switch the version in use: own use php 8.3
  own remove TOOL VERSION     remove a version
  own path TOOL on|off        put a tool on PATH for every new terminal, or take it off
  own start|stop|restart SVC  mariadb, postgresql, mailpit, caddy
  own stop all                every project, its shares and every service
  own port SVC [PORT]         a service's port, or give it another (when MySQL has 3306, say)
  own status                  which services are running
  own shell [DIR]             a shell with the versions own.toml asks for first on PATH
  own env                     the PATH own shell would use, for scripts
  own run CMD [ARGS]          run one command with the kit's tools and settings: own run php -v
  own code [DIR]              open a folder in your editor (VS Code, Neovim, PhpStorm...)
  own where                   where everything lives
  own preset [NAME]           ready-made stacks: laravel, wordpress, node-postgres...
  own stack save [FILE]       save your stack (versions and services) to share
  own stack load FILE         set up a stack someone saved
  own add-local TOOL VER PATH your own build, from a folder, a .zip or a .tar.gz
  own ext [on|off NAME]       the PHP in use's extensions
  own catalog [update]        the tool list in use, or fetch the newest signed one

own.toml, in a project folder, keeps that project's versions:

  php = "8.3"
  node = "22"
`
