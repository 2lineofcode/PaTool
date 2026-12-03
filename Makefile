ENV_FILE ?= .env
DOCKER ?= docker
COMPOSE = $(DOCKER) compose --env-file "$(ENV_FILE)" -f deploy/compose.yaml
ARGS ?= --help
SERVICE ?=
.DEFAULT_GOAL := help

.PHONY: prepare translate-model help config appdata build up down restart logs ps test test-deploy kiyo kiyo-check
help:
	@echo 'make prepare   Download seluruh image + model, tanpa menyalakan layanan'
	@echo 'make translate-model  Download model terjemahan Hy-MT2 saja'
	@echo 'make up        Build dan jalankan seluruh stack'
	@echo 'make down      Stop stack; data dan volume tetap disimpan'
	@echo 'make restart   Restart seluruh stack (SERVICE=patool untuk satu service)'
	@echo 'make build     Build image custom'
	@echo 'make ps        Status container'
	@echo 'make logs      Follow logs (SERVICE=whisper untuk satu service)'
	@echo 'make config    Validasi konfigurasi tanpa menampilkan secret'
	@echo 'make test      Build frontend, tes frontend dan Go'
	@echo 'make kiyo      Jalankan Kukkiri CLI (ARGS=--help secara default)'
	@echo 'make kiyo-check Periksa GPU, model, dan runtime Kiyo/LTX'

config:
	$(COMPOSE) config --quiet
appdata:
	mkdir -p -m 700 .appdata .appdata/job-logs .appdata/downloads
	mkdir -p -m 700 .appdata/whisper-cache .appdata/kiyo .appdata/kiyo-weights
	mkdir -p -m 700 .appdata/restore .appdata/restore-weights .appdata/video-gpu
	mkdir -p -m 700 .appdata/hy-mt2
translate-model: appdata
	sh deploy/models/translate.sh
prepare: config translate-model
	$(COMPOSE) --profile tools pull --ignore-buildable
	$(COMPOSE) --profile tools build --pull
	$(COMPOSE) run --rm --no-deps -T --entrypoint /app/.venv/bin/python whisper - < deploy/models/whisper.py
	$(COMPOSE) run --rm --no-deps -T --user 0:0 --entrypoint sh kiyo -c 'mkdir -p /weights /data && chown "$${PATOOL_UID}:$${PATOOL_GID}" /weights /data'
	$(COMPOSE) run --rm --no-deps -T kiyo download-weights --model kiyo-v4
	$(COMPOSE) run --rm --no-deps -T kiyo download-weights --model kiyo-ltx-v1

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
ps:
	$(COMPOSE) ps

kiyo: appdata
	$(COMPOSE) run --build --rm --no-deps kiyo $(ARGS)

kiyo-check: appdata
	$(COMPOSE) run --build --rm --no-deps kiyo check

test-deploy:
	python3 deploy/tests/check_compose.py
	python3 -m unittest discover -s deploy/tests -p 'test_*.py'

test: test-deploy
	npm --prefix web ci
	npm --prefix web run build
	node web/tests/file-selection.test.ts
	node web/tests/subtitles.test.ts
	node web/tests/navigation.test.ts
	node web/tests/downloads.test.ts
	node web/tests/subtitle-jobs.test.ts
	node web/tests/kiyo-progress.test.ts
	node web/tests/job-ui.test.mjs
	node web/tests/job-actions.test.ts
	node web/tests/compression.test.ts
	go test -race ./...
	go vet ./...
