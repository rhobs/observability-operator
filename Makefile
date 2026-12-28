SHELL=/usr/bin/env bash -o pipefail

include Makefile.tools

# IMG_BASE defines the full registry/namespace/name image name
# This variable is used to construct image tags for bundle and catalog images.
# You can also set REGISTRY_BASE to just change the registry/namespace part.
IMG_BASE ?= $(and $(REGISTRY_BASE),$(REGISTRY_BASE)/)observability-operator

# COO_NAMESPACE is the namespace to deploy the operator.
COO_NAMESPACE ?= operators

VERSION ?= $(shell cat VERSION)
RELEASE_SHA ?= $(shell git rev-parse origin/main)
OPERATOR_IMG = $(IMG_BASE):$(VERSION)
OPERATOR_BUNDLE=observability-operator.v$(VERSION)
CONTAINER_RUNTIME := $(shell command -v podman 2> /dev/null || echo docker)
OSD_E2E_TEST_HARNESS_IMG=$(IMG_BASE)-test-harness:$(VERSION)
OSD_E2E_TEST_HARNESS_IMG_LATEST=$(IMG_BASE)-test-harness:latest
KONFLUX_GO_TOOLSET_IMG=$(IMG_BASE)-go-toolset:$(VERSION)
KONFLUX_GO_TOOLSET_IMG_LATEST=$(IMG_BASE)-go-toolset:latest
CATALOG_TEMP := $(shell mktemp -d)

# running `make` builds the operator (default target)
.DEFAULT_GOAL := operator

## Development

.PHONY: all
all: lint bundle
	$(MAKE) test-unit operator-image bundle-image bundle-art-image

.PHONY: test-unit
test-unit:
	go test -cover ./cmd/... ./pkg/... ./must-gather/...

.PHONY: lint
lint: lint-golang lint-shell commit-lint

.PHONY: lint-golang
lint-golang: $(GOLANGCI_LINT)
	$(GOLANGCI_LINT) run ./... --fix

.PHONY: lint-shell
lint-shell: $(SHELLCHECK)
	find -name "*.sh" -print0 | xargs --null $(SHELLCHECK)

.PHONY: commit-lint
commit-lint:
	git fetch origin main --quiet
	npx --yes @commitlint/cli --from $(shell git merge-base HEAD origin/main) --to HEAD

.PHONY: check-jq
check-jq:
	jq --version > /dev/null

.PHONY: docs
docs: $(CRDOC)
	mkdir -p docs
	$(CRDOC) --resources deploy/crds/common --output docs/api.md

# This generates the prometheus-operator CRD manifests from the
# prometheus-operator dependency defined in go.mod. This ensures we carry the
# correct version of the CRD manifests.
.PHONY: generate-prom-op-crds
generate-prom-operator-crds: $(CONTROLLER_GEN)
	$(CONTROLLER_GEN) crd \
		paths=github.com/rhobs/obo-prometheus-operator/pkg/apis/monitoring/... \
		output:dir=. \
		output:crd:dir=./deploy/crds/kubernetes

.PHONY: generate-perses-op-crds
generate-perses-op-crds: $(CONTROLLER_GEN)
	$(CONTROLLER_GEN) crd:ignoreUnexportedFields=true \
		paths=github.com/rhobs/perses-operator/api/... \
		output:dir=. \
		output:crd:dir=./deploy/perses/crds

.PHONY: generate-crds
generate-crds: $(CONTROLLER_GEN) generate-prom-op-crds
	$(CONTROLLER_GEN) crd \
		paths=./pkg/apis/... \
		paths=./pkg/controllers/... \
		rbac:roleName=observability-operator \
		output:dir=. \
		output:rbac:dir=./deploy/operator \
		output:crd:dir=./deploy/crds/common
	mv deploy/operator/role.yaml deploy/operator/observability-operator-cluster-role.yaml

