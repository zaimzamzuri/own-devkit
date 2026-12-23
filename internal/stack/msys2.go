package stack

// MSYS2, for Ruby: RubyInstaller's Ruby compiles gems' C code (Rails'
// puma, bootsnap, debug and more) with MSYS2's compilers. The kit keeps
// MSYS2 in its tools folder, sets it up as RubyInstaller's `ridk install
// 2 3` does (a system update, then the UCRT64 GCC toolchain and build
// tools), and tells Ruby where it is with MSYS2_PATH, the first place
// RubyInstaller looks. It never goes on PATH: its own programs (sh, make,
// a GCC) would shadow Windows' and the kit's.

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// msys2Packages are the packages RubyInstaller's `ridk install 3` adds
// for a UCRT64 Ruby (its components/03_dev_tools.rb).
var msys2Packages = []string{
	"autoconf", "autogen", "automake-wrapper", "diffutils", "file", "gawk", "grep", "libtool", "m4", "make", "patch", "sed", "texinfo", "texinfo-tex", "wget", "pkgconf",
	"mingw-w64-ucrt-x86_64-binutils", "mingw-w64-ucrt-x86_64-crt-git", "mingw-w64-ucrt-x86_64-cc", "mingw-w64-ucrt-x86_64-headers-git",
	"mingw-w64-ucrt-x86_64-libwinpthread-git", "mingw-w64-ucrt-x86_64-winpthreads-git", "mingw-w64-ucrt-x86_64-libmangle-git",
	"mingw-w64-ucrt-x86_64-make", "mingw-w64-ucrt-x86_64-pkgconf", "mingw-w64-ucrt-x86_64-tools-git",
}

// setUpMSYS2 runs MSYS2 for the first time (it makes its keys for
// checking packages), updates it in two goes as MSYS2 asks (its core,
// then the rest), and adds the compilers. pacman checks every package's
// signature. MSYS2's programs that stay behind (gpg-agent) are stopped
// after each step, so the folder can be moved or removed later.
func (s *Stack) setUpMSYS2(ctx context.Context, dir string) error {
	defer stopProcessesIn(dir)
	steps := []struct{ what, script string }{
		{"first start", "true"},
		{"update", "pacman -Syuu --noconfirm --noprogressbar"},
		{"update", "pacman -Syuu --noconfirm --noprogressbar"},
		{"compilers", "pacman -S --needed --noconfirm --noprogressbar " + strings.Join(msys2Packages, " ")},
	}
	for _, st := range steps {
		if err := msys2Run(ctx, dir, st.script); err != nil {
			return fmt.Errorf("MSYS2's %s failed: %w", st.what, err)
		}
		stopProcessesIn(dir)
	}
	// the downloaded packages (about 90 MB): pacman needs them no more
	cache := filepath.Join(dir, "var", "cache", "pacman", "pkg")
	os.RemoveAll(cache)
	os.MkdirAll(cache, 0o755)
	return nil
}

// msys2Run runs a script in MSYS2's login shell, as UCRT64 (the Ruby's
// flavour), with MSYS2's own minimal PATH. HOME stays out: MSYS2 sets
// itself up only while its own home folder isn't there, and a HOME of this
// PC (many have one, and Git Bash gives one to what it starts) names one
// that is. Then it had no keys, and no package could be checked.
func msys2Run(ctx context.Context, dir, script string) error {
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "usr", "bin", "bash.exe"), "-lc", script)
	cmd.Dir = dir
	cmd.Env = withEnv(without(os.Environ(), "HOME", "BASH_ENV", "ENV", "GNUPGHOME", "SYSCONFDIR", "MSYS", "MSYS_NO_PATHCONV", "MSYS2_ARG_CONV_EXCL"),
		[]string{"MSYSTEM=UCRT64", "CHERE_INVOKING=1", "MSYS2_PATH_TYPE=minimal"})
	hide(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, lastLines(string(out), 3))
	}
	return nil
}

// rubyEnv is what the kit's Ruby runs with. A gem's C code is compiled
// through make, which hands gcc paths such as /C/kit/include, and MSYS2
// turns those into C:\kit\include on the way, unless one of these says not
// to. Many have them set, for Docker in Git Bash.
func (s *Stack) rubyEnv(prog string, env []string) []string {
	if !strings.HasPrefix(prog, filepath.Join(s.Root, "tools", "ruby")+string(filepath.Separator)) {
		return env
	}
	return without(env, "MSYS_NO_PATHCONV", "MSYS2_ARG_CONV_EXCL")
}

// msys2Env tells Ruby where the kit's MSYS2 is.
func (s *Stack) msys2Env() []string {
	if v := s.Active("msys2"); v != "" && fileExists(filepath.Join(s.ToolDir("msys2", v), "usr", "bin", "msys-2.0.dll")) {
		return []string{"MSYS2_PATH=" + s.ToolDir("msys2", v)}
	}
	return nil
}
