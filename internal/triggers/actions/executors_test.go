package actions

import (
	"testing"

	"github.com/solo-io/customer360/internal/triggers"
)

func TestExecutorsImplementInterface(t *testing.T) {
	_ = t
	var _ triggers.ActionExecutor = (*FieldMutationExecutor)(nil)
	var _ triggers.ActionExecutor = (*AgentExecutor)(nil)
}
