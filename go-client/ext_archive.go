package main

import (
	"errors"
	"path/filepath"
)

const archiveExtensionID = "ggdesk.archive"

var shortcutArchives = &archiveStore{dataDir: dataDir}

// Only the exporter can submit a batch. Never rescan the directory or accept
// source paths from the bridge. A backup failure is not an export failure.
func (a *App) archiveGenerated(report *GenerateReport, jobs []lnkJob, failures map[int]string) {
	if report.Created == 0 || !a.extensionEnabled(archiveExtensionID) {
		return
	}
	names := make([]string, 0, report.Created)
	for i, job := range jobs {
		if _, failed := failures[i]; failed {
			continue
		}
		if filepath.Dir(job.Path) != filepath.Clean(report.OutputPath) {
			report.ArchiveError = "生成文件不在本次输出目录中"
			return
		}
		names = append(names, filepath.Base(job.Path))
	}
	if len(names) != report.Created {
		report.ArchiveError = "生成记录与实际文件数不一致"
		return
	}
	id, err := shortcutArchives.save(report.OutputPath, names)
	if err != nil {
		report.ArchiveError = err.Error()
		return
	}
	report.ArchiveID, report.Archived = id, len(names)
}

func (a *App) ListShortcutArchives() ([]ArchiveBatch, error) {
	if err := a.requireExtension(archiveExtensionID); err != nil {
		return nil, err
	}
	return shortcutArchives.list()
}

// Browsing verifies the entire batch, but never sends shortcut data to JS.
func (a *App) VerifyShortcutArchive(id string) ([]ArchiveFile, error) {
	if err := a.requireExtension(archiveExtensionID); err != nil {
		return nil, err
	}
	return shortcutArchives.verify(id)
}

func (a *App) RestoreShortcutArchive(id, directory string) (ArchiveRestoreReport, error) {
	if err := a.requireExtension(archiveExtensionID); err != nil {
		return ArchiveRestoreReport{}, err
	}
	return shortcutArchives.restore(id, directory)
}

func (a *App) RemoveShortcutArchive(id string, confirmed bool) error {
	if err := a.requireExtension(archiveExtensionID); err != nil {
		return err
	}
	if !confirmed {
		return errors.New("请确认移除此批备份")
	}
	return shortcutArchives.remove(id)
}
