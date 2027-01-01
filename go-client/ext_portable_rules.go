package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	portableVersion  = 1
	portableMaxBytes = 4 << 20
	portableMaxItems = 20000
)

var (
	errPortableSize   = errors.New("规则文件超过 4 MiB")
	errPortableFormat = errors.New("规则文件格式不正确，请使用完整的 GGDesk 规则 JSON")
	portableLists     = [...]string{"blocklist", "ignored_dirs", "prog_runtimes", "bad_path_keywords"}
)

type PortableRules struct {
	Version int                 `json:"version"`
	Rules   map[string]string   `json:"rules"`
	Lists   map[string][]string `json:"lists"`
}

// Caller holds configMu. loadINI also repairs legacy section placement in
// memory, so never export the whole section or write it back as a settings bundle.
func readPortableRules(dir string) (PortableRules, error) {
	ini, err := loadINI(filepath.Join(dir, "config.ini"))
	if err != nil {
		return PortableRules{}, err
	}
	doc := PortableRules{Version: portableVersion, Rules: defaultScanRules(), Lists: map[string][]string{}}
	// scan.go reads this optional rule and defaults to .exe independently of defaultRules.
	doc.Rules["target_extensions"] = ".exe"
	for key := range doc.Rules {
		if value, ok := ini["Rules"][key]; ok && (key != "target_extensions" || value != "") {
			doc.Rules[key] = value
		}
	}
	for _, key := range portableLists {
		list, err := loadListFile(filepath.Join(dir, listFiles[key]), defaultLists[key])
		if err != nil {
			return PortableRules{}, err
		}
		doc.Lists[key] = list
	}
	if err := doc.normalize(); err != nil {
		return PortableRules{}, fmt.Errorf("本机扫描规则：%w", err)
	}
	return doc, nil
}

// Plain json.Unmarshal accepts duplicate names and case-insensitive struct
// keys. Read each object once with exact, unique field names instead.
func portableObject[T any](raw []byte, size int) (map[string]T, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return nil, errPortableFormat
	}
	fields := make(map[string]T, size)
	for dec.More() {
		token, err := dec.Token()
		name, ok := token.(string)
		if err != nil || !ok || len(fields) >= size {
			return nil, errPortableFormat
		}
		var value T
		if _, exists := fields[name]; exists || dec.Decode(&value) != nil {
			return nil, errPortableFormat
		}
		fields[name] = value
	}
	if token, err := dec.Token(); err != nil || token != json.Delim('}') || len(fields) != size {
		return nil, errPortableFormat
	}
	return fields, nil
}

func decodePortableRules(raw []byte) (PortableRules, error) {
	var doc PortableRules
	if len(raw) > portableMaxBytes {
		return doc, errPortableSize
	}
	raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	if !utf8.Valid(raw) || !json.Valid(raw) {
		return doc, errPortableFormat
	}
	fields, err := portableObject[json.RawMessage](raw, 3)
	if err != nil || json.Unmarshal(fields["version"], &doc.Version) != nil {
		return doc, errPortableFormat
	}
	if doc.Version != portableVersion {
		return doc, errors.New("不支持此规则文件版本")
	}
	doc.Rules, err = portableObject[string](fields["rules"], len(defaultRules)+1)
	if err != nil {
		return doc, err
	}
	doc.Lists, err = portableObject[[]string](fields["lists"], len(portableLists))
	if err != nil {
		return doc, err
	}
	return doc, doc.normalize()
}

func (doc PortableRules) normalize() error {
	if doc.Version != portableVersion || len(doc.Rules) != len(defaultRules)+1 || len(doc.Lists) != len(portableLists) {
		return errPortableFormat
	}
	for key := range defaultRules {
		value := doc.Rules[key]
		switch key {
		case "min_kb", "max_mb":
			n, err := strconv.ParseUint(value, 10, 31)
			if err != nil {
				return errors.New("文件大小须为 0 到 2147483647 的整数")
			}
			doc.Rules[key] = strconv.FormatUint(n, 10)
		case "dedup_threshold":
			n, err := strconv.ParseFloat(value, 64)
			if err != nil || math.IsNaN(n) || n < 0 || n > 1 {
				return errors.New("去重阈值须在 0 到 1 之间")
			}
			doc.Rules[key] = strconv.FormatFloat(n, 'g', -1, 64)
		default:
			value = strings.ToLower(value)
			if value != "true" && value != "false" {
				return fmt.Errorf("开关 %s 缺失或取值无效", key)
			}
			doc.Rules[key] = value
		}
	}
	minKB, _ := strconv.ParseInt(doc.Rules["min_kb"], 10, 64)
	maxMB, _ := strconv.ParseInt(doc.Rules["max_mb"], 10, 64)
	if maxMB > 0 && minKB > maxMB*1024 {
		return errors.New("最大文件大小不能小于最小值")
	}
	ext := doc.Rules["target_extensions"]
	if !portableLine(ext) || strings.ContainsAny(ext, `\/:<>"|?=[]`) || len(parseTargetExtensions(ext)) == 0 {
		return errors.New("扫描扩展名无效")
	}
	doc.Rules["target_extensions"] = strings.TrimSpace(ext)

	total := 0
	for _, key := range portableLists {
		items := doc.Lists[key]
		if items == nil || len(items) > portableMaxItems {
			return fmt.Errorf("名单 %s 缺失或超过 %d 项", key, portableMaxItems)
		}
		for _, item := range items {
			if !portableLine(item) {
				return fmt.Errorf("名单 %s 含无效条目", key)
			}
			total += len(item)
			if total > portableMaxBytes {
				return errPortableSize
			}
		}
		doc.Lists[key] = sortedUnique(items)
	}
	return nil
}

func portableLine(s string) bool {
	if len(s) > 4096 || !utf8.ValidString(s) || strings.ContainsAny(s, "\x00\r\n\u0085\u2028\u2029") {
		return false
	}
	s = strings.TrimSpace(s)
	return s != "" && !strings.HasPrefix(s, "#")
}
