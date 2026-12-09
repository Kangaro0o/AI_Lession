package server

import (
	"os"
	"os/exec"
	"runtime"
)

// OpenBrowser opens url in the platform default browser.  It is best effort:
// a headless machine simply logs the address and keeps running.
func OpenBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if os.Getenv("CLASSROOM_NO_BROWSER") == "1" {
		return nil
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
