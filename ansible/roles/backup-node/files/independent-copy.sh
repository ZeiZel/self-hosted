#!/bin/sh
set -eu
if [ "$#" -ne 5 ]; then
  echo "Expected source repository, target repository, source password file, target password file and environment file" >&2
  exit 2
fi
source_repo=$1
target_repo=$2
source_password=$3
target_password=$4
credentials_env=$5
set -a
. "$credentials_env"
set +a
restic --repo "$target_repo" --password-file "$target_password" copy --from-repo "$source_repo" --from-password-file "$source_password"
restic --repo "$target_repo" --password-file "$target_password" check