.PHONY: generate-kustomize
generate-kustomize: $(KUSTOMIZE)
	cd deploy/olm && \
		$(KUSTOMIZE) edit set image observability-operator=$(OPERATOR_IMG)
	cd deploy/package-operator/operator && \
		$(KUSTOMIZE) edit set image observability-operator=$(OPERATOR_IMG)

.PHONY: generate-package-resources
generate-package-resources: $(KUSTOMIZE) generate-kustomize
	cd deploy/package-operator && \
		rm -rf package/crds package/dependencies package/operator ;\
		mkdir -p package/crds ;\
		$(KUSTOMIZE) build crds > package/crds/resources.yaml ;\
		mkdir -p package/dependencies ;\
		$(KUSTOMIZE) build dependencies > package/dependencies/resources.yaml ;\
		mkdir -p package/operator ;\
		$(KUSTOMIZE) build operator > package/operator/resources.yaml

.PHONY: generate-package-resources-kubeconfig
generate-package-resources-kubeconfig: $(KUSTOMIZE) generate-kustomize generate-crds
	cd deploy/package-operator && \
		rm -rf package/crds package/dependencies package/operator ;\
		mkdir -p package/crds ;\
		$(KUSTOMIZE) build crds > package/crds/resources.yaml ;\
		mkdir -p package/dependencies ;\
		$(KUSTOMIZE) build dependencies-kubeconfig > package/dependencies/resources.yaml ;\
		mkdir -p package/operator ;\
		$(KUSTOMIZE) build operator-kubeconfig > package/operator/resources.yaml

.PHONY: generate-deepcopy
generate-deepcopy: $(CONTROLLER_GEN)
	$(CONTROLLER_GEN) object:headerFile="hack/boilerplate.go.txt" paths="./pkg/apis/..."

.PHONY: generate
generate: generate-crds generate-deepcopy generate-kustomize generate-package-resources docs

.PHONY: operator
operator: generate build

.PHONY: build
build: must-gather
	go build -o ./tmp/operator ./cmd/operator/...

.PHONY: must-gather
must-gather:
	go build -o ./tmp/gather ./must-gather/cmd

.PHONY: operator-image
operator-image: generate
	$(CONTAINER_RUNTIME) build -f build/Dockerfile . -t $(OPERATOR_IMG)

.PHONY: operator-push
operator-push:
	$(CONTAINER_RUNTIME) push $(PUSH_OPTIONS) ${OPERATOR_IMG}

.PHONY: osd-e2e-test-image
osd-e2e-test-image: tools
	$(CONTAINER_RUNTIME) build -f test/Dockerfile . -t $(OSD_E2E_TEST_HARNESS_IMG)
	$(CONTAINER_RUNTIME) tag $(OSD_E2E_TEST_HARNESS_IMG) $(OSD_E2E_TEST_HARNESS_IMG_LATEST)

.PHONY: osd-e2e-test-push
osd-e2e-test-push: osd-e2e-test-image
	$(CONTAINER_RUNTIME) push $(PUSH_OPTIONS) $(OSD_E2E_TEST_HARNESS_IMG)
	$(CONTAINER_RUNTIME) push $(PUSH_OPTIONS) $(OSD_E2E_TEST_HARNESS_IMG_LATEST)

.PHONY: konflux-go-toolset-image
konflux-go-toolset-image:
	$(CONTAINER_RUNTIME) build -f konflux/integration-tests/Dockerfile.go-toolset . -t $(KONFLUX_GO_TOOLSET_IMG)
	$(CONTAINER_RUNTIME) tag $(KONFLUX_GO_TOOLSET_IMG) $(KONFLUX_GO_TOOLSET_IMG_LATEST)

.PHONY: konflux-go-toolset-push
konflux-go-toolset-push: konflux-go-toolset-image
	$(CONTAINER_RUNTIME) push $(PUSH_OPTIONS) $(KONFLUX_GO_TOOLSET_IMG)
	$(CONTAINER_RUNTIME) push $(PUSH_OPTIONS) $(KONFLUX_GO_TOOLSET_IMG_LATEST)

