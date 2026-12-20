#!/bin/sh
set -eu

case "${1:-}" in
    dev|test|staging|production) ;;
    *)
        echo 'Expected one of: dev, test, staging, production' >&2
        exit 2
        ;;
esac

umask 077
set -C
cat > ".env.$1" <<'ENV'
HUB_IMAGE=kotiki-hub:fixture
HUB_BIND_PORT=8081
HUB_PUBLISH_TOKEN=ci-placeholder-for-hub-publish-only
ENV
