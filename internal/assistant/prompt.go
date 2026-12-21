// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package assistant

import (
	"fmt"
	"strings"

	"github.com/ayode-institute/oribi/internal/render"
)

// BuildPrompt is the per-question task. The role document carries the standing
// behaviour; this document carries the question and the response contract.
func BuildPrompt(question render.Question) string {
	var builder strings.Builder
	builder.WriteString("You are Oribi's AI Assistant. A route step asked a question and the route is suspended waiting for a human decision.\n")
	builder.WriteString("Your job is to understand the question from the recorded evidence, explain the real choice, and propose concrete options the operator can submit as the answer. You do not submit anything and you do not have the owner's authority.\n\n")
	fmt.Fprintf(&builder, "Issue: %s\n", question.Issue)
	if question.Ticket > 0 {
		fmt.Fprintf(&builder, "Ticket: %d\n", question.Ticket)
	}
	if question.Step != "" {
		fmt.Fprintf(&builder, "Step: %s\n", question.Step)
	}
	if question.State != "" {
		fmt.Fprintf(&builder, "State: %s\n", question.State)
	}
	if question.CorrelationID != "" {
		fmt.Fprintf(&builder, "Correlation: %s\n", question.CorrelationID)
	}
	if question.QuestionRecord != "" {
		fmt.Fprintf(&builder, "Question record: %s\n", question.QuestionRecord)
	}
	if question.DecisionRef != "" {
		fmt.Fprintf(&builder, "Escalation record: %s\n", question.DecisionRef)
	}
	if question.ResponseRecord != "" {
		fmt.Fprintf(&builder, "Response record: %s\n", question.ResponseRecord)
	}
	builder.WriteString("\nThe question, as recorded:\n\n")
	builder.WriteString(question.Question)
	builder.WriteString("\n\n")
	if question.Finding != "" {
		builder.WriteString("Recorded finding:\n\n")
		builder.WriteString(question.Finding)
		builder.WriteString("\n\n")
	}
	builder.WriteString("Answer with exactly one JSON object and no surrounding prose:\n")
	builder.WriteString("{\"message\":\"your explanation and the trade-offs\",\"options\":[{\"label\":\"short option name\",\"answer\":\"the exact text to submit as the route answer\",\"rationale\":\"why this option is appropriate\"}]}\n\n")
	builder.WriteString("Rules:\n")
	builder.WriteString("- The `answer` field is submitted verbatim to the requesting instance; make it a complete, self-contained answer.\n")
	builder.WriteString("- Propose at most nine options. If the evidence does not support a responsible choice, say so in `message` and return no options rather than guessing.\n")
	builder.WriteString("- Read the records and the project as needed. Do not write, edit, delete, run commands, or use MCP tools to change anything; this is an advisory conversation.\n")
	builder.WriteString("- Do not ask the route's question tool. If the operator needs more evidence, explain what is missing in `message`.\n")
	return builder.String()
}
