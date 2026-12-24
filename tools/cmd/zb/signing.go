package main

import (
	"os"
	"strings"
)

// signEnv names a program that signs a Windows program. It is given the file, and
// ends with 0 once that is signed. Windows' Smart App Control refuses programs
// that nobody signed (ADR-0093), so what is released needs it. Without it nothing
// is signed, which is enough to try things.
const signEnv = "ZEITBOARD_SIGN"

func signer() string { return strings.TrimSpace(os.Getenv(signEnv)) }

func (t *tool) sign(files ...string) error {
	program := signer()
	if program == "" {
		return nil
	}
	for _, file := range files {
		if err := t.in(".").run(program, file); err != nil {
			return err
		}
	}
	return nil
}

// signedBy has Inno Setup sign what it makes: each setup file and the program that
// removes it. In its own words $q is a quotation mark, and $f the file.
func signedBy(program string) []string {
	if program == "" {
		return nil
	}
	return []string{"/DSigned", "/Szeitboard=$q" + program + "$q $f"}
}
