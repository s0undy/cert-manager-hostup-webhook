# SPDX-License-Identifier: Apache-2.0
# Copyright (C) 2026 s0undy
# Based on cert-manager/webhook-example, modified.

GO ?= $(shell which go)

IMAGE_NAME := cert-manager-hostup-webhook
IMAGE_TAG := latest

OUT := $(shell pwd)/_out

HELM_FILES := $(shell find deploy/cert-manager-hostup-webhook)

GO_FUMPT = mvdan.cc/gofumpt@latest
GO_LINT = github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
GO_LICENSE = github.com/google/go-licenses/v2@latest

LICENSES_IGNORE_LIST = $(shell cat licenses/ignore-list.txt)

.PHONY: test
test:
	$(GO) test ./...

.PHONY: fmt
fmt:
	$(GO) run $(GO_FUMPT) -w .

.PHONY: vet
vet:
	$(GO) vet ./... && $(GO) vet -tags conformance ./...

.PHONY: lint
lint:
	$(GO) run $(GO_LINT) run --timeout 10m

.PHONY: static-analysis
static-analysis: lint vet

.PHONY: license-check
license-check:
	$(GO) run $(GO_LICENSE) check --include_tests \
		--ignore "$(LICENSES_IGNORE_LIST)" ./...

# Runs cert-manager's DNS01 conformance suite against the real Hostup API.
# Needs TEST_ZONE_NAME (e.g. example.com.) and testdata/hostup/secret.yaml.
.PHONY: conformance
conformance: setup-envtest
	assets="$$("$(ENVTEST)" use -i $(ENVTEST_K8S_VERSION) \
		--bin-dir "$(LOCALBIN)" -p path)" && \
	TEST_ASSET_ETCD="$$assets/etcd" \
	TEST_ASSET_KUBE_APISERVER="$$assets/kube-apiserver" \
	TEST_ASSET_KUBECTL="$$assets/kubectl" \
	$(GO) test -tags conformance -count=1 -v -run TestRunsSuite .

# Issues a Let's Encrypt staging certificate on a throwaway kind cluster,
# against the real Hostup API. Same needs as conformance; see hack/e2e.sh.
.PHONY: e2e
e2e:
	./hack/e2e.sh

.PHONY: clean
clean:
	chmod -R u+w $(LOCALBIN) $(OUT) 2>/dev/null || true
	rm -rf $(LOCALBIN) $(OUT)

.PHONY: build
build:
	docker build -t "$(IMAGE_NAME):$(IMAGE_TAG)" .

PLATFORMS ?= linux/amd64,linux/arm64

# Builds all platforms; add --push (or --load for one platform) via
# BUILD_FLAGS to keep the result.
.PHONY: build-multiarch
build-multiarch:
	docker buildx build --platform $(PLATFORMS) $(BUILD_FLAGS) \
		-t "$(IMAGE_NAME):$(IMAGE_TAG)" .

.PHONY: rendered-manifest.yaml
rendered-manifest.yaml: $(OUT)/rendered-manifest.yaml

$(OUT)/rendered-manifest.yaml: $(HELM_FILES) | $(OUT)
	helm template \
	    cert-manager-hostup-webhook \
            --set image.repository=$(IMAGE_NAME) \
            --set image.tag=$(IMAGE_TAG) \
            deploy/cert-manager-hostup-webhook > $@

$(OUT):
	mkdir -p "$(OUT)"

## Location to install dependencies to
LOCALBIN ?= $(shell pwd)/bin
$(LOCALBIN):
	mkdir -p "$(LOCALBIN)"

## Tool Binaries

ENVTEST ?= $(LOCALBIN)/setup-envtest

#ENVTEST_VERSION is the version of controller-runtime release branch to fetch the envtest setup script (i.e. release-0.20)
ENVTEST_VERSION ?= $(shell v='$(call gomodver,sigs.k8s.io/controller-runtime)'; \
  [ -n "$$v" ] || { echo "Set ENVTEST_VERSION manually (controller-runtime replace has no tag)" >&2; exit 1; }; \
  printf '%s\n' "$$v" | sed -E 's/^v?([0-9]+)\.([0-9]+).*/release-\1.\2/')

#ENVTEST_K8S_VERSION is the version of Kubernetes to use for setting up ENVTEST binaries (i.e. 1.31)
ENVTEST_K8S_VERSION ?= $(shell v='$(call gomodver,k8s.io/api)'; \
  [ -n "$$v" ] || { echo "Set ENVTEST_K8S_VERSION manually (k8s.io/api replace has no tag)" >&2; exit 1; }; \
  printf '%s\n' "$$v" | sed -E 's/^v?[0-9]+\.([0-9]+).*/1.\1/')

.PHONY: setup-envtest
setup-envtest: envtest ## Download the binaries required for ENVTEST in the local bin directory.
	@echo "Setting up envtest binaries for Kubernetes version $(ENVTEST_K8S_VERSION)..."
	@"$(ENVTEST)" use $(ENVTEST_K8S_VERSION) --bin-dir "$(LOCALBIN)" -p path || { \
		echo "Error: Failed to set up envtest binaries for version $(ENVTEST_K8S_VERSION)."; \
		exit 1; \
	}

.PHONY: envtest
envtest: $(ENVTEST) ## Download setup-envtest locally if necessary.
$(ENVTEST): $(LOCALBIN)
	$(call go-install-tool,$(ENVTEST),sigs.k8s.io/controller-runtime/tools/setup-envtest,$(ENVTEST_VERSION))

# go-install-tool will 'go install' any package with custom target and name of binary, if it doesn't exist
# $1 - target path with name of binary
# $2 - package url which can be installed
# $3 - specific version of package
define go-install-tool
@[ -f "$(1)-$(3)" ] && [ "$$(readlink -- "$(1)" 2>/dev/null)" = "$(1)-$(3)" ] || { \
set -e; \
package=$(2)@$(3) ;\
echo "Downloading $${package}" ;\
rm -f "$(1)" ;\
GOBIN="$(LOCALBIN)" go install $${package} ;\
mv "$(LOCALBIN)/$$(basename "$(1)")" "$(1)-$(3)" ;\
} ;\
ln -sf "$$(realpath "$(1)-$(3)")" "$(1)"
endef

define gomodver
$(shell go list -m -f '{{if .Replace}}{{.Replace.Version}}{{else}}{{.Version}}{{end}}' $(1) 2>/dev/null)
endef
