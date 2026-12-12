/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package providerproto

import "strings"

// Alias conflict reasons.
const (
	// AliasEmpty: an alias that is empty or only whitespace.
	AliasEmpty = "empty"
	// AliasDuplicate: the same alias on two models, or twice on one.
	AliasDuplicate = "duplicate"
	// AliasShadowsID: an alias equal to the id of another model.
	AliasShadowsID = "shadows_id"
)

// AliasConflict is one alias a host cannot honor: it would not say which
// model the person meant.
type AliasConflict struct {
	// Model is the id of the model that declares the alias.
	Model string
	// Alias is the offending alias, as declared.
	Alias string
	// Reason is one of the Alias* constants.
	Reason string
	// Other is the id of the model the alias collides with; empty for
	// AliasEmpty.
	Other string
}

// AliasConflicts checks Model.Aliases across a models/list answer. Ids and
// aliases share one namespace, compared without regard to case: an alias
// must be non-empty, must name one model only and must not be another
// model's id. An alias equal to its own model's id is redundant, not a
// conflict. The result is empty when every alias is usable.
func AliasConflicts(models []Model) []AliasConflict {
	ids := make(map[string]string, len(models))
	for _, m := range models {
		key := strings.ToLower(strings.TrimSpace(m.ID))
		if _, taken := ids[key]; key != "" && !taken {
			ids[key] = m.ID
		}
	}
	var conflicts []AliasConflict
	owners := map[string]string{}
	for _, m := range models {
		for _, alias := range m.Aliases {
			key := strings.ToLower(strings.TrimSpace(alias))
			switch {
			case key == "":
				conflicts = append(conflicts, AliasConflict{Model: m.ID, Alias: alias, Reason: AliasEmpty})
				continue
			case strings.EqualFold(strings.TrimSpace(m.ID), key):
				continue
			}
			if other, ok := ids[key]; ok {
				conflicts = append(conflicts, AliasConflict{Model: m.ID, Alias: alias, Reason: AliasShadowsID, Other: other})
				continue
			}
			if other, ok := owners[key]; ok {
				conflicts = append(conflicts, AliasConflict{Model: m.ID, Alias: alias, Reason: AliasDuplicate, Other: other})
				continue
			}
			owners[key] = m.ID
		}
	}
	return conflicts
}

// ResolveModel returns the entry of models that id names: the model with
// that id, or else the one that lists it as an alias. The comparison
// ignores case and surrounding space. An id always wins over an alias.
func ResolveModel(models []Model, id string) (Model, bool) {
	key := strings.TrimSpace(id)
	if key == "" {
		return Model{}, false
	}
	for _, m := range models {
		if strings.EqualFold(strings.TrimSpace(m.ID), key) {
			return m, true
		}
	}
	for _, m := range models {
		for _, alias := range m.Aliases {
			if strings.EqualFold(strings.TrimSpace(alias), key) {
				return m, true
			}
		}
	}
	return Model{}, false
}
