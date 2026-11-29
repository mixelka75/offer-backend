package postgres

const (
	querySelectState = `select state
     , revision
from users
where id = $1`

	querySelectStateForUpdate = querySelectState + `
    for update`

	queryCountPendingAIRequests = `select count(*)
from ai_requests
where user_id = $1
  and status = 'pending'`

	queryUpdateState = `update users
set state    = $1
  , revision = revision + 1
where id = $2
  and revision = $3`
)
