# Copyright © 2026 Altran Technologies, a part of Capgemini Group.

# Parameters for setting make environment for SMSF SMService.

SERVICE_ROOT=$(GOPATH)/src/ViNGC/smsf/SMService/

# Set multiple directory paths which need to be compiled.
# Ex: SERVICE_SUBDIRS+=SERVICE_ROOT/<path relative to SERVICE_ROOT>
SMService_SUBDIRS=

# Compile time variables related to Plugins
EnableDefPluginOptions= main.EnableDefPlugin=true

EnableCustPluginOptions= main.EnableCustPlugin=true

EnableLoggerPluginOptions= main.EnableLoggerPlugin=true

LDFLAGS=-X $(EnableDefPluginOptions) -X $(EnableCustPluginOptions) -X $(EnableLoggerPluginOptions)

BUILD_MODE=GOBUILD_BASELESS
