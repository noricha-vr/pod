#!/bin/bash
set -e

# Setup test environment
TEST_DIR="test_env_copy_$(date +%s)"
mkdir -p "$TEST_DIR"
cd "$TEST_DIR"

echo "📂 Creating test repo in $TEST_DIR..."
mkdir repo
cd repo
git init
echo "# Test Repo" > README.md
git add README.md
git commit -m "Initial commit"

# Create expected env files
echo "SECRET=true" > .env
echo "LOCAL=true" > .env.local
echo "TRACKED=true" > .env.tracked
git add .env.tracked
git commit -m "Add tracked env"

# Build pod
echo "🔨 Building pod..."
go build -o ../pod ../../main.go

# Run pod new
echo "🚀 Running pod new..."
../pod new feature-test

# Verify
echo "🔍 Verifying..."
NEW_DIR="../repo-feature-test"

if [ -f "$NEW_DIR/.env" ]; then
    echo "✅ .env copied"
else
    echo "❌ .env NOT copied"
    exit 1
fi

if [ -f "$NEW_DIR/.env.local" ]; then
    echo "✅ .env.local copied"
else
    echo "❌ .env.local NOT copied"
    exit 1
fi

if [ -f "$NEW_DIR/.env.tracked" ]; then
    echo "✅ .env.tracked exists (via git)"
else
    echo "❌ .env.tracked missing"
    exit 1
fi

echo "🎉 All checks passed!"
cd ../..
rm -rf "$TEST_DIR"
