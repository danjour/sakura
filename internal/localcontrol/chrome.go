package localcontrol

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// browserLookPath is stubbed in tests, like browserGOOS/browserFileExists.
var browserLookPath = exec.LookPath

// FindChromeExecutable returns the path to a Chrome/Chromium-family
// browser (Chrome, Chromium, Brave or Edge) suitable for driving
// via CDP, or "" if none is found.
//
// Preference order: AGENT_BROWSER_EXECUTABLE_PATH when it points to an
// existing file, then PATH, then well-known install locations for the OS.
func FindChromeExecutable() string {
	if path := strings.TrimSpace(effectiveEnvValue(nil, "AGENT_BROWSER_EXECUTABLE_PATH")); path != "" && browserFileExists(path) {
		return path
	}
	for _, name := range chromePATHNames() {
		if path, err := browserLookPath(name); err == nil && strings.TrimSpace(path) != "" {
			return path
		}
	}
	seen := make(map[string]bool)
	for _, candidate := range chromeKnownCandidates() {
		if candidate == "" || seen[candidate] {
			continue
		}
		seen[candidate] = true
		if browserFileExists(candidate) {
			return candidate
		}
	}
	return ""
}

// chromePATHNames lists executable names to try on PATH, most preferred
// first: Chrome/Chromium, then Brave, then Edge.
func chromePATHNames() []string {
	if browserGOOS == "windows" {
		// exec.LookPath resolves PATHEXT, so bare names find the .exe.
		return []string{"chrome", "brave", "msedge", "microsoft-edge"}
	}
	return []string{
		"google-chrome",
		"google-chrome-stable",
		"chromium",
		"chromium-browser",
		"chrome",
		"brave",
		"brave-browser",
		"microsoft-edge",
		"msedge",
	}
}

func chromeKnownCandidates() []string {
	switch browserGOOS {
	case "windows":
		return windowsChromeFamilyCandidates()
	case "linux":
		return linuxChromeCandidates()
	case "darwin":
		return darwinChromeCandidates()
	default:
		return nil
	}
}

// windowsChromeCandidates returns the Chrome/Brave install locations the
// agent-browser Windows fallback has always probed, in the same order:
// Chrome for Testing downloaded by agent-browser, Chrome under the
// Program Files env roots, Chrome/Brave under LOCALAPPDATA, then Chrome
// under the fixed C:\ Program Files roots as a last resort.
func windowsChromeCandidates(resolvedEnv []string) []string {
	var candidates []string
	if userProfile := strings.TrimSpace(effectiveEnvValue(resolvedEnv, "USERPROFILE")); userProfile != "" {
		browsersDir := joinWindowsPath(userProfile, ".agent-browser", "browsers")
		if entries, err := browserReadDirNames(browsersDir); err == nil {
			for _, entry := range entries {
				if entry != "" {
					candidates = append(candidates, joinWindowsPath(browsersDir, entry, "chrome-win64", "chrome.exe"))
				}
			}
		}
	}
	envDirs, fallbackDirs := windowsProgramFilesRoots(resolvedEnv, false)
	for _, dir := range envDirs {
		candidates = append(candidates, joinWindowsPath(dir, "Google", "Chrome", "Application", "chrome.exe"))
	}
	if localAppData := strings.TrimSpace(effectiveEnvValue(resolvedEnv, "LOCALAPPDATA")); localAppData != "" {
		candidates = append(candidates,
			joinWindowsPath(localAppData, "Google", "Chrome", "Application", "chrome.exe"),
			joinWindowsPath(localAppData, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
		)
	}
	for _, dir := range fallbackDirs {
		candidates = append(candidates, joinWindowsPath(dir, "Google", "Chrome", "Application", "chrome.exe"))
	}
	return candidates
}

// windowsChromeFamilyCandidates extends windowsChromeCandidates with
// Brave under Program Files and, last, Edge.
func windowsChromeFamilyCandidates() []string {
	candidates := windowsChromeCandidates(nil)
	envDirs, fallbackDirs := windowsProgramFilesRoots(nil, false)
	for _, dir := range envDirs {
		candidates = append(candidates, joinWindowsPath(dir, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"))
	}
	for _, dir := range fallbackDirs {
		candidates = append(candidates, joinWindowsPath(dir, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"))
	}
	if edgePath := windowsFindEdgeExecutable(nil); edgePath != "" {
		candidates = append(candidates, edgePath)
	}
	return candidates
}

func linuxChromeCandidates() []string {
	candidates := []string{
		"/usr/bin/google-chrome",
		"/usr/bin/google-chrome-stable",
		"/usr/bin/chromium",
		"/usr/bin/chromium-browser",
		"/snap/bin/chromium",
	}
	candidates = append(candidates, agentBrowserChromeCandidates("chrome-linux", "chrome-linux64")...)
	candidates = append(candidates,
		"/usr/bin/brave",
		"/usr/bin/brave-browser",
		"/usr/bin/microsoft-edge",
		"/usr/bin/microsoft-edge-stable",
		"/usr/bin/msedge",
	)
	return candidates
}

func darwinChromeCandidates() []string {
	// Per browser, system-wide /Applications before ~/Applications, so a
	// user-installed Chrome still wins over a system-wide Edge.
	apps := []string{
		"Google Chrome.app/Contents/MacOS/Google Chrome",
		"Chromium.app/Contents/MacOS/Chromium",
		"Brave Browser.app/Contents/MacOS/Brave Browser",
		"Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
	}
	home := chromeHomeDir()
	var candidates []string
	for _, app := range apps {
		candidates = append(candidates, "/Applications/"+app)
		if home != "" {
			candidates = append(candidates, strings.TrimRight(home, "/")+"/Applications/"+app)
		}
	}
	return candidates
}

// agentBrowserChromeCandidates returns Chrome for Testing executables
// downloaded by agent-browser under ~/.agent-browser/browsers/*/<subdir>/chrome.
func agentBrowserChromeCandidates(subdirs ...string) []string {
	home := chromeHomeDir()
	if home == "" {
		return nil
	}
	browsersDir := filepath.Join(home, ".agent-browser", "browsers")
	entries, err := browserReadDirNames(browsersDir)
	if err != nil {
		return nil
	}
	var candidates []string
	for _, entry := range entries {
		if entry == "" {
			continue
		}
		for _, subdir := range subdirs {
			candidates = append(candidates, filepath.Join(browsersDir, entry, subdir, "chrome"))
		}
	}
	return candidates
}

func chromeHomeDir() string {
	if home := strings.TrimSpace(effectiveEnvValue(nil, "HOME")); home != "" {
		return home
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(home)
}
