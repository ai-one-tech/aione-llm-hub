package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/db/sqlc"
	"aione-llm-hub/server/internal/usecase/port"
)

type providerRepository struct{ q *sqlc.Queries }

func NewProviderRepository(pool *pgxpool.Pool) port.ProviderRepository {
	return &providerRepository{q: sqlc.New(pool)}
}

func toProvider(r sqlc.Provider) *domain.Provider {
	return &domain.Provider{
		ID: r.ID, Name: r.Name, Type: r.Type, BaseURL: r.BaseUrl, Credential: r.Credential,
		Status: r.Status, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func (r *providerRepository) List(ctx context.Context) ([]domain.Provider, error) {
	rows, err := r.q.ListProviders(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Provider, 0, len(rows))
	for _, row := range rows {
		out = append(out, *toProvider(row))
	}
	return out, nil
}

func (r *providerRepository) Get(ctx context.Context, id int64) (*domain.Provider, error) {
	row, err := r.q.GetProvider(ctx, id)
	if err != nil {
		return nil, mapErr(err)
	}
	return toProvider(row), nil
}

func (r *providerRepository) Create(ctx context.Context, p *domain.Provider) (*domain.Provider, error) {
	row, err := r.q.CreateProvider(ctx, sqlc.CreateProviderParams{
		Name: p.Name, Type: p.Type, BaseUrl: p.BaseURL, Credential: p.Credential, CreatedBy: p.CreatedBy,
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return toProvider(row), nil
}

func (r *providerRepository) Update(ctx context.Context, id int64, name, baseURL, credential string) (*domain.Provider, error) {
	row, err := r.q.UpdateProvider(ctx, sqlc.UpdateProviderParams{ID: id, Name: name, BaseUrl: baseURL, Column4: credential})
	if err != nil {
		return nil, mapErr(err)
	}
	return toProvider(row), nil
}

func (r *providerRepository) SetStatus(ctx context.Context, id int64, status string) error {
	n, err := r.q.SetProviderStatus(ctx, sqlc.SetProviderStatusParams{ID: id, Status: status})
	if err != nil {
		return mapErr(err)
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *providerRepository) Delete(ctx context.Context, id int64) error {
	n, err := r.q.DeleteProvider(ctx, id)
	if err != nil {
		return mapErr(err)
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *providerRepository) CountModels(ctx context.Context, id int64) (int64, error) {
	return r.q.CountModelsOfProvider(ctx, id)
}
