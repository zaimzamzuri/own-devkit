package stack

// A new Venturi shop (sales funnels and checkout, plain PHP), and its first
// install, done from the command line with Venturi's own installer.

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/project"
)

// venturiRelease is where the newest Venturi release's files are.
const venturiRelease = "https://github.com/zaimzamzuri/venturi/releases/latest/download/"

// VenturiOwner is the email address of the owner account a new Venturi
// shop gets; its password is made for each shop.
const VenturiOwner = "owner@example.com"

var sha256Re = regexp.MustCompile(`^[0-9a-f]{64}$`)

// NewVenturi makes a Venturi shop in dir: the newest release's venturi.zip,
// checked against the SHA256SUMS published beside it. Its first run
// installs it (see venturiInstall).
func (s *Stack) NewVenturi(ctx context.Context, dir string, progress Progress) error {
	sums, err := getTextCtx(ctx, venturiRelease+"SHA256SUMS")
	if err != nil {
		return fmt.Errorf("couldn't ask GitHub for Venturi's newest release: %w", err)
	}
	want := venturiSum(sums)
	if want == "" {
		return errors.New("venturi's release has no checksum for venturi.zip")
	}
	zip := filepath.Join(s.Root, "downloads", want[:12]+"-venturi.zip")
	if sum, _ := fileSHA256(zip); sum != want {
		if err := fetch(ctx, venturiRelease+"venturi.zip", zip, want, 0, progress); err != nil {
			return err
		}
	}
	defer os.Remove(zip)
	if err := unzip(zip, dir, 1, ""); err != nil {
		return fmt.Errorf("couldn't unpack Venturi: %w", err)
	}
	if !fileExists(filepath.Join(dir, "venturi")) || !fileExists(filepath.Join(dir, "public", "index.php")) {
		return errors.New("the Venturi download doesn't look like Venturi")
	}
	return nil
}

// venturiSum is venturi.zip's SHA-256 in a SHA256SUMS file.
func venturiSum(sums string) string {
	for _, line := range strings.Split(sums, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == "venturi.zip" && sha256Re.MatchString(f[0]) {
			return f[0]
		}
	}
	return ""
}

// venturiInstall runs Venturi's own installer, with its values on standard
// input: the kit's MariaDB (user root, no password), the project's address,
// a store named after the project, and an owner account (VenturiOwner)
// whose password is made here. The sign-in is kept in
// storage/devkit-owner.txt, private to the project (Venturi never serves
// storage/), for the project's notes.
func (s *Stack) venturiInstall(ctx context.Context, in project.Info) error {
	t, err := catalog.Get(in.DBTool)
	if err != nil || t.Service == nil {
		return errors.New("venturi needs MariaDB or MySQL")
	}
	db, err := s.venturiFreeDatabase(ctx, in, t)
	if err != nil {
		return err
	}
	pass := venturiPassword()
	values, _ := json.Marshal(map[string]string{"url": s.SiteURL(in.Name), "db_host": "127.0.0.1", "db_port": strconv.Itoa(s.portOf(t)),
		"db_name": db, "db_user": "root", "db_pass": "", "name": "Owner", "email": VenturiOwner, "password": pass, "store": in.Name})
	cmd, err := s.command(ctx, in, []string{"php", "venturi", "install", "--stdin"})
	if err != nil {
		return err
	}
	cmd.Stdin = strings.NewReader(string(values))
	log, err := os.OpenFile(s.projectLog(in.Name, ""), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if db != in.Database {
		fmt.Fprintf(log, "\nDatabase %s already has an earlier shop's tables, left as they are: this one uses %s.\n", in.Database, db)
	}
	fmt.Fprintf(log, "\n$ php venturi install --stdin\n")
	cmd.Stdout, cmd.Stderr = log, log
	err = cmd.Run()
	log.Close()
	if err != nil {
		return fmt.Errorf("%v: %s", err, lastLines(tail(s.projectLog(in.Name, ""), 4096), 3))
	}
	note := "Sign in to Studio at /studio/login as " + VenturiOwner + " with the password " + pass + ". Change both under Account in Studio."
	return os.WriteFile(filepath.Join(in.Dir, "storage", "devkit-owner.txt"), []byte(note+"\n"), 0o600)
}

// venturiFreeDatabase is the project's database, or, when an earlier
// project of the same name left its tables there (its folder deleted, its
// database kept), the first free name after it: vt_shop_2, vt_shop_3... An
// earlier shop's data is never touched; Venturi's installer only takes an
// empty database.
func (s *Stack) venturiFreeDatabase(ctx context.Context, in project.Info, t catalog.Tool) (string, error) {
	bin := filepath.Join(s.ToolDir(in.DBTool, s.Active(in.DBTool)), "bin")
	client := filepath.Join(bin, "mariadb"+exeSuffix)
	if !fileExists(client) {
		client = filepath.Join(bin, "mysql"+exeSuffix)
	}
	tables := func(db string) (int, error) {
		cmd := exec.CommandContext(ctx, client, "-u", "root", "-h", "127.0.0.1", "-P", strconv.Itoa(s.portOf(t)), "-N", "-e",
			"SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = '"+db+"'")
		hide(cmd)
		out, err := cmd.Output()
		if err != nil {
			return 0, fmt.Errorf("couldn't look in database %s: %w", db, err)
		}
		return strconv.Atoi(strings.TrimSpace(string(out)))
	}
	for i := 1; i < 100; i++ {
		db := in.Database
		if i > 1 {
			db = fmt.Sprintf("%s_%d", in.Database, i)
		}
		if !dbNameRe.MatchString(db) {
			return "", fmt.Errorf("the database name %q has characters OWN DevKit won't use", db)
		}
		n, err := tables(db)
		if err != nil {
			return "", err
		}
		if n == 0 {
			if i > 1 {
				return db, s.createDatabase(ctx, in.DBTool, db)
			}
			return db, nil
		}
	}
	return "", fmt.Errorf("databases %s to %s_99 all have tables in them already", in.Database, in.Database)
}

// venturiPassword is 20 random letters and digits.
func venturiPassword() string {
	const chars = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 20)
	rand.Read(b)
	for i := range b {
		b[i] = chars[int(b[i])%len(chars)]
	}
	return string(b)
}
