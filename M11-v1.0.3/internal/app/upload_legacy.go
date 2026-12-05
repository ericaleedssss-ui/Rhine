package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func (a *app) legacyUploadQueue() string {
	path := a.uploadQueuePath()
	if path == "" || a.uploadQueueCount() != 0 {
		return ""
	}
	return filepath.Join(filepath.Dir(path), "upload-queue.json")
}

func (a *app) restoreLegacyUploads() {
	path := a.legacyUploadQueue()
	if path == "" {
		return
	}
	if err := migrateOldUploadQueue(path, a.uploadQueuePath(), a.up.user); err != nil {
		a.toast = "恢复旧上传列表失败"
		a.redraw()
		return
	}
	a.up.view.legacy = false
	a.up.queue.restored = false
	a.restoreUploadQueue()
	a.redraw()
}

// migrateOldUploadQueue records which account claimed these legacy jobs before
// writing them. A restart between committing and removing the old file can
// then recognize the committed copy and finish for the same account.
func migrateOldUploadQueue(old, path string, user int64) error {
	data, err := os.ReadFile(old)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var legacy queueFile[cloudUpload, cloudUpload]
	if err := json.Unmarshal(data, &legacy); err != nil {
		return err // Keep unreadable legacy contents on disk.
	}

	ownerPath := old + ".owner"
	fingerprint := fmt.Sprintf("%x ", sha256.Sum256(data))
	claim := fingerprint + strconv.FormatInt(user, 10)
	owner, err := os.ReadFile(ownerPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	claimed := strings.HasPrefix(string(owner), fingerprint)
	if claimed && string(owner) != claim {
		return nil
	}

	current, err := os.ReadFile(path)
	switch {
	case err == nil:
		if !claimed {
			return nil // A queue already belongs to this account.
		}
		if !bytes.Equal(current, data) {
			return errors.New("saved upload queue differs from the claimed legacy queue")
		}
	case errors.Is(err, os.ErrNotExist):
		if !claimed {
			if err := writeFileAtomic(ownerPath, []byte(claim), 0o600); err != nil {
				return err
			}
		}
		if err := writeFileAtomic(path, data, 0o600); err != nil {
			return err
		}
	default:
		return err
	}
	if err := os.Remove(old); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	os.Remove(ownerPath)
	return nil
}
