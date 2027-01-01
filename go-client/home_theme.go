package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	homeJPEGPrefix    = "data:image/jpeg;base64,"
	maxHomePhotoBytes = 8 << 20
)

func homePhotoID(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:16])
}

func homePhotoPath(id string) (string, error) {
	if len(id) != 32 || strings.ToLower(id) != id {
		return "", errors.New("无效的背景图片编号")
	}
	if _, err := hex.DecodeString(id); err != nil {
		return "", errors.New("无效的背景图片编号")
	}
	dir := filepath.Join(dataDir(), "appearance")
	if info, err := os.Lstat(dir); err == nil && !info.IsDir() {
		return "", errors.New("背景图片目录无效")
	} else if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	return filepath.Join(dir, "wallpaper-"+id+".jpg"), nil
}

func checkHomePhoto(data []byte) error {
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 10_000_000 {
		return errors.New("背景图片尺寸或格式不正确")
	}
	if _, err := jpeg.Decode(bytes.NewReader(data)); err != nil {
		return errors.New("背景图片已损坏")
	}
	return nil
}

func validateHomeFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > maxHomePhotoBytes {
		return errors.New("未找到背景图片，请重新选择")
	}
	return nil
}

// LoadHomeWallpaper 只读取本程序管理的副本，不接收本机路径。
func (a *App) LoadHomeWallpaper(id string) (string, error) {
	path, err := homePhotoPath(id)
	if err != nil {
		return "", err
	}
	if err := validateHomeFile(path); err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxHomePhotoBytes+1))
	if err != nil || len(data) > maxHomePhotoBytes || homePhotoID(data) != id {
		return "", errors.New("背景图片已损坏，请重新选择")
	}
	return homeJPEGPrefix + base64.StdEncoding.EncodeToString(data), nil
}

// 临时文件与目的文件同目录。先写新图片，配置成功后再回收旧图片。
func writeHomeFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".ggdesk-theme-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err = file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

// SaveHomeTheme 只有第一次选图才传图像；之后调节外观只更新很小的 JSON。
func (a *App) SaveHomeTheme(raw, imageURL string) (string, error) {
	var theme map[string]json.RawMessage
	if len(raw) > 4096 || json.Unmarshal([]byte(raw), &theme) != nil || theme == nil {
		return "", errors.New("首页主题配置无效")
	}
	var bg, id string
	if json.Unmarshal(theme["background"], &bg) != nil || json.Unmarshal(theme["photo"], &id) != nil {
		return "", errors.New("首页主题配置不完整")
	}
	switch bg {
	case "prism":
		theme["background"] = json.RawMessage(`"glass"`)
	case "glass", "dawn", "coast", "dusk", "solid", "photo":
	default:
		return "", errors.New("未知的背景类型")
	}

	var photo []byte
	if imageURL != "" {
		s, ok := strings.CutPrefix(imageURL, homeJPEGPrefix)
		if !ok || len(s) > base64.StdEncoding.EncodedLen(maxHomePhotoBytes) {
			return "", errors.New("请选择 8 MB 以内的 JPEG 背景副本")
		}
		var err error
		photo, err = base64.StdEncoding.DecodeString(s)
		if err != nil || len(photo) > maxHomePhotoBytes {
			return "", errors.New("背景图片编码无效")
		}
		if err := checkHomePhoto(photo); err != nil {
			return "", err
		}
		id = homePhotoID(photo)
		theme["photo"], _ = json.Marshal(id)
	}
	if bg == "photo" && id == "" {
		return "", errors.New("请选择一张背景图片")
	}
	encoded, err := json.Marshal(theme)
	if err != nil || len(encoded) > 4096 {
		return "", errors.New("首页主题配置过长")
	}

	configMu.Lock()
	defer configMu.Unlock()
	path := configFilePath()
	ini, err := loadINI(path)
	if err != nil {
		return "", err
	}
	var old struct{ Photo string }
	_ = json.Unmarshal([]byte(ini["Settings"]["launcher_theme"]), &old)
	var newPath string
	if id != "" {
		newPath, err = homePhotoPath(id)
		if err != nil {
			return "", err
		}
		if len(photo) > 0 {
			if err := writeHomeFile(newPath, photo); err != nil {
				return "", fmt.Errorf("保存背景图片：%w", err)
			}
		} else if id != old.Photo {
			return "", errors.New("背景图片已更改，请重新打开主题设置")
		} else if bg == "photo" {
			if err := validateHomeFile(newPath); err != nil {
				return "", err
			}
		}
	}
	ini["Settings"]["launcher_theme"] = string(encoded)
	if err := writeHomeFile(path, encodeINI(ini)); err != nil {
		if newPath != "" && id != old.Photo {
			_ = os.Remove(newPath)
		}
		return "", fmt.Errorf("保存首页主题：%w", err)
	}
	if old.Photo != id {
		if oldPath, err := homePhotoPath(old.Photo); err == nil {
			_ = os.Remove(oldPath)
		}
	}
	return string(encoded), nil
}
