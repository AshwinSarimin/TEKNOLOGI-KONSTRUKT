#!/usr/bin/env bash
# Sourced by the other scripts: loads the Azure and Entra IDs that are not in this public
# repository from a local file, and checks that every one is set.
#   File: $KONSTRUKT_ENV, default ~/.config/konstrukt/platform.env (KEY=value lines, no secrets)
KONSTRUKT_ENV="${KONSTRUKT_ENV:-$HOME/.config/konstrukt/platform.env}"
PLATFORM_ID_KEYS=(AZURE_TENANT_ID AZURE_SUBSCRIPTION_ID CLOUD_CLIENT_ID ENTRA_CLIENT_ID ACME_EMAIL)

[ -f "$KONSTRUKT_ENV" ] || { echo "Missing $KONSTRUKT_ENV with: ${PLATFORM_ID_KEYS[*]}"; exit 1; }
set -a
# shellcheck disable=SC1090
. "$KONSTRUKT_ENV"
set +a
for k in "${PLATFORM_ID_KEYS[@]}"; do
  [ -n "${!k:-}" ] || { echo "$k is empty in $KONSTRUKT_ENV"; exit 1; }
done
