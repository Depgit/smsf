include ../../build/custom.mk
# Copyright © 2026 Altran Technologies, a part of Capgemini Group.


# Parameters for setting make environment for SMSF service.
SERVICE_ROOT=$(PWD)/../

# Set multiple directory path which needs to be compiled
# Ex : SERVICE_SUBDIRS+=SERVICE_ROOT/<Path relative to SERVICE_ROOT>
SUBDIRS= SMService

export REL_TAG := $(shell cat ../../CNE/CustomOS/init.env | grep REL_TAG | cut -d "=" -f 2 | tr -d '"')
