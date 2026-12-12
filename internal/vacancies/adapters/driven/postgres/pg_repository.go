package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"offer-backend/internal/shared/logging"
	"offer-backend/internal/vacancies/core/domain"
	"offer-backend/internal/vacancies/core/ports"
	"offer-backend/pkg/postgres"
)

type pgRepo struct {
	db *sqlx.DB
}

func NewPGRepository(db *sqlx.DB) ports.PGRepository {
	return &pgRepo{db: db}
}

type vacancyRow struct {
	ID              string    `db:"id"`
	Source          string    `db:"source"`
	ExternalID      string    `db:"external_id"`
	Direction       string    `db:"direction"`
	Title           string    `db:"title"`
	Company         string    `db:"company"`
	Description     string    `db:"description"`
	Requirements    []byte    `db:"requirements"`
	Education       string    `db:"education"`
	Experience      string    `db:"experience"`
	ExperienceYears int       `db:"experience_years"`
	Format          string    `db:"format"`
	Salary          string    `db:"salary"`
	SalaryMin       int       `db:"salary_min"`
	SalaryMax       int       `db:"salary_max"`
	RegionCode      string    `db:"region_code"`
	RegionName      string    `db:"region_name"`
	Location        string    `db:"location"`
	URL             string    `db:"url"`
	PublishedAt     time.Time `db:"published_at"`
	ModifiedAt      time.Time `db:"modified_at"`
}

func (r vacancyRow) toDomain() (v domain.Vacancy, err error) {
	v = domain.Vacancy{
		ID: r.ID, Source: r.Source, ExternalID: r.ExternalID, Direction: r.Direction, Title: r.Title,
		Company: r.Company, Description: r.Description, Education: r.Education, Experience: r.Experience,
		ExperienceYears: r.ExperienceYears, Format: r.Format, Salary: r.Salary, SalaryMin: r.SalaryMin,
		SalaryMax: r.SalaryMax, RegionCode: r.RegionCode, RegionName: r.RegionName, Location: r.Location,
		URL: r.URL, PublishedAt: r.PublishedAt.UTC(), ModifiedAt: r.ModifiedAt.UTC(),
	}

	if err = json.Unmarshal(r.Requirements, &v.Requirements); err != nil {
		return v, fmt.Errorf("vacancyRow.toDomain(id: %s): %w", r.ID, err)
	}

	if v.Requirements == nil {
		v.Requirements = []string{}
	}

	return v, nil
}

func (p *pgRepo) Upsert(ctx context.Context, vacancies []domain.Vacancy, syncedAt time.Time) (err error) {
	ctx, op := logging.Start(ctx, "vacanciesRepo.Upsert")
	defer op.End(&err)

	tx, err := p.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("pgRepo.Upsert.Begin: %w", err)
	}
	defer postgres.Rollback(tx)

	stmt, err := tx.PreparexContext(ctx, queryUpsertVacancy)
	if err != nil {
		return fmt.Errorf("pgRepo.Upsert.Prepare: %w", err)
	}
	defer stmt.Close()

	for _, v := range vacancies {
		requirements, marshalErr := json.Marshal(v.Requirements)
		if marshalErr != nil {
			return fmt.Errorf("pgRepo.Upsert.Marshal(id: %s): %w", v.ID, marshalErr)
		}

		if _, err = stmt.ExecContext(ctx,
			v.ID, v.Source, v.ExternalID, v.Direction, v.Title, v.Company, v.Description, requirements,
			v.Education, v.Experience, v.ExperienceYears, v.Format, v.Salary, v.SalaryMin, v.SalaryMax,
			v.RegionCode, v.RegionName, v.Location, v.URL, v.PublishedAt, v.ModifiedAt, syncedAt,
		); err != nil {
			return fmt.Errorf("pgRepo.Upsert.Exec(id: %s): %w", v.ID, err)
		}
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("pgRepo.Upsert.Commit: %w", err)
	}

	return nil
}

func (p *pgRepo) DeleteSyncedBefore(ctx context.Context, before time.Time) (deleted int64, err error) {
	ctx, op := logging.Start(ctx, "vacanciesRepo.DeleteSyncedBefore")
	defer op.End(&err)

	res, err := p.db.ExecContext(ctx, queryDeleteSyncedBefore, before)
	if err != nil {
		return 0, fmt.Errorf("pgRepo.DeleteSyncedBefore: %w", err)
	}

	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("pgRepo.DeleteSyncedBefore.RowsAffected: %w", err)
	}

	return n, nil
}

func (p *pgRepo) LastSyncedAt(ctx context.Context) (syncedAt time.Time, err error) {
	ctx, op := logging.Start(ctx, "vacanciesRepo.LastSyncedAt")
	defer op.End(&err)

	var last sql.NullTime
	if err := p.db.GetContext(ctx, &last, querySelectLastSyncedAt); err != nil {
		return time.Time{}, fmt.Errorf("pgRepo.LastSyncedAt: %w", err)
	}

	return last.Time, nil
}

func (p *pgRepo) List(ctx context.Context, f domain.ListFilter) (result []domain.Vacancy, total int, err error) {
	ctx, op := logging.Start(ctx, "vacanciesRepo.List")
	defer op.End(&err)

	pattern := ""
	if q := strings.TrimSpace(f.Query); q != "" {
		pattern = "%" + likeEscaper.Replace(q) + "%"
	}

	args := []any{f.Direction, f.Region, pattern, f.NoExperience}

	if err = p.db.GetContext(ctx, &total, queryCountVacancies, args...); err != nil {
		return nil, 0, fmt.Errorf("pgRepo.List.Count: %w", err)
	}

	var rows []vacancyRow
	if err = p.db.SelectContext(ctx, &rows, querySelectVacancies,
		append(args, f.PerPage, f.Page*f.PerPage)...); err != nil {
		return nil, 0, fmt.Errorf("pgRepo.List.Select: %w", err)
	}

	result = make([]domain.Vacancy, 0, len(rows))

	for _, row := range rows {
		v, convErr := row.toDomain()
		if convErr != nil {
			return nil, 0, convErr
		}

		result = append(result, v)
	}

	return result, total, nil
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func (p *pgRepo) Get(ctx context.Context, id string) (v domain.Vacancy, err error) {
	ctx, op := logging.Start(ctx, "vacanciesRepo.Get")
	defer op.End(&err)

	var row vacancyRow

	err = p.db.GetContext(ctx, &row, querySelectVacancy, id)
	if errors.Is(err, sql.ErrNoRows) {
		return v, domain.ErrNotFound
	}

	if err != nil {
		return v, fmt.Errorf("pgRepo.Get(id: %s): %w", id, err)
	}

	return row.toDomain()
}

func (p *pgRepo) Regions(ctx context.Context) (result []domain.Region, err error) {
	ctx, op := logging.Start(ctx, "vacanciesRepo.Regions")
	defer op.End(&err)

	result = []domain.Region{}
	if err = p.db.SelectContext(ctx, &result, querySelectRegions); err != nil {
		return nil, fmt.Errorf("pgRepo.Regions: %w", err)
	}

	return result, nil
}
