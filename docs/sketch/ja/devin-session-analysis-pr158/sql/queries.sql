-- DuckDB queries for PR #158 Devin session analysis.
-- Run from docs/sketch/ja/devin-session-analysis-pr158:
--   python3 tools/run_queries.py

-- @setup_shell_classified
CREATE OR REPLACE TEMP VIEW shell_classified AS
SELECT
  *,
  CAST(start_ts AS TIMESTAMPTZ) AS start_at,
  CAST(end_ts AS TIMESTAMPTZ) AS end_at,
  duration_ms / 1000.0 AS duration_s,
  lower(coalesce(command, '')) AS cmd,
  CASE
    WHEN lower(coalesce(command, '')) LIKE '%go run ./cmd/zatudan%'
      OR lower(coalesce(command, '')) LIKE '%make storybook-laravel%'
      THEN 'server_or_watch_lifecycle'
    WHEN lower(coalesce(command, '')) LIKE '%cdp%'
      OR lower(coalesce(command, '')) LIKE '%websocket%'
      OR lower(coalesce(command, '')) LIKE '%29229%'
      THEN 'browser_cdp_debug'
    WHEN lower(coalesce(command, '')) LIKE '%playwright%'
      OR lower(coalesce(command, '')) LIKE '%/tmp/pw%'
      OR lower(coalesce(command, '')) LIKE '%pnpm dlx%'
      THEN 'browser_automation'
    WHEN lower(coalesce(command, '')) LIKE '%/events%'
      AND lower(coalesce(command, '')) LIKE '%curl%'
      THEN 'sse_probe'
    WHEN lower(coalesce(command, '')) LIKE '%go test%'
      OR lower(coalesce(command, '')) LIKE '%make test-storybook%'
      THEN 'tests_and_storybook'
    WHEN lower(coalesce(command, '')) LIKE '%laravel-go%'
      OR lower(coalesce(command, '')) LIKE '%go.laravel.com%'
      OR lower(coalesce(command, '')) LIKE '%pkg/mod/go.laravel%'
      THEN 'upstream_reference'
    WHEN lower(coalesce(command, '')) LIKE '%python3 - <<%'
      OR lower(coalesce(command, '')) LIKE '%cat >%'
      OR lower(coalesce(command, '')) LIKE '%cat >>%'
      THEN 'patch_or_script'
    WHEN lower(coalesce(command, '')) LIKE '%git%'
      OR lower(coalesce(command, '')) LIKE '%gh %'
      THEN 'git_pr'
    WHEN lower(coalesce(command, '')) LIKE '%curl%'
      OR lower(coalesce(command, '')) LIKE '%import requests%'
      THEN 'http_contract_probe'
    WHEN lower(coalesce(command, '')) LIKE '%sed -n%'
      OR lower(coalesce(command, '')) LIKE '%grep%'
      OR lower(coalesce(command, '')) LIKE '%rg %'
      OR lower(coalesce(command, '')) LIKE '%ls %'
      OR lower(coalesce(command, '')) LIKE '%find %'
      OR lower(coalesce(command, '')) LIKE '%cat %'
      THEN 'file_inspection'
    WHEN lower(coalesce(command, '')) LIKE '%lsof%'
      OR lower(coalesce(command, '')) LIKE '%ps aux%'
      OR lower(coalesce(command, '')) LIKE '%which %'
      OR lower(coalesce(command, '')) LIKE '%kill %'
      THEN 'environment_debug'
    ELSE 'other'
  END AS command_class,
  CASE
    WHEN lower(coalesce(command, '')) LIKE '%laravel-go%'
      OR lower(coalesce(command, '')) LIKE '%go.laravel.com%'
      OR lower(coalesce(command, '')) LIKE '%pkg/mod/go.laravel%'
      OR lower(coalesce(command, '')) LIKE '%cdp%'
      OR lower(coalesce(command, '')) LIKE '%websocket%'
      OR lower(coalesce(command, '')) LIKE '%29229%'
      THEN 'upstream_sync_toolchain_drift'
    WHEN lower(coalesce(command, '')) LIKE '%go test%'
      OR lower(coalesce(command, '')) LIKE '%make test-storybook%'
      OR lower(coalesce(command, '')) LIKE '%playwright%'
      OR lower(coalesce(command, '')) LIKE '%/tmp/pw%'
      OR lower(coalesce(command, '')) LIKE '%pnpm dlx%'
      OR lower(coalesce(command, '')) LIKE '%curl%'
      OR lower(coalesce(command, '')) LIKE '%import requests%'
      THEN 'oracle_error_recovery'
    WHEN lower(coalesce(command, '')) LIKE '%internal/laravelapp%'
      OR lower(coalesce(command, '')) LIKE '%resources/views%'
      OR lower(coalesce(command, '')) LIKE '%python3 - <<%'
      OR lower(coalesce(command, '')) LIKE '%cat >%'
      OR lower(coalesce(command, '')) LIKE '%cat >>%'
      THEN 'structural_modernization'
    ELSE 'operational_other'
  END AS work_kind,
  CASE
    WHEN lower(coalesce(command, '')) LIKE '%go run ./cmd/zatudan%'
      OR lower(coalesce(command, '')) LIKE '%make storybook-laravel%'
      OR duration_ms >= 300000
      THEN 0
    ELSE duration_ms
  END AS bounded_duration_ms,
  CASE
    WHEN failed = 1
      AND NOT (lower(coalesce(command, '')) LIKE '%go run ./cmd/zatudan%' OR lower(coalesce(command, '')) LIKE '%make storybook-laravel%')
      AND NOT (coalesce(exit_code, '') = '124' AND lower(coalesce(command, '')) LIKE '%timeout%curl%events%')
      THEN 1 ELSE 0
  END AS meaningful_failure
