#!/bin/sh
# tools/dev-server.sh — start a disposable zatudan server for browser
# verification, with enough metadata to prove which server was tested.
#
# Usage:
#   tools/dev-server.sh start [name] [--port PORT] [--db PATH] [--no-seed]
#   tools/dev-server.sh status [name]
#   tools/dev-server.sh stop [name]
#   tools/dev-server.sh logs [name]
#
# Instances live under /tmp/zatudan-dev-servers/<name> (override with
# DEV_SERVER_ROOT). start builds a temporary binary and runs it directly,
# so the recorded PID is the server process itself rather than a `go run`
# wrapper. State, DBs, binaries and logs are scratch data — do not commit.
set -eu
CDPATH=

cd "$(dirname "$0")/.."

ROOT=${DEV_SERVER_ROOT:-/tmp/zatudan-dev-servers}

usage() {
	sed -n '2,14p' "$0" >&2
	exit "${1:-1}"
}

fail() {
	echo "dev-server: $*" >&2
	exit 1
}

valid_name() {
	case $1 in
		''|'.'|'..'|*[!A-Za-z0-9._-]*) return 1 ;;
		*) return 0 ;;
	esac
}

abs_path() {
	python3 -c 'import os, sys; print(os.path.abspath(sys.argv[1]))' "$1"
}

find_free_port() {
	python3 - <<'PY'
import socket
with socket.socket() as s:
    s.bind(("127.0.0.1", 0))
    print(s.getsockname()[1])
PY
}

port_free() {
	python3 - "$1" <<'PY'
import socket
import sys
with socket.socket() as s:
    # Match the Go listener: an inactive TIME_WAIT socket left by SSE or a
    # previous request must not block an immediate fixed-port restart.
    s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    try:
        s.bind(("127.0.0.1", int(sys.argv[1])))
    except OSError:
        sys.exit(1)
PY
}

read_field() {
	cat "$1/$2" 2>/dev/null || true
}

process_matches() {
	dir=$1
	pid=$2
	bin=$(read_field "$dir" binary)
	[ -n "$bin" ] || return 1
	actual=$(ps -p "$pid" -o args= 2>/dev/null | sed 's/^ *//') || return 1
	case $actual in
		"$bin"|"$bin "*) return 0 ;;
		*) return 1 ;;
	esac
}

is_running() {
	dir=$1
	pid=$(read_field "$dir" pid)
	case $pid in
		''|*[!0-9]*) return 1 ;;
	esac
	kill -0 "$pid" 2>/dev/null || return 1
	process_matches "$dir" "$pid"
}

print_state() {
	dir=$1
	state=$2
	echo "name: $(read_field "$dir" name)"
	echo "status: $state"
	echo "url: $(read_field "$dir" url)"
	echo "port: $(read_field "$dir" port)"
	echo "db: $(read_field "$dir" db)"
	echo "pid: $(read_field "$dir" pid)"
	echo "log: $(read_field "$dir" log)"
	echo "binary: $(read_field "$dir" binary)"
}

stop_if_running() {
	dir=$1
	pid=$(read_field "$dir" pid)
	is_running "$dir" || return 0
	kill "$pid" 2>/dev/null || true
	i=0
	while [ "$i" -lt 50 ]; do
		is_running "$dir" || return 0
		sleep 0.1
		i=$((i + 1))
	done
	if is_running "$dir"; then
		kill -KILL "$pid" 2>/dev/null || true
	fi
	i=0
	while [ "$i" -lt 20 ]; do
		is_running "$dir" || return 0
		sleep 0.1
		i=$((i + 1))
	done
	! is_running "$dir"
}

command=${1:-}
[ -n "$command" ] || usage 1
shift

case $command in
	start)
		name=default
		case ${1:-} in
			--*|'') ;;
			*) name=$1; shift ;;
		esac
		port=
		db=
		seed=1
		while [ "$#" -gt 0 ]; do
			case $1 in
				--port)
					[ "$#" -ge 2 ] || usage 1
					port=$2
					shift 2
					;;
				--db)
					[ "$#" -ge 2 ] || usage 1
					db=$2
					shift 2
					;;
				--no-seed)
					seed=0
					shift
					;;
				-h|--help)
					usage 0
					;;
				*)
					usage 1
					;;
			esac
		done
		valid_name "$name" || fail "invalid instance name: $name"
		dir=$ROOT/$name
		if [ -d "$dir" ] && is_running "$dir"; then
			fail "instance '$name' is already running"
		fi
		if [ -z "$port" ]; then
			port=$(find_free_port)
		else
			case $port in
				''|*[!0-9]*) fail "invalid port: $port" ;;
			esac
			[ "$port" -gt 0 ] && [ "$port" -lt 65536 ] || fail "invalid port: $port"
			port_free "$port" || fail "port $port is already in use"
		fi

		rm -rf "$dir"
		mkdir -p "$dir"
		bin=$dir/zatudan
		if [ -z "$db" ]; then
			db=$dir/zatudan.db
		else
			db=$(abs_path "$db")
			mkdir -p "$(dirname "$db")"
		fi
		log=$dir/server.log
		url=http://127.0.0.1:$port

		echo "building: $bin"
		go build -o "$bin" ./cmd/zatudan

		if [ "$seed" -eq 1 ]; then
			"$bin" -seed -db "$db" -addr "127.0.0.1:$port" >"$log" 2>&1 &
		else
			"$bin" -db "$db" -addr "127.0.0.1:$port" >"$log" 2>&1 &
		fi
		pid=$!

		echo "$name" > "$dir/name"
		echo "$pid" > "$dir/pid"
		echo "$port" > "$dir/port"
		echo "$db" > "$dir/db"
		echo "$log" > "$dir/log"
		echo "$url" > "$dir/url"
		echo "$bin" > "$dir/binary"

		ready=0
		i=0
		while [ "$i" -lt 100 ]; do
			if curl -fsS --max-time 1 -o /dev/null "$url/login" 2>/dev/null; then
				ready=1
				break
			fi
			kill -0 "$pid" 2>/dev/null || break
			sleep 0.1
			i=$((i + 1))
		done
		if [ "$ready" -ne 1 ]; then
			echo "server did not become ready; log: $log" >&2
			tail -n 40 "$log" 2>/dev/null >&2 || true
			stop_if_running "$dir" || true
			exit 1
		fi

		print_state "$dir" running
		;;
	status|stop|logs)
		name=${1:-default}
		[ "$#" -le 1 ] || usage 1
		valid_name "$name" || fail "invalid instance name: $name"
		dir=$ROOT/$name
		[ -d "$dir" ] || fail "no such instance: $name"
		case $command in
			status)
				if is_running "$dir"; then
					print_state "$dir" running
				else
					print_state "$dir" stopped
					exit 1
				fi
				;;
			stop)
				pid=$(read_field "$dir" pid)
				if is_running "$dir"; then
					stop_if_running "$dir" || fail "could not stop pid $pid; log: $(read_field "$dir" log)"
					echo "stopped: $name"
					echo "pid: $pid"
					echo "log: $(read_field "$dir" log)"
				else
					echo "already stopped: $name"
					echo "log: $(read_field "$dir" log)"
				fi
				;;
			logs)
				log=$(read_field "$dir" log)
				[ -f "$log" ] || fail "no log file for instance '$name'"
				echo "log: $log"
				tail -n "${DEV_SERVER_LOG_LINES:-100}" "$log"
				;;
		esac
		;;
	-h|--help|help)
		usage 0
		;;
	*)
		usage 1
		;;
esac
