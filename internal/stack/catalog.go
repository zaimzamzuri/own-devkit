package stack

// The signed tool list this kit took last (see catalog/signed.go), kept in
// data\catalog with its signature, so the window and own use the same one;
// it's checked again each time the kit opens.

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/files"
)

func (s *Stack) catalogFiles() (string, string) {
	dir := s.DataDir("catalog")
	return filepath.Join(dir, "catalog.json"), filepath.Join(dir, "catalog.json.sig")
}

// LoadCatalog puts the kept tool list into use, if its signature checks out
// and it's newer than the one this OWN DevKit came with. A kept list that
// doesn't check out is removed.
func (s *Stack) LoadCatalog() error {
	if !catalog.Signing() {
		return nil // a build with no key built in leaves the kept list alone
	}
	list, sigFile := s.catalogFiles()
	data, err := os.ReadFile(list)
	if err != nil {
		return nil // none kept
	}
	sig, err := os.ReadFile(sigFile)
	if err == nil {
		err = catalog.Accept(data, sig)
	}
	if errors.Is(err, catalog.ErrNotNewer) {
		return nil // this OWN DevKit came with a newer one
	}
	if err != nil {
		os.Remove(list)
		os.Remove(sigFile)
	}
	return err
}

// KeepCatalog checks a signed tool list, puts it into use if it's newer
// than the one in use, and keeps it for the next start.
func (s *Stack) KeepCatalog(data, sig []byte) error {
	if err := catalog.Accept(data, sig); err != nil {
		return err
	}
	list, sigFile := s.catalogFiles()
	if err := os.MkdirAll(filepath.Dir(list), 0o755); err != nil {
		return err
	}
	// the signature first: a list without its own signature beside it is
	// refused at the next start, never trusted
	for _, f := range []struct {
		path string
		b    []byte
	}{{sigFile + ".new", sig}, {list + ".new", data}} {
		if err := os.WriteFile(f.path, f.b, 0o644); err != nil {
			return err
		}
	}
	if err := files.Move(sigFile+".new", sigFile); err != nil {
		return err
	}
	return files.Move(list+".new", list)
}