FROM read_csv_auto('data/shell_commands.csv.gz', header=true);

-- @session_overview
WITH event_bounds AS (
  SELECT
    session_order,
    count(*) AS events,
    min(CAST(coalesce(timestamp, created_ts) AS TIMESTAMPTZ)) AS first_event_at,
    max(CAST(coalesce(timestamp, created_ts) AS TIMESTAMPTZ)) AS last_event_at,
    count(*) FILTER (WHERE event_type IN ('initial_user_message', 'user_message')) AS user_messages,
    count(*) FILTER (WHERE event_type = 'devin_message') AS devin_messages,
    count(*) FILTER (WHERE event_type = 'git_push') AS git_push_events
  FROM read_csv_auto('data/events.csv.gz', header=true)
  GROUP BY session_order
), gaps AS (
  SELECT
    session_order,
    sum(GREATEST(date_diff('millisecond', event_at, next_at) - 300000, 0)) / 3600000.0 AS inactive_gap_hours
  FROM (
    SELECT
      session_order,
      CAST(coalesce(timestamp, created_ts) AS TIMESTAMPTZ) AS event_at,
      lead(CAST(coalesce(timestamp, created_ts) AS TIMESTAMPTZ)) OVER (PARTITION BY session_order ORDER BY CAST(coalesce(timestamp, created_ts) AS TIMESTAMPTZ)) AS next_at
    FROM read_csv_auto('data/events.csv.gz', header=true)
  ) x
  WHERE next_at IS NOT NULL
  GROUP BY session_order
), shell AS (
  SELECT session_order, count(*) AS shell_commands, sum(failed) AS shell_failures,
         sum(duration_ms)/3600000.0 AS shell_hours_including_servers,
         sum(bounded_duration_ms)/3600000.0 AS bounded_shell_hours
  FROM shell_classified GROUP BY session_order
), files AS (
  SELECT session_order, count(*) AS file_ops,
         count(*) FILTER (WHERE action_type IN ('edit','write','create')) AS file_writes
  FROM read_csv_auto('data/file_ops.csv.gz', header=true)
  GROUP BY session_order
)
SELECT
  e.session_order,
  e.events,
  e.first_event_at,
  e.last_event_at,
  date_diff('millisecond', e.first_event_at, e.last_event_at)/3600000.0 AS span_hours,
  GREATEST(date_diff('millisecond', e.first_event_at, e.last_event_at)/3600000.0 - coalesce(g.inactive_gap_hours,0), 0) AS active_event_hours,
  coalesce(g.inactive_gap_hours,0) AS inactive_gap_hours,
  e.user_messages,
  e.devin_messages,
  e.git_push_events,
  coalesce(s.shell_commands,0) AS shell_commands,
  coalesce(s.shell_failures,0) AS shell_failures,
  round(coalesce(s.shell_hours_including_servers,0),3) AS shell_hours_including_servers,
  round(coalesce(s.bounded_shell_hours,0),3) AS bounded_shell_hours,
  coalesce(f.file_ops,0) AS file_ops,
  coalesce(f.file_writes,0) AS file_writes
FROM event_bounds e
LEFT JOIN gaps g USING (session_order)
LEFT JOIN shell s USING (session_order)
LEFT JOIN files f USING (session_order)
ORDER BY session_order;

