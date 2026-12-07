package postgres

const (
	// Начальное состояние '{}' — модуль career сам дополняет пустые поля при чтении.
	queryInsertUser = `insert into users (id, login, password, state)
values ($1, $2, $3, '{}'::jsonb)`

	querySelectCredentialsByLogin = `select id
     , password
from users
where login = $1`

	queryUpdatePasswordHash = `update users set password = $2 where id = $1`

	queryInsertSession = `insert into sessions (token_hash, user_id, expires_at)
values ($1, $2, now() + $3 * interval '1 second')`

	querySelectSessionUserID = `select user_id
from sessions
where token_hash = $1
  and expires_at > now()`

	queryDeleteSession = `delete from sessions where token_hash = $1`

	// Суммы расходов остаются, чтобы удаление аккаунта не сбрасывало общий бюджет.
	queryAnonymizeAIRequests = `update ai_requests
set result       = null
  , request_hash = ''
  , kind         = ''
where user_id = $1`

	queryDeleteUser = `delete from users where id = $1`

	queryHitRateLimit = `insert into auth_attempts (bucket, hits, window_start)
values ($1, 1, now())
on conflict (bucket) do update
    set hits         = case
                           when auth_attempts.window_start < now() - $2 * interval '1 second' then 1
                           else auth_attempts.hits + 1 end
      , window_start = case
                           when auth_attempts.window_start < now() - $2 * interval '1 second' then now()
                           else auth_attempts.window_start end
returning hits`
)
