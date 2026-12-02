package postgres

const (
	vacancyColumns = `id
     , source
     , external_id
     , direction
     , title
     , company
     , description
     , requirements
     , education
     , experience
     , experience_years
     , format
     , salary
     , salary_min
     , salary_max
     , region_code
     , region_name
     , location
     , url
     , published_at
     , modified_at`

	queryUpsertVacancy = `insert into vacancies (id, source, external_id, direction, title, company, description,
                       requirements, education, experience, experience_years, format, salary,
                       salary_min, salary_max, region_code, region_name, location, url,
                       published_at, modified_at, synced_at)
values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22)
on conflict (id) do update
    set direction        = excluded.direction
      , title            = excluded.title
      , company          = excluded.company
      , description      = excluded.description
      , requirements     = excluded.requirements
      , education        = excluded.education
      , experience       = excluded.experience
      , experience_years = excluded.experience_years
      , format           = excluded.format
      , salary           = excluded.salary
      , salary_min       = excluded.salary_min
      , salary_max       = excluded.salary_max
      , region_code      = excluded.region_code
      , region_name      = excluded.region_name
      , location         = excluded.location
      , url              = excluded.url
      , published_at     = excluded.published_at
      , modified_at      = excluded.modified_at
      , synced_at        = excluded.synced_at`

	queryDeleteSyncedBefore = `delete from vacancies where synced_at < $1`

	querySelectLastSyncedAt = `select max(synced_at) from vacancies`

	// Пустой параметр фильтра означает «не фильтровать»; $3 — шаблон ILIKE с экранированными % и _.
	listCondition = `where ($1 = '' or direction = $1)
  and ($2 = '' or region_code = $2)
  and ($3 = '' or title ilike $3 escape '\')
  and (not $4 or experience_years = 0)`

	querySelectVacancies = `select ` + vacancyColumns + `
from vacancies
` + listCondition + `
order by modified_at desc, id
limit $5 offset $6`

	queryCountVacancies = `select count(*)
from vacancies
` + listCondition

	querySelectVacancy = `select ` + vacancyColumns + `
from vacancies
where id = $1`

	// Внутри одного кода источник иногда пишет разные названия (Краснодарский край и «Сириус»),
	// поэтому берётся самое частое.
	querySelectRegions = `select region_code
     , mode() within group (order by region_name) as region_name
     , count(*)         as count
from vacancies
where region_code <> ''
group by region_code
order by count desc, region_code`
)
