// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"net/http"
	"os"
	"path/filepath"
)

// The parts of the chat feature (chat.go) that differ between the two relays.

func chatV1JSON(w http.ResponseWriter, status int, v interface{}) { writeJSON(w, status, v) }

func chatStylePath() string {
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "VoiceStudioOBSConnectorRelay", "chat-styles.json")
	}
	return ""
}
