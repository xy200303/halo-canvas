#!/bin/sh
set -e
mkdir -p /app/storage
chown -R appuser:appuser /app/storage
exec su-exec appuser "$@"
