# Environments

`ENV` selects dev, test, staging or production, sets `APP_ENV`, and
selects `.env.<env>`.

`.env.example` lists the required variables. Set their values in the
corresponding environment file. Keep credentials and filled env files
outside version control. Use a separate publish token for each environment.
Supply deployment settings through variables and credentials through the
corresponding GitHub Environment secrets or the deployment platform.

CI explicitly prepares an environment file with dummy values before running
Compose. The same script can prepare a dummy test environment locally with
`sh scripts/write-env-fixture.sh test`. Use a tagged or digest-pinned
`HUB_IMAGE` in staging and production.
