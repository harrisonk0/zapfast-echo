.PHONY: test assets release
PYTHON ?= python3
GO ?= go

test:
	cd src && $(GO) test ./...

assets:
	bash scripts/fetch-runtime-inputs.sh
	$(PYTHON) scripts/build_runtime.py

release:
	$(PYTHON) scripts/build-release.py --base-url "$(BASE_URL)" --repo "$(REPO_URL)"
