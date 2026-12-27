#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

case "${1:-all}" in
  unit)  go test -short ./... ;;
  all)   go test -count=1 ./... ;;
  one)   go test -count=1 -v -run "${2:?give a test name}" ./... ;;
  cover) go test -coverprofile=coverage.out ./...
         go tool cover -html=coverage.out -o coverage.html ;;
  check) gofmt -w . && go vet ./... && go test -count=1 ./... ;;
  api)   npx newman run postman/payment-switch.postman_collection.json \
           -e postman/local.postman_environment.json ;;
  *)     echo "usage: $0 unit|all|one <name>|cover|check|api"; exit 1 ;;
esac