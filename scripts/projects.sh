#!/usr/bin/env bash
# Makes a Laravel and a Django project to test with, in the folder given:
#   scripts/projects.sh /tmp/projects
#   TINKPAD_TEST_LARAVEL=/tmp/projects/shop TINKPAD_TEST_DJANGO=/tmp/projects/blog go test ./internal/runner
set -euo pipefail
dir=${1:?a folder to make them in}
mkdir -p "$dir"
cd "$dir"
if [ ! -d shop ]; then
  composer create-project laravel/laravel shop --no-interaction --quiet
  (cd shop && touch database/database.sqlite && php artisan migrate --force --quiet)
fi
if [ ! -d blog ]; then
  mkdir blog
  python3 -m venv blog/.venv
  blog/.venv/bin/pip install --quiet --disable-pip-version-check django
  blog/.venv/bin/django-admin startproject main blog
fi