-- @command_class_summary
SELECT
  command_class,
  count(*) AS runs,
  sum(failed) AS failures,
  sum(meaningful_failure) AS meaningful_failures,
  round(sum(duration_ms)/1000.0,1) AS total_seconds,
  round(sum(bounded_duration_ms)/1000.0,1) AS bounded_seconds,
  round(median(duration_ms)/1000.0,2) AS median_seconds,
  round(quantile_cont(duration_ms, 0.95)/1000.0,1) AS p95_seconds
FROM shell_classified
GROUP BY command_class
ORDER BY bounded_seconds DESC, runs DESC;

-- @work_kind_summary
SELECT
  work_kind,
  count(*) AS runs,
  sum(failed) AS failures,
  sum(meaningful_failure) AS meaningful_failures,
  round(sum(duration_ms)/1000.0,1) AS total_seconds,
  round(sum(bounded_duration_ms)/1000.0,1) AS bounded_seconds
FROM shell_classified
GROUP BY work_kind
ORDER BY bounded_seconds DESC;

-- @session_command_matrix
SELECT
  session_order,
  command_class,
  count(*) AS runs,
  sum(failed) AS failures,
  sum(meaningful_failure) AS meaningful_failures,
  round(sum(duration_ms)/1000.0,1) AS total_seconds,
  round(sum(bounded_duration_ms)/1000.0,1) AS bounded_seconds
FROM shell_classified
GROUP BY session_order, command_class
ORDER BY session_order, bounded_seconds DESC;

-- @repeated_commands
SELECT
  regexp_replace(coalesce(command,''), '\s+', ' ', 'g') AS normalized_command,
  count(*) AS runs,
  count(DISTINCT session_order) AS sessions,
  sum(failed) AS failures,
  round(sum(duration_ms)/1000.0,1) AS total_seconds,
  round(max(duration_ms)/1000.0,1) AS max_seconds
FROM shell_classified
GROUP BY normalized_command
HAVING count(*) >= 2
ORDER BY runs DESC, total_seconds DESC
LIMIT 50;

-- @long_commands
SELECT
  session_order,
  command_class,
  start_ts,
  round(duration_ms/1000.0,1) AS seconds,
  exit_code,
  failed,
  left(regexp_replace(coalesce(command,''), '\s+', ' ', 'g'), 220) AS command_prefix
FROM shell_classified
ORDER BY duration_ms DESC
LIMIT 40;

-- @meaningful_failures
SELECT
  session_order,
  command_class,
  start_ts,
  round(duration_ms/1000.0,1) AS seconds,
  exit_code,
  left(regexp_replace(coalesce(command,''), '\s+', ' ', 'g'), 180) AS command_prefix,
  left(regexp_replace(coalesce(output_trunc,''), '\s+', ' ', 'g'), 240) AS output_tail
FROM shell_classified
WHERE meaningful_failure = 1
ORDER BY session_order, start_ts;

-- @file_hotspots
WITH normalized AS (
  SELECT
    *,
    CASE
      WHEN file_path LIKE '/home/ubuntu/repos/go-classic-mpa-sample/%' THEN 'repo:' || substring(file_path, length('/home/ubuntu/repos/go-classic-mpa-sample/') + 1)
      WHEN file_path LIKE '/home/ubuntu/repos/laravel-go/%' THEN 'laravel-skeleton:' || substring(file_path, length('/home/ubuntu/repos/laravel-go/') + 1)
      WHEN file_path LIKE '/home/ubuntu/go/pkg/mod/go.laravel.com@v0.2.0/%' THEN 'framework-module:' || substring(file_path, length('/home/ubuntu/go/pkg/mod/go.laravel.com@v0.2.0/') + 1)
      ELSE file_path
    END AS normalized_path
  FROM read_csv_auto('data/file_ops.csv.gz', header=true)
)
SELECT
  normalized_path,
  count(*) AS total_ops,
  count(*) FILTER (WHERE action_type='open') AS opens,
  count(*) FILTER (WHERE action_type='edit') AS edits,
  count(*) FILTER (WHERE action_type='create') AS creates,
  count(DISTINCT session_order) AS sessions,
  sum(coalesce(lines_added,0)) AS lines_added,
  sum(coalesce(lines_removed,0)) AS lines_removed
FROM normalized
GROUP BY normalized_path
ORDER BY total_ops DESC, edits DESC
LIMIT 50;

