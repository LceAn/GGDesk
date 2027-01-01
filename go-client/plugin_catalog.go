package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"GGDeskGo/internal/plugin"
)

const communityIndexURL = "https://raw.githubusercontent.com/LceAn/GGDesk/main/go-client/plugins/catalog.json"
const maxCatalogSize = plugin.MaxCatalogBytes

func readCatalogResponse(resp *http.Response) ([]byte, error) {
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("社区目录暂不可用（HTTP %d），本地插件仍可用", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxCatalogSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxCatalogSize {
		return nil, errors.New("插件目录过大")
	}
	return data, nil
}

func parseCommunityIndex(raw []byte) ([]plugin.Info, error) {
	var all []plugin.Info
	if len(raw) > maxCatalogSize || json.Unmarshal(raw, &all) != nil || all == nil || len(all) > plugin.MaxPackages {
		return nil, errors.New("社区插件目录格式不正确")
	}
	var result []plugin.Info
	ids := map[string]bool{}
	for _, info := range all {
		// Official package versions and hashes always come from the executable.
		if strings.HasPrefix(info.ID, "ggdesk.") {
			continue
		}
		sum, err := hex.DecodeString(info.SHA256)
		if err != nil || len(sum) != 32 || !info.Valid() || ids[info.ID] || !filepath.IsLocal(info.Filename()) {
			return nil, errors.New("社区目录中的插件信息无效")
		}
		ids[info.ID] = true
		result = append(result, info)
	}
	return result, nil
}

func newerPlugin(candidate, current plugin.Info) bool {
	if candidate.ID != current.ID || strings.HasPrefix(candidate.ID, "ggdesk.") {
		return false
	}
	next, okNext := parseReleaseVersion(candidate.Version)
	old, okOld := parseReleaseVersion(current.Version)
	return okNext && okOld && compareReleaseVersions(next, old) > 0
}

func (s *pluginStore) mergeIndex(extra []plugin.Info) {
	merged := slices.Clone(s.builtin)
	for _, info := range extra {
		if strings.HasPrefix(info.ID, "ggdesk.") {
			continue
		}
		if i := slices.IndexFunc(merged, func(ref plugin.Info) bool { return ref.ID == info.ID }); i >= 0 {
			if newerPlugin(info, merged[i]) {
				merged[i] = info
			}
			continue
		}
		merged = append(merged, info)
	}
	s.index = merged
}

func (s *pluginStore) cachePath() string { return filepath.Join(s.dir, "catalog-v1.json") }

func (s *pluginStore) loadCachedIndex() {
	path := s.cachePath()
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > maxCatalogSize {
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	if extra, err := parseCommunityIndex(raw); err == nil {
		s.mergeIndex(extra)
	}
}

func (s *pluginStore) refreshCatalog(raw []byte) error {
	extra, err := parseCommunityIndex(raw)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	if err := writePluginFile(s.dir, s.cachePath(), raw); err != nil {
		return err
	}
	s.mergeIndex(extra)
	return nil
}

// RefreshPluginCatalog is deliberately manual. Nothing is fetched at startup.
func (a *App) RefreshPluginCatalog() error {
	if a.plugins == nil {
		return errors.New("插件服务尚未就绪")
	}
	resp, err := pluginHTTP.Get(communityIndexURL)
	if err != nil {
		return fmt.Errorf("刷新插件目录失败：%w", err)
	}
	raw, err := readCatalogResponse(resp)
	if err != nil {
		return err
	}
	return a.plugins.refreshCatalog(raw)
}
