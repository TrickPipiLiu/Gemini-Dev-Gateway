#!/bin/zsh
# Local dev helper for running bin/gdg in the foreground/background without launchd.
# Usage: ./run-probe.sh [start|stop|status]
set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
BIN="$ROOT/bin/gdg"
LOG="$ROOT/.logs/gdg.log"
PIDFILE="$ROOT/.logs/gdg.pid"
PORT="${GDG_PORT:-8770}"
UID_NUM="$(id -u)"

mkdir -p "$ROOT/.logs"

running() {
  [[ -f "$PIDFILE" ]] && kill -0 "$(cat "$PIDFILE")" 2>/dev/null
}

launchd_active() {
  launchctl print "gui/${UID_NUM}/com.local.gdg" >/dev/null 2>&1
}

port_in_use() {
  lsof -nP -iTCP:"$PORT" -sTCP:LISTEN >/dev/null 2>&1
}

case "${1:-start}" in
  start)
    if launchd_active; then
      echo "ERROR: LaunchAgent com.local.gdg is already loaded (KeepAlive=true)." >&2
      echo "Refusing to start a duplicate process on port ${PORT} to avoid a restart storm." >&2
      echo "Use scripts/install-launchd.sh to reload the service, or bootout it first:" >&2
      echo "  launchctl bootout gui/${UID_NUM} ~/Library/LaunchAgents/com.local.gdg.plist" >&2
      exit 1
    fi
    if running; then
      echo "already running, pid=$(cat "$PIDFILE")"
      exit 0
    fi
    if port_in_use; then
      echo "ERROR: TCP port ${PORT} is already in use:" >&2
      lsof -nP -iTCP:"$PORT" -sTCP:LISTEN >&2
      exit 1
    fi
    nohup "$BIN" >> "$LOG" 2>&1 &
    echo $! > "$PIDFILE"
    sleep 1
    echo "started pid=$(cat "$PIDFILE") log=$LOG"
    lsof -nP -iTCP:"$PORT" -sTCP:LISTEN || true
    ;;
  stop)
    if running; then
      kill "$(cat "$PIDFILE")" && echo "stopped pid=$(cat "$PIDFILE")"
      rm -f "$PIDFILE"
    else
      echo "not running"
    fi
    ;;
  status)
    if launchd_active; then
      echo "launchd: com.local.gdg is loaded"
    fi
    if running; then
      echo "pidfile: running pid=$(cat "$PIDFILE")"
    else
      echo "pidfile: not running"
    fi
    lsof -nP -iTCP:"$PORT" -sTCP:LISTEN || echo "port ${PORT}: not listening"
    ;;
  *)
    echo "usage: $0 [start|stop|status]" >&2
    exit 2
    ;;
esac
