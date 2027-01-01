package main

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	archiveSuffix      = ".ggarchive"
	archiveMagic       = "GGDeskA1"
	archiveLinkLimit   = 1 << 20
	archiveHeaderLimit = 1 << 20
	archiveBatchLimit  = 16 << 20
	archiveTotalLimit  = 256 << 20
	archiveFileLimit   = 1024
	archiveCountLimit  = 200
)

type ArchiveBatch struct {
	ID         string `json:"id"`
	CreatedAt  int64  `json:"createdAt"`
	OutputPath string `json:"outputPath"`
	Count      int    `json:"count"`
	Bytes      int64  `json:"bytes"`
	Issue      string `json:"issue,omitempty"`
}

type ArchiveFile struct {
	Name   string `json:"name"`
	Size   int    `json:"size"`
	SHA256 string `json:"sha256"`
}

type ArchiveRestoreReport struct {
	Restored int      `json:"restored"`
	Skipped  []string `json:"skipped"`
	Failures []string `json:"failures"`
}

type archiveStore struct {
	mu      sync.Mutex
	dataDir func() string
}

func (s *archiveStore) path() string {
	return filepath.Join(s.dataDir(), "extensions", archiveExtensionID)
}

// One immutable file: magic, uint32 header length, JSON manifest, raw links in
// order. The ID binds the manifest (including names, order and per-link hashes).
// Listing only reads the manifest. No mutable index or executable .lnk copies.
type archiveManifest struct {
	CreatedAt  int64         `json:"createdAt"`
	OutputPath string        `json:"outputPath"`
	Nonce      string        `json:"nonce"`
	Files      []ArchiveFile `json:"files"`
}

