package main

import (
	"os"
	"path/filepath"
)

const defaultOutputFolderName = "MyTestShortcuts"

func projectRoot() string {
	starts := []string{}
	if wd, err := os.Getwd(); err == nil {
		starts = append(starts, wd)
	}
	if executable, err := os.Executable(); err == nil {
		starts = append(starts, filepath.Dir(executable))
	}
	for _, start := range starts {
		if root := findProjectRoot(start); root != "" {
			return root
		}
	}

	// Installed Windows apps often run with a read-only working directory.
	// Keep runtime state in a user-writable location when the repo is absent.
	if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
		return filepath.Join(localAppData, "GGDesk")
	}
	if configDir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(configDir, "GGDesk")
	}
	return filepath.Join(os.TempDir(), "GGDesk")
}

func findProjectRoot(start string) string {
	dir, err := filepath.Abs(start)
	if err != nil {
		return ""
	}
	for i := 0; i < 12; i++ {
		if _, err := os.Stat(filepath.Join(dir, "data", "user_data.db")); err == nil {
			return dir
		}
		if _, err := os.Stat(filepath.Join(dir, "config", "config.ini")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

func configDir() string {
	return filepath.Join(projectRoot(), "config")
}

func dataDir() string {
	return filepath.Join(projectRoot(), "data")
}

func configFilePath() string {
	return filepath.Join(configDir(), "config.ini")
}

func userDatabasePath() string {
	return filepath.Join(dataDir(), "user_data.db")
}

func cacheDatabasePath() string {
	return filepath.Join(dataDir(), "cache.db")
}

func desktopDefaultOutputPath() string {
	if userProfile := os.Getenv("USERPROFILE"); userProfile != "" {
		return filepath.Join(userProfile, "Desktop", defaultOutputFolderName)
	}
	home, err := os.UserHomeDir()
	if err == nil {
		return filepath.Join(home, "Desktop", defaultOutputFolderName)
	}
	return filepath.Join(projectRoot(), defaultOutputFolderName)
}
