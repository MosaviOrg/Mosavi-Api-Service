package service

import (
	"context"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
)

// DisappearingMessageService handles business logic for disappearing messages
type DisappearingMessageService struct {
	repo *repo.DisappearingMessageRepo
}

// NewDisappearingMessageService creates a new DisappearingMessageService
func NewDisappearingMessageService(repo *repo.DisappearingMessageRepo) *DisappearingMessageService {
	return &DisappearingMessageService{
		repo: repo,
	}
}

// deduplicateEventIDs removes duplicate event IDs while preserving order
func deduplicateEventIDs(eventIDs []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0)

	for _, id := range eventIDs {
		if !seen[id] {
			seen[id] = true
			result = append(result, id)
		}
	}
	return result
}

// deduplicateEvents removes duplicate events while preserving order
func deduplicateEvents(events []req.DisappearingMessageOpenEvent) []req.DisappearingMessageOpenEvent {
	seen := make(map[string]bool)
	result := make([]req.DisappearingMessageOpenEvent, 0)

	for _, event := range events {
		if !seen[event.ID] {
			seen[event.ID] = true
			result = append(result, event)
		}
	}
	return result
}

// GetStatus retrieves the status of multiple disappearing messages
func (s *DisappearingMessageService) GetStatus(ctx context.Context, userPubkey string, eventIDs []string) ([]res.MessageStatusResult, error) {
	// Deduplicate event IDs
	uniqueEventIDs := deduplicateEventIDs(eventIDs)

	// Get status from repository
	statusMap, err := s.repo.GetMessagesStatus(ctx, userPubkey, uniqueEventIDs)
	if err != nil {
		return nil, err
	}

	// Convert map to array while preserving order
	results := make([]res.MessageStatusResult, 0, len(uniqueEventIDs))
	for _, id := range uniqueEventIDs {
		if status, exists := statusMap[id]; exists {
			results = append(results, res.MessageStatusResult{
				ID:     id,
				State:  status.State,
				BurnAt: status.BurnAt,
			})
		}
	}

	return results, nil
}

// UpdateStatus updates the reading status of multiple disappearing messages
func (s *DisappearingMessageService) UpdateStatus(ctx context.Context, userPubkey string, events []req.DisappearingMessageOpenEvent) ([]res.MessageStatusResult, error) {
	// Deduplicate events
	uniqueEvents := deduplicateEvents(events)

	// Update status in repository
	statusMap, err := s.repo.UpdateMessagesStatus(ctx, userPubkey, uniqueEvents)
	if err != nil {
		return nil, err
	}

	// Convert map to array while preserving order
	results := make([]res.MessageStatusResult, 0, len(uniqueEvents))
	for _, event := range uniqueEvents {
		if status, exists := statusMap[event.ID]; exists {
			results = append(results, res.MessageStatusResult{
				ID:     event.ID,
				State:  status.State,
				BurnAt: status.BurnAt,
			})
		}
	}

	return results, nil
}
