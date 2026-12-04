#!/bin/sh
set -eu

# Fast path for healthcheck invocation.
if [ "${1:-}" = "--healthcheck" ]; then
  exec /usr/local/bin/ark "$@"
fi

DATA_DIR="${ARK_DATA_DIR:-/config}"
WORK_DIR="${ARK_WORK_DIR:-/data}"
UMASK_VAL="${UMASK:-022}"
umask "$UMASK_VAL"

ARCHIVER_ENABLED="${ARCHIVER_ENABLED:-true}"
ARCHIVER_LISTEN_ADDR="${ARCHIVER_LISTEN_ADDR:-:5657}"
ARCHIVER_DATA_DIR="${ARCHIVER_DATA_DIR:-$DATA_DIR}"
ARCHIVER_MEM_LIMIT_MB="${ARCHIVER_MEM_LIMIT_MB:-32}"

if [ -z "${ARCHIVER_ARK_BASE_URL:-}" ]; then
  ARK_ADDR="${ARK_LISTEN_ADDR:-:5656}"
  ARK_PORT="${ARK_ADDR##*:}"
  [ -n "$ARK_PORT" ] || ARK_PORT="5656"
  ARCHIVER_ARK_BASE_URL="http://127.0.0.1:${ARK_PORT}"
fi

if [ -z "${ARK_ARCHIVER_URL:-}" ]; then
  ARCHIVER_PORT="${ARCHIVER_LISTEN_ADDR##*:}"
  [ -n "$ARCHIVER_PORT" ] || ARCHIVER_PORT="5657"
  ARK_ARCHIVER_URL="http://127.0.0.1:${ARCHIVER_PORT}"
fi

export ARCHIVER_ENABLED ARCHIVER_LISTEN_ADDR ARCHIVER_DATA_DIR ARCHIVER_ARK_BASE_URL ARK_ARCHIVER_URL ARCHIVER_MEM_LIMIT_MB

run_both() {
  USE_SUEXEC="${1:-}"
  ARCHIVER_PID=""
  if [ "$ARCHIVER_ENABLED" = "true" ] && [ -x /usr/local/bin/ark-archiver ]; then
    if [ -n "$USE_SUEXEC" ]; then
      GOMEMLIMIT="${ARCHIVER_MEM_LIMIT_MB}MiB" su-exec "$USE_SUEXEC" /usr/local/bin/ark-archiver &
    else
      GOMEMLIMIT="${ARCHIVER_MEM_LIMIT_MB}MiB" /usr/local/bin/ark-archiver &
    fi
    ARCHIVER_PID="$!"
  fi

  if [ -n "$USE_SUEXEC" ]; then
    su-exec "$USE_SUEXEC" /usr/local/bin/ark "$@" &
  else
    /usr/local/bin/ark "$@" &
  fi
  ARK_PID="$!"

  trap 'kill -TERM "$ARK_PID" 2>/dev/null || true; [ -n "$ARCHIVER_PID" ] && kill -TERM "$ARCHIVER_PID" 2>/dev/null || true' TERM INT

  set +e
  wait "$ARK_PID"
  ARK_STATUS=$?
  if [ -n "$ARCHIVER_PID" ]; then
    kill -TERM "$ARCHIVER_PID" 2>/dev/null || true
    wait "$ARCHIVER_PID" 2>/dev/null || true
  fi
  exit "$ARK_STATUS"
}

# If container was explicitly started as a non-root user (e.g. compose `user:`), run directly.
if [ "$(id -u)" -ne 0 ]; then
  run_both "" "$@"
fi

# Support standard NAS PUID/PGID privilege drop without recursively chowning large media trees.
if [ -n "${PUID:-}" ] || [ -n "${PGID:-}" ]; then
  TARGET_UID="${PUID:-0}"
  TARGET_GID="${PGID:-0}"
  mkdir -p "$DATA_DIR" "$ARCHIVER_DATA_DIR"
  chown -R "${TARGET_UID}:${TARGET_GID}" "$DATA_DIR" 2>/dev/null || true
  if [ -n "$WORK_DIR" ]; then
    mkdir -p "$WORK_DIR" \
      "$WORK_DIR/本地监控" \
      "$WORK_DIR/解压输出" \
      "$WORK_DIR/归档区" \
      "$WORK_DIR/归档区/原包留存" \
      "$WORK_DIR/归档区/下载缓存" \
      "$WORK_DIR/归档区/历史归档"
    chown "${TARGET_UID}:${TARGET_GID}" \
      "$WORK_DIR" \
      "$WORK_DIR/本地监控" \
      "$WORK_DIR/解压输出" \
      "$WORK_DIR/归档区" \
      "$WORK_DIR/归档区/原包留存" \
      "$WORK_DIR/归档区/下载缓存" \
      "$WORK_DIR/归档区/历史归档" 2>/dev/null || true
  fi
  run_both "${TARGET_UID}:${TARGET_GID}" "$@"
fi

# Default: run directly as root so UGREEN/Synology/fnOS bind mounts work out of the box.
run_both "" "$@"
