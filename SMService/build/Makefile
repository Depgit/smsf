# Copyright © 2026 Altran Technologies, a part of Capgemini Group.


# Makefile for service

include custom.mk

# Exporting GO system Variable
export GOPATH=${PWD}/../../../../../:${PWD}/../../../vendor
GOFMT=gofmt -w
ifeq ($(BUILD_MODE),GOBUILD_BASELESS)
GOBUILD=CGO_ENABLED=0 go build -v -trimpath
GO_LDFLAG=-ldflags "-s -w"
else
GOBUILD=go build -v -trimpath -buildmode=pie
GO_LDFLAG=-ldflags "-s -w '-linkmode=external' -extldflags '-fuse-ld=bfd' $(LDFLAGS)"
endif
GOLINT=golangci-lint run --max-issues-per-linter 0 --max-same-issues 0 --tests=false --timeout=5m0s

# Exporting service specific variables
GOGETFILES=golang.org/x/oauth2 golang.org/x/net github.com/gorilla/mux github.com/antihax
SERVICE_NAME=SMService
CLIENT_DIR=client
SERVER_DIR=server
MODELS_DIR=models
SERVICE_DIR=genHandler
ADV_SERVICE_DIR=advHandler
MAIN_SERVICE_DIR=handler
APP_DIR=app
COMMON_DIR=../common
CFGNOTIFICATION_DIR=cfgNotification

SERVICE_PATH=${PWD}/../../$(SERVICE_NAME)
COMMON_REST_DIR_PATH=../../common/rest
TO_ENABLE_LIST= -E errcheck -E govet -E ineffassign -E staticcheck -E misspell -E godot -E unused -E bodyclose -E exhaustruct -E exhaustive -E goconst -E gocyclo -E mnd -E gosec -E ireturn -E makezero  -E nilerr -E prealloc -E predeclared -E rowserrcheck -E unparam -E wastedassign -E unused -E dupl -E gochecknoinits -E gocritic -E lll -E nakedret -E revive -E unconvert

APPTARGET=$(SERVICE_PATH)/$(APP_DIR)/bin/$(SERVICE_NAME)

all: client server service 
	@echo "GOPATH: $(GOPATH)"

get: 
	@echo "go get all missing 3rd party dependencies..."
	go get $(GOGETFILES)
	for i in $(SMService_SUBDIRS); \
	do \
		echo "go-get for module $$i" ;  \
		(cd $$i ;  \
		make get; \
		) ;  \
	done

client: 
	@echo "Building service client module..."
	$(GOFMT) $(SERVICE_PATH)/$(COMMON_REST_DIR_PATH)/$(SERVICE_NAME)/$(MODELS_DIR)/*.go
	$(GOFMT) $(SERVICE_PATH)/$(COMMON_REST_DIR_PATH)/$(SERVICE_NAME)/$(CLIENT_DIR)/*.go
	$(GOBUILD) $(SERVICE_PATH)/$(COMMON_REST_DIR_PATH)/$(SERVICE_NAME)/$(MODELS_DIR)/*.go
	$(GOBUILD) $(SERVICE_PATH)/$(COMMON_REST_DIR_PATH)/$(SERVICE_NAME)/$(CLIENT_DIR)/*.go

modules: 
	
# How many modules to build in parallel (override on CLI: make module-all MAKE_P=16)
MAKE_P ?= 1

.PHONY: module-all
module-all: 
	@echo "Building all service modules in parallel: $(SUBDIRS) | jobs: $(MAKE_P)"
	@printf '%s\0' $(SUBDIRS) | xargs -0 -r -P $(MAKE_P) -n1 sh -c '\
        mod="$$2"; \
        echo "[AUSF][MODULE-ALL][START] $$mod"; \
        if [ -n "$(MakeOptions)" ]; then \
            ( cd ../"$$mod"/build && make MakeOptions="$(MakeOptions)" ); \
        else \
            ( cd ../"$$mod"/build && make ); \
        fi; \
        echo "[AUSF][MODULE-ALL][DONE ] $$mod"' _ {}


server: modules
	@echo "Building service server module..."
	$(GOFMT) $(SERVICE_PATH)/$(COMMON_REST_DIR_PATH)/$(SERVICE_NAME)/$(MODELS_DIR)/*.go
	$(GOFMT) $(SERVICE_PATH)/$(SERVER_DIR)/$(SERVICE_DIR)/*.go
	$(GOFMT) $(SERVICE_PATH)/$(SERVER_DIR)/$(ADV_SERVICE_DIR)/*.go
	$(GOFMT) $(SERVICE_PATH)/$(SERVER_DIR)/$(MAIN_SERVICE_DIR)/*.go
	$(GOFMT) $(SERVICE_PATH)/$(COMMON_DIR)/*.go
	$(GOFMT) $(SERVICE_PATH)/$(COMMON_DIR)/$(CFGNOTIFICATION_DIR)/*.go
	if command -v golangci-lint ; then \
                rm -rf jenkinsResults; \
                mkdir jenkinsResults; \
                $(GOLINT) ../../common ../server/handler $(TO_ENABLE_LIST) > jenkinsResults/golangciLintResult.txt ; \
        fi
	$(GOBUILD) $(SERVICE_PATH)/$(COMMON_REST_DIR_PATH)/$(SERVICE_NAME)/$(MODELS_DIR)/*.go
	$(GOBUILD) $(SERVICE_PATH)/$(SERVER_DIR)/$(SERVICE_DIR)/*.go
	$(GOBUILD) $(SERVICE_PATH)/$(SERVER_DIR)/$(ADV_SERVICE_DIR)/*.go
	$(GOBUILD) $(SERVICE_PATH)/$(SERVER_DIR)/$(MAIN_SERVICE_DIR)/*.go

service: server
	@echo "Generating service executable..."
	$(GOFMT) $(SERVICE_PATH)/$(APP_DIR)/*.go
	$(GOBUILD) $(GO_LDFLAG) -o $(APPTARGET) $(SERVICE_PATH)/$(APP_DIR)/*.go

clean: ## Remove previous build
	@echo "Clean previous build"
	rm -fv $(APPTARGET)
	for i in $(SMService_SUBDIRS); \
	do \
		echo "Clean in module $$i" ; \
		(cd $$i ; \
		make clean; \
		) ; \
	done

