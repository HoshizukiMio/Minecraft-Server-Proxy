#!/usr/bin/env bash
set -eu
cd -- "$(dirname -- "$0")"
read -rsp 'Choose an API password for this run (16+ characters): ' ZB_ADMIN_PASSWORD
printf '\n'
if (( ${#ZB_ADMIN_PASSWORD} < 16 )); then
  echo 'Use at least 16 characters' >&2
  exit 1
fi
export ZB_ADMIN_PASSWORD
exec ./zbproxy
