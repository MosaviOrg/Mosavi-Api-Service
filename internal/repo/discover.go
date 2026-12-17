package repo

import (
	"context"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent/discover"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
)

// DiscoverRepo provides methods to interact with the Discover data
type DiscoverRepo struct {
	db *infra.MossDBClient
}

// NewDiscoverRepo creates a new instance of DiscoverRepo
func NewDiscoverRepo(db *infra.MossDBClient) *DiscoverRepo {
	return &DiscoverRepo{db: db}
}

// GetActiveItemsByLanguage retrieves active discover items for a specific language ordered by sort_order
func (repo *DiscoverRepo) GetActiveItemsByLanguage(ctx context.Context, language string) ([]*ent.Discover, error) {
	return repo.db.Client.Discover.Query().
		Where(
			discover.IsActive(true),
			discover.Language(language),
		).
		Order(ent.Asc(discover.FieldSortOrder)).
		All(ctx)
}

// GetByIDAndLanguage retrieves a discover item by its discover_id and language
func (repo *DiscoverRepo) GetByIDAndLanguage(ctx context.Context, discoverID string, language string) (*ent.Discover, error) {
	return repo.db.Client.Discover.Query().
		Where(
			discover.DiscoverID(discoverID),
			discover.Language(language),
		).
		Only(ctx)
}

// Create creates a new discover item for a specific language
func (repo *DiscoverRepo) Create(ctx context.Context, item *ent.Discover) (*ent.Discover, error) {
	return repo.db.Client.Discover.Create().
		SetDiscoverID(item.DiscoverID).
		SetLanguage(item.Language).
		SetIcon(item.Icon).
		SetDarkModeIcon(item.DarkModeIcon).
		SetTitle(item.Title).
		SetURL(item.URL).
		SetMethod(item.Method).
		SetType(item.Type).
		SetIsActive(item.IsActive).
		SetSortOrder(item.SortOrder).
		Save(ctx)
}

// Update updates an existing discover item
func (repo *DiscoverRepo) Update(ctx context.Context, id int, item *ent.Discover) (*ent.Discover, error) {
	builder := repo.db.Client.Discover.UpdateOneID(id)

	if item.Icon != "" {
		builder.SetIcon(item.Icon)
	}
	if item.DarkModeIcon != "" {
		builder.SetDarkModeIcon(item.DarkModeIcon)
	}
	if item.Title != "" {
		builder.SetTitle(item.Title)
	}
	if item.URL != "" {
		builder.SetURL(item.URL)
	}
	if item.Method != "" {
		builder.SetMethod(item.Method)
	}
	if item.Type != "" {
		builder.SetType(item.Type)
	}
	builder.SetIsActive(item.IsActive)
	builder.SetSortOrder(item.SortOrder)

	return builder.Save(ctx)
}

// Delete deletes a discover item (soft delete by setting is_active to false)
func (repo *DiscoverRepo) Delete(ctx context.Context, discoverID string, language string) error {
	item, err := repo.GetByIDAndLanguage(ctx, discoverID, language)
	if err != nil {
		return err
	}

	return repo.db.Client.Discover.UpdateOneID(item.ID).
		SetIsActive(false).
		Exec(ctx)
}

// DeleteAllLanguages soft deletes all language versions of a discover item
func (repo *DiscoverRepo) DeleteAllLanguages(ctx context.Context, discoverID string) error {
	_, err := repo.db.Client.Discover.Update().
		Where(discover.DiscoverID(discoverID)).
		SetIsActive(false).
		Save(ctx)
	return err
}
