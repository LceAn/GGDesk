package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func newClipboardTestStore(t *testing.T) clipboardStore {
	t.Helper()
	// Synthetic codec, no Windows credentials or user profile involved.
	const prefix = "mock-container:"
	return clipboardStore{
		path: filepath.Join(t.TempDir(), "private", "test.dpapi"),
		protect: func(data []byte) ([]byte, error) {
			return append([]byte(prefix), data...), nil
		},
		unprotect: func(data []byte) ([]byte, error) {
			plain, ok := bytes.CutPrefix(data, []byte(prefix))
			if !ok {
				return nil, errors.New("mock: wrong container")
			}
			return plain, nil
		},
	}
}

func TestClipboardFavoritesLifecycle(t *testing.T) {
	s := newClipboardTestStore(t)
	if items, err := s.list(); err != nil || items == nil || len(items) != 0 {
		t.Fatalf("initial list: %v %v", items, err)
	}
	if _, err := os.Stat(filepath.Dir(s.path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("list created storage")
	}
	const text = "  合成\r\n<test> & \t "
	first, err := s.save(text)
	if err != nil || len(first) != 1 || first[0].Text != text || first[0].ID == "" || first[0].TimeMS == 0 {
		t.Fatalf("first save: %v %v", first, err)
	}
	if _, err := s.save(strings.TrimSpace(text)); err != nil {
		t.Fatal(err)
	}
	items, err := s.save(text)
	if err != nil || len(items) != 2 || items[0].ID != first[0].ID || items[0].Text != text {
		t.Fatalf("exact duplicate should move to front: %v %v", items, err)
	}
	if got, err := s.list(); err != nil || !reflect.DeepEqual(got, items) {
		t.Fatal("read-back mismatch")
	}
	if _, err := s.remove("../other"); err == nil {
		t.Fatal("accepted unknown ID")
	}
	remaining, err := s.remove(first[0].ID)
	if err != nil || !reflect.DeepEqual(remaining, items[1:]) {
		t.Fatal("wrong item removed")
	}
	if _, err := s.remove(remaining[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("last removal left a file")
	}
	if _, err := s.save("another"); err != nil {
		t.Fatal(err)
	}
	if s.clear() != nil || s.clear() != nil {
		t.Fatal("clear must be idempotent")
	}
	entries, err := os.ReadDir(filepath.Dir(s.path))
	if err != nil || len(entries) != 0 {
		t.Fatal("clear left files behind")
	}
}

func TestClipboardBoundsAndPreservation(t *testing.T) {
	s := newClipboardTestStore(t)
	for _, bad := range []string{"", "\t\n ", "a\x00b", "\xff", strings.Repeat("x", clipboardMaxText+1)} {
		if _, err := s.save(bad); err != errClipboardText {
			t.Fatal("invalid data accepted")
		}
	}
	maxBytes := make([]ClipboardEntry, clipboardMaxTotal/clipboardMaxText)
	for i := range maxBytes {
		maxBytes[i] = ClipboardEntry{ID: fmt.Sprint(i), Text: strings.Repeat(string(rune('a'+i)), clipboardMaxText)}
	}
	if _, err := s.write(maxBytes); err != nil {
		t.Fatal(err)
	}
	if _, err := s.save("overflow"); err != errClipboardFull {
		t.Fatal("should not evict older favorites on overflow")
	}
	if got, err := s.list(); err != nil || len(got) != clipboardMaxTotal/clipboardMaxText {
		t.Fatal("overflow changed originals")
	}
	if err := s.clear(); err != nil {
		t.Fatal(err)
	}
	maxCount := make([]ClipboardEntry, clipboardMaxItems)
	for i := range maxCount {
		maxCount[i] = ClipboardEntry{ID: fmt.Sprint(i), Text: fmt.Sprint(i)}
	}
	if _, err := s.write(maxCount); err != nil {
		t.Fatal(err)
	}
	if _, err := s.save("new"); err != errClipboardFull {
		t.Fatal("item cap not enforced")
	}
	if _, err := s.save("0"); err != nil {
		t.Fatal("existing favorite should still move to front")
	}
}

func TestClipboardStorageFailsClosed(t *testing.T) {
	s := newClipboardTestStore(t)
	if _, err := s.save("keep me"); err != nil {
		t.Fatal(err)
	}
	failing := s
	failing.protect = func([]byte) ([]byte, error) { return nil, errors.New("private details") }
	if _, err := failing.save("do not persist"); err != errClipboardStorage {
		t.Fatal("codec error leaked or fell back to plaintext")
	}
	if got, err := s.list(); err != nil || len(got) != 1 || got[0].Text != "keep me" {
		t.Fatal("failed write replaced original")
	}
	for _, bad := range []string{"", "different user", "mock-container:null", "mock-container:[{}]", "mock-container:{bad"} {
		if err := os.WriteFile(s.path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := s.save("new"); err != errClipboardStorage {
			t.Fatal("invalid storage accepted")
		}
		if got, err := os.ReadFile(s.path); err != nil || string(got) != bad {
			t.Fatal("invalid storage overwritten")
		}
	}
	if err := s.clear(); err != nil {
		t.Fatal(err)
	}
}

func TestClipboardConcurrentSaves(t *testing.T) {
	s := newClipboardTestStore(t)
	const count = 4
	done := make(chan error, count)
	for i := range count {
		go func() {
			_, err := s.save(fmt.Sprint("synthetic-", i))
			done <- err
		}()
	}
	for range count {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	if got, err := s.list(); err != nil || len(got) != count {
		t.Fatalf("concurrent saves: %d %v", len(got), err)
	}
}
