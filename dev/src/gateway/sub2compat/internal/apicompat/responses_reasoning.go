// SPDX-License-Identifier: LGPL-3.0-or-later
// Copyright (c) 2026 Wesley Liddick and Sub2API contributors.
// Token Share Mesh modifications, 2026-12-02: local package imports
// and isolated protocol-only source selection. See SOURCE.json.
package apicompat

import "strings"

// responsesReasoningText prefers the visible summary, falling back to raw
// reasoning text from compatible upstreams that leave the summary empty.
func responsesReasoningText(item ResponsesOutput) string {
	var text strings.Builder
	for _, part := range item.Summary {
		if part.Type == "summary_text" {
			_, _ = text.WriteString(part.Text)
		}
	}
	if text.Len() == 0 {
		for _, part := range item.Content {
			if part.Type == "reasoning_text" {
				_, _ = text.WriteString(part.Text)
			}
		}
	}
	return text.String()
}
