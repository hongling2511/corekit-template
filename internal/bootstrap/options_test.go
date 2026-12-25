package bootstrap

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The chart passes the secrets as environment variables: with another
// prefix than the program's, a deployment finds no database.
func TestTheChartUsesTheProgramsEnvironmentPrefix(t *testing.T) {
	values, err := os.ReadFile("../../deploy/helm/app/values.yaml")
	require.NoError(t, err)
	prefix := strings.ToUpper(strings.ReplaceAll(Name, "-", "_"))

	assert.Contains(t, string(values), "\nenvPrefix: "+prefix+"\n", "rename the program with scripts/rename.sh")
	assert.True(t, strings.HasPrefix(userPasswordEnv, prefix+"_"), userPasswordEnv)
}