.PHONY: test-e2e
test-e2e:
	go test ./test/e2e/...


## OLM - Bundle

# BUNDLE_IMG defines the image:tag used for the bundle.
# You can use it as an arg. (E.g make bundle-build BUNDLE_IMG=<some-registry>/<project-name-bundle>:<tag>)
BUNDLE_IMG ?= $(IMG_BASE)-bundle:$(VERSION)

# BUNDLE_ART_IMG defines the image:tag used for the downstream (ART) bundle.
# ART/Konflux overrides this; it is only used for local `bundle-art-image` builds.
BUNDLE_ART_IMG ?= $(IMG_BASE)-bundle-art:$(VERSION)

# CHANNELS define the bundle channels used in the bundle.
# To re-generate a bundle for other specific channels without changing the standard setup, you can:
# - use the CHANNELS as arg of the bundle target (e.g make bundle CHANNELS=candidate,fast,stable)
# - use environment variables to overwrite this value (e.g export CHANNELS="candidate,fast,stable")
CHANNELS ?= development
ifneq ($(origin CHANNELS), undefined)
BUNDLE_CHANNELS := --channels=$(CHANNELS)
endif

# DEFAULT_CHANNEL defines the default channel used in the bundle.
# To re-generate a bundle for any other default channel without changing the default setup, use:
# - DEFAULT_CHANNEL as arg of the bundle target (e.g make bundle DEFAULT_CHANNEL=stable)
# - environment variables to overwrite this value (e.g export DEFAULT_CHANNEL="stable")
DEFAULT_CHANNEL ?= development

ifneq ($(origin DEFAULT_CHANNEL), undefined)
BUNDLE_DEFAULT_CHANNEL := --default-channel=$(DEFAULT_CHANNEL)
endif
BUNDLE_METADATA_OPTS ?= $(BUNDLE_CHANNELS) $(BUNDLE_DEFAULT_CHANNEL)


.PHONY: bundle
bundle: $(KUSTOMIZE) $(OPERATOR_SDK) generate
	$(KUSTOMIZE) build deploy/olm | tee tmp/pre-bundle.yaml |  \
	 	$(OPERATOR_SDK) generate bundle \
			--overwrite \
		 	--version $(VERSION) \
			--kustomize-dir=deploy/olm \
			--package=observability-operator \
		 	$(BUNDLE_METADATA_OPTS)
	sed -e 's|<IMG_OBSERVABILITY_OPERATOR>|$(OPERATOR_IMG)|g' \
		-i bundle/manifests/observability-operator.clusterserviceversion.yaml
	$(OPERATOR_SDK) bundle validate ./bundle \
		--select-optional name=operatorhub \
		--optional-values=k8s-version=1.21 \
		--select-optional suite=operatorframework
	git diff --quiet -I'^    createdAt: ' bundle && git checkout bundle || true

.PHONY: bundle-image
bundle-image: bundle ## Build the bundle image.
	$(CONTAINER_RUNTIME) build -f bundle.Dockerfile -t $(BUNDLE_IMG) .

.PHONY: bundle-push
bundle-push: ## Build the bundle image.
	$(CONTAINER_RUNTIME) push $(PUSH_OPTIONS) $(BUNDLE_IMG)

## OLM - Downstream (ART) Bundle
#
# bundle-art/ is a second bundle targeting downstream builds via ART's
# olm_bundle_konflux builder. It is rendered from the community bundle/ by
# hack/render-art-bundle.py (requires python3 + PyYAML) and adds the ART inputs
# (image-references, art.yaml, <package>.package.yaml), RELATED_IMAGE_* env vars
# for disconnected installs, and downstream naming/channels (see the product FBC
# at github.com/rhobs/konflux-coo-fbc).

