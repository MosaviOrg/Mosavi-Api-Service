package repo

import (
	"testing"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/stretchr/testify/assert"
)

// Security: when the mosavi-groups client is missing an error must be returned (the write is rejected on failure), and it must not be let through as a legacy group.
func TestGroupExistsInMosaviGroups_NilClientFailsClosed(t *testing.T) {
	for name, r := range map[string]*ChatEphemeralConfigRepo{
		"nil client":    NewChatEphemeralConfigRepo(nil, nil),
		"nil gorm conn": NewChatEphemeralConfigRepo(nil, &infra.MossGroupDBClient{}),
	} {
		exists, err := r.GroupExistsInMosaviGroups(apicontext.New(), "group-1")
		assert.Error(t, err, name)
		assert.False(t, exists, name)
	}
}
