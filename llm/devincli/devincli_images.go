/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package devincli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/diillson/chatcli/llm/internal/visionwire"
)

// How an image reaches the model. The CLI's print mode takes a text prompt
// and has no attachment flag, but its own file-reading tool shows image
// files to the model as pictures, and reading is allowed in every permission
// mode. So each turn writes the conversation's images into its private
// workdir and asks the model to open them: the one native capability the
// transport preamble's "do not use your own tools" rule makes an exception
// for. The workdir, images included, is removed when the turn ends.

const (
	imagesHeader = "\nImages attached to the conversation above are saved as files in your workspace. They are the one exception to the rule about native capabilities: use your own file-reading tool, which shows image files visually, to look at them, and nothing else. If the tool takes an image size, ask for the full size. These files are yours to open directly; ChatCLI's tools cannot see them.\n"
	// The current turn's images must be looked at; earlier ones are re-sent
	// with every turn, so opening them all each time would cost a round trip
	// per image for nothing.
	imagesNowHeader   = "Open every one of these BEFORE writing your reply; the latest message is about them:\n"
	imagesEarlyHeader = "From earlier messages; open one only if your reply depends on what it shows:\n"
	imagesFooter      = "Describe only what you actually see. If a file cannot be opened, say so instead of guessing. Then write the reply, framed as instructed at the top.\n"
)

// writeImages saves the images in dir.
func writeImages(dir string, images []visionwire.ImageFile) error {
	for _, img := range images {
		if err := os.WriteFile(filepath.Join(dir, img.Name), img.Data, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// imageInstructions tells the model where the images are. It goes at the end
// of the prompt: the paths change with every workdir.
func imageInstructions(dir string, images []visionwire.ImageFile) string {
	if len(images) == 0 {
		return ""
	}
	var now, early strings.Builder
	for _, img := range images {
		b := &early
		if img.Current {
			b = &now
		}
		b.WriteString("- " + filepath.Join(dir, img.Name) + "\n")
	}
	out := imagesHeader
	if now.Len() > 0 {
		out += imagesNowHeader + now.String()
	}
	if early.Len() > 0 {
		out += imagesEarlyHeader + early.String()
	}
	return out + imagesFooter
}

// unopenedImages returns the current images no agent step of the exported
// trajectory mentions, i.e. the ones the model most likely answered without
// looking at. nil when the trajectory cannot tell.
func unopenedImages(trajectory []byte, images []visionwire.ImageFile) []string {
	var doc struct {
		Steps []json.RawMessage `json:"steps"`
	}
	if json.Unmarshal(trajectory, &doc) != nil {
		return nil
	}
	var agent bytes.Buffer
	for _, raw := range doc.Steps {
		var step atifStep
		if json.Unmarshal(raw, &step) != nil || step.Metadata.IsUserInput || strings.EqualFold(step.Source, "user") {
			continue
		}
		agent.Write(raw)
	}
	if agent.Len() == 0 {
		return nil
	}
	var missing []string
	for _, img := range images {
		if img.Current && !bytes.Contains(agent.Bytes(), []byte(img.Name)) {
			missing = append(missing, img.Name)
		}
	}
	return missing
}
