DOCKER_TAG=$(shell git rev-parse HEAD)
DOCKER_IMAGE=parkr/mypod:$(DOCKER_TAG)

all: build test

build:
	go install ./...

test:
	go test ./...

docker-buildx-info:
	docker buildx version
	docker buildx ls

docker-buildx-create: docker-buildx-info
	docker buildx create --platform linux/amd64,linux/arm64 --use

docker-build: docker-buildx-info
	@attempt=1; \
	while [ $$attempt -le 3 ]; do \
		docker buildx build -t $(DOCKER_IMAGE) --platform linux/arm64,linux/amd64 . && exit 0; \
		status=$$?; \
		if [ $$attempt -eq 3 ]; then exit $$status; fi; \
		echo "Docker build failed (attempt $$attempt/3); retrying in 15s..."; \
		sleep 15; \
		attempt=$$((attempt + 1)); \
	done

docker-release: docker-build
	docker buildx build -t $(DOCKER_IMAGE) --platform linux/arm64,linux/amd64 --push .

docker-server: docker-build
	docker run \
		-it \
		--user $(shell id -u):$(shell id -g) \
		-v $(shell pwd)/example:/storage \
		-p 5312:5312 \
		$(DOCKER_IMAGE) \
		-http=:5312 \
		-debug=true

docker-debug: docker-build
	docker run \
		-it \
		--net=host \
		--user $(shell id -u):$(shell id -g) \
		-v $(shell pwd)/example:/storage \
		-p 5312:5312 \
		--entrypoint=/bin/sh \
		$(DOCKER_IMAGE)
