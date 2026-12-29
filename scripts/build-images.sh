#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

TAG="${TAG:-latest}"
REGISTRY="${REGISTRY:-}"
PLATFORM="${PLATFORM:-}"
PUSH=false
NO_CACHE=false
TARGETS=()

usage() {
  cat <<EOF
Usage: $(basename "$0") [options] [target...]

Build LocaleHub Docker images individually or together.

Targets (default: all-in-one):
  all-in-one   Single image bundling migrations + Go Fiber API + Vue SPA (./Dockerfile)
  migration    Standalone migration binary image (./localeHub-migration/Dockerfile)
  service      Backend Go Fiber API image (./localeHub-service/Dockerfile)
  ui           Frontend Nginx + Vue SPA image (./localeHub-ui/Dockerfile)
  split        All 3 split images (migration, service, ui)
  all          All 4 images (all-in-one + split)

Options:
  -t, --tag <tag>           Image tag (default: \$TAG or "latest")
  -r, --registry <prefix>   Optional registry/namespace prefix (e.g. ghcr.io/org)
  -p, --platform <arch>     Target platform(s) via buildx (e.g. linux/amd64,linux/arm64)
      --push                Push built images to registry
      --no-cache            Disable Docker layer cache
  -h, --help                Show this help message

Examples:
  ./scripts/build-images.sh all-in-one
  ./scripts/build-images.sh service ui --tag v1.0.0
  ./scripts/build-images.sh split --registry ghcr.io/myorg --tag v1.0.0
  ./scripts/build-images.sh all --registry ghcr.io/myorg --tag v1.0.0 --platform linux/amd64,linux/arm64 --push
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    -t|--tag)
      TAG="$2"
      shift 2
      ;;
    -r|--registry)
      REGISTRY="${2%/}"
      shift 2
      ;;
    -p|--platform)
      PLATFORM="$2"
      shift 2
      ;;
    --push)
      PUSH=true
      shift
      ;;
    --no-cache)
      NO_CACHE=true
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    all-in-one|migration|service|ui|split|all)
      TARGETS+=("$1")
      shift
      ;;
    *)
      echo "Error: unknown argument '$1'" >&2
      echo "Run '$(basename "$0") --help' for usage." >&2
      exit 1
      ;;
  esac
done

if [[ ${#TARGETS[@]} -eq 0 ]]; then
  TARGETS=("all-in-one")
fi

# Expand group targets while preserving order and deduplicating
EXPANDED=()
add_unique() {
  local item="$1"
  for existing in "${EXPANDED[@]:-}"; do
    [[ "$existing" == "$item" ]] && return 0
  done
  EXPANDED+=("$item")
}

for t in "${TARGETS[@]}"; do
  case "$t" in
    split)
      add_unique "migration"
      add_unique "service"
      add_unique "ui"
      ;;
    all)
      add_unique "all-in-one"
      add_unique "migration"
      add_unique "service"
      add_unique "ui"
      ;;
    *)
      add_unique "$t"
      ;;
  esac
done

image_ref() {
  local name="$1"
  if [[ -n "$REGISTRY" ]]; then
    echo "${REGISTRY}/${name}:${TAG}"
  else
    echo "${name}:${TAG}"
  fi
}

build_one() {
  local name="$1"
  local dockerfile="$2"
  local context="$3"
  local ref
  ref="$(image_ref "$name")"

  echo "==> Building ${ref} (${dockerfile})"

  local args=()
  if [[ -n "$PLATFORM" || "$PUSH" == true ]]; then
    args=(buildx build -f "$dockerfile" -t "$ref")
    [[ -n "$PLATFORM" ]] && args+=(--platform "$PLATFORM")
    [[ "$NO_CACHE" == true ]] && args+=(--no-cache)
    if [[ "$PUSH" == true ]]; then
      args+=(--push)
    elif [[ "$PLATFORM" != *","* ]]; then
      args+=(--load)
    fi
    args+=("$context")
  else
    args=(build -f "$dockerfile" -t "$ref")
    [[ "$NO_CACHE" == true ]] && args+=(--no-cache)
    args+=("$context")
  fi

  docker "${args[@]}"
}

cd "$ROOT_DIR"

for t in "${EXPANDED[@]}"; do
  case "$t" in
    all-in-one)
      build_one "localehub" "Dockerfile" "."
      ;;
    migration)
      build_one "localehub-migration" "localeHub-migration/Dockerfile" "localeHub-migration"
      ;;
    service)
      build_one "localehub-service" "localeHub-service/Dockerfile" "."
      ;;
    ui)
      build_one "localehub-ui" "localeHub-ui/Dockerfile" "localeHub-ui"
      ;;
  esac
done

echo "==> Done! Built targets: ${EXPANDED[*]}"
