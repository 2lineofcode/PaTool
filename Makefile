ENV_FILE ?= .env
DOCKER ?= docker
COMPOSE = $(DOCKER) compose --env-file "$(ENV_FILE)" -f deploy/compose.yaml
ARGS ?= sh
SERVICE ?=
.DEFAULT_GOAL := help

.PHONY: help config appdata prepare build up down restart logs list ps exec test test-deploy
help:
	@printf '%s\n' \
		'make config       Validasi konfigurasi tanpa menampilkan secret' \
		'make prepare      Siapkan image dan model tanpa menyalakan layanan' \
		'make build        Build image custom' \
		'make up           Build dan jalankan stack' \
		'make down         Hentikan stack dan simpan data serta volume' \
		'make restart      Restart stack (SERVICE=patool untuk satu layanan)' \
		'make list         Lihat semua layanan yang tersedia, termasuk yang opsional' \
		'make ps           Lihat status container' \
		'make logs         Ikuti log (SERVICE=whisper untuk satu layanan)' \
		'make exec SERVICE=kiyo-worker  Buka shell di container aktif (default ARGS=sh)' \
		'make test-deploy  Tes konfigurasi dan alur deployment' \
		'make test         Jalankan tes deployment, frontend, dan Go'

config:
	$(COMPOSE) config --quiet

appdata:
	mkdir -p -m 700 .appdata .appdata/job-logs .appdata/downloads \
		.appdata/whisper-cache .appdata/kiyo .appdata/kiyo-weights \
		.appdata/restore .appdata/restore-weights .appdata/video-gpu .appdata/hy-mt2

prepare: config appdata
	sh deploy/models/translate.sh
	$(COMPOSE) --profile tools pull --ignore-buildable
	$(COMPOSE) --profile tools build --pull
	$(COMPOSE) run --rm --no-deps -T --entrypoint /app/.venv/bin/python whisper - < deploy/models/whisper.py
	$(COMPOSE) run --rm --no-deps -T --user 0:0 --entrypoint sh kiyo -c 'mkdir -p /weights /data && chown "$${PATOOL_UID}:$${PATOOL_GID}" /weights /data'
	$(COMPOSE) run --rm --no-deps -T kiyo download-weights --model kiyo-v4
	$(COMPOSE) run --rm --no-deps -T kiyo download-weights --model kiyo-ltx-v1
	$(COMPOSE) run --rm --no-deps -T kiyo download-weights --model kiyo-ltx-v1.2

build:
	$(COMPOSE) build $(SERVICE)
up: appdata
	$(COMPOSE) up -d --build $(SERVICE)
ifneq ($(filter patool,$(or $(strip $(SERVICE)),patool)),)
	@$(COMPOSE) exec -T patool timeout 30 sh -ec '\
		until status=$$(wget -qO- -T 2 http://127.0.0.1:8080/api/auth/status); do sleep 1; done; \
		if printf "%s" "$$status" | grep -q "\"setupRequired\":true" \
			&& token=$$(cat .appdata/setup-token 2>/dev/null) && [ -n "$$token" ]; then \
			printf "\nPatool setup token: %s\n" "$$token"; \
		fi'
endif
down:
	$(COMPOSE) --profile '*' down
restart:
	$(COMPOSE) restart $(SERVICE)
logs:
	$(COMPOSE) logs --tail=100 -f $(SERVICE)
list:
	@$(COMPOSE) --profile '*' config --services
ps:
	$(COMPOSE) ps

exec:
ifeq ($(words $(SERVICE)),1)
	@$(COMPOSE) exec "$(strip $(SERVICE))" $(ARGS)
else
	@printf '%s\n' 'Pilih satu service, misalnya make exec SERVICE=kiyo-worker. Lihat daftar dengan make list.' >&2
	@exit 2
endif

test-deploy:
	python3 deploy/tests/check_compose.py
	python3 -m unittest discover -s deploy/tests -p 'test_*.py'

test: test-deploy
	npm --prefix web ci
	npm --prefix web run build
	node web/tests/file-selection.test.ts
	node web/tests/media-metadata.test.ts
	node web/tests/todo.test.ts
	node web/tests/subtitles.test.ts
	node web/tests/navigation.test.ts
	node web/tests/workflow.test.ts
	node web/tests/downloads.test.ts
	node web/tests/subtitle-jobs.test.ts
	node web/tests/kiyo-progress.test.ts
	node web/tests/job-ui.test.mjs
	node web/tests/job-actions.test.ts
	node web/tests/compression.test.ts
	go test -race ./...
	go vet ./...
