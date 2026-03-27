#!/bin/bash

# Exit on error
set -e

# Default values
REPO="jacktea"
TAG="latest"
PLATFORMS="linux/amd64,linux/arm64"
PUSH=false

# Help function
show_help() {
    echo "Usage: $0 [options]"
    echo "Options:"
    echo "  -t, --tag <tag>        Docker image tag (default: latest)"
    echo "  -r, --repo <repo>      Docker repository name (default: bridgeplane)"
    echo "  -p, --platforms <p>    Platforms to build (default: linux/amd64,linux/arm64)"
    echo "  --push                 Push images to registry (default: false, just load locally if single platform)"
    echo "  -h, --help             Show this help message"
}

# Parse arguments
while [[ $# -gt 0 ]]; do
    case $1 in
        -t|--tag)
            TAG="$2"
            shift 2
            ;;
        -r|--repo)
            REPO="$2"
            shift 2
            ;;
        -p|--platforms)
            PLATFORMS="$2"
            shift 2
            ;;
        --push)
            PUSH=true
            shift
            ;;
        -h|--help)
            show_help
            exit 0
            ;;
        *)
            echo "Unknown option: $1"
            show_help
            exit 1
            ;;
    esac
done

# Ensure buildx is available
if ! docker buildx version > /dev/null 2>&1; then
    echo "Error: docker buildx is not installed or enabled."
    exit 1
fi

# Ensure a builder exists and is selected
BUILDER_NAME="bridgeplane-builder"
if ! docker buildx inspect "$BUILDER_NAME" > /dev/null 2>&1; then
    echo "Creating new buildx builder: $BUILDER_NAME"
    docker buildx create --name "$BUILDER_NAME" --use
else
    docker buildx use "$BUILDER_NAME"
fi

# Multi-platform build requires push or a registry, or it will only save one arch to local docker images if we use --load
# However, buildx build --platform p1,p2 --load is not supported. 
# We use --push if multiple platforms are specified, otherwise we can use --load for local dev.
EXTRA_ARGS="--load"
if [[ "$PUSH" == "true" ]]; then
    EXTRA_ARGS="--push"
elif [[ "$PLATFORMS" == *","* ]]; then
    echo "Warning: Multiple platforms detected but --push is not set."
    echo "Docker buildx does not support --load for multiple platforms simultaneously."
    echo "Falling back to building without loading to Docker (caching only)."
    echo "Use --push to push to a registry, or specify a single platform with --platforms to use locally."
    EXTRA_ARGS=""
fi

echo "Building Agent image: $REPO/bridge-plane-agent:$TAG for $PLATFORMS..."
docker buildx build \
    --platform "$PLATFORMS" \
    -t "$REPO/bridge-plane-agent:$TAG" \
    -f deploy/agent.Dockerfile \
    $EXTRA_ARGS .

echo "Building Server image: $REPO/bridge-plane-server:$TAG for $PLATFORMS..."
docker buildx build \
    --platform "$PLATFORMS" \
    -t "$REPO/bridge-plane-server:$TAG" \
    -f deploy/server.Dockerfile \
    $EXTRA_ARGS .

echo "Build completed successfully!"
