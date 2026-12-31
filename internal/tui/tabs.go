// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import "strings"

// tabNames are the eight top-level screens. Workflows is the board; Escalations
// is the questions/decisions list; Leases is the held-lease view; Dependencies
// is the external-dependency view; Jobs is the scheduled-jobs view; Queue is
// the Eland/Nyala queue view; Agents lists the models currently in use; System
// shows Eland's current server limits.
var tabNames = []string{"Workflows", "Escalations", "Leases", "Dependencies", "Jobs", "Queue", "Agents", "System"}

func (m *Model) activeTabIndex() int {
	if m.QuestionsOpen {
		return 1
	}
	if m.LeasesOpen {
		return 2
	}
	if m.DependenciesOpen {
		return 3
	}
	if m.JobsOpen {
		return 4
	}
	if m.QueuesOpen {
		return 5
	}
	if m.ModelsOpen {
		return 6
	}
	if m.SystemOpen {
		return 7
	}
	return 0
}

func (m *Model) setActiveTab(index int) {
	switch index {
	case 1:
		m.closeLeases()
		m.closeDependencies()
		m.closeJobs()
		m.closeQueues()
		m.closeModels()
		m.closeSystem()
		m.openQuestions()
	case 2:
		m.closeQuestions()
		m.closeDependencies()
		m.closeJobs()
		m.closeQueues()
		m.closeModels()
		m.closeSystem()
		m.QuestionNotice = ""
		m.openLeases()
	case 3:
		m.closeQuestions()
		m.closeLeases()
		m.closeJobs()
		m.closeQueues()
		m.closeModels()
		m.closeSystem()
		m.QuestionNotice = ""
		m.openDependencies()
	case 4:
		m.closeQuestions()
		m.closeLeases()
		m.closeDependencies()
		m.closeQueues()
		m.closeModels()
		m.closeSystem()
		m.QuestionNotice = ""
		m.openJobs()
	case 5:
		m.closeQuestions()
		m.closeLeases()
		m.closeDependencies()
		m.closeJobs()
		m.closeModels()
		m.closeSystem()
		m.QuestionNotice = ""
		m.openQueues()
	case 6:
		m.closeQuestions()
		m.closeLeases()
		m.closeDependencies()
		m.closeJobs()
		m.closeQueues()
		m.closeSystem()
		m.QuestionNotice = ""
		m.openModels()
	case 7:
		m.closeQuestions()
		m.closeLeases()
		m.closeDependencies()
		m.closeJobs()
		m.closeQueues()
		m.closeModels()
		m.QuestionNotice = ""
		m.openSystem()
	default:
		m.closeQuestions()
		m.closeLeases()
		m.closeDependencies()
		m.closeJobs()
		m.closeQueues()
		m.closeModels()
		m.closeSystem()
		m.QuestionNotice = ""
	}
}

func (m *Model) selectTab(delta int) {
	if delta == 0 {
		return
	}
	active := m.activeTabIndex()
	next := (active + delta) % len(tabNames)
	if next < 0 {
		next += len(tabNames)
	}
	m.setActiveTab(next)
}

// tabsRow renders the tab layer immediately below the stats view. The active
// tab carries the title-bar colour, or the inverse cursor while FocusTabs holds
// the cursor. The first character of each tab name is underlined to mark its
// Ctrl-W / Ctrl-E / Ctrl-L / Ctrl-D / Ctrl-J / Ctrl-Q / Ctrl-A / Ctrl-S accelerator.
func (m *Model) tabsRow(width int, colour bool) string {
	if width < 1 {
		return ""
	}
	active := m.activeTabIndex()
	var builder strings.Builder
	for index, name := range tabNames {
		label := tabLabel(name, colour)
		if index == active {
			escape := titleBarStyle
			if m.Focus == FocusTabs {
				escape = selectStyle
			}
			builder.WriteString(style(label, escape, colour))
		} else {
			builder.WriteString(label)
		}
		if index < len(tabNames)-1 {
			builder.WriteString(" ")
		}
	}
	row := builder.String()
	if displayWidth(row) > width {
		return line(strings.Join(tabNames, " "), width)
	}
	return padVisible(row, width)
}

// tabLabel underlines the first character of a tab name. The underline is an
// SGR attribute, so --no-color keeps the label plain text.
func tabLabel(name string, colour bool) string {
	runes := []rune(name)
	if len(runes) == 0 {
		return "  "
	}
	if !colour {
		return " " + name + " "
	}
	return " \x1b[4m" + string(runes[0]) + "\x1b[24m" + string(runes[1:]) + " "
}
