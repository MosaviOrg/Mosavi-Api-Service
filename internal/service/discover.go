package service

import (
	"context"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
)

// DiscoverService provides methods to get discover items
type DiscoverService struct {
	discoverRepo *repo.DiscoverRepo
}

// NewDiscoverService creates a new instance of DiscoverService
func NewDiscoverService(repo *repo.DiscoverRepo) *DiscoverService {
	return &DiscoverService{
		discoverRepo: repo,
	}
}

// GetActiveItems retrieves active discover items for the specified language
func (s *DiscoverService) GetActiveItems(ctx context.Context, lang string) ([]res.GetDiscoverResponse, error) {
	// Fallback to English if language not supported
	if lang != "zh" && lang != "jp" && lang != "ru" {
		lang = "en"
	}

	items, err := s.discoverRepo.GetActiveItemsByLanguage(ctx, lang)
	if err != nil {
		return nil, err
	}

	// If no items found for the requested language, fallback to English
	if len(items) == 0 && lang != "en" {
		items, err = s.discoverRepo.GetActiveItemsByLanguage(ctx, "en")
		if err != nil {
			return nil, err
		}
	}

	result := make([]res.GetDiscoverResponse, 0, len(items))
	for _, item := range items {
		result = append(result, res.GetDiscoverResponse{
			DiscoverID:   item.DiscoverID,
			Icon:         item.Icon,
			DarkModeIcon: item.DarkModeIcon,
			Title:        item.Title,
			Method:       item.Method,
			Type:         item.Type,
			Url:          item.URL,
		})
	}

	return result, nil
}
