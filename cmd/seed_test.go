package cmd

import (
	"testing"

	"github.com/nutrixpos/pos/common/userio"
	"github.com/nutrixpos/pos/modules"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type noopLogger struct{}

func (noopLogger) Info(string, ...interface{})    {}
func (noopLogger) Warning(string, ...interface{}) {}
func (noopLogger) Error(string, ...interface{})   {}

type fakeTreePrompter struct {
	tree []userio.PromptTreeElement
}

func (f fakeTreePrompter) Confirmation(string) (bool, error) { return true, nil }
func (f fakeTreePrompter) MultiChooseTree(_ string, _ []userio.PromptTreeElement) ([]userio.PromptTreeElement, error) {
	return f.tree, nil
}

type fakeSeederModule struct {
	seedables []string
	seeded    [][]string
}

func (f *fakeSeederModule) OnStart() func() error { return func() error { return nil } }
func (f *fakeSeederModule) OnEnd() func()         { return func() {} }
func (f *fakeSeederModule) GetSeedables() ([]string, error) {
	return f.seedables, nil
}
func (f *fakeSeederModule) Seed(entities []string, _ bool) error {
	f.seeded = append(f.seeded, entities)
	return nil
}

func TestSeedProcess_SeedChildWithoutParentSelected(t *testing.T) {
	module := &fakeSeederModule{seedables: []string{"products", "customers"}}
	sp := SeedProcess{
		Logger:  noopLogger{},
		Modules: map[string]modules.IBaseModule{"core": module},
	}
	prompter := fakeTreePrompter{tree: []userio.PromptTreeElement{
		{
			Title:    "core",
			Selected: false,
			SubElements: []userio.PromptTreeElement{
				{Title: "products", Selected: false},
				{Title: "customers", Selected: true},
			},
		},
	}}

	require.NoError(t, sp.Seed(sp.Modules, prompter))
	require.Len(t, module.seeded, 1)
	assert.Equal(t, []string{"customers"}, module.seeded[0])
}

func TestSeedProcess_SeedSkipsUnselectedModule(t *testing.T) {
	module := &fakeSeederModule{seedables: []string{"customers"}}
	sp := SeedProcess{
		Logger:  noopLogger{},
		Modules: map[string]modules.IBaseModule{"core": module},
	}
	prompter := fakeTreePrompter{tree: []userio.PromptTreeElement{
		{
			Title:    "core",
			Selected: false,
			SubElements: []userio.PromptTreeElement{
				{Title: "customers", Selected: false},
			},
		},
	}}

	require.NoError(t, sp.Seed(sp.Modules, prompter))
	assert.Empty(t, module.seeded)
}
