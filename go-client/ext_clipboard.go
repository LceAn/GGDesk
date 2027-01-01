package main

import "errors"

// Windows history is a one-shot snapshot, never part of the favorites store.
func (a *App) ReadClipboardHistory(confirmed bool) (ClipboardSnapshot, error) {
	if err := a.requireExtension(clipboardExtensionID); err != nil {
		return ClipboardSnapshot{}, err
	}
	if !confirmed {
		return ClipboardSnapshot{}, errClipboardConsent
	}
	return clipboardReadWindows(false), nil
}

func (a *App) ReadClipboardCurrentText(confirmed bool) (string, error) {
	if err := a.requireExtension(clipboardExtensionID); err != nil {
		return "", err
	}
	if !confirmed {
		return "", errClipboardConsent
	}
	snapshot := clipboardReadWindows(true)
	if len(snapshot.Items) != 1 {
		return "", errors.New("未读到可用的纯文本，请手动粘贴")
	}
	return snapshot.Items[0].Text, nil
}

func (a *App) OpenClipboardSettings() error {
	if err := a.requireExtension(clipboardExtensionID); err != nil {
		return err
	}
	return clipboardOpenSettings()
}

func (a *App) ListClipboardFavorites() ([]ClipboardEntry, error) {
	if err := a.requireExtension(clipboardExtensionID); err != nil {
		return nil, err
	}
	return clipboardLocalStore().list()
}

func (a *App) SaveClipboardFavorite(text string) ([]ClipboardEntry, error) {
	if err := a.requireExtension(clipboardExtensionID); err != nil {
		return nil, err
	}
	return clipboardLocalStore().save(text)
}

func (a *App) RemoveClipboardFavorite(id string) ([]ClipboardEntry, error) {
	if err := a.requireExtension(clipboardExtensionID); err != nil {
		return nil, err
	}
	return clipboardLocalStore().remove(id)
}

func (a *App) ClearClipboardFavorites(confirmed bool) error {
	if err := a.requireExtension(clipboardExtensionID); err != nil {
		return err
	}
	if !confirmed {
		return errClipboardConsent
	}
	return clipboardLocalStore().clear()
}
