//go:build !windows

package main

import "errors"

func installInBrowser(Browser, string) error {
	return errors.New("automatic installation in an existing profile requires Windows")
}