-- @file_hotspots_by_session
WITH normalized AS (
  SELECT
    *,
    CASE
      WHEN file_path LIKE '/home/ubuntu/repos/go-classic-mpa-sample/%' THEN 'repo:' || substring(file_path, length('/home/ubuntu/repos/go-classic-mpa-sample/') + 1)
      WHEN file_path LIKE '/home/ubuntu/repos/laravel-go/%' THEN 'laravel-skeleton:' || substring(file_path, length('/home/ubuntu/repos/laravel-go/') + 1)
      WHEN file_path LIKE '/home/ubuntu/go/pkg/mod/go.laravel.com@v0.2.0/%' THEN 'framework-module:' || substring(file_path, length('/home/ubuntu/go/pkg/mod/go.laravel.com@v0.2.0/') + 1)
      ELSE file_path
    END AS normalized_path
  FROM read_csv_auto('data/file_ops.csv.gz', header=true)
)
SELECT
  session_order,
  normalized_path,
  count(*) AS total_ops,
  count(*) FILTER (WHERE action_type='open') AS opens,
  count(*) FILTER (WHERE action_type='edit') AS edits,
  count(*) FILTER (WHERE action_type='create') AS creates,
  sum(coalesce(lines_added,0)) AS lines_added,
  sum(coalesce(lines_removed,0)) AS lines_removed
FROM normalized
GROUP BY session_order, normalized_path
ORDER BY session_order, total_ops DESC;

-- @tool_usage_by_session
SELECT
  session_order,
  count(*) AS shell_commands,
  count(*) FILTER (WHERE cmd LIKE '%laravel-go%' OR cmd LIKE '%go.laravel.com%' OR cmd LIKE '%pkg/mod/go.laravel%') AS laravel_reference_commands,
  count(*) FILTER (WHERE cmd LIKE '%playwright%' OR cmd LIKE '%/tmp/pw%' OR cmd LIKE '%pnpm dlx%') AS playwright_commands,
  count(*) FILTER (WHERE cmd LIKE '%cdp%' OR cmd LIKE '%websocket%' OR cmd LIKE '%29229%') AS cdp_debug_commands,
  count(*) FILTER (WHERE cmd LIKE '%go test%') AS go_test_commands,
  count(*) FILTER (WHERE cmd LIKE '%make test-storybook%') AS storybook_test_commands,
  count(*) FILTER (WHERE cmd LIKE '%curl%') AS curl_commands,
  count(*) FILTER (WHERE cmd LIKE '%import requests%') AS python_requests_commands,
  count(*) FILTER (WHERE cmd LIKE '%git%') AS git_related_commands,
  round(sum(bounded_duration_ms)/1000.0,1) AS bounded_shell_seconds
FROM shell_classified
GROUP BY session_order
ORDER BY session_order;

-- @skill_usage
SELECT
  session_order,
  skill_name,
  count(*) AS activations,
  min(timestamp) AS first_activated_at
FROM read_csv_auto('data/skills.csv.gz', header=true)
GROUP BY session_order, skill_name
ORDER BY session_order, first_activated_at;

-- @browser_usage
SELECT
  session_order,
  count(*) AS browser_events,
  count(*) FILTER (WHERE subagent_id = 'testing-agent') AS testing_agent_events,
  sum(action_count) AS browser_actions,
  min(timestamp) AS first_browser_at,
  max(timestamp) AS last_browser_at
FROM read_csv_auto('data/browser_ops.csv.gz', header=true)
GROUP BY session_order
ORDER BY session_order;

-- @message_timeline
SELECT
  session_order,
  timestamp,
  event_type,
  coalesce(username, '') AS username,
  left(regexp_replace(coalesce(message,''), '\s+', ' ', 'g'), 260) AS message_prefix
FROM read_csv_auto('data/messages.csv.gz', header=true)
ORDER BY timestamp, session_order;

-- @event_type_summary
SELECT
  category,
  event_type,
  count(*) AS events,
  count(DISTINCT session_order) AS sessions
FROM read_csv_auto('data/events.csv.gz', header=true)
GROUP BY category, event_type
ORDER BY events DESC
LIMIT 60;

-- @subagent_run_summary
SELECT
  session_order,
  count(*) AS runs,
  round(sum(duration_ms)/60000.0,1) AS total_minutes,
  round(avg(duration_ms)/60000.0,1) AS avg_minutes,
  round(max(duration_ms)/60000.0,1) AS max_minutes,
  sum(CASE WHEN success THEN 0 ELSE 1 END) AS unsuccessful_runs
FROM read_csv_auto('data/subagent_runs.csv.gz', header=true)
GROUP BY session_order
ORDER BY session_order;

-- @subagent_runs
SELECT
  session_order,
  start_ts,
  end_ts,
  round(duration_ms/60000.0,1) AS minutes,
  success,
  left(regexp_replace(coalesce(task,''), '\s+', ' ', 'g'), 180) AS task_prefix,
  left(regexp_replace(coalesce(summary,''), '\s+', ' ', 'g'), 260) AS summary_prefix
FROM read_csv_auto('data/subagent_runs.csv.gz', header=true)
ORDER BY start_ts;
