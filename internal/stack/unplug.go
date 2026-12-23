package stack

// A portable kit on a drive that can be taken away (Stack.OnDrive): quitting
// OWN DevKit then stops everything too, because a drive with something
// running from it can't be ejected, and a database is best ended properly.

import (
	"context"

	"github.com/zaimzamzuri/own-devkit/internal/project"
)

// StopEverything stops every project, its shares, and every service, once
// what has to be finished first is.
func (s *Stack) StopEverything(ctx context.Context) {
	s.Finish()
	off := false
	for _, in := range project.Scan(s.Settings().Projects) {
		s.StopProject(in.Name)
		if sh := s.Settings().Shares[in.Name]; sh.Network || sh.Public {
			s.SetShare(ctx, in.Name, &off, &off, nil)
		}
	}
	// and those of projects whose folder has another name by now, or is gone
	s.stopPIDs("proj-")
	s.stopPIDs("tunnel-")
	s.stopPIDs("making-") // (left by one that was ended from outside)
	s.StopAll(ctx)
}