.PHONY: bundle-art
bundle-art: bundle ## Render the downstream (ART) bundle into bundle-art/.
	python3 hack/render-art-bundle.py
	$(OPERATOR_SDK) bundle validate ./bundle-art \
		--select-optional suite=operatorframework
	git diff --quiet -I'^    createdAt: ' bundle-art && git checkout -- bundle-art || true

.PHONY: bundle-art-image
bundle-art-image: bundle-art ## Build the downstream (ART) bundle image.
	$(CONTAINER_RUNTIME) build -f bundle-art.Dockerfile -t $(BUNDLE_ART_IMG) .

.PHONY: bundle-art-push
bundle-art-push: ## Push the downstream (ART) bundle image.
	$(CONTAINER_RUNTIME) push $(PUSH_OPTIONS) $(BUNDLE_ART_IMG)

# The image tag given to the resulting catalog image
CATALOG_IMG_BASE ?= $(IMG_BASE)-catalog
CATALOG_IMG ?= $(CATALOG_IMG_BASE):$(VERSION)

# The tag is used as latest since it allows a CatalogSubscription to point to
# a single image which keeps updating there by allowing auto upgrades
CATALOG_IMG_LATEST ?= $(IMG_BASE)-catalog:latest

# Build a catalog image by adding bundle images to an empty catalog using the
# operator package manager tool, 'opm'.
.PHONY: catalog-image
catalog-image: $(OPM)
	mkdir $(CATALOG_TEMP)/observability-operator-index
	cp olm/observability-operator-index.Dockerfile $(CATALOG_TEMP)
	./olm/update-channels.sh $(CHANNELS) $(OPERATOR_BUNDLE) $(BUNDLE_IMG)
	$(OPM) alpha render-template basic --output yaml --migrate-level bundle-object-to-csv-metadata olm/index-template.yaml > $(CATALOG_TEMP)/observability-operator-index/index.yaml
	$(OPM) validate $(CATALOG_TEMP)/observability-operator-index

	$(CONTAINER_RUNTIME) build \
		-f $(CATALOG_TEMP)/observability-operator-index.Dockerfile \
		-t $(CATALOG_IMG)

	# tag the catalog img:version as latest so that continious release
	# is possible by refering to latest tag instead of a version
	$(CONTAINER_RUNTIME) tag $(CATALOG_IMG) $(CATALOG_IMG_LATEST)

# NOTE: This is required to enable continuous deployment to
# staging/integration environments via app-interface (OSD-13603)
#
# The git short-hash of the most recent commit in the main branch.
# This will be used to associate the catalog image with the operator code that
# was used to build the imate.
CATALOG_IMG_SHA = $(CATALOG_IMG_BASE):$(shell git rev-parse --short=8 $(RELEASE_SHA))

# NOTE: This target ensures that the catalog image points to the
# commit in the main branch that was used to build the catalog image
# In a prior version we used the commit on the olm-catalog branch to tag this.
.PHONY: catalog-tag-sha
catalog-tag-sha: ## Push a catalog image.
	$(CONTAINER_RUNTIME) tag $(CATALOG_IMG) $(CATALOG_IMG_SHA)

# Push the catalog image.
.PHONY: catalog-push
catalog-push: catalog-tag-sha ## Push a catalog image.
	$(CONTAINER_RUNTIME) push $(PUSH_OPTIONS) $(CATALOG_IMG)
	$(CONTAINER_RUNTIME) push $(PUSH_OPTIONS) $(CATALOG_IMG_LATEST)
	$(CONTAINER_RUNTIME) push $(PUSH_OPTIONS) $(CATALOG_IMG_SHA)

## package-operator package

# The image tag given to the resulting package image
PACKAGE_IMG_BASE ?= $(IMG_BASE)-package
PACKAGE_IMG ?= $(PACKAGE_IMG_BASE):$(VERSION)

