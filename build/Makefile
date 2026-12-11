# Copyright © 2026 Altran Technologies, a part of Capgemini Group.


# Makefile for service

include custom.mk

BUILD_IMAGE ?= vingc_src_build_image:ver_$(REL_TAG)


NPROC := $(shell nproc)
MAKE_P := $(shell echo $$(( $(NPROC) < 32 ? 1 : 3 )))


target: ## Build Micro Services (Parallelized inside containers)
	@echo "Building all service modules... $(SERVICE_ROOT)"
	@echo "Building all service modules... $(GOPATH)"
	@echo "Parallel: modules=$(MAKE_P)"

    # --- Packaging ---
	cd $(SERVICE_ROOT)../package/ ; \
    rm -rf $(SERVICE_ROOT)../package/ViNGC_SMSF_Rel_source_* ; \
    rm -rf /home/smsf/src ; \
	python3 packageViNGC.py source src_smsf.cfg SMSF_Rel --allpackages ; \
	mkdir -p /home/smsf/src/ ; \
    /bin/bash -c "tar -xzf ViNGC_SMSF_Rel_source_* --directory=/home/smsf/src/";

    # --- Ensure build image exists ---
	@if [ `docker images -q $(BUILD_IMAGE) | wc -l` -eq "1" ]; then \
        echo "custom image is ready ... " ; \
    else \
        echo "building the custom image ... " ; \
        cd $(SERVICE_ROOT)../build/ ; \
        ./make_custom_build_image.sh ; \
        echo "custom image is ready ... " ; \
    fi

    
	cd $(SERVICE_ROOT)/build/ ; \
    make clean
	@echo "Building SMSF modules in parallel: $(SUBDIRS) | jobs: $(MAKE_P)"

    
	@printf '%s\0' $(SUBDIRS) | xargs -0 -r -P $(MAKE_P) -n1 sh -c '\
        mod="$$2"; \
        echo "[SMSF][START] $$mod"; \
        if [ -n "$(MakeOptions)" ]; then \
            docker run --rm \
                -v "$(SERVICE_ROOT)/$$mod/app/bin/:/home/smsf/src/ViNGC/smsf/$$mod/app/bin/" \
                -v "/home/smsf/src/:/home/smsf/src/" \
                -w "/home/smsf/src/ViNGC/smsf/$$mod/build" \
                $(BUILD_IMAGE) \
                /bin/bash -c " set -e ; cd /home/smsf/src/ViNGC/smsf/$$mod/build; make MakeOptions=\"$(MakeOptions)\""; \
        else \
            docker run --rm \
                -v "$(SERVICE_ROOT)/$$mod/app/bin/:/home/smsf/src/ViNGC/smsf/$$mod/app/bin/" \
                -v "/home/smsf/src/:/home/smsf/src/" \
                -w "/home/smsf/src/ViNGC/smsf/$$mod/build" \
                $(BUILD_IMAGE) \
                /bin/bash -c " set -e ; cd /home/smsf/src/ViNGC/smsf/$$mod/build; make"; \
        fi' _ {}
	rm -rf /home/smsf
all: target

arm: target

docker: ## Create Docker Image 
	@echo "Building all Docker Images... $(SUBDIRS)"
	for i in $(SUBDIRS); \
	do \
		echo "Building in module $$i" ; \
		(cd $(SERVICE_ROOT)/$$i/ || continue; \
		docker build -f Docker/Dockerfile -t `echo $$i | tr A-Z a-z`:ver_$(REL_TAG)_baseless .; \
                docker build -f Docker/Dockerfile.alpine -t `echo $$i | tr A-Z a-z`:ver_$(REL_TAG) .; \
		) ; \
	done
dockerpush: ## Create Docker Image 
	@echo "Building all Docker Images... $(SUBDIRS)"
	@echo "Registry Name $(DOCKER_REGISTRY)"
	for i in $(SUBDIRS); \
	do \
		echo "Building in module $$i" ; \
		(cd $(SERVICE_ROOT)/$$i/ || continue ; \
		docker build -f Docker/Dockerfile -t $(DOCKER_REGISTRY)`echo $$i | tr A-Z a-z`:ver_$(REL_TAG)_baseless .; \
                docker build -f Docker/Dockerfile.alpine -t $(DOCKER_REGISTRY)`echo $$i | tr A-Z a-z`:ver_$(REL_TAG) .; \
		docker push $(DOCKER_REGISTRY)`echo $$i | tr A-Z a-z`:ver_$(REL_TAG) ; \
                docker push $(DOCKER_REGISTRY)`echo $$i | tr A-Z a-z`:ver_$(REL_TAG)_baseless ; \
		) ; \
	done
dockerpushclean: ## Create Docker Image 
	@echo "Clean docker Images From Registry.. $(SUBDIRS)"
	@echo "Registry Name $(DOCKER_REGISTRY)"
	for i in $(SUBDIRS); \
	do \
		echo "Removing Image From Registry $$i" ; \
		(cd $(SERVICE_ROOT)/$$i/ || continue; \
		docker rmi $(DOCKER_REGISTRY)`echo $$i | tr A-Z a-z`:ver_$(REL_TAG) ; \
                docker rmi $(DOCKER_REGISTRY)`echo $$i | tr A-Z a-z`:ver_$(REL_TAG)_baseless ; \
		) ; \
	done

clean: ## Remove previous build
	@echo "Clean previous build"
	for i in $(SUBDIRS); \
	do \
		echo "Clean in module $$i" ; \
		if command -v docker ; \
		then\
			docker rmi -f `echo $$i | tr A-Z a-z`:ver_$(REL_TAG) ;\
                        docker rmi -f `echo $$i | tr A-Z a-z`:ver_$(REL_TAG)_baseless ;\
		fi;\
		(cd $(SERVICE_ROOT)/$$i/build || continue; \
		make clean || exit 1 ; \
		) ; \
	done

arm_clean: ## Remove previous build
	@echo "Clean previous build"
	for i in $(SUBDIRS); \
	do \
		echo "Clean in module $$i" ; \
		(cd $(SERVICE_ROOT)/$$i/build ; \
		make clean; \
		) ; \
	done
cleanall: clean
