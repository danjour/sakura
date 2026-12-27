package localcontrol

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// stubChromeDiscovery isolates FindChromeExecutable from the host: no real
// Chrome, PATH, or home directory leaks into the test.
func stubChromeDiscovery(t *testing.T, goos string, existingFiles []string, dirEntries map[string][]string, onPATH map[string]string) {
	t.Helper()
	t.Setenv("AGENT_BROWSER_EXECUTABLE_PATH", "")
	t.Setenv("HOME", "/home/testuser")
	t.Setenv("USERPROFILE", `C:\Users\TestUser`)
	t.Setenv("LOCALAPPDATA", `C:\Users\TestUser\AppData\Local`)
	t.Setenv("ProgramFiles", "")
	t.Setenv("ProgramFiles(x86)", "")
	t.Setenv("ProgramW6432", "")

	fileSet := make(map[string]bool, len(existingFiles))
	for _, f := range existingFiles {
		fileSet[f] = true
	}

	oldGOOS := browserGOOS
	browserGOOS = goos
	oldFileExists := browserFileExists
	browserFileExists = func(path string) bool { return fileSet[path] }
	oldReadDir := browserReadDirNames
	browserReadDirNames = func(dir string) ([]string, error) {
		if entries, ok := dirEntries[dir]; ok {
			return entries, nil
		}
		return nil, os.ErrNotExist
	}
	oldLookPath := browserLookPath
	browserLookPath = func(name string) (string, error) {
		if path, ok := onPATH[name]; ok {
			return path, nil
		}
		return "", errors.New("not found on PATH")
	}
	oldSnap := snapChromiumExists
	snapChromiumExists = func() bool { return fileSet["/snap/bin/chromium"] }
	t.Cleanup(func() {
		browserGOOS = oldGOOS
		browserFileExists = oldFileExists
		browserReadDirNames = oldReadDir
		browserLookPath = oldLookPath
		snapChromiumExists = oldSnap
	})
}

func TestFindChromeExecutableEnvVarWins(t *testing.T) {
	stubChromeDiscovery(t, "linux",
		[]string{"/custom/chrome", "/usr/bin/google-chrome"},
		nil,
		map[string]string{"google-chrome": "/usr/local/bin/google-chrome"},
	)
	t.Setenv("AGENT_BROWSER_EXECUTABLE_PATH", "/custom/chrome")

	if got := FindChromeExecutable(); got != "/custom/chrome" {
		t.Fatalf("FindChromeExecutable = %q, want env var path", got)
	}
}

func TestFindChromeExecutableEnvVarMissingFileFallsThrough(t *testing.T) {
	stubChromeDiscovery(t, "linux",
		[]string{"/usr/bin/chromium"},
		nil,
		nil,
	)
	t.Setenv("AGENT_BROWSER_EXECUTABLE_PATH", "/does/not/exist")

	if got := FindChromeExecutable(); got != "/usr/bin/chromium" {
		t.Fatalf("FindChromeExecutable = %q, want /usr/bin/chromium", got)
	}
}

func TestFindChromeExecutablePATHWinsOverKnownLocations(t *testing.T) {
	stubChromeDiscovery(t, "linux",
		[]string{"/usr/bin/google-chrome"},
		nil,
		map[string]string{
			"google-chrome-stable": "/opt/chrome/google-chrome-stable",
			"chromium":             "/opt/chromium/chromium",
		},
	)

	// google-chrome-stable precedes chromium in the preference order, and
	// any PATH hit precedes the well-known locations.
	if got := FindChromeExecutable(); got != "/opt/chrome/google-chrome-stable" {
		t.Fatalf("FindChromeExecutable = %q, want PATH google-chrome-stable", got)
	}
}

