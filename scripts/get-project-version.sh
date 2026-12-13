#!/usr/bin/env bash

# SPDX-FileCopyrightText: 2026 Chen Linxuan <me@black-desk.cn>
#
# SPDX-License-Identifier: GPL-3.0-or-later

set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
VERSION="$(awk -F= '/^PROJECT_VERSION[[:space:]]*=/{gsub(/[[:space:]]/, "", $2); print $2; exit}' "$SCRIPT_DIR/../Makefile")"
if [ -z "$VERSION" ]; then
	echo "Failed to read PROJECT_VERSION from Makefile" >&2
	exit 1
fi
printf 'v%s\n' "$VERSION"
