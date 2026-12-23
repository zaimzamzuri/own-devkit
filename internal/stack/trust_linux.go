package stack

import "errors"

const userRoots = "ROOT"

func rootTrusted([]byte, string) bool { return false }

func trustRoot([]byte, string) error {
	return errors.New("trusting the certificate authority is for Windows and the Mac")
}

func untrustRoot([]byte, string) error { return nil }