.PHONY: package
package: generate
	cd deploy/package-operator && \
		$(CONTAINER_RUNTIME) build \
			-f package.Containerfile \
			-t $(PACKAGE_IMG) package/

.PHONY: package-kubeconfig
package-kubeconfig: generate-package-resources-kubeconfig
	cd deploy/package-operator && \
		$(CONTAINER_RUNTIME) build \
			-f package.Containerfile \
			-t $(PACKAGE_IMG)-kubeconfig package/

.PHONY: package-push
package-push:
	$(CONTAINER_RUNTIME) push $(PUSH_OPTIONS) $(PACKAGE_IMG)

.PHONY: package-push-kubeconfig
package-push-kubeconfig:
	$(CONTAINER_RUNTIME) push $(PUSH_OPTIONS) $(PACKAGE_IMG)-kubeconfig

## Release process

.PHONY: release
release: operator-image operator-push bundle-image bundle-push catalog-image catalog-push

STANDARD_VERSION=$(TOOLS_DIR)/standard-version
$(STANDARD_VERSION):
	npm install -g --prefix tmp standard-version

.PHONY: initiate-release
initiate-release: $(STANDARD_VERSION)
	git fetch https://github.com/rhobs/observability-operator.git --tags
	$(STANDARD_VERSION) -a --skip.tag # The tag will be created in the pipeline

.PHONY: initiate-release-as
initiate-release-as: $(STANDARD_VERSION)
	git fetch https://github.com/rhobs/observability-operator.git --tags
	$(STANDARD_VERSION) -a --skip.tag --release-as $(RELEASE_VERSION)

.PHONY: kind-cluster
kind-cluster: $(OPERATOR_SDK)
	kind create cluster --config hack/kind/config.yaml
	$(OPERATOR_SDK) olm install
	kubectl apply -f hack/kind/registry.yaml -n $(COO_NAMESPACE)
	kubectl create -k deploy/crds/kubernetes/
	kubectl create -k deploy/dependencies

.PHONY: deploy
deploy: $(OPERATOR_SDK) operator-image operator-push bundle-image bundle-push run-bundle

.PHONY: run-bundle
run-bundle: check-jq
	kubectl get ns/$(COO_NAMESPACE) 2> /dev/null || kubectl create namespace $(COO_NAMESPACE)
	$(OPERATOR_SDK) run bundle $(BUNDLE_IMG) --namespace $(COO_NAMESPACE) --install-mode AllNamespaces
	# SDK sets manual InstallPlan approval, which also affects subscriptions created by COO.
	kubectl patch -n $(COO_NAMESPACE) \
		"subscription/$$(./hack/olm/find-bundle-subscription.sh $(COO_NAMESPACE))" \
		--type merge -p '{"spec":{"installPlanApproval":"Automatic"}}'

.PHONY: undeploy
undeploy: $(OPERATOR_SDK)
	$(OPERATOR_SDK) cleanup observability-operator --namespace $(COO_NAMESPACE) --delete-all=false --timeout 5m

.PHONY: clean
clean: clean-tools
	rm -rf bundle/ bundle.Dockerfile

.PHONY: run-local
COO_POD_SELECTOR=-n $(COO_NAMESPACE) -l app.kubernetes.io/name=observability-operator,app.kubernetes.io/component=operator
run-local: generate-deepcopy
	kubectl scale -n $(COO_NAMESPACE) --replicas=0 deploy/observability-operator
	@pods=$$(kubectl get pods $(COO_POD_SELECTOR) -o name) || exit $$?; \
	if [ -n "$$pods" ]; then \
		kubectl wait $(COO_POD_SELECTOR) --for=delete pod --timeout=2m; \
	fi
	go run ./cmd/operator/... --namespace=$(COO_NAMESPACE) --zap-devel $(RUN_ARGS)

.PHONY: scale-up
scale-up:
	kubectl scale -n $(COO_NAMESPACE) --replicas=1 deploy/observability-operator
