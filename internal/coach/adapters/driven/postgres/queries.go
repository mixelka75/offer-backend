package postgres

const (
	// Суммы берутся за текущий месяц UTC (сессия открывается с timezone=UTC).
	querySelectMonthlySpend = `select coalesce(sum(cost), 0)                                    as total
     , coalesce(sum(cost) filter (where user_id = $1), 0)          as user_spent
     , count(*) filter (where user_id = $1
    and created_at >= date_trunc('day', now()))                     as daily
from ai_requests
where created_at >= date_trunc('month', now())`

	// Резерв (cost) сохраняется: оборванный запрос мог быть оплачен.
	queryMarkStaleFailed = `update ai_requests
set status      = 'failed'
  , finished_at = now()
where status = 'pending'
  and created_at < now() - $1 * interval '1 second'`
)