func TestFindChromeExecutableWindowsCandidates(t *testing.T) {
	const (
		edgeX86      = `C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`
		chromePF     = `C:\Program Files\Google\Chrome\Application\chrome.exe`
		bravePF      = `C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe`
		braveLocal   = `C:\Users\TestUser\AppData\Local\BraveSoftware\Brave-Browser\Application\brave.exe`
		cftBrowsers  = `C:\Users\TestUser\.agent-browser\browsers`
		cftChromeExe = `C:\Users\TestUser\.agent-browser\browsers\chromium-1492\chrome-win64\chrome.exe`
	)

	for _, tc := range []struct {
		name       string
		existing   []string
		dirEntries map[string][]string
		env        map[string]string
		want       string
	}{
		{
			name:       "agent-browser chrome-for-testing first",
			existing:   []string{edgeX86, chromePF, cftChromeExe},
			dirEntries: map[string][]string{cftBrowsers: {"chromium-1492"}},
			want:       cftChromeExe,
		},
		{
			// Chrome under the ProgramFiles env root precedes LOCALAPPDATA
			// Brave; the fixed C:\ fallback below does not (see next case).
			name:     "program-files-env chrome before brave and edge",
			existing: []string{edgeX86, braveLocal, `D:\Program Files\Google\Chrome\Application\chrome.exe`},
			env:      map[string]string{"ProgramFiles": `D:\Program Files`},
			want:     `D:\Program Files\Google\Chrome\Application\chrome.exe`,
		},
		{
			name:     "localappdata brave before fixed-c fallback chrome",
			existing: []string{edgeX86, braveLocal, chromePF},
			want:     braveLocal,
		},
		{
			name:     "localappdata brave before edge",
			existing: []string{edgeX86, braveLocal},
			want:     braveLocal,
		},
		{
			name:     "program-files brave before edge",
			existing: []string{edgeX86, bravePF},
			want:     bravePF,
		},
		{
			name:     "edge as last resort",
			existing: []string{edgeX86},
			want:     edgeX86,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stubWindowsBrowserFS(t, "windows", tc.existing, tc.dirEntries)
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			oldLookPath := browserLookPath
			browserLookPath = func(string) (string, error) { return "", errors.New("not found on PATH") }
			t.Cleanup(func() { browserLookPath = oldLookPath })

			if got := FindChromeExecutable(); got != tc.want {
				t.Fatalf("FindChromeExecutable = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFindChromeExecutableWindowsPATH(t *testing.T) {
	stubChromeDiscovery(t, "windows",
		[]string{`C:\Program Files\Google\Chrome\Application\chrome.exe`},
		nil,
		map[string]string{
			"brave":  `C:\Tools\brave.exe`,
			"msedge": `C:\Tools\msedge.exe`,
		},
	)

	if got := FindChromeExecutable(); got != `C:\Tools\brave.exe` {
		t.Fatalf("FindChromeExecutable = %q, want PATH brave before msedge and known locations", got)
	}
}

func TestFindChromeExecutableLinuxKnownLocations(t *testing.T) {
	browsersDir := filepath.Join("/home/testuser", ".agent-browser", "browsers")
	cftLinux64 := filepath.Join(browsersDir, "chromium-1492", "chrome-linux64", "chrome")

	t.Run("snap chromium before agent-browser download", func(t *testing.T) {
		stubChromeDiscovery(t, "linux",
			[]string{"/snap/bin/chromium", cftLinux64},
			map[string][]string{browsersDir: {"chromium-1492"}},
			nil,
		)
		if got := FindChromeExecutable(); got != "/snap/bin/chromium" {
			t.Fatalf("FindChromeExecutable = %q, want /snap/bin/chromium", got)
		}
	})

	t.Run("agent-browser chrome-linux64 download", func(t *testing.T) {
		stubChromeDiscovery(t, "linux",
			[]string{cftLinux64},
			map[string][]string{browsersDir: {"chromium-1492"}},
			nil,
		)
		if got := FindChromeExecutable(); got != cftLinux64 {
			t.Fatalf("FindChromeExecutable = %q, want %q", got, cftLinux64)
		}
	})
}

func TestFindChromeExecutableDarwinKnownLocations(t *testing.T) {
	const (
		chromeApp = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
		edgeApp   = "/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"
		braveApp  = "/Applications/Brave Browser.app/Contents/MacOS/Brave Browser"
	)
	userChrome := "/home/testuser/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"

	t.Run("system chrome first", func(t *testing.T) {
		stubChromeDiscovery(t, "darwin", []string{edgeApp, braveApp, chromeApp}, nil, nil)
		if got := FindChromeExecutable(); got != chromeApp {
			t.Fatalf("FindChromeExecutable = %q, want %q", got, chromeApp)
		}
	})

	t.Run("user-applications chrome before system edge", func(t *testing.T) {
		stubChromeDiscovery(t, "darwin", []string{edgeApp, userChrome}, nil, nil)
		if got := FindChromeExecutable(); got != userChrome {
			t.Fatalf("FindChromeExecutable = %q, want %q", got, userChrome)
		}
	})
}

func TestFindChromeExecutableNotFound(t *testing.T) {
	for _, goos := range []string{"linux", "darwin", "windows"} {
		t.Run(goos, func(t *testing.T) {
			stubChromeDiscovery(t, goos, nil, nil, nil)
			t.Setenv("AGENT_BROWSER_EXECUTABLE_PATH", "/does/not/exist")
			if got := FindChromeExecutable(); got != "" {
				t.Fatalf("FindChromeExecutable = %q, want empty", got)
			}
		})
	}
}
