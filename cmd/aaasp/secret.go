package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"golang.org/x/term"
)

// readSecret reads a password or key. From a terminal it reads without
// echo; otherwise it reads the next line of r, so a script can pipe the
// secret in rather than put it in a flag, where ps and shell history see it.
func readSecret(r *bufio.Reader, fd int) (string, error) {
	defer fmt.Println() // end the prompt's line; the secret is not echoed
	var secret string
	if term.IsTerminal(fd) {
		b, err := term.ReadPassword(fd)
		if err != nil {
			return "", err
		}
		secret = string(b)
	} else {
		line, err := r.ReadString('\n')
		if err != nil && err != io.EOF {
			return "", err
		}
		secret = strings.TrimRight(line, "\r\n")
	}
	if secret == "" {
		return "", errors.New("nothing was entered")
	}
	return secret, nil
}
