#!/bin/sh
set -e

echo "Starting Redis and app via docker-compose..."
docker compose -f deployments/docker-compose.yml up -d

echo "Waiting for app to be ready..."
until curl -sf http://localhost:8080/health > /dev/null; do
  sleep 1
done

echo "Ready at http://localhost:8080"
