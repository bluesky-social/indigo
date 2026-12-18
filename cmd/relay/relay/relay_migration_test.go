package relay

import (
	"testing"

	"github.com/bluesky-social/indigo/cmd/relay/relay/models"
	"github.com/stretchr/testify/require"
)

func TestMigrateSQLiteCreatesAccountHostIndex(t *testing.T) {
	r, db := testRelayWithHostDB(t)
	require.NoError(t, r.MigrateDatabase())
	require.True(t, db.Migrator().HasIndex(&models.Account{}, "idx_account_host_id"))
	require.NoError(t, r.MigrateDatabase())
}