func archiveHash(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func archiveValidID(id string) bool {
	if len(id) != sha256.Size*2 || strings.ToLower(id) != id {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func archiveCheckNames(names []string) error {
	if len(names) == 0 || len(names) > archiveFileLimit {
		return fmt.Errorf("每批需包含 1 至 %d 个快捷方式", archiveFileLimit)
	}
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		key := strings.ToLower(name)
		if !archiveLinkName(name) || seen[key] {
			return fmt.Errorf("快捷方式文件名无效或重复：%q", name)
		}
		seen[key] = true
	}
	return nil
}

func (s *archiveStore) save(output string, names []string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := archiveCheckNames(names); err != nil {
		return "", err
	}
	dir, err := filepath.Abs(output)
	if err != nil {
		return "", err
	}
	source, err := archiveDirectory(dir, false)
	if err != nil {
		return "", fmt.Errorf("打开输出目录失败：%w", err)
	}
	defer source.Close()
	meta := archiveManifest{CreatedAt: time.Now().UnixMilli(), OutputPath: dir, Nonce: rand.Text()}
	var body []byte
	for _, name := range names {
		data, err := archiveReadLink(source, name)
		if err != nil {
			return "", fmt.Errorf("备份 %s 失败：%w", name, err)
		}
		if len(body)+len(data) > archiveBatchLimit {
			return "", errors.New("单批归档超过 16 MiB，请分批生成")
		}
		meta.Files = append(meta.Files, ArchiveFile{Name: name, Size: len(data), SHA256: archiveHash(data)})
		body = append(body, data...)
	}
	header, err := json.Marshal(meta)
	if err != nil {
		return "", err
	}
	if len(header) > archiveHeaderLimit || len(header)+len(body)+len(archiveMagic)+4 > archiveBatchLimit {
		return "", errors.New("归档清单或单批容量超限，请分批生成")
	}
	data := binary.LittleEndian.AppendUint32([]byte(archiveMagic), uint32(len(header)))
	data = append(data, header...)
	data = append(data, body...)
	root, err := archiveDirectory(s.path(), true)
	if err != nil {
		return "", fmt.Errorf("打开归档目录失败：%w", err)
	}
	defer root.Close()
	entries, used, err := archiveInventory(root)
	if err != nil {
		return "", err
	}
	if len(entries) >= archiveCountLimit || used+int64(len(data)) > archiveTotalLimit {
		return "", errors.New("归档已达 200 批或 256 MiB 上限，请先移除旧备份")
	}
	id := archiveHash(header)
	if err := archivePublish(root, id+archiveSuffix, data); err != nil {
		return "", fmt.Errorf("保存归档失败：%w", err)
	}
	return id, nil
}

func archiveInventory(root *os.Root) ([]ArchiveBatch, int64, error) {
	dir, err := root.Open(".")
	if err != nil {
		return nil, 0, err
	}
	defer dir.Close()
	entries := []ArchiveBatch{}
	var used int64
	for {
		group, err := dir.ReadDir(64)
		if err == io.EOF {
			return entries, used, nil
		}
		if err != nil {
			return nil, 0, err
		}
		for _, item := range group {
			id, ok := strings.CutSuffix(item.Name(), archiveSuffix)
			if !ok || !archiveValidID(id) {
				continue
			}
			info, err := root.Lstat(item.Name())
			if err != nil {
				return nil, 0, err
			}
			if len(entries) >= archiveCountLimit {
				return nil, 0, errors.New("归档目录异常：批次数超过上限")
			}
			used += min(info.Size(), int64(archiveTotalLimit))
			entries = append(entries, ArchiveBatch{
				ID: id, Bytes: info.Size(), CreatedAt: info.ModTime().UnixMilli(),
			})
		}
	}
}

func (s *archiveStore) list() ([]ArchiveBatch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	root, err := archiveDirectory(s.path(), false)
	if errors.Is(err, fs.ErrNotExist) {
		return []ArchiveBatch{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	items, _, err := archiveInventory(root)
	if err != nil {
		return nil, err
	}
	for i := range items {
		item := &items[i]
		meta, _, err := archiveRead(root, item.ID, false)
		if err != nil {
			item.Issue = err.Error()
			continue
		}
		item.CreatedAt, item.OutputPath, item.Count = meta.CreatedAt, meta.OutputPath, len(meta.Files)
	}
	slices.SortFunc(items, func(a, b ArchiveBatch) int {
		return cmp.Or(cmp.Compare(b.CreatedAt, a.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	return items, nil
}

func archiveHeader(f *os.File, id string) ([]byte, error) {
	var prefix [len(archiveMagic) + 4]byte
	if _, err := io.ReadFull(f, prefix[:]); err != nil || !bytes.HasPrefix(prefix[:], []byte(archiveMagic)) {
		return nil, errors.New("归档文件头损坏或版本不支持")
	}
	n := binary.LittleEndian.Uint32(prefix[len(archiveMagic):])
	if n == 0 || n > archiveHeaderLimit {
		return nil, errors.New("归档清单大小无效")
	}
	header := make([]byte, n)
	if _, err := io.ReadFull(f, header); err != nil || archiveHash(header) != id {
		return nil, errors.New("归档清单校验失败，文件已损坏或被替换")
	}
	return header, nil
}

func archiveRead(root *os.Root, id string, full bool) (archiveManifest, [][]byte, error) {
	var meta archiveManifest
	if !archiveValidID(id) {
		return meta, nil, errors.New("归档编号无效")
	}
	f, info, err := archiveOpen(root, id+archiveSuffix, archiveBatchLimit)
	if err != nil {
		return meta, nil, fmt.Errorf("打开归档失败：%w", err)
	}
	defer f.Close()
	header, err := archiveHeader(f, id)
	if err != nil {
		return meta, nil, err
	}
	if json.Unmarshal(header, &meta) != nil || meta.CreatedAt <= 0 || meta.Nonce == "" ||
		!filepath.IsAbs(meta.OutputPath) || len(meta.Files) > archiveFileLimit {
		return meta, nil, errors.New("归档清单格式无效")
	}
	names := make([]string, len(meta.Files))
	size := int64(len(archiveMagic) + 4 + len(header))
	for i, entry := range meta.Files {
		if entry.Size < 0x4c || entry.Size > archiveLinkLimit || !archiveValidID(entry.SHA256) {
			return meta, nil, errors.New("归档文件大小或摘要无效")
		}
		names[i] = entry.Name
		size += int64(entry.Size)
	}
	if err := archiveCheckNames(names); err != nil {
		return meta, nil, err
	}
	if size != info.Size() {
		return meta, nil, errors.New("归档长度不符，文件可能已损坏")
	}
	if !full {
		return meta, nil, nil
	}
	links := make([][]byte, len(meta.Files))
	for i, entry := range meta.Files {
		data := make([]byte, entry.Size)
		if _, err := io.ReadFull(f, data); err != nil || !archiveIsLink(data) || archiveHash(data) != entry.SHA256 {
			return meta, nil, fmt.Errorf("%s 校验失败，归档已损坏", entry.Name)
		}
		links[i] = data
	}
	return meta, links, nil
}

func (s *archiveStore) load(id string) (archiveManifest, [][]byte, error) {
	root, err := archiveDirectory(s.path(), false)
	if err != nil {
		return archiveManifest{}, nil, err
	}
	defer root.Close()
	return archiveRead(root, id, true)
}

func (s *archiveStore) verify(id string) ([]ArchiveFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	meta, _, err := s.load(id)
	if err != nil {
		return nil, err
	}
	return meta.Files, nil
}

func (s *archiveStore) restore(id, directory string) (ArchiveRestoreReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := ArchiveRestoreReport{Skipped: []string{}, Failures: []string{}}
	// Verify every byte before touching the chosen directory. Use this exact
	// snapshot, not a second read of a potentially replaced archive.
	meta, links, err := s.load(id)
	if err != nil {
		return out, err
	}
	dst, err := archiveDirectory(directory, false)
	if err != nil {
		return out, fmt.Errorf("打开恢复目录失败：%w", err)
	}
	defer dst.Close()
	if rel, err := filepath.Rel(s.path(), directory); err == nil && filepath.IsLocal(rel) {
		return out, errors.New("请选择归档区以外的恢复目录")
	}
	for i, entry := range meta.Files {
		err := archivePublish(dst, entry.Name, links[i])
		switch {
		case err == nil:
			out.Restored++
		case errors.Is(err, fs.ErrExist):
			out.Skipped = append(out.Skipped, entry.Name)
		default:
			out.Failures = append(out.Failures, entry.Name+"："+err.Error())
		}
	}
	return out, nil
}

func (s *archiveStore) remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !archiveValidID(id) {
		return errors.New("归档编号无效")
	}
	root, err := archiveDirectory(s.path(), false)
	if err != nil {
		return err
	}
	defer root.Close()
	name := id + archiveSuffix
	f, info, err := archiveOpen(root, name, archiveBatchLimit)
	if err != nil {
		return err
	}
	// A corrupt payload can be removed, but never a substituted batch.
	_, err = archiveHeader(f, id)
	f.Close()
	if err != nil {
		return fmt.Errorf("未移除备份：%w", err)
	}
	return archiveRemoveSame(root, name, info)
}
