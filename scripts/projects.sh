#!/usr/bin/env bash
# Makes a Laravel and a Django project to test with, in the folder given. The
# versions can follow it; without them it takes the newest:
#   scripts/projects.sh /tmp/projects
#   scripts/projects.sh /tmp/old 12 4.2
#   TINKPAD_TEST_LARAVEL=/tmp/projects/shop TINKPAD_TEST_DJANGO=/tmp/projects/blog go test ./internal/runner
set -euo pipefail
dir=${1:?a folder to make them in}
laravel=${2:-} django=${3:-}
mkdir -p "$dir"
cd "$dir"
if [ ! -d shop ]; then
  composer create-project laravel/laravel shop ${laravel:+"^$laravel.0"} --no-interaction --quiet
  (cd shop && touch database/database.sqlite && php artisan migrate --force --quiet)
fi
if [ ! -d blog ]; then
  mkdir blog
  python3 -m venv blog/.venv
  blog/.venv/bin/pip install --quiet --disable-pip-version-check "django${django:+==$django.*}"
  blog/.venv/bin/django-admin startproject main blog
fi
