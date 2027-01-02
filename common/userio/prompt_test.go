package userio

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpdateTreeSelection_SpaceTogglesAndEnterConfirms(t *testing.T) {
	m := &BubbleTeaSeedablesPrompter{
		IsTreeChoices: true,
		TreeChoices: []PromptTreeElement{
			{Title: "products", CounterIndex: 0},
			{Title: "customers", CounterIndex: 1},
		},
		ElementsCount: 2,
	}

	_, cmd := UpdateTreeSelection(m, tea.KeyMsg{Type: tea.KeySpace})
	assert.Nil(t, cmd)
	require.Len(t, m.TreeChoices, 2)
	assert.True(t, m.TreeChoices[0].Selected)
	assert.False(t, m.TreeChoices[1].Selected)

	_, cmd = UpdateTreeSelection(m, tea.KeyMsg{Type: tea.KeyEnter})
	require.NotNil(t, cmd)
	assert.Equal(t, tea.QuitMsg{}, cmd())
	assert.True(t, m.TreeChoices[0].Selected, "enter must confirm without changing selection")
	assert.False(t, m.TreeChoices[1].Selected)
}

func TestUpdateTreeSelection_ChildSelectionSyncsParent(t *testing.T) {
	m := &BubbleTeaSeedablesPrompter{
		TreeChoices: []PromptTreeElement{
			{
				Title:        "core",
				CounterIndex: 0,
				SubElements: []PromptTreeElement{
					{Title: "products", CounterIndex: 1},
					{Title: "customers", CounterIndex: 2},
				},
			},
		},
		ElementsCount: 3,
		cursor:        2,
	}

	_, cmd := UpdateTreeSelection(m, tea.KeyMsg{Type: tea.KeySpace})
	assert.Nil(t, cmd)
	assert.True(t, m.TreeChoices[0].Selected, "selecting a child should select its parent")
	assert.True(t, m.TreeChoices[0].SubElements[1].Selected)
	assert.False(t, m.TreeChoices[0].SubElements[0].Selected)

	_, cmd = UpdateTreeSelection(m, tea.KeyMsg{Type: tea.KeySpace})
	assert.Nil(t, cmd)
	assert.False(t, m.TreeChoices[0].Selected, "clearing the last child should clear its parent")
}

func TestTreeSelectionView_PartialAndFullModuleSelection(t *testing.T) {
	m := &BubbleTeaSeedablesPrompter{
		IsTreeChoices: true,
		TreeChoices: []PromptTreeElement{
			{
				Title:        "core",
				CounterIndex: 0,
				SubElements: []PromptTreeElement{
					{Title: "products", CounterIndex: 1, Selected: true},
					{Title: "customers", CounterIndex: 2, Selected: false},
				},
			},
		},
		FullySelectedTreeChar: "X",
		SemiSelectedTreeChar:  "-",
		UnselectedTreeChar:    " ",
	}

	view := m.View()
	assert.Contains(t, view, "[-] core")
	assert.Contains(t, view, "[X] products")
	assert.Contains(t, view, "[ ] customers")

	m.TreeChoices[0].SubElements[1].Selected = true
	SyncParentSelections(m.TreeChoices)
	view = m.View()
	assert.Contains(t, view, "[X] core")
	assert.Contains(t, view, "[X] customers")
}
