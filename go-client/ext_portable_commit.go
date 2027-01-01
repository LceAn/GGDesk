package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Patch only changed rule assignments. encodeINI would also rewrite unrelated
// settings, move legacy keys, and discard comments and unknown sections.
func portableINI(raw []byte, changes map[string]string) []byte {
	lines := strings.SplitAfter(string(raw), "\n")
	eol := "\n"
	if strings.Contains(string(raw), "\r\n") {
		eol = "\r\n"
	}
	missing := maps.Clone(changes)
	header := -1
	inRules := false
	for i, original := range lines {
		line := strings.TrimSpace(original)
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inRules = strings.TrimSpace(line[1:len(line)-1]) == "Rules"
			if inRules {
				header = i
			}
			continue
		}
		if !inRules {
			continue
		}
		key, _, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if value, change := changes[key]; ok && change {
			end := original[len(strings.TrimRight(original, "\r\n")):]
			lines[i] = key + " = " + value + end
			delete(missing, key)
		}
	}
	if len(missing) > 0 {
		if header < 0 {
			if len(raw) > 0 && raw[len(raw)-1] != '\n' {
				lines = append(lines, eol)
			}
			lines = append(lines, "[Rules]"+eol)
			header = len(lines) - 1
		} else if !strings.HasSuffix(lines[header], "\n") {
			lines[header] += eol
		}
		for _, key := range slices.Sorted(maps.Keys(missing)) {
			lines[header] += key + " = " + missing[key] + eol
		}
	}
	return []byte(strings.Join(lines, ""))
}

type portableChange struct {
	path, staged, backup string
}

// The caller holds configMu through validation, staging, replacement and
// rollback. Publish the INI last so it never needs a second backup of secrets.
func commitPortableRules(dir string, before, after PortableRules, replace func(string, string) error) error {
	rules := map[string]string{}
	for key, value := range after.Rules {
		if before.Rules[key] != value {
			rules[key] = value
		}
	}
	var keys []string
	for _, key := range portableLists {
		if !slices.Equal(before.Lists[key], after.Lists[key]) {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 && len(rules) == 0 {
		return nil
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(dir, ".portable-*")
	if err != nil {
		return err
	}
	keepBackups := false
	defer func() {
		if !keepBackups {
			_ = os.RemoveAll(stage)
		}
	}()
	var changes []portableChange
	for _, key := range keys {
		name := listFiles[key]
		item := portableChange{path: filepath.Join(dir, name), staged: filepath.Join(stage, name)}
		old, err := portableOriginal(item.path)
		if err != nil {
			return err
		}
		if old != nil {
			item.backup = item.staged + ".old"
			if err := os.WriteFile(item.backup, old, 0600); err != nil {
				return err
			}
		}
		if err := saveListFile(item.staged, after.Lists[key]); err != nil {
			return err
		}
		changes = append(changes, item)
	}
	if len(rules) != 0 {
		item := portableChange{path: filepath.Join(dir, "config.ini"), staged: filepath.Join(stage, "config.ini")}
		raw, err := portableOriginal(item.path)
		if err != nil {
			return err
		}
		if err := os.WriteFile(item.staged, portableINI(raw, rules), 0600); err != nil {
			return err
		}
		changes = append(changes, item)
	}
	for i, item := range changes {
		if err := replace(item.staged, item.path); err != nil {
			// Never retain an uncommitted INI alongside failed list backups.
			_ = os.Remove(filepath.Join(stage, "config.ini"))
			if undoErr := rollbackPortableLists(changes[:i]); undoErr != nil {
				keepBackups = true
				return fmt.Errorf("规则导入失败，名单回滚未完成，备份位于 %s：%w", stage, errors.Join(err, undoErr))
			}
			return fmt.Errorf("规则导入失败，已撤销本次更改：%w", err)
		}
	}
	return nil
}

func portableOriginal(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s 不是普通文件", filepath.Base(path))
	}
	return os.ReadFile(path)
}

func rollbackPortableLists(published []portableChange) error {
	var failures []error
	for _, item := range slices.Backward(published) {
		var err error
		if item.backup == "" {
			err = os.Remove(item.path)
		} else {
			err = os.Rename(item.backup, item.path)
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
