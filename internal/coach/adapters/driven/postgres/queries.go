package postgres

// Ключ глобальной advisory-блокировки резервирования: проверка бюджета и вставка резерва
// выполняются строго по одной, чтобы параллельные запросы не превысили общий лимит.
const reserveLockKey = 762832

const (
	querySelectReserveLock = `select pg_advisory_xact_lock($1)`

	querySelectRequest = `select request_hash
     , status
     , result
from ai_requests
where request_key = $1
  and user_id = $2`

	querySelectStateForUpdate = `select state
     , revision
from users
where id = $1
    for update`

	queryCountPending = `select count(*)
from ai_requests
where user_id = $1
  and status = 'pending'`

	// Суммы берутся за текущий месяц UTC (сессия открывается с timezone=UTC).
	querySelectMonthlySpend = `select coalesce(sum(cost), 0)                           as total
     , coalesce(sum(cost) filter (where user_id = $1), 0) as user_spent
     , count(*) filter (where user_id = $1
    and created_at >= date_trunc('day', now()))            as daily
from ai_requests
where created_at >= date_trunc('month', now())`

	queryInsertPending = `insert into ai_requests (user_id, request_key, request_hash, kind, status, cost)
values ($1, $2, $3, $4, 'pending', $5)`

	queryMarkDone = `update ai_requests
set status      = 'done'
  , result      = $2
  , cost        = $3
  , finished_at = now()
where request_key = $1`

	queryMarkFailed = `update ai_requests
set status      = 'failed'
  , cost        = $2
  , finished_at = now()
where request_key = $1`

	// Резерв (cost) сохраняется: оборванный запрос мог быть оплачен.
	queryMarkStaleFailed = `update ai_requests
set status      = 'failed'
  , finished_at = now()
where status = 'pending'
  and created_at < now() - $1 * interval '1 second'`
)
