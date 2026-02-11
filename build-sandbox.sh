#!/usr/bin/env bash
set -euo pipefail

# Build the sandbox Docker image locally and configure ma to use it.

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
DOCKER_DIR="$SCRIPT_DIR/docker"
IMAGE_TAG="ma-sandbox:local"
CONFIG_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/ma"
CONFIG_FILE="$CONFIG_DIR/config.yaml"

if [ ! -f "$DOCKER_DIR/Dockerfile" ]; then
    echo "Error: docker/Dockerfile not found at $DOCKER_DIR/Dockerfile" >&2
    echo "Run this script from the ma repository." >&2
    exit 1
fi

echo "Building $IMAGE_TAG from $DOCKER_DIR/Dockerfile..."
docker build -t "$IMAGE_TAG" "$DOCKER_DIR"
echo "Build complete: $IMAGE_TAG"

# Update ~/.config/ma/config.yaml to use the local image.
mkdir -p "$CONFIG_DIR"

if [ ! -f "$CONFIG_FILE" ]; then
    cat > "$CONFIG_FILE" <<EOF
sandbox:
  image: $IMAGE_TAG
EOF
    chmod 0600 "$CONFIG_FILE"
    echo "Created $CONFIG_FILE with sandbox.image: $IMAGE_TAG"
elif grep -q "^sandbox:" "$CONFIG_FILE"; then
    if grep -q "^  image:" "$CONFIG_FILE"; then
        sed -i.bak "s|^  image:.*|  image: $IMAGE_TAG|" "$CONFIG_FILE" && rm -f "$CONFIG_FILE.bak"
        echo "Updated sandbox.image in $CONFIG_FILE to $IMAGE_TAG"
    else
        sed -i.bak "/^sandbox:/a\\
  image: $IMAGE_TAG" "$CONFIG_FILE" && rm -f "$CONFIG_FILE.bak"
        echo "Added sandbox.image to $CONFIG_FILE: $IMAGE_TAG"
    fi
else
    printf "\nsandbox:\n  image: %s\n" "$IMAGE_TAG" >> "$CONFIG_FILE"
    echo "Added sandbox section to $CONFIG_FILE with image: $IMAGE_TAG"
fi

echo ""
echo "Done! ma will now use the locally built image."
echo "To revert, remove or change 'sandbox.image' in $CONFIG_FILE"
