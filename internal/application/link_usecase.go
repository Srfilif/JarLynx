package application

import (
	"context"
	"fmt"

	"linkdrop/internal/domain"
	"linkdrop/internal/repositories"
)

// CreateLinkUseCase — application layer isolates business orchestration from transport and DB.
type CreateLinkUseCase struct {
	repo repositories.LinkRepo
}

func NewCreateLinkUseCase(repo repositories.LinkRepo) *CreateLinkUseCase {
	return &CreateLinkUseCase{repo: repo}
}

func (uc *CreateLinkUseCase) Execute(ctx context.Context, link *domain.Link) (*domain.Link, error) {
	// Domain rule: code must be valid (enforced by domain earlier or service)
	if link.Code == "" {
		return nil, fmt.Errorf("link code required")
	}
	if err := uc.repo.Create(ctx, link); err != nil {
		return nil, fmt.Errorf("link repo create: %w", err)
	}
	return link, nil
}

// ResolveLinkUseCase handles redirect logic with domain rules.
type ResolveLinkUseCase struct {
	repo repositories.LinkRepo
}

func NewResolveLinkUseCase(repo repositories.LinkRepo) *ResolveLinkUseCase {
	return &ResolveLinkUseCase{repo: repo}
}

func (uc *ResolveLinkUseCase) Execute(ctx context.Context, code string) (*domain.Link, string, error) {
	link, err := uc.repo.FindByCode(ctx, code)
	if err != nil {
		return nil, "", err
	}
	// Domain lifecycle rule — the entity decides if usable
	if !link.IsUsable() {
		return link, "not_usable", fmt.Errorf("link not usable")
	}
	return link, "resolved", nil
}