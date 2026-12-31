package main

import (
	"context"
	_ "embed"
	"encoding/base64"
	"fmt"
	"os/exec"
	"strings"
	"time"
	"unicode/utf16"
)

//go:embed install_windows.ps1
var windowsInstaller string

func installInBrowser(b Browser, directory string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
	defer cancel()

	// Windows PowerShell expects UTF-16LE for an encoded command.
	code := utf16.Encode([]rune(windowsInstaller))
	bytes := make([]byte, 0, len(code)*2)
	for _, value := range code {
		bytes = append(bytes, byte(value), byte(value>>8))
	}
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(bytes))
	cmd.Env = append(browserEnvironment(), "ADDONBRIDGE_INSTALL_EXE="+b.Executable, "ADDONBRIDGE_INSTALL_PROFILE="+b.Profile, "ADDONBRIDGE_INSTALL_DIR="+directory)
	hideConsole(cmd)
	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return fmt.Errorf("browser installation timed out")
	}
	if err != nil {
		return fmt.Errorf("browser installation: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
