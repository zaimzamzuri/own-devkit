//go:build !windows

package stack

import "errors"

const userRoots = "ROOT"

func rootTrusted([]byte, string) bool { return false }

func trustRoot([]byte, string) error {
	return errors.New("trusting the certificate authority is for Windows")
}

func untrustRoot([]byte, string) error { return nil }
