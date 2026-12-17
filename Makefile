.DEFAULT_GOAL := help


# Output directory for security scan reports (generated artifacts, not committed).
SEC_DIR := .security
# Target address of the contract tests (default: [Basic] HttpAddress of env.example.toml). The service must already be running locally (go run .); override with CONTRACT_URL.
CONTRACT_URL ?= http://127.0.0.1:2445
# Number of test cases per endpoint.
N ?= 25

.PHONY: help sec-contract sec-clean

help: ## Show available targets
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) \
		| awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'

sec-contract: ## Security: schemathesis contract tests (business-code oracle, requires a running service)
	@command -v uvx >/dev/null || { echo "uv is not installed: brew install uv"; exit 1; }
	@curl -sf -m 2 $(CONTRACT_URL)/api/v1/health >/dev/null \
		|| { echo "Service is not running: start it first with go run . (or set CONTRACT_URL=... to point at a target)"; exit 1; }
	@mkdir -p $(SEC_DIR)/schemathesis
	BASE_URL=$(CONTRACT_URL) N=$(N) REPORT_DIR=$(abspath $(SEC_DIR)/schemathesis) \
		./test/schemathesis/run.sh

sec-clean: ## Security: clear scan reports
	@find $(SEC_DIR) -type f ! -name .gitignore -delete 2>/dev/null || true
	@find $(SEC_DIR) -mindepth 1 -type d -empty -delete 2>/dev/null || true
