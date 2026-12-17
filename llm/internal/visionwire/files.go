/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package visionwire

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/diillson/chatcli/models"
)

// Providers whose request is one flat text (Devin, StackSpot) hand images
// over as files beside it. The transcript keeps a placeholder where each
// image was, naming its file.

// imageFileExt maps a canonical image media type to a file extension.
var imageFileExt = map[string]string{
	"image/png":  ".png",
	"image/jpeg": ".jpg",
	"image/gif":  ".gif",
	"image/webp": ".webp",
}

const (
	imagePlaceholderFmt = "\n[Attached image: %s%s]"
	imageLinkFmt        = "\n[Attached image by link: %s]"
)

// ImageFile is one distinct image of a conversation.
type ImageFile struct {
	Name    string // file name, derived from the content
	Data    []byte
	Current bool // attached after the last assistant reply
}

// ImageFileName names an image after its content, so its placeholder is the
// same on every turn (the prompt prefix stays cacheable) and a repeated
// image is sent once. "" when there are no usable bytes.
func ImageFileName(img models.ImageContent) string {
	if len(img.Data) == 0 {
		return ""
	}
	mime, ok := models.NormalizeImageMediaType(img.MediaType)
	if !ok {
		if mime, ok = models.DetectImageMediaType(img.Data); !ok {
			return ""
		}
	}
	sum := sha256.Sum256(img.Data)
	return "image-" + hex.EncodeToString(sum[:6]) + imageFileExt[mime]
}

// ImagePlaceholders is the text that stands for a message's images in a
// flattened transcript.
func ImagePlaceholders(m models.Message) string {
	var b strings.Builder
	for _, img := range m.Images {
		if name := ImageFileName(img); name != "" {
			original := ""
			if fn := strings.Join(strings.Fields(img.FileName), " "); fn != "" {
				original = " (" + fn + ")"
			}
			fmt.Fprintf(&b, imagePlaceholderFmt, name, original)
		} else if img.URL != "" {
			fmt.Fprintf(&b, imageLinkFmt, img.URL)
		}
	}
	return b.String()
}

// ImageFiles lists the distinct images of the history in order.
func ImageFiles(history []models.Message) []ImageFile {
	lastReply := -1
	for i, m := range history {
		if strings.EqualFold(strings.TrimSpace(m.Role), "assistant") {
			lastReply = i
		}
	}
	var out []ImageFile
	index := map[string]int{}
	for i, m := range history {
		for _, img := range m.Images {
			name := ImageFileName(img)
			if name == "" {
				continue
			}
			at, seen := index[name]
			if !seen {
				at = len(out)
				index[name] = at
				out = append(out, ImageFile{Name: name, Data: img.Data})
			}
			out[at].Current = out[at].Current || i > lastReply
		}
	}
	return out
}

// AnyImages reports whether any message carries a valid image.
func AnyImages(history []models.Message) bool {
	for _, m := range history {
		if HasImages(m.Images) {
			return true
		}
	}
	return false
}
