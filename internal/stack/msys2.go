package stack

// MSYS2, for Ruby: RubyInstaller's Ruby compiles gems' C code (Rails'
// puma, bootsnap, debug and more) with MSYS2's compilers. The kit keeps
// MSYS2 in its tools folder, sets it up as RubyInstaller's `ridk install
// 2 3` does (a system update, then the UCRT64 GCC toolchain and build
// tools), and tells Ruby where it is with MSYS2_PATH, the first place
// RubyInstaller looks. It never goes on PATH: its own programs (sh, make,
// a GCC) would shadow Windows' and the kit's.

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ulikunitz/xz"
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
// flavour), with MSYS2's own minimal PATH.
func msys2Run(ctx context.Context, dir, script string) error {
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "usr", "bin", "bash.exe"), "-lc", script)
	cmd.Dir = dir
	cmd.Env = withEnv(os.Environ(), []string{"MSYSTEM=UCRT64", "CHERE_INVOKING=1", "MSYS2_PATH_TYPE=minimal"})
	hide(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, lastLines(string(out), 3))
	}
	return nil
}

// msys2Env tells Ruby where the kit's MSYS2 is.
func (s *Stack) msys2Env() []string {
	if v := s.Active("msys2"); v != "" && fileExists(filepath.Join(s.ToolDir("msys2", v), "usr", "bin", "msys-2.0.dll")) {
		return []string{"MSYS2_PATH=" + s.ToolDir("msys2", v)}
	}
	return nil
}

// untarXZ unpacks a .tar.xz, dropping strip leading folders and refusing
// any name that would land outside dir. Only folders and plain files are
// made (MSYS2's has nothing else).
func untarXZ(archive, dir string, strip int) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	x, err := xz.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(x)
	clean := filepath.Clean(dir) + string(os.PathSeparator)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		parts := strings.Split(strings.Trim(strings.ReplaceAll(h.Name, "\\", "/"), "/"), "/")
		if len(parts) <= strip {
			continue
		}
		dest := filepath.Join(dir, filepath.Join(parts[strip:]...))
		if !strings.HasPrefix(dest, clean) {
			return errors.New("a file in it would land outside its folder")
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
			if err != nil {
				return err
			}
			_, err = io.Copy(out, tr)
			if cerr := out.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return err
			}
		}
	}
}
